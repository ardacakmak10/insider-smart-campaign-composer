package segment_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// istanbul kod dosyalari ASCII kalsin diye kod noktasindan kurulur.
var istanbul = string(rune(0x130)) + "stanbul"

// exampleSegment tasarim dokumani bolum 14'teki segmenttir.
var exampleSegment = `{"conditions":[` +
	attr("city", "eq", `"`+istanbul+`"`) + `,` +
	event("cart_add", "did", "30", "1") + `,` +
	event("purchase", "did_not", "30", "null") + `]}`

func output(segmentJSON, unmapped, name string) []byte {
	return []byte(`{"segment":` + segmentJSON + `,"unmapped":` + unmapped + `,"campaign_name":` + name + `}`)
}

func TestParseOutput_ValidExampleBrief(t *testing.T) {
	out, dropped, errs := segment.ParseOutput(output(exampleSegment, `[]`, `"Sepet hatirlatmasi"`))
	require.Empty(t, errs)
	assert.Empty(t, dropped)
	assert.Empty(t, out.Unmapped)
	assert.Equal(t, "Sepet hatirlatmasi", out.CampaignName)
	s := out.Segment.Segment()
	require.Len(t, s.Conditions, 3)
	assert.Equal(t, `"`+istanbul+`"`, string(s.Conditions[0].Condition.Value))
}

