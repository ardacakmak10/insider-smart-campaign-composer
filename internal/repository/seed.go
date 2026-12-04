package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
	// Reset, kullanicilari ve onlara bagli her seyi (oturumlar) siler.
	Reset(ctx context.Context) error
	InsertUser(ctx context.Context, email, name, hash string, roles []string, createdAt time.Time) error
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
	_, err := s.tx.Exec(ctx, `TRUNCATE users, sessions RESTART IDENTITY CASCADE`)
	return err
}

func (s seedTx) InsertUser(ctx context.Context, email, name, hash string, roles []string, createdAt time.Time) error {
	_, err := s.tx.Exec(ctx,
		`INSERT INTO users (email, name, password_hash, roles, created_at) VALUES ($1, $2, $3, $4, $5)`,
		email, name, hash, roles, createdAt)
	return err
}
