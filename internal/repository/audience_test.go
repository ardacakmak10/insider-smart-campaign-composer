package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// istanbul kod dosyalari ASCII kalsin diye kod noktasindan kurulur.
var istanbul = string(rune(0x130)) + "stanbul"

// anchor: t0 (2026-12-01T09:00Z) ile calisan seed'in anchor'i; as_of olarak kullanilir.
var anchor = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func istanbulLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Istanbul")
	require.NoError(t, err)
	return loc
}

// seededDB, migration'lari uygulanmis ve seed.DefaultCustomers musteriyle
// doldurulmus bir veritabani doner.
func seededDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratedDB(t)
	s := seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clock.NewFake(t0), DemoPassword: "test-pass", Customers: seed.DefaultCustomers}
	sum, err := s.Run(context.Background(), false)
	require.NoError(t, err)
	require.Equal(t, anchor, sum.Anchor)
	return pool
}

func mustParse(t *testing.T, raw string) segment.Valid {
	t.Helper()
	v, errs := segment.Parse([]byte(raw))
	require.Empty(t, errs, raw)
	return v
}

func exampleSegment() string {
	return `{"conditions":[
	  {"kind":"attribute","field":"city","op":"eq","value":"` + istanbul + `"},
	  {"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":1},
	  {"kind":"event","event":"purchase","mode":"did_not","within_days":30,"min_count":null}]}`
}

// specQuery tasarim dokumani bolum 14'teki elle yazilmis sorgudur; izin
// kolonu kanal icin degistirilir. Olaylar seed'de as_of'tan once oldugu icin
// ust sinir (occurred_at < as_of) sonucu degistirmez.
func specQuery(consent string) string {
	return `SELECT count(*)
FROM customers c
WHERE ` + consent + `
  AND c.city = $1
  AND EXISTS (SELECT 1 FROM customer_events e
              WHERE e.customer_id = c.id AND e.type = 'cart_add'
                AND e.occurred_at >= $2::timestamptz - make_interval(days => $3))
  AND NOT EXISTS (SELECT 1 FROM customer_events e
              WHERE e.customer_id = c.id AND e.type = 'purchase'
                AND e.occurred_at >= $2::timestamptz - make_interval(days => $4))`
}

func TestAudience_ExampleBriefMatchesSpecQuery(t *testing.T) {
	pool := seededDB(t)
	ctx := context.Background()
	q := segment.Compile(mustParse(t, exampleSegment()), anchor, istanbulLoc(t))
	got, err := repository.NewAudienceStore(pool).Count(ctx, q)
	require.NoError(t, err)

	for ch, col := range map[string]string{"sms": "c.sms_consent", "email": "c.email_consent"} {
		var eligible, excluded int
		require.NoError(t, pool.QueryRow(ctx, specQuery(col), istanbul, anchor, 30, 30).Scan(&eligible))
		require.NoError(t, pool.QueryRow(ctx, specQuery("NOT "+col), istanbul, anchor, 30, 30).Scan(&excluded))
		assert.Equal(t, eligible, got[ch].Eligible, ch)
		assert.Equal(t, excluded, got[ch].ExcludedNoConsent, ch)
		assert.GreaterOrEqual(t, eligible, 200, ch)
	}
}

// --- elle eklenen musteriler (sinir testleri) ---

var nextCustomerID int64 = 1

func insertCustomer(t *testing.T, pool *pgxpool.Pool, birth time.Time, createdAt time.Time) int64 {
	t.Helper()
	id := nextCustomerID
	nextCustomerID++
	_, err := pool.Exec(context.Background(),
		`INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date, language,
		                        created_at, sms_consent, email_consent, consent_updated_at)
		 VALUES ($1, 'Test', 'Musteri', $2, $3, 'Ankara', $4, 'tr', $5, true, false, $5)`,
		id, fmt.Sprintf("t%d@example.com", id), fmt.Sprintf("+90532%07d", id), birth, createdAt)
	require.NoError(t, err)
	return id
}

