package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

type UserStore interface {
	// ByEmail, kullaniciyi ve sifre hash'ini doner. E-posta kucuk harfle aranir.
	ByEmail(ctx context.Context, email string) (domain.User, string, error)
	ByID(ctx context.Context, id int64) (domain.User, error)
}

type userStore struct{ pool *pgxpool.Pool }

func NewUserStore(pool *pgxpool.Pool) UserStore { return &userStore{pool: pool} }

func (s *userStore) ByEmail(ctx context.Context, email string) (domain.User, string, error) {
	var u domain.User
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, name, roles, password_hash FROM users WHERE email = $1`, email).
		Scan(&u.ID, &u.Email, &u.Name, &u.Roles, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, "", ErrNotFound
	}
	return u, hash, err
}

func (s *userStore) ByID(ctx context.Context, id int64) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, name, roles FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return u, err
}
