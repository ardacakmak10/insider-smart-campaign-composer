package db_test

import (
	"context"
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
		 WHERE table_schema = 'public' AND table_name IN ('users', 'sessions')`).Scan(&tables))
	assert.Equal(t, 0, tables, "down tum tablolari silmeli")

	require.NoError(t, m.Up(), "down'dan sonra up tekrar calismali")
}
