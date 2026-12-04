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
	return seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clk, DemoPassword: "demo1234", Customers: 50}, pool, clk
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
	assert.Equal(t, 50, sum.Customers)
	assert.Equal(t, 50, count(t, pool, "customers"))
	assert.Equal(t, sum.Events, count(t, pool, "customer_events"))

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
	assert.Equal(t, 50, count(t, pool, "customers"))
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
	assert.Equal(t, 50, count(t, pool, "customers"))
}

// Musteri id'leri e-postadaki numarayla ayni olmali; seed'den sonra eklenen
// musteri id cakismasi yasamamali.
func TestSeeder_CustomerIDsMatchEmailsAndSequenceAdvances(t *testing.T) {
	s, pool, _ := newSeeder(t)
	_, err := s.Run(context.Background(), false)
	require.NoError(t, err)

	var email string
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT email FROM customers WHERE id = 42`).Scan(&email))
	assert.Contains(t, email, "musteri00042@")

	var id int64
	require.NoError(t, pool.QueryRow(context.Background(),
		`INSERT INTO customers (first_name, last_name, email, phone, city, birth_date, language,
		   created_at, sms_consent, email_consent, consent_updated_at)
		 VALUES ('Yeni', 'Musteri', 'yeni@example.com', '+905329999999', 'Ankara', '1990-01-01', 'tr',
		   $1, true, true, $1) RETURNING id`, seedT0).Scan(&id))
	assert.Equal(t, int64(51), id)
}

// Bolum 14'teki ornek brief'in derlenmis sorgusu; seed her kanalda yuzlerce
// kisilik kitle vermeli (D42).
func TestSeeder_ExampleBriefAudienceIsHundredsPerChannel(t *testing.T) {
	s, pool, _ := newSeeder(t)
	s.Customers = 5000
	_, err := s.Run(context.Background(), false)
	require.NoError(t, err)

	anchor := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, consent := range []string{"sms_consent", "email_consent"} {
		var n int
		require.NoError(t, pool.QueryRow(context.Background(), `
			SELECT count(*) FROM customers c
			WHERE c.`+consent+`
			  AND c.city = $1
			  AND EXISTS (SELECT 1 FROM customer_events e
			              WHERE e.customer_id = c.id AND e.type = 'cart_add'
			                AND e.occurred_at >= $2::timestamptz - make_interval(days => $3))
			  AND NOT EXISTS (SELECT 1 FROM customer_events e
			              WHERE e.customer_id = c.id AND e.type = 'purchase'
			                AND e.occurred_at >= $2::timestamptz - make_interval(days => $3))`,
			"\u0130stanbul", anchor, 30).Scan(&n))
		assert.GreaterOrEqual(t, n, 200, consent)
		assert.Less(t, n, 1000, consent)
	}
}

// The VIP example brief with its suggestion accepted (Istanbul, cart_add in
// 30 days, no purchase in 30 days, 5+ purchases in 90 days) must not be empty
// on any channel (bolum 16.1).
func TestSeeder_VIPSuggestionAudienceIsNotEmpty(t *testing.T) {
	s, pool, _ := newSeeder(t)
	s.Customers = 5000
	_, err := s.Run(context.Background(), false)
	require.NoError(t, err)

	anchor := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, consent := range []string{"sms_consent", "email_consent"} {
		var n int
		require.NoError(t, pool.QueryRow(context.Background(), `
			SELECT count(*) FROM customers c
			WHERE c.`+consent+`
			  AND c.city = $1
			  AND EXISTS (SELECT 1 FROM customer_events e
			              WHERE e.customer_id = c.id AND e.type = 'cart_add'
			                AND e.occurred_at >= $2::timestamptz - make_interval(days => 30))
			  AND NOT EXISTS (SELECT 1 FROM customer_events e
			              WHERE e.customer_id = c.id AND e.type = 'purchase'
			                AND e.occurred_at >= $2::timestamptz - make_interval(days => 30))
			  AND (SELECT count(*) FROM customer_events e
			       WHERE e.customer_id = c.id AND e.type = 'purchase'
			         AND e.occurred_at >= $2::timestamptz - make_interval(days => 90)) >= 5`,
			"\u0130stanbul", anchor).Scan(&n))
		assert.GreaterOrEqual(t, n, 10, consent)
	}
}

// Musteri sayisi unutulursa seed sessizce bos veri yazmamali.
func TestSeeder_RejectsNonPositiveCustomerCount(t *testing.T) {
	s, pool, _ := newSeeder(t)
	s.Customers = 0
	_, err := s.Run(context.Background(), false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "musteri sayisi")
	assert.Equal(t, 0, count(t, pool, "users"), "hata durumunda hicbir sey yazilmamali")
}
