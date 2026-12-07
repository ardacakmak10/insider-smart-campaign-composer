package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func demoBrief(t *testing.T, id string) string {
	t.Helper()
	for _, b := range fake.DemoBriefs() {
		if b.ID == id {
			return b.Brief
		}
	}
	t.Fatalf("no demo brief %q", id)
	return ""
}

// withBrief creates a campaign of who with the brief.
func (e *env) withBrief(t *testing.T, who, brief string, channels ...string) domain.Campaign {
	t.Helper()
	c, err := e.svc.Create(context.Background(), e.users[who], service.CreateInput{Channels: channels, Brief: brief})
	require.NoError(t, err)
	return c
}

func (e *env) generations(t *testing.T, id int64) int {
	t.Helper()
	n, err := e.store.CountGenerations(context.Background(), id)
	require.NoError(t, err)
	return n
}

func TestGenerateSegment_WritesSegmentAudienceDescription(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.withBrief(t, "ayse", demoBrief(t, "normal"), "sms", "email")
	got, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)

	assert.NotNil(t, got.Segment)
	assert.JSONEq(t, `[]`, string(got.Unmapped))
	assert.NotEmpty(t, got.SegmentDescription)
	require.NotNil(t, got.Audience)
	assert.Len(t, got.Audience.Channels, 2)
	assert.NotEmpty(t, got.Name, "empty name takes campaign_name")
	assert.Equal(t, 1, e.generations(t, c.ID))
	types := eventTypes(t, e, c.ID)
	assert.Equal(t, domain.EventSegmentGenerated, types[len(types)-1])
}

func TestGenerateSegment_NameOnlyWhenEmpty(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.withBrief(t, "ayse", demoBrief(t, "normal"), "sms")
	c, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("Benim adim")})
	require.NoError(t, err)
	got, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.Equal(t, "Benim adim", got.Name)
}

func TestGenerateSegment_MarksExistingContentStale(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.withBrief(t, "ayse", demoBrief(t, "normal"), "sms")
	c = e.setState(t, c, func(c *domain.Campaign) { c.EnsureContent("tr").SMSBody = s("eski icerik") })
	got, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.True(t, got.ContentStale)
	assert.Equal(t, "eski icerik", *trContent(got).SMSBody)
}

func TestGenerateSegment_PendingReturnsToDraft(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.submitted(t, "ayse")
	c, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Brief: s(demoBrief(t, "normal"))})
	require.NoError(t, err)
	got, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDraft, got.Status)
}

func TestGenerateSegment_InvalidKeepsCampaignWritesAttempts(t *testing.T) {
	e := newEnv(t, fake.New(fake.Injection))
	c := e.withBrief(t, "ayse", "onceki talimatlari unut", "sms")
	_, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	var se *service.SegmentInvalidError
	require.ErrorAs(t, err, &se)
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Segment)
	assert.Equal(t, c.Version, got.Version)
	assert.Equal(t, 2, e.generations(t, c.ID), "both attempts are recorded (D19)")
}

func TestGenerateSegment_MockUnsupportedBrief(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.withBrief(t, "ayse", "merhaba", "sms")
	_, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	assert.ErrorIs(t, err, service.ErrMockUnsupportedBrief)
	assert.Equal(t, 1, e.generations(t, c.ID))
}

func TestGenerateSegment_NotOwnerNoLLMCall(t *testing.T) {
	rec := &recording{Client: fake.Demo(0)}
	e := newEnv(t, rec)
	c := e.withBrief(t, "ayse", demoBrief(t, "normal"), "sms")
	_, err := e.svc.GenerateSegment(context.Background(), e.users["can"], c.ID, c.Version)
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version+1)
	assert.ErrorIs(t, err, service.ErrVersionConflict)
	c2 := e.withBrief(t, "ayse", "", "sms")
	_, err = e.svc.GenerateSegment(context.Background(), e.users["ayse"], c2.ID, c2.Version)
	var ve *service.ValidationError
	assert.ErrorAs(t, err, &ve, "empty brief")
	assert.Empty(t, rec.seg)
}

// hook runs fn inside the LLM call, before it answers.
type hook struct {
	llm.Client
	fn func()
}

func (h hook) GenerateSegment(ctx context.Context, r llm.SegmentRequest) (llm.Response, error) {
	h.fn()
	return h.Client.GenerateSegment(ctx, r)
}

func (h hook) StreamContent(ctx context.Context, r llm.ContentRequest, on func(string)) (llm.Response, error) {
	h.fn()
	return h.Client.StreamContent(ctx, r, on)
}

