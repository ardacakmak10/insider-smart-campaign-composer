package content_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
)

// sh is the Turkish letter s-cedilla, built from its code point so this file stays ASCII.
var sh = string(rune(0x15f))

func codes(errs []content.FieldError) []string {
	var out []string
	for _, e := range errs {
		out = append(out, e.Field+":"+e.Code)
	}
	return out
}

func TestFields_FollowChannelsInFixedOrder(t *testing.T) {
	assert.Equal(t, []string{"sms_body"}, content.Fields([]string{"sms"}))
	assert.Equal(t, []string{"email_subject", "email_body"}, content.Fields([]string{"email"}))
	assert.Equal(t, []string{"sms_body", "email_subject", "email_body"}, content.Fields([]string{"email", "sms"}))
}

func TestParse_ReadsSelectedFields(t *testing.T) {
	c, errs := content.Parse([]byte(`{"email_subject":"Konu","email_body":"Govde"}`), []string{"email"})
	require.Empty(t, errs)
	assert.Equal(t, content.Content{EmailSubject: "Konu", EmailBody: "Govde"}, c)
}

func TestParse_RequiresSelectedFields(t *testing.T) {
	_, errs := content.Parse([]byte(`{}`), []string{"sms"})
	assert.Equal(t, []string{"sms_body:required"}, codes(errs))

	_, errs = content.Parse([]byte(`{"sms_body":null}`), []string{"sms"})
	assert.Equal(t, []string{"sms_body:required"}, codes(errs))
}

func TestParse_RejectsFieldOfUnselectedChannel(t *testing.T) {
	_, errs := content.Parse([]byte(`{"sms_body":"a","email_subject":"b"}`), []string{"sms"})
	assert.Equal(t, []string{"email_subject:unknown_field"}, codes(errs))
}

func TestParse_InvalidJSON(t *testing.T) {
	_, errs := content.Parse([]byte(`{"sms_body":`), []string{"sms"})
	assert.Equal(t, []string{":invalid_json"}, codes(errs))
}

func TestParse_RejectsNonString(t *testing.T) {
	_, errs := content.Parse([]byte(`{"sms_body":5}`), []string{"sms"})
	assert.Equal(t, []string{"sms_body:invalid_type"}, codes(errs))
}

func TestValidate_EmptyAfterTrim(t *testing.T) {
	errs := content.Validate(content.Content{SMSBody: "   "}, []string{"sms"}, content.Lengths{})
	assert.Equal(t, []string{"sms_body:empty"}, codes(errs))
}

func TestValidate_UnknownPlaceholder(t *testing.T) {
	for _, body := range []string{
		"Merhaba {{vip_level}}",
		"Merhaba {{ first_name }}",
		"Merhaba {{first_name",
		"Merhaba {{}}",
	} {
		errs := content.Validate(content.Content{SMSBody: body}, []string{"sms"}, content.Lengths{})
		assert.Equal(t, []string{"sms_body:unknown_placeholder"}, codes(errs), body)
	}
}

func TestValidate_AllowsKnownPlaceholders(t *testing.T) {
	errs := content.Validate(content.Content{SMSBody: "Merhaba {{first_name}}, {{city}}"}, []string{"sms"}, content.Lengths{})
	assert.Empty(t, errs)
}

func TestValidate_LimitUsesWorstCase(t *testing.T) {
	base := strings.Repeat("a", 150)

	// Fallback "Degerli Musterimiz" (18 runes) is longer than the longest name (5).
	errs := content.Validate(content.Content{SMSBody: base + "{{first_name}}"}, []string{"sms"}, content.Lengths{FirstName: 5})
	assert.Equal(t, []string{"sms_body:too_long"}, codes(errs))

	// Fallback for city has 10 runes: 150 + 10 = 160 fits exactly.
	errs = content.Validate(content.Content{SMSBody: base + "{{city}}"}, []string{"sms"}, content.Lengths{City: 3})
	assert.Empty(t, errs)

	// A longer real value wins over the fallback.
	errs = content.Validate(content.Content{SMSBody: base + "{{city}}"}, []string{"sms"}, content.Lengths{City: 11})
	assert.Equal(t, []string{"sms_body:too_long"}, codes(errs))
}