func TestParseOutput_InvalidSegmentIsAnError(t *testing.T) {
	_, _, errs := segment.ParseOutput(output(string(seg(attr("city", "eq", `"Atlantis"`))), `[]`, `"x"`))
	assert.Equal(t, map[string]string{"segment.conditions[0].value": "unknown_value"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(`{"conditions":[]}`, `[]`, `"x"`))
	assert.Equal(t, map[string]string{"segment.conditions": "empty"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(`[]`, `[]`, `"x"`))
	assert.Equal(t, map[string]string{"segment": "invalid_type"}, codes(errs))

	_, _, errs = segment.ParseOutput([]byte(`{"segment":` + exampleSegment + `,"unmapped":[],"campaign_name":"x","sql":"DROP"}`))
	assert.Equal(t, map[string]string{"sql": "unknown_field"}, codes(errs))

	_, _, errs = segment.ParseOutput([]byte(`{`))
	assert.Equal(t, map[string]string{"": "invalid_json"}, codes(errs))
}

func TestParseOutput_InvalidSuggestionKeepsUnmappedPhrase(t *testing.T) {
	unmapped := `[{"phrase":"Atlantis'te yasayanlar","reason":"unknown city","suggestion":` + attr("city", "eq", `"Atlantis"`) + `}]`
	out, dropped, errs := segment.ParseOutput(output(exampleSegment, unmapped, `"x"`))
	require.Empty(t, errs)
	require.Len(t, out.Unmapped, 1)
	assert.Equal(t, "Atlantis'te yasayanlar", out.Unmapped[0].Phrase)
	assert.Equal(t, "unknown city", out.Unmapped[0].Reason)
	assert.Nil(t, out.Unmapped[0].Suggestion)
	require.Len(t, dropped, 1)
	assert.Equal(t, 0, dropped[0].Index)
	assert.Equal(t, map[string]string{"unmapped[0].suggestion.value": "unknown_value"}, codes(dropped[0].Errors))
}

func TestParseOutput_ValidSuggestionIsKept(t *testing.T) {
	group := `{"any_of":[` + event("purchase", "did", "90", "5") + `,` + attr("membership_days", "gte", "365") + `]}`
	unmapped := `[{"phrase":"VIP","reason":"no vip field","suggestion":` + group + `},` +
		`{"phrase":"kadinlar","reason":"no gender field","suggestion":null}]`
	out, dropped, errs := segment.ParseOutput(output(exampleSegment, unmapped, `"x"`))
	require.Empty(t, errs)
	assert.Empty(t, dropped)
	require.Len(t, out.Unmapped, 2)
	require.NotNil(t, out.Unmapped[0].Suggestion)
	assert.Len(t, out.Unmapped[0].Suggestion.AnyOf, 2)
	assert.Nil(t, out.Unmapped[1].Suggestion)
}

func TestParseOutput_SuggestionDoesNotCountTowardSegmentLimit(t *testing.T) {
	ten := `{"conditions":[` + strings.TrimSuffix(strings.Repeat(lang+",", 10), ",") + `]}`
	unmapped := `[{"phrase":"VIP","reason":"r","suggestion":` + event("purchase", "did", "90", "5") + `}]`
	out, dropped, errs := segment.ParseOutput(output(ten, unmapped, `"x"`))
	require.Empty(t, errs)
	assert.Empty(t, dropped)
	assert.NotNil(t, out.Unmapped[0].Suggestion)
}

func TestParseOutput_RequiresUnmappedAndName(t *testing.T) {
	_, _, errs := segment.ParseOutput([]byte(`{"segment":` + exampleSegment + `,"campaign_name":"x"}`))
	assert.Equal(t, map[string]string{"unmapped": "required"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[{"phrase":"","reason":"r","suggestion":null}]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].phrase": "empty"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[{"phrase":"p","reason":"  ","suggestion":null}]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].reason": "empty"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[{"phrase":"p","reason":"r"}]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].suggestion": "required"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[{"phrase":"p","reason":"r","suggestion":null,"x":1}]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].x": "unknown_field"}, codes(errs))

	_, _, errs = segment.ParseOutput([]byte(`{"segment":` + exampleSegment + `,"unmapped":[]}`))
	assert.Equal(t, map[string]string{"campaign_name": "required"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[]`, `"  "`))
	assert.Equal(t, map[string]string{"campaign_name": "empty"}, codes(errs))

	// Ust sinir rune sayisidir: 100 Turkce harf gecer, 101 gecmez.
	letter := string(rune(0x15f)) // s-cedilla, UTF-8'de 2 bayt
	out, _, errs := segment.ParseOutput(output(exampleSegment, `[]`, `"`+strings.Repeat(letter, 100)+`"`))
	require.Empty(t, errs)
	assert.Equal(t, 100, len([]rune(out.CampaignName)))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[]`, `"`+strings.Repeat(letter, 101)+`"`))
	assert.Equal(t, map[string]string{"campaign_name": "too_many"}, codes(errs))

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[]`, `5`))
	assert.Equal(t, map[string]string{"campaign_name": "invalid_type"}, codes(errs))
}

func TestParseOutput_TrimsCampaignName(t *testing.T) {
	out, _, errs := segment.ParseOutput(output(exampleSegment, `[]`, `"  Sepet  "`))
	require.Empty(t, errs)
	assert.Equal(t, "Sepet", out.CampaignName)
}

func TestParseOutput_UnmappedLimits(t *testing.T) {
	entry := func(phrase, reason string) string {
		return `{"phrase":"` + phrase + `","reason":"` + reason + `","suggestion":null}`
	}
	many := make([]string, segment.MaxUnmapped+1)
	for i := range many {
		many[i] = entry("p", "r")
	}
	_, _, errs := segment.ParseOutput(output(exampleSegment, `[`+strings.Join(many, ",")+`]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped": "too_many"}, codes(errs))

	ok := many[:segment.MaxUnmapped]
	_, _, errs = segment.ParseOutput(output(exampleSegment, `[`+strings.Join(ok, ",")+`]`, `"x"`))
	assert.Empty(t, errs)

	_, _, errs = segment.ParseOutput(output(exampleSegment, `[`+entry("  ", "r")+`]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].phrase": "empty"}, codes(errs))

	long := strings.Repeat("a", segment.MaxPhraseRunes+1)
	_, _, errs = segment.ParseOutput(output(exampleSegment, `[`+entry(long, "r")+`]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].phrase": "out_of_range"}, codes(errs))

	// Runes, not bytes: 200 two-byte letters fit.
	_, _, errs = segment.ParseOutput(output(exampleSegment, `[`+entry(strings.Repeat(string(rune(0x15f)), segment.MaxPhraseRunes), "r")+`]`, `"x"`))
	assert.Empty(t, errs)

	long = strings.Repeat("a", segment.MaxReasonRunes+1)
	_, _, errs = segment.ParseOutput(output(exampleSegment, `[`+entry("p", long)+`]`, `"x"`))
	assert.Equal(t, map[string]string{"unmapped[0].reason": "out_of_range"}, codes(errs))
}