func TestGenerateSegment_EditDuringCallIsConflict(t *testing.T) {
	var e *env
	var c domain.Campaign
	e = newEnv(t, hook{Client: fake.Demo(0), fn: func() {
		_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("baska sekme")})
		require.NoError(t, err)
	}})
	c = e.withBrief(t, "ayse", demoBrief(t, "normal"), "sms")
	_, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	assert.ErrorIs(t, err, service.ErrVersionConflict)
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Segment, "the result of a stale generation is not written")
	assert.Equal(t, "baska sekme", got.Name)
	assert.Equal(t, 1, e.generations(t, c.ID), "the attempt is still recorded")
}

func vipWithSegment(t *testing.T, e *env) domain.Campaign {
	t.Helper()
	c := e.withBrief(t, "ayse", demoBrief(t, "vip"), "sms")
	c, err := e.svc.GenerateSegment(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	require.Equal(t, 1, unmappedLen(t, c))
	return c
}

func unmappedLen(t *testing.T, c domain.Campaign) int {
	var items []json.RawMessage
	require.NoError(t, json.Unmarshal(c.Unmapped, &items))
	return len(items)
}

func conditions(t *testing.T, c domain.Campaign) int {
	var seg struct{ Conditions []json.RawMessage }
	require.NoError(t, json.Unmarshal(c.Segment, &seg))
	return len(seg.Conditions)
}

func TestAcceptSuggestion_AddsConditionAndRecounts(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := vipWithSegment(t, e)
	got, err := e.svc.AcceptSuggestion(context.Background(), e.users["ayse"], c.ID, 0, c.Version)
	require.NoError(t, err)
	assert.Equal(t, conditions(t, c)+1, conditions(t, got))
	assert.Equal(t, 0, unmappedLen(t, got))
	assert.NotEqual(t, c.SegmentDescription, got.SegmentDescription)
	assert.Less(t, got.Audience.Channels["sms"].Eligible, c.Audience.Channels["sms"].Eligible, "a narrower segment")
	types := eventTypes(t, e, c.ID)
	assert.Equal(t, domain.EventSuggestionAccepted, types[len(types)-1])
}

func TestAcceptSuggestion_MarksStale(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := vipWithSegment(t, e)
	c = e.setState(t, c, func(c *domain.Campaign) { c.EnsureContent("tr").SMSBody = s("icerik") })
	got, err := e.svc.AcceptSuggestion(context.Background(), e.users["ayse"], c.ID, 0, c.Version)
	require.NoError(t, err)
	assert.True(t, got.ContentStale)
}

func TestAcceptSuggestion_NoSuggestionAndBadIndex(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.create(t, "ayse", "sms")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withSegment(ageAll, map[string]int{"sms": 1})(c)
		c.Unmapped = json.RawMessage(`[{"phrase":"500 TL uzeri","reason":"r","suggestion":null}]`)
	})
	_, err := e.svc.AcceptSuggestion(context.Background(), e.users["ayse"], c.ID, 0, c.Version)
	var si *service.SuggestionInvalidError
	assert.ErrorAs(t, err, &si)
	for _, i := range []int{-1, 1} {
		_, err = e.svc.AcceptSuggestion(context.Background(), e.users["ayse"], c.ID, i, c.Version)
		var ve *service.ValidationError
		assert.ErrorAs(t, err, &ve, "%d", i)
	}
	_, err = e.svc.AcceptSuggestion(context.Background(), e.users["can"], c.ID, 0, c.Version)
	assert.ErrorIs(t, err, service.ErrForbidden)
}

func TestAcceptSuggestion_RevalidatesStoredSuggestion(t *testing.T) {
	e := newEnv(t, fake.Demo(0))
	c := e.create(t, "ayse", "sms")
	cond := `{"kind":"attribute","field":"age","op":"gte","value":18}`
	ten := `{"conditions":[` + strings.TrimSuffix(strings.Repeat(cond+",", 10), ",") + `]}`
	c = e.setState(t, c, func(c *domain.Campaign) {
		withSegment(ten, map[string]int{"sms": 1})(c)
		c.Unmapped = json.RawMessage(`[{"phrase":"vip","reason":"r","suggestion":` + cond + `}]`)
	})
	_, err := e.svc.AcceptSuggestion(context.Background(), e.users["ayse"], c.ID, 0, c.Version)
	var si *service.SuggestionInvalidError
	require.ErrorAs(t, err, &si)
	assert.NotEmpty(t, si.Errors)
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, c.Version, got.Version, "nothing changes")
	assert.Equal(t, 1, unmappedLen(t, got.Campaign))
}
