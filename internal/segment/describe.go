package segment

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Turkce sablonlar UTF-8 veri dosyasindadir; kod dosyalari ASCII kalir.
//
//go:embed data/describe_tr.json
var describeTR []byte

type templates struct {
	Attribute map[string]map[string]string `json:"attribute"`
	Values    map[string]map[string]string `json:"values"`
	Events    map[string]string            `json:"events"`
	Modes     map[string]string            `json:"modes"`
	And       string                       `json:"and"`
	Or        string                       `json:"or"`
	Consent   map[string]string            `json:"consent"`
}

// didCount: min_count >= 2 olan did kosulunun sablon anahtari.
const didCount = "did_count"

var tpl = mustTemplates(describeTR)

func mustTemplates(b []byte) templates {
	var t templates
	if err := json.Unmarshal(b, &t); err != nil {
		panic("segment: describe_tr.json okunamadi: " + err.Error())
	}
	return t
}

// Describe segmenti Turkce okunabilir metne cevirir. Sonuna sistemin her
// zaman uyguladigi kanal izni filtresi eklenir (D48); channels bossa ya da
// bilinmeyen kanal iceriyorsa ek yapilmaz (kanal kontrolu service'tedir).
func Describe(v Valid, channels []string) string {
	parts := make([]string, 0, len(v.seg.Conditions))
	for _, it := range v.seg.Conditions {
		if it.Condition != nil {
			parts = append(parts, describeCondition(*it.Condition))
			continue
		}
		ors := make([]string, len(it.AnyOf))
		for i, c := range it.AnyOf {
			ors[i] = describeCondition(c)
		}
		parts = append(parts, "("+strings.Join(ors, tpl.Or)+")")
	}
	return upperFirst(strings.Join(parts, tpl.And)) + consentSuffix(channels)
}

func describeCondition(c Condition) string {
	if c.Kind == kindEvent {
		mode := c.Mode
		count := 0
		if c.Mode == ModeDid && c.MinCount != nil && *c.MinCount > 1 {
			mode, count = didCount, *c.MinCount
		}
		return fill(tpl.Modes[mode], map[string]string{
			"days":  strconv.Itoa(c.WithinDays),
			"count": strconv.Itoa(count),
			"event": tpl.Events[c.Event],
		})
	}

	t := tpl.Attribute[c.Field][c.Op]
	switch c.Op {
	case OpIn, OpNotIn:
		var vals []string
		_ = json.Unmarshal(c.Value, &vals)
		for i, s := range vals {
			vals[i] = valueText(c.Field, s)
		}
		return fill(t, map[string]string{"values": strings.Join(vals, ", ")})
	case OpBetween:
		var p [2]int
		_ = json.Unmarshal(c.Value, &p)
		return fill(t, map[string]string{"min": strconv.Itoa(p[0]), "max": strconv.Itoa(p[1])})
	}
	var s string
	if jsonType(c.Value) == '"' {
		_ = json.Unmarshal(c.Value, &s)
		s = valueText(c.Field, s)
	} else {
		s = string(c.Value)
	}
	return fill(t, map[string]string{"value": s})
}

// valueText degerin okunur karsiligidir ("en" -> "Ingilizce"); yoksa kendisi.
func valueText(field, v string) string {
	if txt, ok := tpl.Values[field][v]; ok {
		return txt
	}
	return v
}

func fill(t string, vars map[string]string) string {
	for k, v := range vars {
		t = strings.ReplaceAll(t, "{"+k+"}", v)
	}
	return t
}

func consentSuffix(channels []string) string {
	sms, email := false, false
	for _, ch := range channels {
		switch ch {
		case "sms":
			sms = true
		case "email":
			email = true
		default:
			return ""
		}
	}
	switch {
	case sms && email:
		return tpl.Consent["both"]
	case sms:
		return tpl.Consent["sms"]
	case email:
		return tpl.Consent["email"]
	}
	return ""
}

// upperFirst ilk harfi Turkce kurala gore buyutur ("(sehir ..." -> "(Sehir ...").
func upperFirst(s string) string {
	for i, r := range s {
		if unicode.IsLetter(r) {
			return s[:i] + string(unicode.TurkishCase.ToUpper(r)) + s[i+utf8.RuneLen(r):]
		}
	}
	return s
}

// missingTemplates katalogdaki her alan/operator, olay ve mod icin sablon
// olup olmadigini kontrol eder (add-dsl-field adimlarindan biri).
func missingTemplates() []string {
	var missing []string
	for _, f := range fieldOrder {
		for _, op := range fields[f].ops {
			if tpl.Attribute[f][op] == "" {
				missing = append(missing, "attribute."+f+"."+op)
			}
		}
	}
	for _, e := range eventOrder {
		if tpl.Events[e] == "" {
			missing = append(missing, "events."+e)
		}
	}
	for _, m := range append(slices.Clone(modeOrder), didCount) {
		if tpl.Modes[m] == "" {
			missing = append(missing, "modes."+m)
		}
	}
	for _, v := range AllowedValues(FieldLanguage) {
		if tpl.Values[FieldLanguage][v] == "" {
			missing = append(missing, "values.language."+v)
		}
	}
	for _, k := range []string{"sms", "email", "both"} {
		if tpl.Consent[k] == "" {
			missing = append(missing, "consent."+k)
		}
	}
	if tpl.And == "" || tpl.Or == "" {
		missing = append(missing, "and/or")
	}
	return missing
}
