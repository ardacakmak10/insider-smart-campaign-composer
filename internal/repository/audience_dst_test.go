package repository_test

import (
	neturl "net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
)

// berlinSessionDB, oturum saat dilimi yaz saati uygulayan bir yerde
// (Europe/Berlin) olan bir GORM baglantisi doner. Uygulama DB'nin saat dilimine
// guvenmemeli: "N gun" her zaman N * 24 saattir.
func berlinSessionDB(t *testing.T) *gorm.DB {
	t.Helper()
	url, _ := dbtest.New(t)
	dbtest.Migrate(t, url)
	u, err := neturl.Parse(url)
	require.NoError(t, err)
	// pgx sorgu dizesindeki degeri cozmez: "Europe/Berlin" kacissiz yazilir.
	u.RawQuery = strings.TrimPrefix(u.RawQuery+"&timezone=Europe/Berlin", "&")
	gdb := dbtest.NewGORM(t, u.String())

	var tz string
	require.NoError(t, gdb.Raw("SHOW timezone").Row().Scan(&tz))
	require.Equal(t, "Europe/Berlin", tz)
	return gdb
}

// Berlin'de yaz saati 2026-10-25'te biter; 2026-11-01'den geriye 30 gunluk
// pencere bu gecisi keser. Takvim gunuyle cikarma baslangici 1 saat geri kaydirir.
var dstAsOf = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func TestAudience_EventWindowIgnoresSessionDST(t *testing.T) {
	gdb := berlinSessionDB(t)
	start := dstAsOf.Add(-30 * 24 * time.Hour)
	birth, created := date(1990, 5, 5), date(2020, 1, 1)

	atStart := insertCustomer(t, gdb, birth, created)
	insertEvent(t, gdb, atStart, "cart_add", start)
	halfHourBefore := insertCustomer(t, gdb, birth, created)
	insertEvent(t, gdb, halfHourBefore, "cart_add", start.Add(-30*time.Minute))

	did := `{"conditions":[{"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":null}]}`
	assert.Equal(t, 1, countSMS(t, gdb, did, dstAsOf, time.UTC), "pencere tam 30 * 24 saat")
}

func TestAudience_MembershipIgnoresSessionDST(t *testing.T) {
	gdb := berlinSessionDB(t)
	// 30 gun 30 dakikalik uye: floor(sure / 24 saat) = 30.
	insertCustomer(t, gdb, date(1990, 5, 5), dstAsOf.Add(-30*24*time.Hour-30*time.Minute))

	gte := `{"conditions":[{"kind":"attribute","field":"membership_days","op":"gte","value":30}]}`
	lte := `{"conditions":[{"kind":"attribute","field":"membership_days","op":"lte","value":29}]}`
	assert.Equal(t, 1, countSMS(t, gdb, gte, dstAsOf, time.UTC))
	assert.Equal(t, 0, countSMS(t, gdb, lte, dstAsOf, time.UTC))
}
