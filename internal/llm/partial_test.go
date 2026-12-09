package llm_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
)

func TestPartialStrings_Prefixes(t *testing.T) {
	cases := []struct {
		in   string
		want map[string]string
	}{
		{``, map[string]string{}},
		{`{`, map[string]string{}},
		{`{"sms_body`, map[string]string{}},
		{`{"sms_body"`, map[string]string{}},
		{`{"sms_body":`, map[string]string{}},
		{`{"sms_body":"`, map[string]string{"sms_body": ""}},
		{`{"sms_body":"Mer`, map[string]string{"sms_body": "Mer"}},
		{`{"sms_body":"a","email_subject":"b`, map[string]string{"sms_body": "a", "email_subject": "b"}},
		{` { "sms_body" : "a" , "x" : "b" } `, map[string]string{"sms_body": "a", "x": "b"}},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, llm.PartialStrings(c.in), c.in)
	}
}

func TestPartialStrings_SplitEscape(t *testing.T) {
	ccedil := string(rune(0xe7))
	grin := string(rune(0x1f600))
	sh := string(rune(0x15f))
	cases := []struct{ in, want string }{
		{`{"f":"a\`, "a"},
		{`{"f":"a\u`, "a"},
		{`{"f":"a\u00`, "a"},
		{`{"f":"a\u00e7"}`, "a" + ccedil},
		{`{"f":"a\nb\"c\\d\/e\tf"}`, "a\nb\"c\\d/e\tf"},
		{`{"f":"\ud83d`, ""},
		{`{"f":"\ud83d\u`, ""},
		{`{"f":"\ud83d\ude00`, grin},
		{`{"f":"a` + sh[:1], "a"}, // stream cut inside a UTF-8 sequence
		{`{"f":"a` + sh, "a" + sh},
	}
	for _, c := range cases {
		got := llm.PartialStrings(c.in)
		assert.Equal(t, c.want, got["f"], c.in)
	}
}

func TestPartialStrings_EveryPrefixIsPrefixOfFinal(t *testing.T) {
	full := `{"sms_body":"Merhaba {{first_name}}, sepetin seni bekliyor: \"%30\" ` +
		`\u00e7ok yak\u0131nda ` + string(rune(0x15f)) + `ehrinde!\nHemen al.",` +
		` "email_subject":"Sepetin ` + string(rune(0x131)) + `ndirimde \ud83d\ude00", "email_body":"Sat\u0131r 1\nSat\u0131r 2"}`
	var final map[string]string
	require.NoError(t, json.Unmarshal([]byte(full), &final))

	for i := 0; i <= len(full); i++ {
		for k, v := range llm.PartialStrings(full[:i]) {
			assert.True(t, strings.HasPrefix(final[k], v), "prefix %d: %q is not a prefix of %q", i, v, final[k])
		}
	}
	assert.Equal(t, final, llm.PartialStrings(full))
}

func TestPartialStrings_IgnoresNestedAndNonString(t *testing.T) {
	got := llm.PartialStrings(`{"a":1,"b":{"x":"y"},"c":[1,"z",{"q":"}"}],"d":"ok","e":true,"f":null,"g":-1.5e3}`)
	assert.Equal(t, map[string]string{"d": "ok"}, got)

	assert.Equal(t, map[string]string{}, llm.PartialStrings(`{"a":tr`))
	assert.Equal(t, map[string]string{"a": "x"}, llm.PartialStrings(`{"a":"x","b":{"c":"`))
}

func TestPartialStrings_NoPanicOnGarbage(t *testing.T) {
	for _, in := range []string{`}`, `[`, `"a"`, `{"a":"b"}}}`, `{,}`, `{"a" "b"}`, `{"a":"b",,`, `{1:2}`, "{\"a\":\"\\x\"}"} {
		assert.NotPanics(t, func() { llm.PartialStrings(in) }, in)
	}
}

func TestPartialNested_Prefixes(t *testing.T) {
	final := `{"tr":{"sms_body":"Merhaba","email_body":"G"},"en":{"sms_body":"Hi \"x\""}}`
	assert.Equal(t, map[string]string{"tr.sms_body": "Merhaba", "tr.email_body": "G", "en.sms_body": `Hi "x"`}, llm.PartialNested(final))
	assert.Equal(t, map[string]string{"tr.sms_body": "Mer"}, llm.PartialNested(`{"tr":{"sms_body":"Mer`))
	assert.Equal(t, map[string]string{"tr.sms_body": "Merhaba", "en.sms_body": ""}, llm.PartialNested(`{"tr":{"sms_body":"Merhaba"}, "en": {"sms_body":"`))
	for i := range final {
		got := llm.PartialNested(final[:i])
		for k, v := range got {
			assert.True(t, strings.HasPrefix(llm.PartialNested(final)[k], v), "%q at %d", k, i)
		}
	}
	assert.Empty(t, llm.PartialStrings(final), "the flat parser skips nested objects")
}

func TestPartialDeep(t *testing.T) {
	assert.Equal(t, map[string]string{"tr.B.sms_body": "Mer"}, llm.PartialDeep(`{"tr":{"B":{"sms_body":"Mer`, 2))
	assert.Equal(t, map[string]string{"A.sms_body": "x", "B.sms_body": ""}, llm.PartialDeep(`{"A":{"sms_body":"x"},"B":{"sms_body":"`, 2))
	assert.Equal(t, llm.PartialNested(`{"tr":{"sms_body":"Mer`), llm.PartialDeep(`{"tr":{"sms_body":"Mer`, 1))
}
