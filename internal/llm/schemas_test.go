package llm_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

type node = map[string]any

func decode(t *testing.T, raw json.RawMessage) node {
	t.Helper()
	var n node
	require.NoError(t, json.Unmarshal(raw, &n))
	return n
}

func allSchemas(t *testing.T) map[string]node {
	t.Helper()
	out := map[string]node{"segment": decode(t, llm.SegmentSchema())}
	for _, chans := range [][]string{{"sms"}, {"email"}, {"sms", "email"}} {
		raw, err := llm.ContentSchema(chans, []string{"tr"})
		require.NoError(t, err)
		out["content_"+strings.Join(chans, "_")] = decode(t, raw)
	}
	raw, err := llm.ContentSchema([]string{"sms", "email"}, []string{"tr", "en"})
	require.NoError(t, err)
	out["content_sms_email_tr_en"] = decode(t, raw)
	return out
}

func def(root node, name string) node { return root["$defs"].(node)[name].(node) }

func enum(n node) []string {
	var out []string
	for _, v := range n["enum"].([]any) {
		out = append(out, v.(string))
	}
	sort.Strings(out)
	return out
}

func sorted(s []string) []string { s = slices.Clone(s); sort.Strings(s); return slices.Compact(s) }

func TestSegmentSchema_EnumsMatchCatalog(t *testing.T) {
	root := decode(t, llm.SegmentSchema())
	attr := def(root, "attribute")["properties"].(node)
	ev := def(root, "event")["properties"].(node)

	assert.Equal(t, sorted(segment.Fields()), enum(attr["field"].(node)))
	var ops []string
	for _, f := range segment.Fields() {
		ops = append(ops, segment.Ops(f)...)
	}
	assert.Equal(t, sorted(ops), enum(attr["op"].(node)))
	assert.Equal(t, sorted(segment.Events()), enum(ev["event"].(node)))
	assert.Equal(t, sorted([]string{segment.ModeDid, segment.ModeDidNot}), enum(ev["mode"].(node)))
}

// walk visits every schema node under n.
func walk(n any, visit func(node)) {
	switch v := n.(type) {
	case node:
		visit(v)
		for _, c := range v {
			walk(c, visit)
		}
	case []any:
		for _, c := range v {
			walk(c, visit)
		}
	}
}

// unions counts union-typed parameters with every $ref expanded, the
// conservative reading of the structured outputs limit (D14).
func unions(root node, n any) int {
	count := 0
	switch v := n.(type) {
	case node:
		if ref, ok := v["$ref"].(string); ok {
			return unions(root, def(root, strings.TrimPrefix(ref, "#/$defs/")))
		}
		if _, ok := v["anyOf"]; ok {
			count++
		}
		if _, ok := v["type"].([]any); ok {
			count++
		}
		for k, c := range v {
			if k == "$defs" {
				continue
			}
			count += unions(root, c)
		}
	case []any:
		for _, c := range v {
			count += unions(root, c)
		}
	}
	return count
}

func refCycle(root node) bool {
	defs, _ := root["$defs"].(node)
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(name string) bool
	visit = func(name string) bool {
		if state[name] == 1 {
			return true
		}
		if state[name] == 2 {
			return false
		}
		state[name] = 1
		cyc := false
		walk(defs[name], func(n node) {
			if ref, ok := n["$ref"].(string); ok && visit(strings.TrimPrefix(ref, "#/$defs/")) {
				cyc = true
			}
		})
		state[name] = 2
		return cyc
	}
	for name := range defs {
		if visit(name) {
			return true
		}
	}
	return false
}

func TestSchemas_StructuredOutputRules(t *testing.T) {
	for name, root := range allSchemas(t) {
		t.Run(name, func(t *testing.T) {
			walk(root, func(n node) {
				assert.NotContains(t, n, "oneOf")
				assert.NotContains(t, n, "not")
				if _, ok := n["anyOf"]; ok {
					assert.NotContains(t, n, "type", "anyOf next to type")
					assert.NotContains(t, n, "properties", "anyOf next to properties")
				}
				if n["type"] == "object" {
					assert.Equal(t, false, n["additionalProperties"], "additionalProperties must be false")
					var props, req []string
					for k := range n["properties"].(node) {
						props = append(props, k)
					}
					for _, k := range n["required"].([]any) {
						req = append(req, k.(string))
					}
					assert.Equal(t, sorted(props), sorted(req), "every property is required")
				}
			})
			assert.False(t, refCycle(root), "schema must not be recursive")
			assert.LessOrEqual(t, unions(root, root), 16)
		})
	}
}

