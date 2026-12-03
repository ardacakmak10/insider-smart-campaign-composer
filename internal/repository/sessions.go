package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// SessionStore, oturumlari token hash'i ile tutar; ham token DB'ye yazilmaz (D3).
type SessionStore interface {
	Create(ctx context.Context, userID int64, tokenHash []byte, expiresAt, now time.Time) error
	// UserByToken, suresi dolmamis oturumun kullanicisini doner.
	UserByToken(ctx context.Context, tokenHash []byte, now time.Time) (domain.User, error)
	Delete(ctx context.Context, tokenHash []byte) error
	// DeleteExpired, oturumu yalnizca suresi dolmussa siler.
	DeleteExpired(ctx context.Context, tokenHash []byte, now time.Time) error
}

type sessionStore struct{ pool *pgxpool.Pool }

func NewSessionStore(pool *pgxpool.Pool) SessionStore { return &sessionStore{pool: pool} }

func (s *sessionStore) Create(ctx context.Context, userID int64, tokenHash []byte, expiresAt, now time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at, created_at) VALUES ($1, $2, $3, $4)`,
		userID, tokenHash, expiresAt, now)
	return err
}

func (s *sessionStore) UserByToken(ctx context.Context, tokenHash []byte, now time.Time) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.email, u.name, u.roles
		   FROM sessions s JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = $1 AND s.expires_at > $2`, tokenHash, now).
		Scan(&u.ID, &u.Email, &u.Name, &u.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return u, err
}

func (s *sessionStore) Delete(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *sessionStore) DeleteExpired(ctx context.Context, tokenHash []byte, now time.Time) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM sessions WHERE token_hash = $1 AND expires_at <= $2`, tokenHash, now)
	return err
}
