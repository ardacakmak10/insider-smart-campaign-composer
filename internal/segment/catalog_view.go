package segment

// CatalogView katalogun disari acilan halidir: arayuzdeki kural editoru (D72)
// alanlari, operatorleri, izinli degerleri ve sinirlari buradan alir; arayuzde
// ayri bir kopya tutulmaz. Kural yine yalnizca Parse'tan gecerek yazilir.
type CatalogView struct {
	Fields        []FieldView `json:"fields"`
	Events        []string    `json:"events"`
	Modes         []string    `json:"modes"`
	WithinDays    [2]int      `json:"within_days"`
	MinCount      [2]int      `json:"min_count"`
	MaxConditions int         `json:"max_conditions"`
	MaxInValues   int         `json:"max_in_values"`
}

// FieldView bir attribute alanidir. Kind "string" ise Values izinli degerlerdir;
// "int" ise Min ve Max kapali araliktir.
type FieldView struct {
	Name   string   `json:"name"`
	Ops    []string `json:"ops"`
	Kind   string   `json:"kind"`
	Values []string `json:"values"`
	Min    int      `json:"min"`
	Max    int      `json:"max"`
}

// Catalog katalogu katalog fonksiyonlarindan kurar.
func Catalog() CatalogView {
	c := CatalogView{
		Events:        Events(),
		Modes:         []string{ModeDid, ModeDidNot},
		WithinDays:    [2]int{withinDaysMin, withinDaysMax},
		MinCount:      [2]int{minCountMin, minCountMax},
		MaxConditions: MaxConditions,
		MaxInValues:   MaxInValues,
	}
	for _, name := range Fields() {
		f := FieldView{Name: name, Ops: Ops(name), Kind: "string", Values: AllowedValues(name)}
		if lo, hi, ok := Range(name); ok {
			f.Kind, f.Min, f.Max, f.Values = "int", lo, hi, []string{}
		}
		c.Fields = append(c.Fields, f)
	}
	return c
}