// conforms is a tiny validator for the keywords these schemas use.
func conforms(root node, s node, v any, path string) error {
	if ref, ok := s["$ref"].(string); ok {
		return conforms(root, def(root, strings.TrimPrefix(ref, "#/$defs/")), v, path)
	}
	if alts, ok := s["anyOf"].([]any); ok {
		for _, a := range alts {
			if conforms(root, a.(node), v, path) == nil {
				return nil
			}
		}
		return fmt.Errorf("%s: no anyOf branch matches", path)
	}
	types := []string{}
	switch tv := s["type"].(type) {
	case string:
		types = append(types, tv)
	case []any:
		for _, x := range tv {
			types = append(types, x.(string))
		}
	}
	if !slices.ContainsFunc(types, func(ty string) bool { return hasType(v, ty) }) {
		return fmt.Errorf("%s: want %v", path, types)
	}
	if e, ok := s["enum"].([]any); ok && !slices.Contains(e, v) {
		return fmt.Errorf("%s: %v not in enum", path, v)
	}
	switch val := v.(type) {
	case map[string]any:
		props := s["properties"].(node)
		for k := range val {
			if _, ok := props[k]; !ok {
				return fmt.Errorf("%s.%s: unknown property", path, k)
			}
		}
		for _, k := range s["required"].([]any) {
			if _, ok := val[k.(string)]; !ok {
				return fmt.Errorf("%s.%s: missing", path, k)
			}
		}
		for k, pv := range val {
			if err := conforms(root, props[k].(node), pv, path+"."+k); err != nil {
				return err
			}
		}
	case []any:
		for i, iv := range val {
			if err := conforms(root, s["items"].(node), iv, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasType(v any, ty string) bool {
	switch ty {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "integer":
		f, ok := v.(float64)
		return ok && f == float64(int64(f))
	case "null":
		return v == nil
	}
	return false
}

var istanbul = string(rune(0x130)) + "stanbul"

func TestSegmentSchema_AcceptsSpecExample(t *testing.T) {
	out := `{"segment":{"conditions":[
	  {"kind":"attribute","field":"city","op":"eq","value":"` + istanbul + `"},
	  {"any_of":[{"kind":"attribute","field":"age","op":"between","value":[18,30]},
	             {"kind":"attribute","field":"city","op":"in","value":["Ankara","Bursa"]}]},
	  {"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":1},
	  {"kind":"event","event":"purchase","mode":"did_not","within_days":30,"min_count":null}]},
	  "unmapped":[{"phrase":"VIP","reason":"not in catalog","suggestion":{"kind":"event","event":"purchase","mode":"did","within_days":90,"min_count":5}},
	              {"phrase":"x","reason":"y","suggestion":null}],
	  "campaign_name":"Sepet hatirlatmasi"}`
	var v any
	require.NoError(t, json.Unmarshal([]byte(out), &v))
	root := decode(t, llm.SegmentSchema())
	require.NoError(t, conforms(root, root, v, "$"))

	_, _, errs := segment.ParseOutput([]byte(out))
	assert.Empty(t, errs)

	// The schema itself rejects obvious mistakes.
	require.NoError(t, json.Unmarshal([]byte(`{"segment":{"conditions":[]},"unmapped":[],"campaign_name":"x","sql":"DROP"}`), &v))
	assert.Error(t, conforms(root, root, v, "$"))
}

func TestContentSchema_Variants(t *testing.T) {
	props := func(chans ...string) []string {
		raw, err := llm.ContentSchema(chans, []string{"tr"})
		require.NoError(t, err)
		var keys []string
		for k := range decode(t, raw)["properties"].(node) {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys
	}
	assert.Equal(t, []string{"sms_body"}, props("sms"))
	assert.Equal(t, []string{"email_body", "email_subject"}, props("email"))
	assert.Equal(t, []string{"email_body", "email_subject", "sms_body"}, props("email", "sms"))

	for _, bad := range [][]string{nil, {}, {"push"}, {"sms", "push"}} {
		_, err := llm.ContentSchema(bad, []string{"tr"})
		assert.Error(t, err, "%v", bad)
	}
}

func TestContentSchema_TwoLanguages(t *testing.T) {
	raw, err := llm.ContentSchema([]string{"sms"}, []string{"tr", "en"})
	require.NoError(t, err)
	root := decode(t, raw)
	assert.Equal(t, "object", root["type"])
	assert.Equal(t, false, root["additionalProperties"])
	assert.Equal(t, []any{"tr", "en"}, root["required"])
	one, err := llm.ContentSchema([]string{"sms"}, []string{"en"})
	require.NoError(t, err)
	for _, lang := range []string{"tr", "en"} {
		assert.Equal(t, decode(t, one), root["properties"].(node)[lang], lang)
	}

	_, err = llm.ContentSchema([]string{"sms"}, []string{"tr", "de"})
	assert.Error(t, err, "unknown language")
	_, err = llm.ContentSchema([]string{"sms"}, nil)
	assert.NoError(t, err, "no language means the single tr shape")
}

func TestContentSchema_AB(t *testing.T) {
	one, err := llm.ContentSchema([]string{"sms"}, []string{"tr"})
	require.NoError(t, err)
	raw, err := llm.ContentSchema([]string{"sms"}, []string{"tr"}, "A", "B")
	require.NoError(t, err)
	root := decode(t, raw)
	assert.Equal(t, []any{"A", "B"}, root["required"])
	assert.Equal(t, false, root["additionalProperties"])
	assert.Equal(t, decode(t, one), root["properties"].(node)["B"])

	raw, err = llm.ContentSchema([]string{"sms"}, []string{"tr", "en"}, "A", "B")
	require.NoError(t, err)
	root = decode(t, raw)
	assert.Equal(t, []any{"tr", "en"}, root["required"])
	en := root["properties"].(node)["en"].(node)
	assert.Equal(t, []any{"A", "B"}, en["required"])

	same, err := llm.ContentSchema([]string{"sms"}, []string{"tr"}, "A")
	require.NoError(t, err)
	assert.JSONEq(t, string(one), string(same), "one variant keeps the plan 14 shape")
}
