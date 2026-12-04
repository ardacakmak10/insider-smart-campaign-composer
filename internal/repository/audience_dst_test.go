package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

// berlinSessionDB, oturum saat dilimi yaz saati uygulayan bir yerde
// (Europe/Berlin) olan bir havuz doner. Uygulama DB'nin saat dilimine
// guvenmemeli: "N gun" her zaman N * 24 saattir.
func berlinSessionDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url, _ := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	cfg, err := pgxpool.ParseConfig(url)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["timezone"] = "Europe/Berlin"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	var tz string
	require.NoError(t, pool.QueryRow(context.Background(), "SHOW timezone").Scan(&tz))
	require.Equal(t, "Europe/Berlin", tz)
	return pool
}

// Berlin'de yaz saati 2026-10-25'te biter; 2026-11-01'den geriye 30 gunluk
// pencere bu gecisi keser. Takvim gunuyle cikarma baslangici 1 saat geri kaydirir.
var dstAsOf = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func TestAudience_EventWindowIgnoresSessionDST(t *testing.T) {
	pool := berlinSessionDB(t)
	start := dstAsOf.Add(-30 * 24 * time.Hour)
	birth, created := date(1990, 5, 5), date(2020, 1, 1)

	atStart := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, atStart, "cart_add", start)
	halfHourBefore := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, halfHourBefore, "cart_add", start.Add(-30*time.Minute))

	did := `{"conditions":[{"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":null}]}`
	assert.Equal(t, 1, countSMS(t, pool, did, dstAsOf, time.UTC), "pencere tam 30 * 24 saat")
}

func TestAudience_MembershipIgnoresSessionDST(t *testing.T) {
	pool := berlinSessionDB(t)
	// 30 gun 30 dakikalik uye: floor(sure / 24 saat) = 30.
	insertCustomer(t, pool, date(1990, 5, 5), dstAsOf.Add(-30*24*time.Hour-30*time.Minute))

	gte := `{"conditions":[{"kind":"attribute","field":"membership_days","op":"gte","value":30}]}`
	lte := `{"conditions":[{"kind":"attribute","field":"membership_days","op":"lte","value":29}]}`
	assert.Equal(t, 1, countSMS(t, pool, gte, dstAsOf, time.UTC))
	assert.Equal(t, 0, countSMS(t, pool, lte, dstAsOf, time.UTC))
}
