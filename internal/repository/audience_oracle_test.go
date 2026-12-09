package repository_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// Oracle: segmenti SQL'e hic bakmadan, tanimlardan Go'da degerlendirir.
//   - yas: as_of'un yerel tarihindeki takvim yasi
//   - uyelik gunu: floor((as_of - created_at) / 24 saat)
//   - olay penceresi: [as_of - d * 24 saat, as_of)

type oracle struct {
	asOf      time.Time
	localDate time.Time
	events    map[int64][]seed.Event
}

func newOracle(data seed.Dataset, asOf time.Time, loc *time.Location) oracle {
	y, m, d := asOf.In(loc).Date()
	o := oracle{asOf: asOf, localDate: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), events: map[int64][]seed.Event{}}
	for _, e := range data.Events {
		o.events[e.CustomerID] = append(o.events[e.CustomerID], e)
	}
	return o
}

func calendarAge(birth, on time.Time) int {
	age := on.Year() - birth.Year()
	if on.Month() < birth.Month() || (on.Month() == birth.Month() && on.Day() < birth.Day()) {
		age--
	}
	return age
}

func (o oracle) matches(c seed.Customer, s segment.Segment) bool {
	for _, it := range s.Conditions {
		if it.Condition != nil {
			if !o.cond(c, *it.Condition) {
				return false
			}
			continue
		}
		any := false
		for _, m := range it.AnyOf {
			any = any || o.cond(c, m)
		}
		if !any {
			return false
		}
	}
	return true
}

func (o oracle) cond(c seed.Customer, cd segment.Condition) bool {
	if cd.Kind == "event" {
		n := 0
		from := o.asOf.Add(-time.Duration(cd.WithinDays) * 24 * time.Hour)
		for _, e := range o.events[c.ID] {
			if e.Type == cd.Event && !e.OccurredAt.Before(from) && e.OccurredAt.Before(o.asOf) {
				n++
			}
		}
		if cd.Mode == "did_not" {
			return n == 0
		}
		want := 1
		if cd.MinCount != nil {
			want = *cd.MinCount
		}
		return n >= want
	}
	var val int
	switch cd.Field {
	case "age":
		val = calendarAge(c.BirthDate, o.localDate)
	case "membership_days":
		val = int(o.asOf.Sub(c.CreatedAt) / (24 * time.Hour))
	case "city", "language":
		have := c.City
		if cd.Field == "language" {
			have = c.Language
		}
		switch cd.Op {
		case "eq", "neq":
			var s string
			_ = json.Unmarshal(cd.Value, &s)
			return (have == s) == (cd.Op == "eq")
		default:
			var list []string
			_ = json.Unmarshal(cd.Value, &list)
			in := false
			for _, s := range list {
				in = in || have == s
			}
			return in == (cd.Op == "in")
		}
	}
	switch cd.Op {
	case "gte":
		var n int
		_ = json.Unmarshal(cd.Value, &n)
		return val >= n
	case "lte":
		var n int
		_ = json.Unmarshal(cd.Value, &n)
		return val <= n
	default:
		var p [2]int
		_ = json.Unmarshal(cd.Value, &p)
		return val >= p[0] && val <= p[1]
	}
}

func (o oracle) count(data seed.Dataset, s segment.Segment) map[string]domain.ChannelCount {
	var sms, email domain.ChannelCount
	for _, c := range data.Customers {
		if !o.matches(c, s) {
			continue
		}
		for _, ch := range []struct {
			cc *domain.ChannelCount
			ok bool
		}{{&sms, c.SMSConsent}, {&email, c.EmailConsent}} {
			if !ch.ok {
				ch.cc.ExcludedNoConsent++
				continue
			}
			ch.cc.Eligible++
			if ch.cc.ByLanguage == nil {
				ch.cc.ByLanguage = map[string]int{}
			}
			ch.cc.ByLanguage[c.Language]++
		}
	}
	return map[string]domain.ChannelCount{"sms": sms, "email": email}
}

// oracleSegments her alan, operator, mode, min_count ve any_of'u kapsar.
func oracleSegments() []string {
	c := func(items ...string) string {
		out := `{"conditions":[`
		for i, it := range items {
			if i > 0 {
				out += ","
			}
			out += it
		}
		return out + `]}`
	}
	a := func(field, op, value string) string {
		return `{"kind":"attribute","field":"` + field + `","op":"` + op + `","value":` + value + `}`
	}
	e := func(ev, mode, within, minCount string) string {
		return `{"kind":"event","event":"` + ev + `","mode":"` + mode + `","within_days":` + within + `,"min_count":` + minCount + `}`
	}
	return []string{
		exampleSegment(),
		c(a("city", "eq", `"`+istanbul+`"`)),
		c(a("city", "neq", `"`+istanbul+`"`), a("language", "eq", `"en"`)),
		c(a("city", "in", `["Ankara","Bursa","`+istanbul+`"]`)),
		c(a("city", "not_in", `["Ankara","Bursa"]`), a("language", "eq", `"tr"`)),
		c(a("age", "gte", "30")),
		c(a("age", "lte", "25")),
		c(a("age", "between", "[25, 34]")),
		c(a("membership_days", "gte", "365")),
		c(a("membership_days", "lte", "90")),
		c(a("membership_days", "between", "[30, 400]")),
		c(e("purchase", "did", "90", "3")),
		c(e("product_view", "did", "7", "null")),
		c(e("cart_add", "did", "60", "2"), e("purchase", "did_not", "60", "null")),
		c(`{"any_of":[`+a("city", "eq", `"Ankara"`)+`,`+e("cart_add", "did", "14", "null")+`]}`, a("age", "gte", "18")),
		c(`{"any_of":[` + e("purchase", "did", "30", "2") + `,` + a("membership_days", "lte", "30") + `,` + a("language", "eq", `"en"`) + `]}`),
	}
}

func TestAudience_MatchesInMemoryEvaluator(t *testing.T) {
	pool := seededDB(t)
	data := seed.Generate(seed.DefaultCustomers, anchor)
	store := repository.NewAudienceStore(pool)

	// Ogle ve gece yarisina yakin iki an: yerel tarih UTC'den farkli olabilir.
	for _, asOf := range []time.Time{anchor.Add(12 * time.Hour), anchor.Add(-90 * time.Minute)} {
		loc := istanbulLoc(t)
		o := newOracle(data, asOf, loc)
		nonEmpty := 0
		for _, raw := range oracleSegments() {
			v := mustParse(t, raw)
			got, err := store.Count(context.Background(), segment.Compile(v, asOf, loc))
			require.NoError(t, err, raw)
			want := o.count(data, v.Segment())
			assert.Equal(t, want, got, "as_of %s: %s", asOf, raw)
			if want["sms"].Eligible+want["sms"].ExcludedNoConsent > 0 {
				nonEmpty++
			}
		}
		assert.Equal(t, len(oracleSegments()), nonEmpty, "her segment en az bir musteri secmeli; yoksa test bir sey kanitlamaz")
	}
}