func TestWorstCaseLength(t *testing.T) {
	assert.Equal(t, 2+18, content.WorstCaseLength("a {{first_name}}", content.Lengths{}))
	assert.Equal(t, 2+30, content.WorstCaseLength("a {{first_name}}", content.Lengths{FirstName: 30}))
}

func TestValidate_CountsRunesNotBytes(t *testing.T) {
	errs := content.Validate(content.Content{SMSBody: strings.Repeat(sh, 160)}, []string{"sms"}, content.Lengths{})
	assert.Empty(t, errs)
	errs = content.Validate(content.Content{SMSBody: strings.Repeat(sh, 161)}, []string{"sms"}, content.Lengths{})
	assert.Equal(t, []string{"sms_body:too_long"}, codes(errs))
}

func TestValidate_SubjectAndBodyLimits(t *testing.T) {
	ok := content.Content{EmailSubject: strings.Repeat("a", 80), EmailBody: strings.Repeat("b", 5000)}
	assert.Empty(t, content.Validate(ok, []string{"email"}, content.Lengths{}))

	bad := content.Content{EmailSubject: strings.Repeat("a", 81), EmailBody: strings.Repeat("b", 5001)}
	errs := content.Validate(bad, []string{"email"}, content.Lengths{})
	assert.Equal(t, []string{"email_subject:too_long", "email_body:too_long"}, codes(errs))
}

func TestValidate_IgnoresUnselectedChannel(t *testing.T) {
	errs := content.Validate(content.Content{SMSBody: "Merhaba"}, []string{"sms"}, content.Lengths{})
	assert.Empty(t, errs)
}

func TestValidate_MessagesAreASCII(t *testing.T) {
	errs := content.Validate(content.Content{SMSBody: "{{" + sh + "}}"}, []string{"sms"}, content.Lengths{})
	require.Len(t, errs, 1)
	for _, r := range errs[0].Message {
		assert.Less(t, r, rune(128), errs[0].Message)
	}
}

func TestParseLangs_SingleFlat(t *testing.T) {
	got, errs := content.ParseLangs([]byte(`{"sms_body":"Hi {{first_name}}"}`), []string{"sms"}, []string{"en"})
	assert.Empty(t, errs)
	assert.Equal(t, map[string]content.Content{"en": {SMSBody: "Hi {{first_name}}"}}, got)

	_, errs = content.ParseLangs([]byte(`{"email_body":"x"}`), []string{"sms"}, []string{"tr"})
	assert.Equal(t, []string{"tr.email_body", "tr.sms_body"}, fieldsOf(errs))

	_, errs = content.ParseLangs([]byte(`nope`), []string{"sms"}, []string{"tr"})
	assert.Equal(t, []string{""}, fieldsOf(errs), "top-level json error has no language")
}

func TestParseLangs_Nested(t *testing.T) {
	raw := `{"tr":{"sms_body":"Merhaba"},"en":{"sms_body":"Hello"}}`
	got, errs := content.ParseLangs([]byte(raw), []string{"sms"}, []string{"tr", "en"})
	assert.Empty(t, errs)
	assert.Equal(t, map[string]content.Content{"tr": {SMSBody: "Merhaba"}, "en": {SMSBody: "Hello"}}, got)

	raw = `{"tr":{"sms_body":"Merhaba"},"en":"Hello","de":{}}`
	_, errs = content.ParseLangs([]byte(raw), []string{"sms"}, []string{"tr", "en"})
	assert.Equal(t, []string{"de", "en"}, fieldsOf(errs))
	assert.Equal(t, content.CodeUnknownField, errs[0].Code)
	assert.Equal(t, content.CodeInvalidJSON, errs[1].Code)
}

