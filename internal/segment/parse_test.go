package segment_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// lang: yapi testlerinde kullanilan gecerli bir kosul.
const lang = `{"kind":"attribute","field":"language","op":"eq","value":"tr"}`

func seg(items ...string) []byte {
	return []byte(`{"conditions":[` + strings.Join(items, ",") + `]}`)
}

func codes(errs segment.Errors) map[string]string {
	out := map[string]string{}
	for _, e := range errs {
		out[e.Path] = e.Code
	}
	return out
}

func requireValid(t *testing.T, raw []byte) segment.Valid {
	t.Helper()
	v, errs := segment.Parse(raw)
	require.Empty(t, errs, "%s", raw)
	return v
}

func TestParse_RejectsInvalidJSON(t *testing.T) {
	for _, raw := range []string{`{`, ``, `[]`, `"x"`, `{"conditions":[]} {}`} {
		_, errs := segment.Parse([]byte(raw))
		require.Len(t, errs, 1, raw)
		assert.Equal(t, "", errs[0].Path, raw)
		assert.Contains(t, []string{"invalid_json", "invalid_type"}, errs[0].Code, raw)
	}
}

func TestParse_RequiresNonEmptyConditions(t *testing.T) {
	_, errs := segment.Parse([]byte(`{}`))
	assert.Equal(t, map[string]string{"conditions": "required"}, codes(errs))

	_, errs = segment.Parse([]byte(`{"conditions":null}`))
	assert.Equal(t, map[string]string{"conditions": "required"}, codes(errs))

	_, errs = segment.Parse([]byte(`{"conditions":[]}`))
	assert.Equal(t, map[string]string{"conditions": "empty"}, codes(errs))

	_, errs = segment.Parse([]byte(`{"conditions":{}}`))
	assert.Equal(t, map[string]string{"conditions": "invalid_type"}, codes(errs))
}

func TestParse_RejectsUnknownKeys(t *testing.T) {
	_, errs := segment.Parse(seg(`{"kind":"attribute","field":"language","op":"eq","value":"tr","extra":1}`))
	assert.Equal(t, map[string]string{"conditions[0].extra": "unknown_field"}, codes(errs))

	_, errs = segment.Parse([]byte(`{"conditions":[` + lang + `],"limit":5}`))
	assert.Equal(t, map[string]string{"limit": "unknown_field"}, codes(errs))
}

func TestParse_RejectsUnknownKind(t *testing.T) {
	_, errs := segment.Parse(seg(`{"kind":"sql","field":"x"}`))
	assert.Equal(t, map[string]string{"conditions[0].kind": "unknown_value"}, codes(errs))

	_, errs = segment.Parse(seg(`{"field":"language","op":"eq","value":"tr"}`))
	assert.Equal(t, map[string]string{"conditions[0].kind": "required"}, codes(errs))

	_, errs = segment.Parse(seg(`"language"`))
	assert.Equal(t, map[string]string{"conditions[0]": "invalid_type"}, codes(errs))
}

func TestParse_RequiresConditionFields(t *testing.T) {
	_, errs := segment.Parse(seg(`{"kind":"attribute","field":"language"}`))
	assert.Equal(t, map[string]string{"conditions[0].op": "required", "conditions[0].value": "required"}, codes(errs))

	_, errs = segment.Parse(seg(`{"kind":"event","event":"purchase","mode":"did","within_days":"30"}`))
	assert.Equal(t, map[string]string{"conditions[0].within_days": "invalid_type"}, codes(errs))

	_, errs = segment.Parse(seg(`{"kind":"event","event":"purchase"}`))
	assert.Equal(t, map[string]string{"conditions[0].mode": "required", "conditions[0].within_days": "required"}, codes(errs))
}

func TestParse_ItemCannotBeBothConditionAndGroup(t *testing.T) {
	_, errs := segment.Parse(seg(`{"kind":"attribute","field":"language","op":"eq","value":"tr","any_of":[` + lang + `,` + lang + `]}`))
	assert.Equal(t, map[string]string{"conditions[0]": "not_allowed"}, codes(errs))
}

