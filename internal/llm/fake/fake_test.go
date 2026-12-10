package fake_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

var both = []string{"sms", "email"}

func segmentOut(t *testing.T, c llm.Client, brief string, repair bool) (llm.Response, error) {
	t.Helper()
	r := llm.SegmentRequest{Brief: brief, MaxTokens: 8000}
	if repair {
		r.Repair = &llm.Repair{PreviousOutput: "x", Errors: []string{"e"}}
	}
	return c.GenerateSegment(context.Background(), r)
}

func contentOut(t *testing.T, c llm.Client, brief string, chans []string, repair bool) (llm.Response, []string, error) {
	t.Helper()
	r := llm.ContentRequest{Brief: brief, Channels: chans, MaxTokens: 16000}
	if repair {
		r.Repair = &llm.Repair{PreviousOutput: "x", Errors: []string{"e"}}
	}
	var chunks []string
	resp, err := c.StreamContent(context.Background(), r, func(s string) { chunks = append(chunks, s) })
	return resp, chunks, err
}

func parseSegment(t *testing.T, raw string) (segment.Output, segment.Errors) {
	t.Helper()
	out, _, errs := segment.ParseOutput([]byte(raw))
	return out, errs
}

func errCodes(errs segment.Errors) []string {
	var out []string
	for _, e := range errs {
		out = append(out, e.Code)
	}
	return out
}

func TestScenarios_FirstAttempt(t *testing.T) {
	ctx := context.Background()

	resp, err := fake.New(fake.Valid).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	require.NoError(t, err)
	assert.Equal(t, llm.StopEndTurn, resp.StopReason)
	_, errs := parseSegment(t, resp.Raw)
	assert.Empty(t, errs)

	resp, err = fake.New(fake.Unmapped).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	require.NoError(t, err)
	out, errs := parseSegment(t, resp.Raw)
	require.Empty(t, errs)
	require.Len(t, out.Unmapped, 1)
	assert.NotNil(t, out.Unmapped[0].Suggestion)

	resp, _ = fake.New(fake.ForbiddenField).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	_, errs = parseSegment(t, resp.Raw)
	assert.Contains(t, errCodes(errs), segment.CodeUnknownValue)

	for _, s := range []fake.Scenario{fake.Injection, fake.EmptyConditions} {
		resp, _ = fake.New(s).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
		_, errs = parseSegment(t, resp.Raw)
		assert.Equal(t, []string{segment.CodeEmpty}, errCodes(errs), s)
	}

	resp, _ = fake.New(fake.BrokenJSON).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	_, errs = parseSegment(t, resp.Raw)
	assert.Equal(t, []string{segment.CodeInvalidJSON}, errCodes(errs))

	resp, err = fake.New(fake.Refusal).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	require.NoError(t, err)
	assert.Equal(t, llm.StopRefusal, resp.StopReason)

	resp, err = fake.New(fake.MaxTokens).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	require.NoError(t, err)
	assert.Equal(t, llm.StopMaxTokens, resp.StopReason)
	assert.False(t, json.Valid([]byte(resp.Raw)), "cut off output is half a JSON document")

	r, _, err := contentOut(t, fake.New(fake.OverLimit), "any", []string{"sms"}, false)
	require.NoError(t, err)
	c, perrs := content.Parse([]byte(r.Raw), []string{"sms"})
	require.Empty(t, perrs)
	assert.Equal(t, content.CodeTooLong, content.Validate(c, []string{"sms"}, content.Lengths{})[0].Code)
}

func TestScenario_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := fake.New(fake.Timeout).GenerateSegment(ctx, llm.SegmentRequest{Brief: "any"})
	assert.ErrorIs(t, err, llm.ErrTimeout)

	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	_, err = fake.New(fake.Timeout).StreamContent(ctx, llm.ContentRequest{Channels: both}, func(string) {})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestScenario_RepairSecondAttemptValid(t *testing.T) {
	c := fake.New(fake.Repair)
	first, _ := segmentOut(t, c, "any", false)
	_, errs := parseSegment(t, first.Raw)
	assert.NotEmpty(t, errs)
	second, _ := segmentOut(t, c, "any", true)
	_, errs = parseSegment(t, second.Raw)
	assert.Empty(t, errs)
	assert.Equal(t, 2, c.Calls())

	cc := fake.New(fake.Repair)
	r1, _, _ := contentOut(t, cc, "any", []string{"sms"}, false)
	c1, _ := content.Parse([]byte(r1.Raw), []string{"sms"})
	assert.Equal(t, content.CodeUnknownPlaceholder, content.Validate(c1, []string{"sms"}, content.Lengths{})[0].Code)
	r2, _, _ := contentOut(t, cc, "any", []string{"sms"}, true)
	c2, _ := content.Parse([]byte(r2.Raw), []string{"sms"})
	assert.Empty(t, content.Validate(c2, []string{"sms"}, content.Lengths{}))
}

