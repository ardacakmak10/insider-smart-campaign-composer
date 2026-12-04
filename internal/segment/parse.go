package segment

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sort"
)

const (
	kindAttribute = "attribute"
	kindEvent     = "event"
)

var (
	attributeKeys = []string{"kind", "field", "op", "value"}
	eventKeys     = []string{"kind", "event", "mode", "within_days", "min_count"}
)

// Parse ham DSL'i dogrular. Hatalarin hepsini birden dondurur; hata varsa
// Valid sifir degerdir. JSON elle yurunur: bilinmeyen anahtar, yanlis tip ve
// eksik alan path ile raporlanir.
func Parse(raw []byte) (Valid, Errors) {
	var errs Errors
	top, ok := decodeObject(raw, "", &errs)
	if !ok {
		return Valid{}, errs
	}
	seg := parseSegment(top, "", &errs)
	if len(errs) > 0 {
		return Valid{}, errs
	}
	return Valid{seg: seg}, nil
}

// parseSegment {"conditions":[...]} nesnesini path altinda dogrular
// (ParseOutput'ta path "segment").
func parseSegment(top map[string]json.RawMessage, path string, errs *Errors) Segment {
	for _, k := range sortedKeys(top) {
		if k != "conditions" {
			errs.add(key(path, pathKey(k)), CodeUnknownField, "unknown field")
		}
	}

	var seg Segment
	cpath := key(path, "conditions")
	condRaw, present := top["conditions"]
	switch {
	case !present || isNull(condRaw):
		errs.add(cpath, CodeRequired, "conditions is required")
	case jsonType(condRaw) != '[':
		errs.add(cpath, CodeInvalidType, "conditions must be an array")
	default:
		var items []json.RawMessage
		_ = json.Unmarshal(condRaw, &items)
		if len(items) == 0 {
			errs.add(cpath, CodeEmpty, "conditions must not be empty")
		}
		leaves := 0
		for i, itemRaw := range items {
			item, n := parseItem(itemRaw, index(cpath, i), errs)
			seg.Conditions = append(seg.Conditions, item)
			leaves += n
		}
		if leaves > MaxConditions {
			errs.add(cpath, CodeTooMany, "at most 10 conditions in total, including any_of members")
		}
	}
	return seg
}

// parseItem tek bir conditions elemanini okur ve kac yaprak kosul tasidigini
// dondurur.
func parseItem(raw json.RawMessage, path string, errs *Errors) (Item, int) {
	obj, ok := decodeObject(raw, path, errs)
	if !ok {
		return Item{}, 1
	}
	groupRaw, isGroup := obj["any_of"]
	if !isGroup {
		c, _ := parseCondition(obj, path, errs)
		return Item{Condition: &c}, 1
	}

	for _, k := range sortedKeys(obj) {
		if k == "any_of" {
			continue
		}
		if slices.Contains(attributeKeys, k) || slices.Contains(eventKeys, k) {
			errs.add(path, CodeNotAllowed, "an item is either a condition or an any_of group, not both")
			return Item{}, 1
		}
	}
	for _, k := range sortedKeys(obj) {
		if k != "any_of" {
			errs.add(key(path, pathKey(k)), CodeUnknownField, "unknown field")
		}
	}

	gpath := key(path, "any_of")
	switch {
	case isNull(groupRaw):
		errs.add(gpath, CodeRequired, "any_of is required")
		return Item{}, 1
	case jsonType(groupRaw) != '[':
		errs.add(gpath, CodeInvalidType, "any_of must be an array")
		return Item{}, 1
	}
	var members []json.RawMessage
	_ = json.Unmarshal(groupRaw, &members)
	if len(members) < 2 {
		errs.add(gpath, CodeTooFew, "any_of needs at least 2 conditions")
	}
	group := make([]Condition, 0, len(members))
	for j, mRaw := range members {
		mpath := index(gpath, j)
		m, ok := decodeObject(mRaw, mpath, errs)
		if !ok {
			continue
		}
		if _, nested := m["any_of"]; nested {
			errs.add(mpath, CodeNotAllowed, "any_of groups cannot be nested")
			continue
		}
		c, _ := parseCondition(m, mpath, errs)
		group = append(group, c)
	}
	return Item{AnyOf: group}, len(members)
}

