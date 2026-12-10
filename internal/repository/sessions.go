package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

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

type sessionStore struct{ db *gorm.DB }

func NewSessionStore(db *gorm.DB) SessionStore { return &sessionStore{db: db} }

func (s *sessionStore) Create(ctx context.Context, userID int64, tokenHash []byte, expiresAt, now time.Time) error {
	return s.db.WithContext(ctx).Omit("User").
		Create(&sessionRow{UserID: userID, TokenHash: tokenHash, ExpiresAt: expiresAt, CreatedAt: now}).Error
}

func (s *sessionStore) UserByToken(ctx context.Context, tokenHash []byte, now time.Time) (domain.User, error) {
	var row sessionRow
	err := s.db.WithContext(ctx).Joins("User").
		Where("sessions.token_hash = ? AND sessions.expires_at > ?", tokenHash, now).
		Take(&row).Error
	if err != nil {
		return domain.User{}, notFound(err)
	}
	return row.User.domain(), nil
}

func (s *sessionStore) Delete(ctx context.Context, tokenHash []byte) error {
	return s.db.WithContext(ctx).Where("token_hash = ?", tokenHash).Delete(&sessionRow{}).Error
}

func (s *sessionStore) DeleteExpired(ctx context.Context, tokenHash []byte, now time.Time) error {
	return s.db.WithContext(ctx).Where("token_hash = ? AND expires_at <= ?", tokenHash, now).
		Delete(&sessionRow{}).Error
}
