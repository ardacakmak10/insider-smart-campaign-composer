package segment_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

type ruleCase struct {
	name string
	cond string
	path string // beklenen hata yolu; bos = conditions[0]
	code string // bos = gecerli
}

func attr(field, op, value string) string {
	return `{"kind":"attribute","field":"` + field + `","op":"` + op + `","value":` + value + `}`
}

func event(ev, mode, within, minCount string) string {
	return `{"kind":"event","event":"` + ev + `","mode":"` + mode + `","within_days":` + within + `,"min_count":` + minCount + `}`
}

func runRules(t *testing.T, cases []ruleCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := segment.Parse(seg(tc.cond))
			if tc.code == "" {
				require.Empty(t, errs, tc.cond)
				return
			}
			require.Len(t, errs, 1, "%s -> %v", tc.cond, errs)
			assert.Equal(t, "conditions[0]"+tc.path, errs[0].Path, tc.cond)
			assert.Equal(t, tc.code, errs[0].Code, tc.cond)
			assert.NotEmpty(t, errs[0].Message)
		})
	}
}

func jsonList(vals []string) string {
	b, _ := json.Marshal(vals)
	return string(b)
}

func TestParse_AttributeRules(t *testing.T) {
	eleven := jsonList(domain.KnownCities()[:11])
	runRules(t, []ruleCase{
		{"city eq istanbul", attr("city", "eq", `"\u0130stanbul"`), "", ""},
		{"city eq ascii Istanbul", attr("city", "eq", `"Istanbul"`), ".value", "unknown_value"},
		{"city eq lowercase", attr("city", "eq", `"istanbul"`), ".value", "unknown_value"},
		{"city eq empty", attr("city", "eq", `""`), ".value", "unknown_value"},
		{"city neq ankara", attr("city", "neq", `"Ankara"`), "", ""},
		{"city eq list", attr("city", "eq", `["Ankara"]`), ".value", "invalid_type"},
		{"city in string", attr("city", "in", `"Ankara"`), ".value", "invalid_type"},
		{"city in empty", attr("city", "in", `[]`), ".value", "empty"},
		{"city in eleven", attr("city", "in", eleven), ".value", "too_many"},
		{"city in unknown member", attr("city", "in", `["Ankara","Gotham"]`), ".value[1]", "unknown_value"},
		{"city in number member", attr("city", "in", `["Ankara",5]`), ".value[1]", "invalid_type"},
		{"city not_in two", attr("city", "not_in", `["Ankara","Bursa"]`), "", ""},
		{"city gte", attr("city", "gte", `"Ankara"`), ".op", "not_allowed"},
		{"city like", attr("city", "like", `"Ank%"`), ".op", "not_allowed"},
		{"language en", attr("language", "eq", `"en"`), "", ""},
		{"language de", attr("language", "eq", `"de"`), ".value", "unknown_value"},
		{"language neq", attr("language", "neq", `"tr"`), ".op", "not_allowed"},
		{"age gte 13", attr("age", "gte", `13`), "", ""},
		{"age gte 12", attr("age", "gte", `12`), ".value", "out_of_range"},
		{"age lte 120", attr("age", "lte", `120`), "", ""},
		{"age lte 121", attr("age", "lte", `121`), ".value", "out_of_range"},
		{"age gte string", attr("age", "gte", `"25"`), ".value", "invalid_type"},
		{"age gte float", attr("age", "gte", `25.5`), ".value", "invalid_type"},
		{"age gte huge", attr("age", "gte", `1e400`), ".value", "invalid_type"},
		{"age between", attr("age", "between", `[20, 30]`), "", ""},
		{"age between equal", attr("age", "between", `[30, 30]`), "", ""},
		{"age between reversed", attr("age", "between", `[30, 20]`), ".value", "out_of_range"},
		{"age between one", attr("age", "between", `[20]`), ".value", "invalid_type"},
		{"age between three", attr("age", "between", `[20, 30, 40]`), ".value", "invalid_type"},
		{"age between string member", attr("age", "between", `[20, "30"]`), ".value", "invalid_type"},
		{"age between high", attr("age", "between", `[20, 200]`), ".value", "out_of_range"},
		{"age between scalar", attr("age", "between", `25`), ".value", "invalid_type"},
		{"age eq", attr("age", "eq", `25`), ".op", "not_allowed"},
		{"membership gte 3650", attr("membership_days", "gte", `3650`), "", ""},
		{"membership gte 3651", attr("membership_days", "gte", `3651`), ".value", "out_of_range"},
		{"membership lte 0", attr("membership_days", "lte", `0`), ".value", "out_of_range"},
		{"membership between", attr("membership_days", "between", `[1, 365]`), "", ""},
		{"field gender", attr("gender", "eq", `"f"`), ".field", "unknown_value"},
		{"field total_spent", attr("total_spent", "gte", `100`), ".field", "unknown_value"},
	})
}

