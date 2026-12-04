package segment

import (
	"slices"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// Katalog (tasarim dokumani bolum 9.4, D41). Kolon adlari SQL'e yalnizca bu
// sabitlerden girer; LLM'in yazdigi hicbir ad SQL'e ulasmaz.
const (
	MaxConditions = 10 // any_of icindekiler dahil yaprak kosul sayisi
	MaxInValues   = 10 // in / not_in dizisinin en fazla eleman sayisi
)

const (
	FieldCity           = "city"
	FieldLanguage       = "language"
	FieldAge            = "age"
	FieldMembershipDays = "membership_days"

	EventProductView = "product_view"
	EventCartAdd     = "cart_add"
	EventPurchase    = "purchase"

	ModeDid    = "did"
	ModeDidNot = "did_not"

	OpEq      = "eq"
	OpNeq     = "neq"
	OpIn      = "in"
	OpNotIn   = "not_in"
	OpGte     = "gte"
	OpLte     = "lte"
	OpBetween = "between"
)

type valueKind int

const (
	stringValue valueKind = iota // izinli degerler kumesinden
	intValue                     // [min, max] araliginda tam sayi
)

type field struct {
	ops      []string
	kind     valueKind
	allowed  func() []string // stringValue icin
	min, max int             // intValue icin
}

var fields = map[string]field{
	FieldCity:           {ops: []string{OpEq, OpNeq, OpIn, OpNotIn}, kind: stringValue, allowed: domain.KnownCities},
	FieldLanguage:       {ops: []string{OpEq}, kind: stringValue, allowed: func() []string { return []string{"tr", "en"} }},
	FieldAge:            {ops: []string{OpGte, OpLte, OpBetween}, kind: intValue, min: 13, max: 120},
	FieldMembershipDays: {ops: []string{OpGte, OpLte, OpBetween}, kind: intValue, min: 1, max: 3650},
}

var (
	fieldOrder = []string{FieldCity, FieldLanguage, FieldAge, FieldMembershipDays}
	eventOrder = []string{EventProductView, EventCartAdd, EventPurchase}
	modeOrder  = []string{ModeDid, ModeDidNot}
)

const (
	withinDaysMin = 1
	withinDaysMax = 365
)

// Fields katalogdaki attribute alanlaridir (sirali).
func Fields() []string { return slices.Clone(fieldOrder) }

// Events katalogdaki olay turleridir (sirali).
func Events() []string { return slices.Clone(eventOrder) }

// Ops alanin izinli operatorleridir; bilinmeyen alan icin nil.
func Ops(name string) []string {
	f, ok := fields[name]
	if !ok {
		return nil
	}
	return slices.Clone(f.ops)
}

// Range sayisal alanin (age, membership_days) ya da olay penceresinin
// ("within_days") kapali araligidir.
func Range(name string) (min, max int, ok bool) {
	if name == "within_days" {
		return withinDaysMin, withinDaysMax, true
	}
	f, found := fields[name]
	if !found || f.kind != intValue {
		return 0, 0, false
	}
	return f.min, f.max, true
}

// AllowedValues string degerli alanin izinli degerleridir (city, language).
func AllowedValues(name string) []string {
	f, ok := fields[name]
	if !ok || f.kind != stringValue {
		return nil
	}
	return f.allowed()
}
