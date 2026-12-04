package repository

import (
	"context"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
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
	InsertUser(ctx context.Context, email, name, hash string, roles []string, createdAt time.Time) error
	// CopyCustomers, musterileri toplu yazar ve id sequence'ini en buyuk id'ye ilerletir.
	CopyCustomers(ctx context.Context, cs []SeedCustomer) error
	CopyEvents(ctx context.Context, es []SeedEvent) error
}

type seedStore struct{ pool *pgxpool.Pool }

func NewSeedStore(pool *pgxpool.Pool) SeedStore { return &seedStore{pool: pool} }

func (s *seedStore) WithTx(ctx context.Context, fn func(SeedTx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, seedLockID); err != nil {
			return err
		}
		return fn(seedTx{tx: tx})
	})
}

type seedTx struct{ tx pgx.Tx }

func (s seedTx) HasUsers(ctx context.Context) (bool, error) {
	var has bool
	err := s.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&has)
	return has, err
}

func (s seedTx) Reset(ctx context.Context) error {
	// CASCADE kampanyalari ve deliveries'i de siler. channel_status satirlari kalir,
	// yalnizca 429 bilgisi sifirlanir.
	if _, err := s.tx.Exec(ctx, `TRUNCATE users, sessions, customers, customer_events RESTART IDENTITY CASCADE`); err != nil {
		return err
	}
	_, err := s.tx.Exec(ctx, `UPDATE channel_status SET paused_until = NULL, last_429_at = NULL,
		last_retry_after_ms = NULL, rescheduled_count = 0, updated_at = NULL`)
	return err
}

func (s seedTx) InsertUser(ctx context.Context, email, name, hash string, roles []string, createdAt time.Time) error {
	_, err := s.tx.Exec(ctx,
		`INSERT INTO users (email, name, password_hash, roles, created_at) VALUES ($1, $2, $3, $4, $5)`,
		email, name, hash, roles, createdAt)
	return err
}

func (s seedTx) CopyCustomers(ctx context.Context, cs []SeedCustomer) error {
	_, err := s.tx.CopyFrom(ctx, pgx.Identifier{"customers"},
		[]string{"id", "first_name", "last_name", "email", "phone", "city", "birth_date", "language",
			"created_at", "sms_consent", "email_consent", "consent_updated_at"},
		pgx.CopyFromSlice(len(cs), func(i int) ([]any, error) {
			c := cs[i]
			return []any{c.ID, c.FirstName, c.LastName, c.Email, c.Phone, c.City,
				pgtype.Date{Time: c.BirthDate, Valid: true}, c.Language, c.CreatedAt,
				c.SMSConsent, c.EmailConsent, c.ConsentUpdatedAt}, nil
		}))
	if err != nil {
		return err
	}
	// Id'ler acikca yazildi; sonradan eklenen musteri cakismasin diye sequence ilerletilir.
	_, err = s.tx.Exec(ctx,
		`SELECT setval(pg_get_serial_sequence('customers', 'id'), (SELECT max(id) FROM customers))
		 WHERE EXISTS (SELECT 1 FROM customers)`)
	return err
}

func (s seedTx) CopyEvents(ctx context.Context, es []SeedEvent) error {
	_, err := s.tx.CopyFrom(ctx, pgx.Identifier{"customer_events"},
		[]string{"customer_id", "type", "occurred_at", "amount"},
		pgx.CopyFromSlice(len(es), func(i int) ([]any, error) {
			e := es[i]
			amount := pgtype.Numeric{}
			if e.Type == "purchase" {
				amount = pgtype.Numeric{Int: big.NewInt(e.AmountCents), Exp: -2, Valid: true}
			}
			return []any{e.CustomerID, e.Type, e.OccurredAt, amount}, nil
		}))
	return err
}