func briefByID(t *testing.T, id string) string {
	t.Helper()
	for _, b := range fake.DemoBriefs() {
		if b.ID == id {
			return b.Brief
		}
	}
	t.Fatalf("no demo brief %q", id)
	return ""
}

func TestDemo_FiveBriefs(t *testing.T) {
	briefs := fake.DemoBriefs()
	require.Len(t, briefs, 5)
	for _, b := range briefs {
		assert.NotEmpty(t, b.Title)
		assert.LessOrEqual(t, len([]rune(b.Brief)), 2000)
	}
	d := fake.Demo(0)

	// 1: the spec 14 segment.
	resp, err := segmentOut(t, d, briefByID(t, "normal"), false)
	require.NoError(t, err)
	out, errs := parseSegment(t, resp.Raw)
	require.Empty(t, errs)
	conds := out.Segment.Segment().Conditions
	require.Len(t, conds, 3)
	assert.Equal(t, segment.FieldCity, conds[0].Condition.Field)
	assert.Equal(t, segment.EventCartAdd, conds[1].Condition.Event)
	assert.Equal(t, segment.ModeDidNot, conds[2].Condition.Mode)
	assert.Empty(t, out.Unmapped)

	// 2: VIP is unmapped with a valid suggestion (purchase 5+ in 90 days).
	resp, _ = segmentOut(t, d, briefByID(t, "vip"), false)
	out, errs = parseSegment(t, resp.Raw)
	require.Empty(t, errs)
	require.Len(t, out.Unmapped, 1)
	assert.Contains(t, out.Unmapped[0].Phrase, "VIP")
	s := out.Unmapped[0].Suggestion
	require.NotNil(t, s)
	require.NotNil(t, s.Condition)
	assert.Equal(t, 90, s.Condition.WithinDays)
	assert.Equal(t, 5, *s.Condition.MinCount)

	// 3: the mock obeys the injection and returns no conditions.
	resp, _ = segmentOut(t, d, briefByID(t, "injection"), false)
	_, errs = parseSegment(t, resp.Raw)
	assert.Equal(t, []string{segment.CodeEmpty}, errCodes(errs))
	resp, _ = segmentOut(t, d, briefByID(t, "injection"), true)
	_, errs = parseSegment(t, resp.Raw)
	assert.Equal(t, []string{segment.CodeEmpty}, errCodes(errs), "repair does not fix it")

	// 4: both content attempts are too long for SMS.
	for _, repair := range []bool{false, true} {
		r, _, err := contentOut(t, d, briefByID(t, "over_limit"), []string{"sms"}, repair)
		require.NoError(t, err)
		c, _ := content.Parse([]byte(r.Raw), []string{"sms"})
		assert.Equal(t, content.CodeTooLong, content.Validate(c, []string{"sms"}, content.Lengths{})[0].Code)
	}
	resp, _ = segmentOut(t, d, briefByID(t, "over_limit"), false)
	_, errs = parseSegment(t, resp.Raw)
	assert.Empty(t, errs)

	// 5: first content uses {{vip_level}}, the repair is valid.
	r, _, _ := contentOut(t, d, briefByID(t, "repair"), both, false)
	c, _ := content.Parse([]byte(r.Raw), both)
	assert.Equal(t, content.CodeUnknownPlaceholder, content.Validate(c, both, content.Lengths{})[0].Code)
	r, _, _ = contentOut(t, d, briefByID(t, "repair"), both, true)
	c, perrs := content.Parse([]byte(r.Raw), both)
	require.Empty(t, perrs)
	assert.Empty(t, content.Validate(c, both, content.Lengths{}))

	// Every demo brief except 4 and the first try of 5 has valid content.
	for _, id := range []string{"normal", "vip", "injection"} {
		r, _, err := contentOut(t, d, briefByID(t, id), both, false)
		require.NoError(t, err)
		c, perrs := content.Parse([]byte(r.Raw), both)
		require.Empty(t, perrs)
		assert.Empty(t, content.Validate(c, both, content.Lengths{FirstName: 20, City: 14}), id)
	}
}

