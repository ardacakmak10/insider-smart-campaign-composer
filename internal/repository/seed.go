package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// SeedCustomer, seed'in yazdigi bir musteridir. ID acikca verilir.
type SeedCustomer struct {
	ID                  int64
	FirstName, LastName string
	Email, Phone        string
	City                string
	BirthDate           time.Time
	Language            string
	CreatedAt           time.Time
	SMSConsent          bool
	EmailConsent        bool
	ConsentUpdatedAt    time.Time
}

// SeedEvent, bir musteri olayidir. AmountCents yalnizca purchase'ta doludur (kurus).
type SeedEvent struct {
	CustomerID  int64
	Type        string
	OccurredAt  time.Time
	AmountCents int64
}

// seedLockID, ayni anda iki seed'in calismasini onleyen advisory lock'un
// anahtaridir (ornegin `make reseed` ile compose'un seed'i ust uste binerse).
const seedLockID = 20261203

// seedBatch toplu yazmada tek INSERT'teki satir sayisidir. En genis tablo
// (customers, 12 kolon) icin 12.000 parametre: Postgres'in 65.535 sinirinin altinda.
const seedBatch = 1000

// SeedStore, seed'in tek transaction icinde calismasini saglar.
type SeedStore interface {
	// WithTx, fn'i bir transaction ve seed kilidi icinde calistirir. fn hata
	// donerse hicbir sey yazilmaz.
	WithTx(ctx context.Context, fn func(SeedTx) error) error
}

// SeedTx, seed transaction'i icindeki islemlerdir.
type SeedTx interface {
	HasUsers(ctx context.Context) (bool, error)
	// Reset, kullanicilari, musterileri ve onlara bagli her seyi siler.
	Reset(ctx context.Context) error
	InsertUser(ctx context.Context, email, name, hash string, createdAt time.Time) error
	// InsertCustomers, musterileri toplu yazar ve id sequence'ini en buyuk id'ye ilerletir.
	InsertCustomers(ctx context.Context, cs []SeedCustomer) error
	InsertEvents(ctx context.Context, es []SeedEvent) error
}

type seedStore struct{ db *gorm.DB }

func NewSeedStore(db *gorm.DB) SeedStore { return &seedStore{db: db} }

func (s *seedStore) WithTx(ctx context.Context, fn func(SeedTx) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(?)`, seedLockID).Error; err != nil {
			return err
		}
		return fn(seedTx{tx: tx})
	})
}

type seedTx struct{ tx *gorm.DB }

func (s seedTx) HasUsers(ctx context.Context) (bool, error) {
	var n int64
	err := s.tx.WithContext(ctx).Model(&userRow{}).Limit(1).Count(&n).Error
	return n > 0, err
}

func (s seedTx) Reset(ctx context.Context) error {
	tx := s.tx.WithContext(ctx)
	// CASCADE kampanyalari ve deliveries'i de siler. channel_status satirlari kalir,
	// yalnizca 429 bilgisi sifirlanir.
	if err := tx.Exec(`TRUNCATE users, sessions, customers, customer_events RESTART IDENTITY CASCADE`).Error; err != nil {
		return err
	}
	return tx.Model(&channelStatusRow{}).Where("TRUE").Updates(map[string]any{
		"paused_until": nil, "last_429_at": nil, "last_retry_after_ms": nil,
		"rescheduled_count": 0, "updated_at": nil,
	}).Error
}

func (s seedTx) InsertUser(ctx context.Context, email, name, hash string, createdAt time.Time) error {
	return s.tx.WithContext(ctx).
		Create(&userRow{Email: email, Name: name, PasswordHash: hash, CreatedAt: createdAt}).Error
}

func (s seedTx) InsertCustomers(ctx context.Context, cs []SeedCustomer) error {
	if len(cs) == 0 {
		return nil
	}
	rows := make([]customerRow, len(cs))
	for i, c := range cs {
		rows[i] = customerRow(c)
	}
	tx := s.tx.WithContext(ctx)
	if err := tx.CreateInBatches(rows, seedBatch).Error; err != nil {
		return err
	}
	// Id'ler acikca yazildi; sonradan eklenen musteri cakismasin diye sequence ilerletilir.
	return tx.Exec(`SELECT setval(pg_get_serial_sequence('customers', 'id'), (SELECT max(id) FROM customers))`).Error
}

func (s seedTx) InsertEvents(ctx context.Context, es []SeedEvent) error {
	if len(es) == 0 {
		return nil
	}
	rows := make([]customerEventRow, len(es))
	for i, e := range es {
		rows[i] = customerEventRow{CustomerID: e.CustomerID, Type: e.Type, OccurredAt: e.OccurredAt}
		if e.Type == "purchase" {
			amount := fmt.Sprintf("%d.%02d", e.AmountCents/100, e.AmountCents%100)
			rows[i].Amount = &amount
		}
	}
	return s.tx.WithContext(ctx).CreateInBatches(rows, seedBatch).Error
}