func TestParse_AnyOfNeedsTwoFlatConditions(t *testing.T) {
	_, errs := segment.Parse(seg(`{"any_of":[` + lang + `]}`))
	assert.Equal(t, map[string]string{"conditions[0].any_of": "too_few"}, codes(errs))

	_, errs = segment.Parse(seg(`{"any_of":[` + lang + `,{"any_of":[` + lang + `,` + lang + `]}]}`))
	assert.Equal(t, map[string]string{"conditions[0].any_of[1]": "not_allowed"}, codes(errs))

	_, errs = segment.Parse(seg(`{"any_of":[` + lang + `,` + lang + `],"note":"x"}`))
	assert.Equal(t, map[string]string{"conditions[0].note": "unknown_field"}, codes(errs))
}

func TestParse_AnyOfMayMixAttributeAndEvent(t *testing.T) {
	v := requireValid(t, seg(`{"any_of":[`+lang+`,{"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":null}]}`))
	s := v.Segment()
	require.Len(t, s.Conditions, 1)
	require.Len(t, s.Conditions[0].AnyOf, 2)
	assert.Nil(t, s.Conditions[0].Condition)
	assert.Equal(t, "event", s.Conditions[0].AnyOf[1].Kind)
	assert.Equal(t, 30, s.Conditions[0].AnyOf[1].WithinDays)
}

func TestParse_LimitsTotalConditionsToTen(t *testing.T) {
	group := `{"any_of":[` + lang + `,` + lang + `]}`
	nine := strings.TrimSuffix(strings.Repeat(lang+",", 9), ",")

	_, errs := segment.Parse(seg(nine, group))
	assert.Equal(t, map[string]string{"conditions": "too_many"}, codes(errs), "9 duz + 2 grupta = 11")

	eight := strings.TrimSuffix(strings.Repeat(lang+",", 8), ",")
	requireValid(t, seg(eight, group))
}

func TestParse_ReportsEveryErrorAtOnce(t *testing.T) {
	_, errs := segment.Parse(seg(lang, `{"kind":"attribute","field":"language","op":"eq"}`, `{"kind":"magic"}`))
	assert.Equal(t, map[string]string{
		"conditions[1].value": "required",
		"conditions[2].kind":  "unknown_value",
	}, codes(errs))
	for _, e := range errs {
		assert.NotEmpty(t, e.Message)
	}
	assert.Contains(t, errs.Error(), "conditions[1].value")
}

func TestParse_OtherKindKeysOnlyAsNull(t *testing.T) {
	requireValid(t, seg(`{"kind":"attribute","field":"language","op":"eq","value":"tr","min_count":null,"event":null}`))

	_, errs := segment.Parse(seg(`{"kind":"attribute","field":"language","op":"eq","value":"tr","event":"purchase"}`))
	assert.Equal(t, map[string]string{"conditions[0].event": "not_allowed"}, codes(errs))

	_, errs = segment.Parse(seg(`{"kind":"event","event":"purchase","mode":"did","within_days":30,"min_count":null,"field":"city"}`))
	assert.Equal(t, map[string]string{"conditions[0].field": "not_allowed"}, codes(errs))
}

func TestValid_MarshalRoundTrip(t *testing.T) {
	raw := seg(lang,
		`{"kind":"event","event":"purchase","mode":"did","within_days":90,"min_count":5}`,
		`{"any_of":[{"kind":"attribute","field":"city","op":"in","value":["Ankara","Bursa"]},{"kind":"event","event":"cart_add","mode":"did_not","within_days":30,"min_count":null}]}`)
	v := requireValid(t, raw)

	b, err := v.MarshalJSON()
	require.NoError(t, err)
	again := requireValid(t, b)
	assert.Equal(t, v.Segment(), again.Segment(), "%s", b)
}

func TestValid_SegmentIsACopy(t *testing.T) {
	v := requireValid(t, seg(`{"kind":"event","event":"purchase","mode":"did","within_days":90,"min_count":5}`))
	s := v.Segment()
	*s.Conditions[0].Condition.MinCount = 99
	s.Conditions[0].Condition.Event = "cart_add"
	assert.Equal(t, 5, *v.Segment().Conditions[0].Condition.MinCount)
	assert.Equal(t, "purchase", v.Segment().Conditions[0].Condition.Event)
}

func TestValid_IsZero(t *testing.T) {
	assert.True(t, segment.Valid{}.IsZero())
	v, _ := segment.Parse([]byte(`{"conditions":[]}`))
	assert.True(t, v.IsZero(), "hatali Parse sifir Valid doner")
	assert.False(t, requireValid(t, seg(lang)).IsZero())
}
