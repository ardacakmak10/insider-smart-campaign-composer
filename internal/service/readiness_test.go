package service_test

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func TestDBReadiness_FailsWhenMigrationsMissing(t *testing.T) {
	url, _ := dbtest.New(t)
	r := service.NewDBReadiness(dbtest.NewGORM(t, url), 2*time.Second)

	err := r.Ready(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration")
}

func TestDBReadiness_OKAfterMigrate(t *testing.T) {
	g := migratedDB(t)
	r := service.NewDBReadiness(g, 2*time.Second)

	assert.NoError(t, r.Ready(context.Background()))
}

func TestDBReadiness_FailsWhenDirty(t *testing.T) {
	g := migratedDB(t)
	require.NoError(t, g.Exec(`UPDATE schema_migrations SET dirty = true`).Error)

	err := service.NewDBReadiness(g, 2*time.Second).Ready(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "migration")
}

func TestDBReadiness_FailsWhenDBIsNewerThanBinary(t *testing.T) {
	g := migratedDB(t)
	// Eski bir imaja geri donulmus gibi: DB'deki surum binary'deki en yeni surumden buyuk.
	require.NoError(t, g.Exec(`UPDATE schema_migrations SET version = 999`).Error)

	err := service.NewDBReadiness(g, 2*time.Second).Ready(context.Background())
	require.Error(t, err, "uyumsuz sema hazir sayilmamali")
}

func TestReadiness_TimesOut(t *testing.T) {
	// Baglantiyi kabul edip hic cevap vermeyen yerel bir sunucu: Postgres'in
	// asili kaldigi durumu her ortamda ayni sekilde taklit eder.
	addr := silentListener(t)
	g, err := gorm.Open(postgres.Open("postgres://u:p@"+addr+"/x?sslmode=disable"),
		&gorm.Config{DisableAutomaticPing: true, Logger: logger.Discard})
	require.NoError(t, err)
	r := service.NewDBReadiness(g, 200*time.Millisecond)

	start := time.Now()
	err = r.Ready(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded, "hata zaman asimindan gelmeli")
	assert.Less(t, time.Since(start), time.Second, "readyz asili kalmamali")
}

// silentListener, gelen baglantilari kabul eder ama hicbir sey yazmaz.
// Baglantilar test bitince kapanir.
func silentListener(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return ln.Addr().String()
}

func migratedDB(t *testing.T) *gorm.DB {
	t.Helper()
	url, _ := dbtest.New(t)
	g := dbtest.NewGORM(t, url)
	require.NoError(t, db.MigrateUp(context.Background(), g))
	return g
}