// parseCondition kosulun yapisini, yapi gecerliyse katalog kurallarini
// (rules.go) dogrular.
func parseCondition(obj map[string]json.RawMessage, path string, errs *Errors) (Condition, bool) {
	before := len(*errs)
	var c Condition

	kindRaw, present := obj["kind"]
	if !present || isNull(kindRaw) {
		errs.add(key(path, "kind"), CodeRequired, "kind is required")
		return c, false
	}
	if !readString(kindRaw, key(path, "kind"), &c.Kind, errs) {
		return c, false
	}

	var own, other []string
	switch c.Kind {
	case kindAttribute:
		own, other = attributeKeys, eventKeys
	case kindEvent:
		own, other = eventKeys, attributeKeys
	default:
		errs.add(key(path, "kind"), CodeUnknownValue, `kind must be "attribute" or "event"`)
		return c, false
	}
	for _, k := range sortedKeys(obj) {
		switch {
		case slices.Contains(own, k):
		case slices.Contains(other, k):
			if !isNull(obj[k]) {
				errs.add(key(path, k), CodeNotAllowed, "field belongs to the other kind; only null is allowed")
			}
		default:
			errs.add(key(path, pathKey(k)), CodeUnknownField, "unknown field")
		}
	}

	if c.Kind == kindAttribute {
		requiredString(obj, path, "field", &c.Field, errs)
		requiredString(obj, path, "op", &c.Op, errs)
		if v, ok := obj["value"]; !ok || isNull(v) {
			errs.add(key(path, "value"), CodeRequired, "value is required")
		} else {
			var buf bytes.Buffer
			_ = json.Compact(&buf, v)
			c.Value = buf.Bytes()
		}
	} else {
		requiredString(obj, path, "event", &c.Event, errs)
		requiredString(obj, path, "mode", &c.Mode, errs)
		if v, ok := obj["within_days"]; !ok || isNull(v) {
			errs.add(key(path, "within_days"), CodeRequired, "within_days is required")
		} else {
			readInt(v, key(path, "within_days"), &c.WithinDays, errs)
		}
		if v, ok := obj["min_count"]; ok && !isNull(v) {
			var n int
			if readInt(v, key(path, "min_count"), &n, errs) {
				c.MinCount = &n
			}
		}
	}
	if len(*errs) != before {
		return c, false
	}
	if c.Kind == kindAttribute {
		checkAttribute(c, path, errs)
	} else {
		checkEvent(c, path, errs)
	}
	return c, len(*errs) == before
}

func requiredString(obj map[string]json.RawMessage, path, k string, dst *string, errs *Errors) {
	v, ok := obj[k]
	if !ok || isNull(v) {
		errs.add(key(path, k), CodeRequired, k+" is required")
		return
	}
	readString(v, key(path, k), dst, errs)
}

func readString(raw json.RawMessage, path string, dst *string, errs *Errors) bool {
	if jsonType(raw) != '"' {
		errs.add(path, CodeInvalidType, "must be a string")
		return false
	}
	_ = json.Unmarshal(raw, dst)
	return true
}

func readInt(raw json.RawMessage, path string, dst *int, errs *Errors) bool {
	var n json.Number
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if jsonType(raw) != 'n' || dec.Decode(&n) != nil {
		errs.add(path, CodeInvalidType, "must be an integer")
		return false
	}
	i, err := n.Int64()
	if err != nil || int64(int(i)) != i {
		errs.add(path, CodeInvalidType, "must be an integer")
		return false
	}
	*dst = int(i)
	return true
}

// decodeObject raw'in tek bir JSON nesnesi oldugunu dogrular. Kokte (path "")
// gecersiz JSON invalid_json, diger her yerde nesne olmayan deger
// invalid_type olarak raporlanir.
func decodeObject(raw []byte, path string, errs *Errors) (map[string]json.RawMessage, bool) {
	if path == "" {
		dec := json.NewDecoder(bytes.NewReader(raw))
		var whole json.RawMessage
		if err := dec.Decode(&whole); err != nil {
			errs.add("", CodeInvalidJSON, "body is not valid JSON")
			return nil, false
		}
		if _, err := dec.Token(); !errors.Is(err, io.EOF) {
			errs.add("", CodeInvalidJSON, "unexpected data after the JSON value")
			return nil, false
		}
		raw = whole
	}
	if jsonType(raw) != '{' {
		errs.add(path, CodeInvalidType, "must be an object")
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		errs.add(path, CodeInvalidJSON, "not valid JSON")
		return nil, false
	}
	return obj, true
}

// jsonType gecerli bir JSON degerinin turunu ilk karakterden okur:
// '{' nesne, '[' dizi, '"' dize, 'n' sayi, 't'/'f' bool, 0 null ya da bos.
func jsonType(raw []byte) byte {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return 0
	}
	switch c := raw[0]; {
	case c == '{' || c == '[' || c == '"':
		return c
	case c == '-' || (c >= '0' && c <= '9'):
		return 'n'
	case c == 't' || c == 'f':
		return c
	default:
		return 0
	}
}

func isNull(raw []byte) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
