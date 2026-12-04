package db_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

func TestMigrateUp_AppliesAllAndReportsClean(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	require.NoError(t, db.MigrateUp(url, migrations.FS))

	cur, latest, dirty, err := db.MigrationStatus(ctx, pool, migrations.FS)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, latest, uint(1))
	assert.Equal(t, latest, cur)
	assert.False(t, dirty)
}

func TestMigrateUp_IsIdempotent(t *testing.T) {
	url, _ := dbtest.New(t)

	require.NoError(t, db.MigrateUp(url, migrations.FS))
	require.NoError(t, db.MigrateUp(url, migrations.FS), "ikinci calistirma hata vermemeli")
}

func TestMigrationStatus_FreshDBIsBehind(t *testing.T) {
	ctx := context.Background()
	_, pool := dbtest.New(t)

	cur, latest, dirty, err := db.MigrationStatus(ctx, pool, migrations.FS)
	require.NoError(t, err)
	assert.Equal(t, uint(0), cur)
	assert.GreaterOrEqual(t, latest, uint(1))
	assert.False(t, dirty)
}

func TestUsersRolesCheck_RejectsUnknownRole(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	insert := func(email, roles string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (email, name, password_hash, roles, created_at)
			 VALUES ($1, 'Test', 'x', $2::text[], '2026-12-03T09:00:00Z')`, email, roles)
		return err
	}

	assert.Error(t, insert("a@demo", "{admin}"), "bilinmeyen rol reddedilmeli")
	assert.Error(t, insert("b@demo", "{}"), "rolsuz kullanici reddedilmeli")
	assert.Error(t, insert("d@demo", "{{editor}}"), "iki boyutlu rol dizisi reddedilmeli")
	assert.NoError(t, insert("c@demo", "{editor,approver}"))
}

func TestUsersEmail_IsUniqueAndLowercase(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	insert := func(email string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (email, name, password_hash, roles, created_at)
			 VALUES ($1, 'Test', 'x', '{editor}', '2026-12-03T09:00:00Z')`, email)
		return err
	}

	require.NoError(t, insert("ayse@demo"))
	assert.Error(t, insert("ayse@demo"), "ayni e-posta ikinci kez eklenmemeli")
	assert.Error(t, insert("Ayse@Demo"), "buyuk harfli e-posta reddedilmeli; uygulama kucuk harfe cevirir")
	assert.Error(t, insert(""), "bos e-posta reddedilmeli")
}

func TestUsersPasswordHash_RejectsEmpty(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	_, err := pool.Exec(ctx,
		`INSERT INTO users (email, name, password_hash, roles, created_at)
		 VALUES ('a@demo', 'Test', '', '{editor}', '2026-12-03T09:00:00Z')`)
	assert.Error(t, err, "bos sifre ozeti reddedilmeli")
}

func TestMigrationStatus_ReportsDirty(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	// Yarim kalmis bir migration'i taklit et: /readyz bu durumda hazir dememeli.
	_, err := pool.Exec(ctx, `UPDATE schema_migrations SET dirty = true`)
	require.NoError(t, err)

	_, _, dirty, err := db.MigrationStatus(ctx, pool, migrations.FS)
	require.NoError(t, err)
	assert.True(t, dirty)
}

func TestMigrations_UpDownUp(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()

	require.NoError(t, m.Up())
	require.NoError(t, m.Down(), "down migration'lari hatasiz calismali")

	var tables int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name IN ('users', 'sessions', 'customers', 'customer_events')`).Scan(&tables))
	assert.Equal(t, 0, tables, "down tum tablolari silmeli")

	require.NoError(t, m.Up(), "down'dan sonra up tekrar calismali")
}

func TestMigrations_CustomerChecks(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	customer := func(id int, first, phone, lang string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date, language,
			   created_at, sms_consent, email_consent, consent_updated_at)
			 VALUES ($1, $2, 'Test', $5, $3, 'Ankara', '1990-01-01', $4,
			   '2026-01-01T00:00:00Z', true, true, '2026-01-01T00:00:00Z')`,
			id, first, phone, lang, fmt.Sprintf("m%d@example.com", id))
		return err
	}
	require.NoError(t, customer(1, "", "+905321234567", "tr"), "bos first_name kabul edilmeli")
	assert.Error(t, customer(2, "Ali", "+905321234568", "de"), "gecersiz dil reddedilmeli")
	assert.Error(t, customer(3, "Ali", "05321234569", "tr"), "E.164 olmayan telefon reddedilmeli")

	event := func(typ string, amount any) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO customer_events (customer_id, type, occurred_at, amount)
			 VALUES (1, $1, '2026-11-20T10:00:00Z', $2::numeric)`, typ, amount)
		return err
	}
	assert.NoError(t, event("purchase", "149.90"))
	assert.Error(t, event("purchase", nil), "tutarsiz purchase reddedilmeli")
	assert.Error(t, event("purchase", "0"), "sifir tutarli purchase reddedilmeli")
	assert.Error(t, event("cart_add", "10"), "purchase disinda tutar reddedilmeli")
	assert.Error(t, event("refund", nil), "gecersiz olay tipi reddedilmeli")
	assert.NoError(t, event("product_view", nil))

	_, err := pool.Exec(ctx, `DELETE FROM customers WHERE id = 1`)
	require.NoError(t, err)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM customer_events`).Scan(&n))
	assert.Equal(t, 0, n, "musteri silinince olaylari da silinmeli")
}
