package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

var authT0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type authEnv struct {
	svc  *service.AuthService
	clk  *clock.Fake
	pool *pgxpool.Pool
}

func newAuthEnv(t *testing.T, perMin int) authEnv {
	t.Helper()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	h, err := auth.HashPassword("demo1234")
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO users (email, name, password_hash, roles, created_at)
		 VALUES ('ayse@demo', 'Ayse', $1, '{editor}', $2)`, h, authT0)
	require.NoError(t, err)
	clk := clock.NewFake(authT0)
	svc := service.NewAuthService(repository.NewUserStore(pool), repository.NewSessionStore(pool),
		clk, 8*time.Hour, service.NewLoginLimiter(perMin, clk))
	return authEnv{svc: svc, clk: clk, pool: pool}
}

func TestLogin_Succeeds(t *testing.T) {
	e := newAuthEnv(t, 10)
	u, token, err := e.svc.Login(context.Background(), "ayse@demo", "demo1234", "10.0.0.1")
	require.NoError(t, err)
	assert.Equal(t, "ayse@demo", u.Email)
	assert.Len(t, token, 43)

	got, err := e.svc.Authenticate(context.Background(), token)
	require.NoError(t, err)
	assert.Equal(t, u.ID, got.ID)
}

func TestLogin_NormalizesEmail(t *testing.T) {
	e := newAuthEnv(t, 10)
	_, _, err := e.svc.Login(context.Background(), "  Ayse@Demo ", "demo1234", "10.0.0.1")
	assert.NoError(t, err)
}

func TestLogin_UnknownEmailLooksLikeWrongPassword(t *testing.T) {
	e := newAuthEnv(t, 10)
	ctx := context.Background()

	start := time.Now()
	_, _, errWrong := e.svc.Login(ctx, "ayse@demo", "yanlis", "10.0.0.1")
	wrong := time.Since(start)
	start = time.Now()
	_, _, errUnknown := e.svc.Login(ctx, "yok@demo", "yanlis", "10.0.0.1")
	unknown := time.Since(start)

	assert.ErrorIs(t, errWrong, service.ErrInvalidCredentials)
	assert.ErrorIs(t, errUnknown, service.ErrInvalidCredentials)
	// Kaba kontrol: iki yol da bcrypt calistirir (zamanlama saldirisi testi degil).
	assert.Less(t, wrong, 5*unknown, "olmayan e-posta belirgin sekilde hizli donmemeli")
	assert.Less(t, unknown, 5*wrong)
}

func TestLogin_EmptyFieldsAreValidationErrors(t *testing.T) {
	e := newAuthEnv(t, 10)
	_, _, err := e.svc.Login(context.Background(), "  ", "", "10.0.0.1")

	var ve *service.ValidationError
	require.True(t, errors.As(err, &ve))
	assert.ErrorIs(t, err, service.ErrValidation)
	assert.Equal(t, map[string]string{"email": "zorunlu", "password": "zorunlu"}, ve.Fields)
}

func TestLogin_ThrottledAfterLimit(t *testing.T) {
	e := newAuthEnv(t, 2)
	ctx := context.Background()
	_, _, _ = e.svc.Login(ctx, "ayse@demo", "yanlis", "10.0.0.1")
	_, _, _ = e.svc.Login(ctx, "ayse@demo", "yanlis", "10.0.0.1")

	_, _, err := e.svc.Login(ctx, "ayse@demo", "demo1234", "10.0.0.1")
	var tm *service.TooManyAttemptsError
	require.True(t, errors.As(err, &tm), "dogru sifre de olsa sinir asildiysa reddedilmeli")
	assert.Equal(t, time.Minute, tm.RetryAfter)
}

func TestAuthenticate_ExpiredSessionIsRejectedAndDeleted(t *testing.T) {
	e := newAuthEnv(t, 10)
	ctx := context.Background()
	_, token, err := e.svc.Login(ctx, "ayse@demo", "demo1234", "10.0.0.1")
	require.NoError(t, err)

	e.clk.Advance(8*time.Hour + time.Second)
	_, err = e.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, service.ErrUnauthenticated)

	var n int
	require.NoError(t, e.pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&n))
	assert.Zero(t, n, "suresi dolmus oturum silinmeli")
}

func TestAuthenticate_UnknownTokenIsUnauthenticated(t *testing.T) {
	e := newAuthEnv(t, 10)
	_, err := e.svc.Authenticate(context.Background(), "yok")
	assert.ErrorIs(t, err, service.ErrUnauthenticated)
	_, err = e.svc.Authenticate(context.Background(), "")
	assert.ErrorIs(t, err, service.ErrUnauthenticated)
}

func TestLogout_InvalidatesToken(t *testing.T) {
	e := newAuthEnv(t, 10)
	ctx := context.Background()
	_, token, err := e.svc.Login(ctx, "ayse@demo", "demo1234", "10.0.0.1")
	require.NoError(t, err)

	require.NoError(t, e.svc.Logout(ctx, token))
	_, err = e.svc.Authenticate(ctx, token)
	assert.ErrorIs(t, err, service.ErrUnauthenticated)
}
