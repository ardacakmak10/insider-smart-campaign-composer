package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

var t0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// migratedDB, migration'lari uygulanmis bos bir test veritabani doner.
func migratedDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	return pool
}

func insertUser(t *testing.T, pool *pgxpool.Pool, email string, roles ...string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(),
		`INSERT INTO users (email, name, password_hash, roles, created_at)
		 VALUES ($1, $2, 'hash-'||$1, $3, $4) RETURNING id`,
		email, "Test "+email, roles, t0).Scan(&id)
	require.NoError(t, err)
	return id
}
