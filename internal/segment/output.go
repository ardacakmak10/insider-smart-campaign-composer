package segment

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxCampaignNameRunes kampanya adinin en fazla karakter (rune) sayisidir.
const MaxCampaignNameRunes = 100

// unmapped listesinin sinirlari: LLM ciktisi ve onay ekrani makul boyutta kalsin.
const (
	MaxUnmapped    = 10
	MaxPhraseRunes = 200
	MaxReasonRunes = 300
)

// Unmapped LLM'in katalogla eslestiremedigi bir ifadedir (D5). Suggestion
// gecerli bir oneri ya da nil'dir; gecersiz oneri dusurulur ama ifade kalir.
type Unmapped struct {
	Phrase     string `json:"phrase"`
	Reason     string `json:"reason"`
	Suggestion *Item  `json:"suggestion"`
}

// Output segment uretim cagrisinin dogrulanmis ciktisidir.
type Output struct {
	Segment      Valid
	Unmapped     []Unmapped
	CampaignName string
}

// DroppedSuggestion gecersiz oldugu icin cikarilan bir oneridir. Cagiran
// loglar (bolum 9.4); Index Unmapped icindeki sirasidir.
type DroppedSuggestion struct {
	Index  int
	Errors Errors
}

// ParseOutput LLM'in segment ciktisinin tamamini dogrular:
// {"segment":{...},"unmapped":[...],"campaign_name":"..."}. Segment ya da
// unmapped yapisi hataliysa Errors doner ve Output sifir degerdir. Gecersiz
// bir oneri hata sayilmaz: nil yapilir ve DroppedSuggestion olarak doner.
func ParseOutput(raw []byte) (Output, []DroppedSuggestion, Errors) {
	var errs Errors
	top, ok := decodeObject(raw, "", &errs)
	if !ok {
		return Output{}, nil, errs
	}
	for _, k := range sortedKeys(top) {
		switch k {
		case "segment", "unmapped", "campaign_name":
		default:
			errs.add(pathKey(k), CodeUnknownField, "unknown field")
		}
	}

	var seg Segment
	if segRaw, ok := top["segment"]; !ok || isNull(segRaw) {
		errs.add("segment", CodeRequired, "segment is required")
	} else if obj, ok := decodeObject(segRaw, "segment", &errs); ok {
		seg = parseSegment(obj, "segment", &errs)
	}

	unmapped, dropped := parseUnmapped(top["unmapped"], &errs)
	name := parseCampaignName(top["campaign_name"], &errs)

	if len(errs) > 0 {
		return Output{}, nil, errs
	}
	return Output{Segment: Valid{seg: seg}, Unmapped: unmapped, CampaignName: name}, dropped, nil
}

func parseUnmapped(raw json.RawMessage, errs *Errors) ([]Unmapped, []DroppedSuggestion) {
	const path = "unmapped"
	switch {
	case raw == nil || isNull(raw):
		errs.add(path, CodeRequired, "unmapped is required; use [] when everything mapped")
		return nil, nil
	case jsonType(raw) != '[':
		errs.add(path, CodeInvalidType, "unmapped must be an array")
		return nil, nil
	}
	var entries []json.RawMessage
	_ = json.Unmarshal(raw, &entries)
	if len(entries) > MaxUnmapped {
		errs.add(path, CodeTooMany, fmt.Sprintf("unmapped has at most %d entries", MaxUnmapped))
		return nil, nil
	}

	out := make([]Unmapped, 0, len(entries))
	var dropped []DroppedSuggestion
	for i, entryRaw := range entries {
		epath := index(path, i)
		obj, ok := decodeObject(entryRaw, epath, errs)
		if !ok {
			continue
		}
		for _, k := range sortedKeys(obj) {
			switch k {
			case "phrase", "reason", "suggestion":
			default:
				errs.add(key(epath, pathKey(k)), CodeUnknownField, "unknown field")
			}
		}
		var u Unmapped
		u.Phrase = boundedString(obj, epath, "phrase", MaxPhraseRunes, errs)
		u.Reason = boundedString(obj, epath, "reason", MaxReasonRunes, errs)

		spath := key(epath, "suggestion")
		sraw, present := obj["suggestion"]
		switch {
		case !present:
			errs.add(spath, CodeRequired, "suggestion is required; use null when there is none")
		case isNull(sraw):
		default:
			var serrs Errors
			item, n := parseItem(sraw, spath, &serrs)
			if n > MaxConditions {
				serrs.add(spath, CodeTooMany, "a suggestion has at most 10 conditions")
			}
			if len(serrs) > 0 {
				dropped = append(dropped, DroppedSuggestion{Index: i, Errors: serrs})
			} else {
				u.Suggestion = &item
			}
		}
		out = append(out, u)
	}
	return out, dropped
}

func parseCampaignName(raw json.RawMessage, errs *Errors) string {
	const path = "campaign_name"
	var name string
	switch {
	case raw == nil || isNull(raw):
		errs.add(path, CodeRequired, "campaign_name is required")
		return ""
	case !readString(raw, path, &name, errs):
		return ""
	}
	name = strings.TrimSpace(name)
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		errs.add(path, CodeEmpty, "campaign_name must not be empty")
	case n > MaxCampaignNameRunes:
		errs.add(path, CodeTooMany, "campaign_name has at most 100 characters")
	}
	return name
}

// boundedString bos olmayan ve en fazla maxRunes rune'luk bir string okur.
func boundedString(obj map[string]json.RawMessage, path, k string, maxRunes int, errs *Errors) string {
	before := len(*errs)
	s := nonEmptyString(obj, path, k, errs)
	if len(*errs) == before && utf8.RuneCountInString(s) > maxRunes {
		errs.add(key(path, k), CodeOutOfRange, fmt.Sprintf("%s has at most %d characters", k, maxRunes))
	}
	return s
}

func nonEmptyString(obj map[string]json.RawMessage, path, k string, errs *Errors) string {
	var s string
	before := len(*errs)
	requiredString(obj, path, k, &s, errs)
	if len(*errs) == before && strings.TrimSpace(s) == "" {
		errs.add(key(path, k), CodeEmpty, k+" must not be empty")
	}
	return s
}
