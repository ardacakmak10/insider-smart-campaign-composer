package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
)

func TestOpen_PingsAndUsesClock(t *testing.T) {
	url, _ := dbtest.New(t)
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

	g, err := db.Open(context.Background(), url, clock.NewFake(at))
	require.NoError(t, err)
	sqlDB, err := g.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	assert.Equal(t, at, g.NowFunc(), "GORM zamani clock'tan almali")
	assert.GreaterOrEqual(t, sqlDB.Stats().MaxOpenConnections, 4)
}

func TestOpen_UnreachableFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.Open(ctx, "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=2", clock.System{})
	require.Error(t, err)
}
