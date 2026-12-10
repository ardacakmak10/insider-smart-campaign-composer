package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

type UserStore interface {
	// ByEmail, kullaniciyi ve sifre hash'ini doner. E-posta kucuk harfle aranir.
	ByEmail(ctx context.Context, email string) (domain.User, string, error)
	ByID(ctx context.Context, id int64) (domain.User, error)
}

type userStore struct{ db *gorm.DB }

func NewUserStore(db *gorm.DB) UserStore { return &userStore{db: db} }

func (s *userStore) ByEmail(ctx context.Context, email string) (domain.User, string, error) {
	var u userRow
	if err := s.db.WithContext(ctx).Where("email = ?", email).Take(&u).Error; err != nil {
		return domain.User{}, "", notFound(err)
	}
	return u.domain(), u.PasswordHash, nil
}

func (s *userStore) ByID(ctx context.Context, id int64) (domain.User, error) {
	var u userRow
	if err := s.db.WithContext(ctx).Take(&u, id).Error; err != nil {
		return domain.User{}, notFound(err)
	}
	return u.domain(), nil
}
