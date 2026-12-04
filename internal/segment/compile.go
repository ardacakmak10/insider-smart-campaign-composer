package segment

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Query derlenmis bir segmenttir. Where "customers c" tablosuna gore
// yazilmis kosullardir; deger icermez, degerler yalnizca Args'ta $n olarak
// gecer. $1 her zaman as_of (timestamptz), $2 as_of'un yerel tarihidir
// (date, "YYYY-MM-DD"). Bir Where $1 ya da $2'yi kullanmayabilir; sorguyu
// kuran taraf ikisinin de tipini bildirmelidir (repository.AudienceStore).
type Query struct {
	Where string
	Args  []any
}

// Kolon adlari SQL'e yalnizca buradan girer.
var stringColumns = map[string]string{
	FieldCity:     "c.city",
	FieldLanguage: "c.language",
}

// Compile dogrulanmis bir segmenti parametreli SQL'e derler. Yas, as_of'un
// loc'taki takvim gunune gore hesaplanir (bugun dogum gunu olan o yasa
// girmis sayilir); uyelik gunu ve olay penceresi as_of anina goredir. Olay
// penceresi [as_of - within_days * 24 saat, as_of) araligidir.
//
// "N gun" her zaman N * 24 saattir: make_interval(days => N) timestamptz'den
// oturumun saat dilimine gore cikarilir ve yaz saati gecisinde 1 saat kayar.
// hours bileseni saat diliminden bagimsizdir.
//
// loc nil ise UTC kullanilir. v sifir ise (IsZero) Where bostur; cagiran
// once IsZero'yu kontrol eder (service.AudienceService).
func Compile(v Valid, asOf time.Time, loc *time.Location) Query {
	if loc == nil {
		loc = time.UTC
	}
	b := &builder{args: []any{asOf, asOf.In(loc).Format(time.DateOnly)}}
	parts := make([]string, 0, len(v.seg.Conditions))
	for _, it := range v.seg.Conditions {
		if it.Condition != nil {
			parts = append(parts, b.condition(*it.Condition))
			continue
		}
		ors := make([]string, len(it.AnyOf))
		for i, c := range it.AnyOf {
			ors[i] = b.condition(c)
		}
		parts = append(parts, "("+strings.Join(ors, " OR ")+")")
	}
	return Query{Where: strings.Join(parts, " AND "), Args: b.args}
}

type builder struct {
	args []any
}

// arg degeri Args'a ekler ve yer tutucusunu ($n) dondurur.
func (b *builder) arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func (b *builder) condition(c Condition) string {
	if c.Kind == kindEvent {
		return b.event(c)
	}
	switch c.Field {
	case FieldAge:
		return b.intRange(c, b.age)
	case FieldMembershipDays:
		return b.intRange(c, b.membership)
	}
	col := stringColumns[c.Field]
	switch c.Op {
	case OpIn, OpNotIn:
		var vals []string
		_ = json.Unmarshal(c.Value, &vals)
		if c.Op == OpIn {
			return col + " = ANY(" + b.arg(vals) + ")"
		}
		return col + " <> ALL(" + b.arg(vals) + ")"
	default:
		var s string
		_ = json.Unmarshal(c.Value, &s)
		if c.Op == OpNeq {
			return col + " <> " + b.arg(s)
		}
		return col + " = " + b.arg(s)
	}
}

// intRange gte / lte / between'i tek tek sinir ifadelerine cevirir.
func (b *builder) intRange(c Condition, bound func(op string, n int) string) string {
	if c.Op == OpBetween {
		var pair [2]int
		_ = json.Unmarshal(c.Value, &pair)
		return bound(OpGte, pair[0]) + " AND " + bound(OpLte, pair[1])
	}
	var n int
	_ = json.Unmarshal(c.Value, &n)
	return bound(c.Op, n)
}

// age: N yasinda ya da buyuk = dogum tarihi (yerel tarih - N yil) ya da
// once. En fazla N yasinda = dogum tarihi (yerel tarih - (N+1) yil)'dan sonra.
func (b *builder) age(op string, n int) string {
	if op == OpGte {
		return "c.birth_date <= $2::date - make_interval(years => " + b.arg(n) + "::int)"
	}
	return "c.birth_date > $2::date - make_interval(years => " + b.arg(n) + "::int + 1)"
}

// membership: en az N gunluk uye = as_of - N gunde ya da once kayit olmus.
func (b *builder) membership(op string, n int) string {
	if op == OpGte {
		return "c.created_at <= $1::timestamptz - make_interval(hours => " + b.arg(n) + "::int * 24)"
	}
	return "c.created_at > $1::timestamptz - make_interval(hours => (" + b.arg(n) + "::int + 1) * 24)"
}

// event: min_count null ya da 1 ise EXISTS (en az bir olay ile ayni anlam,
// sayim yapmadan); daha buyukse alt sorgudaki sayim. did_not -> NOT EXISTS.
func (b *builder) event(c Condition) string {
	sub := "FROM customer_events e WHERE e.customer_id = c.id AND e.type = " + b.arg(c.Event) +
		" AND e.occurred_at >= $1::timestamptz - make_interval(hours => " + b.arg(c.WithinDays) + "::int * 24)" +
		" AND e.occurred_at < $1::timestamptz"
	switch {
	case c.Mode == ModeDidNot:
		return "NOT EXISTS (SELECT 1 " + sub + ")"
	case c.MinCount == nil || *c.MinCount == 1:
		return "EXISTS (SELECT 1 " + sub + ")"
	default:
		return "(SELECT count(*) " + sub + ") >= " + b.arg(*c.MinCount)
	}
}