func TestParseLangs_MissingLanguage(t *testing.T) {
	raw := `{"tr":{"sms_body":"Merhaba","email_subject":"Konu","email_body":"Govde"}}`
	_, errs := content.ParseLangs([]byte(raw), []string{"sms", "email"}, []string{"tr", "en"})
	assert.Equal(t, []string{"en.sms_body", "en.email_subject", "en.email_body"}, fieldsOf(errs))
	for _, e := range errs {
		assert.Equal(t, content.CodeRequired, e.Code)
	}
}

func TestValidateLangs_PrefixesPaths(t *testing.T) {
	cs := map[string]content.Content{
		"tr": {SMSBody: "Merhaba"},
		"en": {SMSBody: strings.Repeat("a", 161)},
	}
	errs := content.ValidateLangs(cs, []string{"sms"}, []string{"tr", "en"}, content.Lengths{})
	require.Len(t, errs, 1)
	assert.Equal(t, "en.sms_body", errs[0].Field)
	assert.Equal(t, content.CodeTooLong, errs[0].Code)

	errs = content.ValidateLangs(map[string]content.Content{"tr": {SMSBody: "x"}}, []string{"sms"}, []string{"tr", "en"}, content.Lengths{})
	assert.Equal(t, []string{"en.sms_body"}, fieldsOf(errs), "missing language is empty")
}

func fieldsOf(errs []content.FieldError) []string {
	out := []string{}
	for _, e := range errs {
		out = append(out, e.Field)
	}
	return out
}

func TestParseSlots_SingleLanguageAB(t *testing.T) {
	raw := `{"A":{"sms_body":"x"},"B":{"sms_body":"y"}}`
	got, errs := content.ParseSlots([]byte(raw), []string{"sms"}, []string{"tr"}, []string{"A", "B"})
	assert.Empty(t, errs)
	assert.Equal(t, map[string]content.Content{"tr": {SMSBody: "x"}, "tr.B": {SMSBody: "y"}}, got)

	_, errs = content.ParseSlots([]byte(`nope`), []string{"sms"}, []string{"tr"}, []string{"A", "B"})
	assert.Equal(t, []string{""}, fieldsOf(errs), "top-level json error has no path")

	got, errs = content.ParseSlots([]byte(`{"sms_body":"x"}`), []string{"sms"}, []string{"tr"}, []string{"A"})
	assert.Empty(t, errs, "one variant keeps the plan 14 shape")
	assert.Equal(t, map[string]content.Content{"tr": {SMSBody: "x"}}, got)
}

func TestParseSlots_TwoLanguagesAB(t *testing.T) {
	raw := `{"tr":{"A":{"sms_body":"a"},"B":{"sms_body":"b"}},"en":{"A":{"sms_body":"c"},"B":{"sms_body":1}}}`
	got, errs := content.ParseSlots([]byte(raw), []string{"sms"}, []string{"tr", "en"}, []string{"A", "B"})
	assert.Equal(t, []string{"en.B.sms_body"}, fieldsOf(errs))
	assert.Equal(t, "a", got["tr"].SMSBody)
	assert.Equal(t, "b", got["tr.B"].SMSBody)
	assert.Equal(t, "c", got["en"].SMSBody)

	raw = `{"tr":{"A":{"sms_body":"a"},"B":"b"},"de":{}}`
	_, errs = content.ParseSlots([]byte(raw), []string{"sms"}, []string{"tr", "en"}, []string{"A", "B"})
	assert.Equal(t, []string{"de", "tr.B", "en.sms_body", "en.B.sms_body"}, fieldsOf(errs))
}

func TestParseSlots_MissingVariant(t *testing.T) {
	raw := `{"A":{"sms_body":"a"}}`
	_, errs := content.ParseSlots([]byte(raw), []string{"sms"}, []string{"en"}, []string{"A", "B"})
	assert.Equal(t, []string{"en.B.sms_body"}, fieldsOf(errs))
	assert.Equal(t, content.CodeRequired, errs[0].Code)
}
