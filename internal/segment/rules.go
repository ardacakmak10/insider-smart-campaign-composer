package segment

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Mesajlar onarim denemesinde Claude'a gider (plan 04): ne yanlis, neler
// izinli. Mesaj metni Ingilizce ve ASCII; katalog degerleri ve girdideki deger
// ise birebir (UTF-8) yazilir, cunku onarim dogru yazimi gormelidir.

func checkAttribute(c Condition, path string, errs *Errors) {
	f, ok := fields[c.Field]
	if !ok {
		errs.add(key(path, "field"), CodeUnknownValue,
			fmt.Sprintf("unknown field %s; allowed: %s", strconv.Quote(c.Field), quoteList(fieldOrder)))
		return
	}
	if !slices.Contains(f.ops, c.Op) {
		errs.add(key(path, "op"), CodeNotAllowed,
			fmt.Sprintf("op %s is not allowed for %s; allowed: %s", strconv.Quote(c.Op), c.Field, quoteList(f.ops)))
		return
	}
	vpath := key(path, "value")
	switch {
	case f.kind == stringValue && (c.Op == OpIn || c.Op == OpNotIn):
		checkStringList(c.Value, vpath, c.Field, f.allowed(), errs)
	case f.kind == stringValue:
		var s string
		if jsonType(c.Value) != '"' {
			errs.add(vpath, CodeInvalidType, fmt.Sprintf("value for %s %s must be a string", c.Field, c.Op))
			return
		}
		_ = json.Unmarshal(c.Value, &s)
		checkAllowed(s, vpath, c.Field, f.allowed(), errs)
	case c.Op == OpBetween:
		checkBetween(c.Value, vpath, c.Field, f.min, f.max, errs)
	default:
		var n int
		if !readInt(c.Value, vpath, &n, errs) {
			return
		}
		checkRange(n, vpath, c.Field, f.min, f.max, errs)
	}
}

func checkEvent(c Condition, path string, errs *Errors) {
	if !slices.Contains(eventOrder, c.Event) {
		errs.add(key(path, "event"), CodeUnknownValue,
			fmt.Sprintf("unknown event %s; allowed: %s", strconv.Quote(c.Event), quoteList(eventOrder)))
	}
	if !slices.Contains(modeOrder, c.Mode) {
		errs.add(key(path, "mode"), CodeUnknownValue,
			fmt.Sprintf("unknown mode %s; allowed: %s", strconv.Quote(c.Mode), quoteList(modeOrder)))
	}
	checkRange(c.WithinDays, key(path, "within_days"), "within_days", withinDaysMin, withinDaysMax, errs)
	if c.MinCount == nil {
		return
	}
	mpath := key(path, "min_count")
	switch {
	case c.Mode == ModeDidNot:
		errs.add(mpath, CodeNotAllowed, "min_count is only allowed with mode did; use null with did_not")
	case *c.MinCount < 1:
		errs.add(mpath, CodeOutOfRange, fmt.Sprintf("min_count must be at least 1 or null, got %d", *c.MinCount))
	}
}

func checkStringList(raw json.RawMessage, path, field string, allowed []string, errs *Errors) {
	if jsonType(raw) != '[' {
		errs.add(path, CodeInvalidType, fmt.Sprintf("value for %s in / not_in must be an array of strings", field))
		return
	}
	var items []json.RawMessage
	_ = json.Unmarshal(raw, &items)
	switch {
	case len(items) == 0:
		errs.add(path, CodeEmpty, "value list must not be empty")
		return
	case len(items) > MaxInValues:
		errs.add(path, CodeTooMany, fmt.Sprintf("value list has %d items; at most %d", len(items), MaxInValues))
		return
	}
	for i, it := range items {
		ipath := index(path, i)
		if jsonType(it) != '"' {
			errs.add(ipath, CodeInvalidType, "must be a string")
			continue
		}
		var s string
		_ = json.Unmarshal(it, &s)
		checkAllowed(s, ipath, field, allowed, errs)
	}
}

func checkAllowed(s, path, field string, allowed []string, errs *Errors) {
	if !slices.Contains(allowed, s) {
		errs.add(path, CodeUnknownValue,
			fmt.Sprintf("unknown %s %s; allowed (exact spelling): %s", field, strconv.Quote(s), quoteList(allowed)))
	}
}

func checkBetween(raw json.RawMessage, path, field string, min, max int, errs *Errors) {
	var items []json.RawMessage
	if jsonType(raw) == '[' {
		_ = json.Unmarshal(raw, &items)
	}
	bad := Errors{}
	var lo, hi int
	if len(items) != 2 || !readInt(items[0], path, &lo, &bad) || !readInt(items[1], path, &hi, &bad) {
		errs.add(path, CodeInvalidType, fmt.Sprintf("value for %s between must be [min, max] with two integers", field))
		return
	}
	switch {
	case lo < min || hi > max:
		errs.add(path, CodeOutOfRange, fmt.Sprintf("%s between [%d, %d] is outside %d-%d", field, lo, hi, min, max))
	case lo > hi:
		errs.add(path, CodeOutOfRange, fmt.Sprintf("%s between needs min <= max, got [%d, %d]", field, lo, hi))
	}
}

func checkRange(n int, path, field string, min, max int, errs *Errors) {
	if n < min || n > max {
		errs.add(path, CodeOutOfRange, fmt.Sprintf("%s must be between %d and %d, got %d", field, min, max, n))
	}
}

func quoteList(vals []string) string {
	q := make([]string, len(vals))
	for i, v := range vals {
		q[i] = strconv.Quote(v)
	}
	return strings.Join(q, ", ")
}