func TestParse_EventRules(t *testing.T) {
	runRules(t, []ruleCase{
		{"did 30 null", event("purchase", "did", "30", "null"), "", ""},
		{"did 365 two", event("purchase", "did", "365", "2"), "", ""},
		{"did 1", event("product_view", "did", "1", "null"), "", ""},
		{"within 0", event("purchase", "did", "0", "null"), ".within_days", "out_of_range"},
		{"within 366", event("purchase", "did", "366", "null"), ".within_days", "out_of_range"},
		{"within negative", event("purchase", "did", "-5", "null"), ".within_days", "out_of_range"},
		{"within float", event("purchase", "did", "7.5", "null"), ".within_days", "invalid_type"},
		{"min_count 0", event("purchase", "did", "30", "0"), ".min_count", "out_of_range"},
		{"min_count 1", event("cart_add", "did", "30", "1"), "", ""},
		{"min_count 1000", event("purchase", "did", "365", "1000"), "", ""},
		{"min_count 1001", event("purchase", "did", "365", "1001"), ".min_count", "out_of_range"},
		{"min_count huge", event("purchase", "did", "365", "99999999999999"), ".min_count", "out_of_range"},
		{"did_not min_count", event("purchase", "did_not", "30", "2"), ".min_count", "not_allowed"},
		{"did_not null", event("purchase", "did_not", "30", "null"), "", ""},
		{"event refund", event("refund", "did", "30", "null"), ".event", "unknown_value"},
		{"mode maybe", event("purchase", "maybe", "30", "null"), ".mode", "unknown_value"},
	})
	// min_count anahtari hic yazilmasa da gecerli.
	runRules(t, []ruleCase{{"no min_count", `{"kind":"event","event":"cart_add","mode":"did","within_days":30}`, "", ""}})
}

func TestParse_RulesApplyInsideAnyOf(t *testing.T) {
	_, errs := segment.Parse(seg(`{"any_of":[` + attr("city", "eq", `"Gotham"`) + `,` + event("refund", "did", "30", "null") + `]}`))
	assert.Equal(t, map[string]string{
		"conditions[0].any_of[0].value": "unknown_value",
		"conditions[0].any_of[1].event": "unknown_value",
	}, codes(errs))
}

func TestParse_UnknownValueMessageListsAllowedValues(t *testing.T) {
	_, errs := segment.Parse(seg(attr("language", "eq", `"de"`)))
	require.Len(t, errs, 1)
	assert.Contains(t, errs[0].Message, `"de"`)
	assert.Contains(t, errs[0].Message, `"tr"`)
	assert.Contains(t, errs[0].Message, `"en"`)

	_, errs = segment.Parse(seg(attr("city", "gte", `"Ankara"`)))
	require.Len(t, errs, 1)
	assert.Contains(t, errs[0].Message, `"in"`)
}

func TestCatalog_RangesMatchSpec(t *testing.T) {
	for field, want := range map[string][2]int{"age": {13, 120}, "membership_days": {1, 3650}, "within_days": {1, 365}, "min_count": {1, 1000}} {
		lo, hi, ok := segment.Range(field)
		require.True(t, ok, field)
		assert.Equal(t, want, [2]int{lo, hi}, field)
	}
	_, _, ok := segment.Range("city")
	assert.False(t, ok)

	assert.Equal(t, []string{"city", "language", "age", "membership_days"}, segment.Fields())
	assert.Equal(t, []string{"product_view", "cart_add", "purchase"}, segment.Events())
	assert.Equal(t, []string{"eq", "neq", "in", "not_in"}, segment.Ops("city"))
	assert.Equal(t, []string{"eq"}, segment.Ops("language"))
	assert.Equal(t, []string{"gte", "lte", "between"}, segment.Ops("age"))
	assert.Nil(t, segment.Ops("gender"))
	assert.Equal(t, 10, segment.MaxConditions)
	assert.Equal(t, 10, segment.MaxInValues)
}
