package repository_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
)

var t0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// migratedDB, migration'lari uygulanmis bos bir test veritabani doner.
func migratedDB(t *testing.T) *gorm.DB {
	t.Helper()
	url, gdb := dbtest.New(t)
	dbtest.Migrate(t, url)
	return gdb
}

func insertUser(t *testing.T, gdb *gorm.DB, email string) int64 {
	t.Helper()
	var id int64
	err := gdb.Raw(
		`INSERT INTO users (email, name, password_hash, created_at)
		 VALUES ($1, $2, 'hash-'||$1, $3) RETURNING id`,
		email, "Test "+email, t0).Row().Scan(&id)
	require.NoError(t, err)
	return id
}
