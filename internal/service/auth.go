package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

var (
	// ErrInvalidCredentials: e-posta yok ya da sifre yanlis. Ikisi ayirt edilmez.
	ErrInvalidCredentials = errors.New("e-posta veya sifre hatali")
	// ErrUnauthenticated: oturum yok, gecersiz ya da suresi dolmus.
	ErrUnauthenticated = errors.New("oturum yok")
	// ErrValidation, *ValidationError'in errors.Is ile eslestigi hatadir.
	ErrValidation = errors.New("dogrulama hatasi")
)

// ValidationError, alan bazli dogrulama hatalaridir (alan -> aciklama).
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string        { return fmt.Sprintf("dogrulama hatasi: %v", e.Fields) }
func (e *ValidationError) Is(target error) bool { return target == ErrValidation }

// TooManyAttemptsError, giris siniri asildiginda doner.
type TooManyAttemptsError struct {
	RetryAfter time.Duration
}

func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("cok fazla giris denemesi; %s sonra tekrar deneyin", e.RetryAfter)
}

type AuthService struct {
	users    repository.UserStore
	sessions repository.SessionStore
	clk      clock.Clock
	ttl      time.Duration
	limiter  *LoginLimiter
}

func NewAuthService(users repository.UserStore, sessions repository.SessionStore,
	clk clock.Clock, ttl time.Duration, limiter *LoginLimiter) *AuthService {
	return &AuthService{users: users, sessions: sessions, clk: clk, ttl: ttl, limiter: limiter}
}

// Login, kimligi dogrular ve yeni bir oturum acar. Ham token yalnizca cagirana
// doner (cookie'ye yazilmak icin); DB'de hash'i tutulur.
func (s *AuthService) Login(ctx context.Context, email, password, ip string) (domain.User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fields := map[string]string{}
	if email == "" {
		fields["email"] = "zorunlu"
	}
	if password == "" {
		fields["password"] = "zorunlu"
	}
	if len(fields) > 0 {
		return domain.User{}, "", &ValidationError{Fields: fields}
	}

	if ok, retry := s.limiter.Allow(ip); !ok {
		return domain.User{}, "", &TooManyAttemptsError{RetryAfter: retry}
	}

	u, hash, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		auth.DummyCheck(password)
		return domain.User{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return domain.User{}, "", err
	}
	if !auth.CheckPassword(hash, password) {
		return domain.User{}, "", ErrInvalidCredentials
	}

	raw, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return domain.User{}, "", err
	}
	now := s.clk.Now()
	if err := s.sessions.Create(ctx, u.ID, tokenHash, now.Add(s.ttl), now); err != nil {
		return domain.User{}, "", err
	}
	return u, raw, nil
}

// Authenticate, token'in sahibini doner. Suresi dolmus oturum bulunursa silinir.
func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (domain.User, error) {
	if rawToken == "" {
		return domain.User{}, ErrUnauthenticated
	}
	tokenHash := auth.HashToken(rawToken)
	now := s.clk.Now()
	u, err := s.sessions.UserByToken(ctx, tokenHash, now)
	if errors.Is(err, repository.ErrNotFound) {
		if err := s.sessions.DeleteExpired(ctx, tokenHash, now); err != nil {
			return domain.User{}, err
		}
		return domain.User{}, ErrUnauthenticated
	}
	if err != nil {
		return domain.User{}, err
	}
	return u, nil
}

// Logout, oturumu siler. Token zaten yoksa hata degildir.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	return s.sessions.Delete(ctx, auth.HashToken(rawToken))
}