func insertEvent(t *testing.T, pool *pgxpool.Pool, customerID int64, typ string, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO customer_events (customer_id, type, occurred_at) VALUES ($1, $2, $3)`, customerID, typ, at)
	require.NoError(t, err)
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func countSMS(t *testing.T, pool *pgxpool.Pool, raw string, asOf time.Time, loc *time.Location) int {
	t.Helper()
	got, err := repository.NewAudienceStore(pool).Count(context.Background(), segment.Compile(mustParse(t, raw), asOf, loc))
	require.NoError(t, err)
	assert.Equal(t, 0, got["email"].Eligible, "test musterilerinin e-posta izni yok")
	return got["sms"].Eligible
}

func ageSeg(op, n string) string {
	return `{"conditions":[{"kind":"attribute","field":"age","op":"` + op + `","value":` + n + `}]}`
}

func TestAudience_AgeBoundaryOnBirthday(t *testing.T) {
	pool := migratedDB(t)
	ist := istanbulLoc(t)
	created := date(2020, 1, 1)
	insertCustomer(t, pool, date(2001, 12, 1), created) // 2026-12-01'de 25 yasina girer
	insertCustomer(t, pool, date(2001, 12, 2), created) // 2026-12-02'de 25 yasina girer
	insertCustomer(t, pool, date(2000, 2, 29), created) // 29 Subat; 2026-12-01'de 26 yasinda

	morning := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	assert.Equal(t, 2, countSMS(t, pool, ageSeg("gte", "25"), morning, ist), "dogum gunu bugun olan dahil, yarin olan haric")
	assert.Equal(t, 1, countSMS(t, pool, ageSeg("lte", "24"), morning, ist), "yalnizca yarin 25 olacak olan")
	assert.Equal(t, 2, countSMS(t, pool, ageSeg("between", "[25, 26]"), morning, ist))

	// 22:30Z Istanbul'da 2 Aralik 01:30'dur: ikinci musteri de 25 yasina girmistir.
	late := time.Date(2026, 12, 1, 22, 30, 0, 0, time.UTC)
	assert.Equal(t, 3, countSMS(t, pool, ageSeg("gte", "25"), late, ist))
	assert.Equal(t, 2, countSMS(t, pool, ageSeg("gte", "25"), late, time.UTC))
}

func TestAudience_LeapDayBirthday(t *testing.T) {
	pool := migratedDB(t)
	insertCustomer(t, pool, date(2000, 2, 29), date(2020, 1, 1))
	// Artik olmayan yilda 29 Subat dogumlu, 1 Mart'ta yas alir.
	assert.Equal(t, 0, countSMS(t, pool, ageSeg("gte", "25"), time.Date(2025, 2, 28, 12, 0, 0, 0, time.UTC), time.UTC))
	assert.Equal(t, 1, countSMS(t, pool, ageSeg("gte", "25"), time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC), time.UTC))
}

func TestAudience_EventWindowBoundary(t *testing.T) {
	pool := migratedDB(t)
	asOf := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	start := asOf.Add(-30 * 24 * time.Hour)
	created := date(2020, 1, 1)
	birth := date(1990, 5, 5)

	atStart := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, atStart, "cart_add", start)
	beforeStart := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, beforeStart, "cart_add", start.Add(-time.Second))
	atAsOf := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, atAsOf, "cart_add", asOf)
	afterAsOf := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, afterAsOf, "cart_add", asOf.Add(time.Second))
	justBefore := insertCustomer(t, pool, birth, created)
	insertEvent(t, pool, justBefore, "cart_add", asOf.Add(-time.Second))

	did := `{"conditions":[{"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":null}]}`
	didNot := `{"conditions":[{"kind":"event","event":"cart_add","mode":"did_not","within_days":30,"min_count":null}]}`
	assert.Equal(t, 2, countSMS(t, pool, did, asOf, time.UTC), "pencere baslangici ve as_of'tan 1 sn once dahil")
	assert.Equal(t, 3, countSMS(t, pool, didNot, asOf, time.UTC))
}

func TestAudience_MembershipBoundary(t *testing.T) {
	pool := migratedDB(t)
	asOf := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	birth := date(1990, 5, 5)
	insertCustomer(t, pool, birth, asOf.Add(-30*24*time.Hour))             // tam 30 gun
	insertCustomer(t, pool, birth, asOf.Add(-30*24*time.Hour+time.Second)) // 29 gun 23:59:59

	m := func(op, n string) string {
		return `{"conditions":[{"kind":"attribute","field":"membership_days","op":"` + op + `","value":` + n + `}]}`
	}
	assert.Equal(t, 1, countSMS(t, pool, m("gte", "30"), asOf, time.UTC))
	assert.Equal(t, 1, countSMS(t, pool, m("lte", "29"), asOf, time.UTC))
	assert.Equal(t, 2, countSMS(t, pool, m("lte", "30"), asOf, time.UTC))
}

func TestAudience_EmptyResultCountsZero(t *testing.T) {
	pool := migratedDB(t)
	got, err := repository.NewAudienceStore(pool).Count(context.Background(),
		segment.Compile(mustParse(t, ageSeg("gte", "25")), anchor, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, map[string]domain.ChannelCount{"sms": {}, "email": {}}, got)
}

func TestAudience_PlaceholderLengths(t *testing.T) {
	pool := migratedDB(t)
	ctx := context.Background()
	birth := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)
	a := insertCustomer(t, pool, birth, anchor.AddDate(-1, 0, 0))
	b := insertCustomer(t, pool, birth, anchor.AddDate(-1, 0, 0))
	izmir := string(rune(0x130)) + "zmir" // 5 runes, 6 bytes
	_, err := pool.Exec(ctx, `UPDATE customers SET first_name = 'Ay', city = $2 WHERE id = $1`, a, izmir)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE customers SET first_name = 'Abdulkerimcan', city = 'Van' WHERE id = $1`, b)
	require.NoError(t, err)

	store := repository.NewAudienceStore(pool)
	q := segment.Compile(mustParse(t, `{"conditions":[{"kind":"attribute","field":"language","op":"eq","value":"tr"}]}`), anchor, time.UTC)
	got, err := store.PlaceholderLengths(ctx, q)
	require.NoError(t, err)
	assert.Equal(t, content.Lengths{FirstName: 13, City: 5}, got)

	q = segment.Compile(mustParse(t, `{"conditions":[{"kind":"attribute","field":"language","op":"eq","value":"en"}]}`), anchor, time.UTC)
	got, err = store.PlaceholderLengths(ctx, q)
	require.NoError(t, err)
	assert.Equal(t, content.Lengths{}, got)
}

func TestCount_ByLanguage(t *testing.T) {
	pool := migratedDB(t)
	ctx := context.Background()
	birth := time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)
	var ids []int64
	for range 6 {
		ids = append(ids, insertCustomer(t, pool, birth, anchor.AddDate(-1, 0, 0)))
	}
	// 3 tr + 2 en izinli, 1 en izinsiz.
	_, err := pool.Exec(ctx, `UPDATE customers SET language = 'en' WHERE id = ANY($1)`, ids[3:])
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE customers SET sms_consent = false WHERE id = $1`, ids[5])
	require.NoError(t, err)

	got, err := repository.NewAudienceStore(pool).Count(ctx,
		segment.Compile(mustParse(t, ageSeg("gte", "18")), anchor, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, domain.ChannelCount{Eligible: 5, ExcludedNoConsent: 1, ByLanguage: map[string]int{"tr": 3, "en": 2}}, got["sms"])
	assert.Equal(t, domain.ChannelCount{ExcludedNoConsent: 6}, got["email"], "no consent, no language counts")
}