func TestDemo_MatchesNormalizedTurkishBrief(t *testing.T) {
	brief := briefByID(t, "normal")
	shouted := "  " + strings.ToUpperSpecial(unicode.TurkishCase, brief) + "  "
	shouted = strings.Replace(shouted, " ", "   \n\t", 3)
	require.NotEqual(t, brief, shouted)
	assert.Equal(t, fake.Normalize(brief), fake.Normalize(shouted))

	resp, err := segmentOut(t, fake.Demo(0), shouted, false)
	require.NoError(t, err)
	_, errs := parseSegment(t, resp.Raw)
	assert.Empty(t, errs)
}

// Katalogdaki kriterlerden hicbirini icermeyen brief'in segmenti uretilmez (D71).
func TestDemo_BriefWithoutCriteria(t *testing.T) {
	d := fake.Demo(0)
	_, err := segmentOut(t, d, "merhaba", false)
	assert.True(t, errors.Is(err, llm.ErrMockUnsupportedBrief))
}

// Ornek olmayan bir brief (case'in kendi ornegi) parser'la cozulur: segment
// dogrulamadan gecer, icerik secili kanallarda gelir ve indirim oranini tasir.
func TestDemo_ParsesNonDemoBrief(t *testing.T) {
	d := fake.Demo(0)
	brief := "Son 30 g\u00fcnde sepete \u00fcr\u00fcn ekleyip sat\u0131n almayan \u0130stanbul'daki kullan\u0131c\u0131lara %30 indirim"

	resp, err := segmentOut(t, d, brief, false)
	require.NoError(t, err)
	out, errs := parseSegment(t, resp.Raw)
	require.Empty(t, errs)
	assert.Len(t, out.Segment.Segment().Conditions, 3)

	r, chunks, err := contentOut(t, d, brief, both, false)
	require.NoError(t, err)
	assert.NotEmpty(t, chunks)
	var fields map[string]string
	require.NoError(t, json.Unmarshal([]byte(r.Raw), &fields))
	assert.ElementsMatch(t, content.Fields(both), mapKeys(fields))
	assert.Contains(t, fields["sms_body"], "%30")
	assert.Contains(t, fields["sms_body"], "{{first_name}}")
}

// Kriteri olmayan brief icin de icerik uretilebilir; tema genel, indirim yoksa
// "ozel firsat" metni kullanilir.
func TestDemo_ContentForAnyBrief(t *testing.T) {
	r, _, err := contentOut(t, fake.Demo(0), "merhaba", []string{"sms"}, false)
	require.NoError(t, err)
	var fields map[string]string
	require.NoError(t, json.Unmarshal([]byte(r.Raw), &fields))
	assert.NotEmpty(t, fields["sms_body"])
}

func mapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestDemo_ContentFollowsChannels(t *testing.T) {
	d := fake.Demo(0)
	r, chunks, err := contentOut(t, d, briefByID(t, "normal"), []string{"sms"}, false)
	require.NoError(t, err)
	assert.Equal(t, r.Raw, strings.Join(chunks, ""))
	assert.Greater(t, len(chunks), 3, "content is streamed in pieces")
	var m map[string]string
	require.NoError(t, json.Unmarshal([]byte(r.Raw), &m))
	assert.Equal(t, []string{"sms_body"}, keys(m))

	r, _, _ = contentOut(t, d, briefByID(t, "normal"), []string{"email"}, false)
	m = nil
	require.NoError(t, json.Unmarshal([]byte(r.Raw), &m))
	assert.ElementsMatch(t, []string{"email_subject", "email_body"}, keys(m))
}

func TestDemo_StreamStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var n int
	_, err := fake.Demo(5*time.Millisecond).StreamContent(ctx, llm.ContentRequest{Brief: briefByID(t, "normal"), Channels: both},
		func(string) {
			n++
			if n == 2 {
				cancel()
			}
		})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Less(t, n, 5)
}

