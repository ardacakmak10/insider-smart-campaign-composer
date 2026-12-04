package seed_test

import (
	"context"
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
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

var seedT0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func newSeeder(t *testing.T) (seed.Seeder, *pgxpool.Pool, *clock.Fake) {
	t.Helper()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	clk := clock.NewFake(seedT0)
	return seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clk, DemoPassword: "demo1234"}, pool, clk
}

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n))
	return n
}

func TestDemoAccounts_AreFourWithPurposes(t *testing.T) {
	accs := seed.DemoAccounts()
	require.Len(t, accs, 4)
	roles := map[string][]string{}
	for _, a := range accs {
		assert.NotEmpty(t, a.Name)
		assert.NotEmpty(t, a.Purpose)
		roles[a.Email] = a.Roles
	}
	assert.Equal(t, map[string][]string{
		"ayse@demo":   {"editor"},
		"can@demo":    {"editor"},
		"mehmet@demo": {"approver"},
		"zeynep@demo": {"editor", "approver"},
	}, roles)
}

func TestSeeder_CreatesDemoAccountsThatCanLogIn(t *testing.T) {
	s, pool, clk := newSeeder(t)
	sum, err := s.Run(context.Background(), false)
	require.NoError(t, err)
	assert.False(t, sum.Skipped)
	assert.Equal(t, 4, sum.Users)

	users := repository.NewUserStore(pool)
	authSvc := service.NewAuthService(users, repository.NewSessionStore(pool), clk, time.Hour, service.NewLoginLimiter(10, clk))
	for _, a := range seed.DemoAccounts() {
		u, _, err := authSvc.Login(context.Background(), a.Email, "demo1234", "10.0.0.1")
		require.NoError(t, err, a.Email)
		assert.Equal(t, a.Roles, u.Roles)
		assert.Equal(t, a.Name, u.Name)
	}
}

func TestSeeder_IsIdempotent(t *testing.T) {
	s, pool, _ := newSeeder(t)
	_, err := s.Run(context.Background(), false)
	require.NoError(t, err)

	sum, err := s.Run(context.Background(), false)
	require.NoError(t, err)
	assert.True(t, sum.Skipped)
	assert.Equal(t, 4, count(t, pool, "users"))
}

func TestSeeder_ResetReseeds(t *testing.T) {
	s, pool, _ := newSeeder(t)
	_, err := s.Run(context.Background(), false)
	require.NoError(t, err)
	_, hash, err := auth.NewSessionToken()
	require.NoError(t, err)
	_, err = pool.Exec(context.Background(),
		`INSERT INTO sessions (user_id, token_hash, expires_at, created_at)
		 SELECT id, $1, $2, $3 FROM users WHERE email = 'ayse@demo'`, hash, seedT0.Add(time.Hour), seedT0)
	require.NoError(t, err)

	sum, err := s.Run(context.Background(), true)
	require.NoError(t, err)
	assert.False(t, sum.Skipped)
	assert.Equal(t, 4, count(t, pool, "users"))
	assert.Equal(t, 0, count(t, pool, "sessions"))
}
