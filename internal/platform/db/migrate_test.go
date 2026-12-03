package db_test

import (
	"context"
	"testing"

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
}
