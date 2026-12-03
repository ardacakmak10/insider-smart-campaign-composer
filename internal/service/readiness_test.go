package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

func TestDBReadiness_FailsWhenMigrationsMissing(t *testing.T) {
	_, pool := dbtest.New(t)
	r := service.NewDBReadiness(pool, migrations.FS, 2*time.Second)

	err := r.Ready(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration")
}

func TestDBReadiness_OKAfterMigrate(t *testing.T) {
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	r := service.NewDBReadiness(pool, migrations.FS, 2*time.Second)

	assert.NoError(t, r.Ready(context.Background()))
}

func TestDBReadiness_FailsWhenDirty(t *testing.T) {
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	_, err := pool.Exec(context.Background(), `UPDATE schema_migrations SET dirty = true`)
	require.NoError(t, err)

	err = service.NewDBReadiness(pool, migrations.FS, 2*time.Second).Ready(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration")
}

func TestDBReadiness_FailsWhenDBIsNewerThanBinary(t *testing.T) {
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	// Eski bir imaja geri donulmus gibi: DB'deki surum binary'deki en yeni surumden buyuk.
	_, err := pool.Exec(context.Background(), `UPDATE schema_migrations SET version = 999`)
	require.NoError(t, err)

	err = service.NewDBReadiness(pool, migrations.FS, 2*time.Second).Ready(context.Background())
	require.Error(t, err, "uyumsuz sema hazir sayilmamali")
}

func TestReadiness_TimesOut(t *testing.T) {
	// 10.255.255.1 cevap vermeyen bir adres: baglanti denemesi asili kalir.
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@10.255.255.1:5432/x?sslmode=disable")
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	r := service.NewDBReadiness(pool, migrations.FS, 200*time.Millisecond)

	start := time.Now()
	err = r.Ready(context.Background())
	require.Error(t, err)
	assert.Less(t, time.Since(start), time.Second, "readyz asili kalmamali")
}
