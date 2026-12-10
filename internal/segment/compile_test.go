package segment_test

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

var asOf = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	require.NoError(t, err)
	return loc
}

const exampleWhere = `c.city = $3` +
	` AND EXISTS (SELECT 1 FROM customer_events e WHERE e.customer_id = c.id AND e.type = $4` +
	` AND e.occurred_at >= $1::timestamptz - make_interval(hours => $5::int * 24) AND e.occurred_at < $1::timestamptz)` +
	` AND NOT EXISTS (SELECT 1 FROM customer_events e WHERE e.customer_id = c.id AND e.type = $6` +
	` AND e.occurred_at >= $1::timestamptz - make_interval(hours => $7::int * 24) AND e.occurred_at < $1::timestamptz)`

func TestCompile_ExampleBrief(t *testing.T) {
	v := requireValid(t, []byte(exampleSegment))
	q := segment.Compile(v, asOf, mustLoc(t, "Europe/Istanbul"))
	assert.Equal(t, exampleWhere, q.Where)
	assert.Equal(t, []any{asOf, "2026-12-01", istanbul, "cart_add", 30, "purchase", 30}, q.Args)
}

func TestCompile_LocalDateUsesLocation(t *testing.T) {
	v := requireValid(t, seg(lang))
	late := time.Date(2026, 12, 1, 22, 30, 0, 0, time.UTC)
	assert.Equal(t, "2026-12-02", segment.Compile(v, late, mustLoc(t, "Europe/Istanbul")).Args[1])
	assert.Equal(t, "2026-12-01", segment.Compile(v, late, time.UTC).Args[1])
}

// coverage: her alan, operator ve mode en az bir kez.
var coverage = []string{
	string(seg(attr("city", "neq", `"Ankara"`), attr("language", "eq", `"en"`))),
	string(seg(attr("city", "in", `["Ankara","Bursa"]`), attr("city", "not_in", `["Konya"]`))),
	string(seg(attr("age", "gte", "25"), attr("age", "lte", "40"), attr("membership_days", "between", "[30, 365]"))),
	string(seg(attr("age", "between", "[18, 30]"), attr("membership_days", "gte", "7"), attr("membership_days", "lte", "90"))),
	string(seg(event("purchase", "did", "90", "5"), event("product_view", "did", "7", "null"), event("cart_add", "did_not", "14", "null"))),
	string(seg(`{"any_of":[`+attr("city", "eq", `"Ankara"`)+`,`+event("cart_add", "did", "30", "2")+`,`+attr("age", "lte", "30")+`]}`, attr("language", "eq", `"tr"`))),
	exampleSegment,
}

var (
	placeholder = regexp.MustCompile(`\$(\d+)`)
	wordRe      = regexp.MustCompile(`[A-Za-z_]+`)
	digitsRe    = regexp.MustCompile(`\d+`)
)

func TestCompile_ValuesNeverAppearInSQL(t *testing.T) {
	sqlWords := map[string]bool{}
	for _, w := range []string{
		"c", "e", "city", "language", "birth_date", "created_at", "id", "customer_id", "type", "occurred_at",
		"customer_events", "SELECT", "FROM", "WHERE", "AND", "OR", "NOT", "EXISTS", "ANY", "ALL",
		"count", "make_interval", "hours", "years", "int", "date", "timestamptz",
	} {
		sqlWords[w] = true
	}
	for _, raw := range coverage {
		q := segment.Compile(requireValid(t, []byte(raw)), asOf, time.UTC)
		assert.NotRegexp(t, `['";\\]|--|/\*`, q.Where, "tirnak, noktali virgul ya da yorum yok")
		// Sorgu GORM Raw ile calisir: '?' konumsal, '@' adlandirilmis yer tutucudur
		// ve $n argumanlarini dusurur; derlenmis SQL ikisini de icermez.
		assert.NotRegexp(t, `[?@]`, q.Where, "GORM yer tutucu karakteri yok")
		for _, w := range wordRe.FindAllString(q.Where, -1) {
			assert.True(t, sqlWords[w], "SQL'de beklenmeyen kelime %q: %s", w, q.Where)
		}
		// $n disindaki sayilar "SELECT 1", "+ 1" ve "* 24" sabitleridir.
		rest := placeholder.ReplaceAllString(q.Where, "$$")
		for _, d := range digitsRe.FindAllString(rest, -1) {
			assert.Contains(t, []string{"1", "24"}, d, q.Where)
		}
	}
}

func TestCompile_PlaceholdersAreDenseAndMatchArgs(t *testing.T) {
	for _, raw := range coverage {
		q := segment.Compile(requireValid(t, []byte(raw)), asOf, time.UTC)
		used := map[int]bool{}
		for _, m := range placeholder.FindAllStringSubmatch(q.Where, -1) {
			n, _ := strconv.Atoi(m[1])
			used[n] = true
		}
		var nums []int
		for n := range used {
			nums = append(nums, n)
		}
		sort.Ints(nums)
		// $1 (as_of) ve $2 (yerel tarih) her zaman Args'ta; $3'ten sonrasi bosluksuz kullanilir.
		require.GreaterOrEqual(t, len(q.Args), 2)
		for n := 3; n <= len(q.Args); n++ {
			assert.True(t, used[n], "$%d kullanilmamis: %s", n, q.Where)
		}
		assert.LessOrEqual(t, nums[len(nums)-1], len(q.Args), fmt.Sprint(q.Args))
	}
}

func TestCompile_ArgTypes(t *testing.T) {
	q := segment.Compile(requireValid(t, seg(
		attr("city", "in", `["Ankara","Bursa"]`),
		attr("age", "between", "[18, 30]"),
		event("purchase", "did", "90", "5"),
	)), asOf, time.UTC)
	assert.Equal(t, []any{asOf, "2026-12-01", []string{"Ankara", "Bursa"}, 18, 30, "purchase", 90, 5}, q.Args)
}

func TestCompile_NilLocationMeansUTC(t *testing.T) {
	v := requireValid(t, seg(lang))
	late := time.Date(2026, 12, 1, 22, 30, 0, 0, time.UTC)
	assert.NotPanics(t, func() { segment.Compile(v, late, nil) })
	assert.Equal(t, "2026-12-01", segment.Compile(v, late, nil).Args[1])
}
