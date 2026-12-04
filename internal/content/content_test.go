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