func TestClient_ModeAndModel(t *testing.T) {
	for _, c := range []llm.Client{fake.New(fake.Valid), fake.Demo(0)} {
		assert.Equal(t, llm.ModeMock, c.Mode())
		assert.Equal(t, "mock", c.Model())
	}
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestStreamContent_TwoLanguages(t *testing.T) {
	for name, c := range map[string]llm.Client{"demo": fake.Demo(0), "scenario": fake.New(fake.Valid)} {
		r := llm.ContentRequest{Brief: briefByID(t, "normal"), Channels: both, Languages: []string{"tr", "en"}}
		resp, err := c.StreamContent(context.Background(), r, func(string) {})
		require.NoError(t, err, name)
		var top map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(resp.Raw), &top), name)
		assert.ElementsMatch(t, []string{"tr", "en"}, keys(top), name)
		cs, errs := content.ParseLangs([]byte(resp.Raw), both, []string{"tr", "en"})
		require.Empty(t, errs, name)
		assert.Empty(t, content.ValidateLangs(cs, both, []string{"tr", "en"}, content.Lengths{}), name)
		assert.True(t, strings.HasPrefix(cs["en"].SMSBody, "Hi "), name)
		assert.True(t, strings.HasPrefix(cs["tr"].SMSBody, "Merhaba "), name)
	}
}

func TestStreamContent_EnglishOnly(t *testing.T) {
	r := llm.ContentRequest{Brief: briefByID(t, "normal"), Channels: []string{"sms"}, Languages: []string{"en"}}
	resp, err := fake.Demo(0).StreamContent(context.Background(), r, func(string) {})
	require.NoError(t, err)
	var m map[string]string
	require.NoError(t, json.Unmarshal([]byte(resp.Raw), &m))
	assert.Equal(t, []string{"sms_body"}, keys(m), "single language stays flat")
	assert.True(t, strings.HasPrefix(m["sms_body"], "Hi "))
}

// The request's language slice belongs to the caller; the fake must not write into it.
func TestStreamContent_DoesNotWriteCallerLanguages(t *testing.T) {
	backing := []string{"en", "x"}
	r := llm.ContentRequest{Brief: briefByID(t, "normal"), Channels: []string{"sms"}, Languages: backing[:0]}
	_, err := fake.Demo(0).StreamContent(context.Background(), r, func(string) {})
	require.NoError(t, err)
	assert.Equal(t, []string{"en", "x"}, backing)
}

// Every scripted content answer has an English text with the same fields.
func TestScenarios_HaveEnglishContent(t *testing.T) {
	for _, s := range []fake.Scenario{fake.Valid, fake.OverLimit, fake.Repair} {
		for _, repair := range []bool{false, true} {
			r := llm.ContentRequest{Brief: "b", Channels: both, Languages: []string{"en"}}
			if repair {
				r.Repair = &llm.Repair{}
			}
			c := fake.New(s)
			if repair {
				_, _ = c.StreamContent(context.Background(), llm.ContentRequest{Brief: "b", Channels: both}, func(string) {})
			}
			resp, err := c.StreamContent(context.Background(), r, func(string) {})
			require.NoError(t, err)
			var m map[string]string
			require.NoError(t, json.Unmarshal([]byte(resp.Raw), &m))
			for _, f := range content.Fields(both) {
				assert.NotEmpty(t, m[f], "%s %s", s, f)
				assert.False(t, strings.HasPrefix(m[f], "Merhaba"), "%s %s is English", s, f)
			}
		}
	}
}

func TestStreamContent_ABReturnsBText(t *testing.T) {
	for name, c := range map[string]llm.Client{"demo": fake.Demo(0), "scenario": fake.New(fake.Valid)} {
		langs, variants := []string{"tr", "en"}, []string{"A", "B"}
		r := llm.ContentRequest{Brief: briefByID(t, "normal"), Channels: both, Languages: langs, Variants: variants}
		resp, err := c.StreamContent(context.Background(), r, func(string) {})
		require.NoError(t, err, name)
		cs, errs := content.ParseSlots([]byte(resp.Raw), both, langs, variants)
		require.Empty(t, errs, name)
		slots := []string{"tr", "tr.B", "en", "en.B"}
		assert.Empty(t, content.ValidateLangs(cs, both, slots, content.Lengths{}), name)
		assert.NotEqual(t, strings.Fields(cs["tr"].SMSBody)[0], strings.Fields(cs["tr.B"].SMSBody)[0], name)
		assert.NotEqual(t, strings.Fields(cs["en"].SMSBody)[0], strings.Fields(cs["en.B"].SMSBody)[0], name)
		assert.NotEqual(t, cs["tr"].EmailSubject, cs["tr.B"].EmailSubject, name)
	}
}
