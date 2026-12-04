// Package segment, LLM'in urettigi segment DSL'ini dogrular ve guvenli SQL'e
// derler. LLM ciktisi asla SQL olarak calistirilmaz; yalnizca Parse'tan gecen
// bir Valid derlenebilir.
package segment

import (
	"encoding/json"
	"slices"
)

// Condition tek bir kosuldur: kind "attribute" (field/op/value) ya da
// "event" (event/mode/within_days/min_count).
type Condition struct {
	Kind       string          `json:"kind"`
	Field      string          `json:"field,omitempty"`
	Op         string          `json:"op,omitempty"`
	Value      json.RawMessage `json:"value,omitempty"`
	Event      string          `json:"event,omitempty"`
	Mode       string          `json:"mode,omitempty"`
	WithinDays int             `json:"within_days,omitempty"`
	MinCount   *int            `json:"min_count,omitempty"`
}

// Item conditions dizisinin bir elemanidir: ya tek kosul ya da tek seviyeli
// bir VEYA grubu. JSON'da kosul nesnesi ya da {"any_of":[...]} olarak yazilir.
type Item struct {
	Condition *Condition
	AnyOf     []Condition
}

// MarshalJSON Item'i kosul nesnesi ya da {"any_of":[...]} olarak yazar.
func (it Item) MarshalJSON() ([]byte, error) {
	if it.Condition != nil {
		return json.Marshal(it.Condition)
	}
	return json.Marshal(struct {
		AnyOf []Condition `json:"any_of"`
	}{it.AnyOf})
}

// Segment kosullarin VE ile baglanmis listesidir.
type Segment struct {
	Conditions []Item `json:"conditions"`
}

// Valid dogrulanmis bir segmenttir. Sifir olmayan bir Valid yalnizca Parse
// ile uretilir; derleyici ve sayim yalnizca Valid kabul eder.
type Valid struct {
	seg Segment
}

// Segment segmentin derin bir kopyasini dondurur; kopyayi degistirmek
// Valid'i degistirmez.
func (v Valid) Segment() Segment {
	return v.seg.clone()
}

// IsZero Valid'in Parse'tan gelmedigini (sifir deger) soyler. Gecerli bir
// segmentin en az bir kosulu vardir; sifir Valid derlenirse WHERE bos kalir.
func (v Valid) IsZero() bool { return len(v.seg.Conditions) == 0 }

// MarshalJSON segmenti kanonik bicimde yazar (campaigns.segment jsonb).
func (v Valid) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.seg)
}

func (s Segment) clone() Segment {
	if s.Conditions == nil {
		return Segment{}
	}
	out := Segment{Conditions: make([]Item, len(s.Conditions))}
	for i, it := range s.Conditions {
		if it.Condition != nil {
			c := it.Condition.clone()
			out.Conditions[i].Condition = &c
		}
		if it.AnyOf != nil {
			out.Conditions[i].AnyOf = make([]Condition, len(it.AnyOf))
			for j, c := range it.AnyOf {
				out.Conditions[i].AnyOf[j] = c.clone()
			}
		}
	}
	return out
}

func (c Condition) clone() Condition {
	c.Value = slices.Clone(c.Value)
	if c.MinCount != nil {
		n := *c.MinCount
		c.MinCount = &n
	}
	return c
}
