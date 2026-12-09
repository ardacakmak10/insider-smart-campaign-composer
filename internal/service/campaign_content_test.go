package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// withSegmentCampaign is a draft of ayse with a valid segment and the given brief.
func (e *env) withSegmentCampaign(t *testing.T, brief string, channels ...string) domain.Campaign {
	t.Helper()
	c := e.withBrief(t, "ayse", brief, channels...)
	aud := map[string]int{}
	for _, ch := range channels {
		aud[ch] = 1
	}
	return e.setState(t, c, withSegment(ageAll, aud))
}

func runJob(t *testing.T, e *env, ctx context.Context, c domain.Campaign, onEvent func(service.ContentEvent)) (events, error) {
	t.Helper()
	job, err := e.svc.PrepareContent(ctx, e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	var evs events
	err = job.Run(ctx, func(ev service.ContentEvent) {
		evs = append(evs, ev)
		if onEvent != nil {
			onEvent(ev)
		}
	})
	return evs, err
}

func TestContentJob_ValidSavesAndDoneCarriesVersion(t *testing.T) {
	e := newEnv(t, fake.New(fake.Valid))
	c := e.withSegmentCampaign(t, "b", "sms", "email")
	var seenAtDone domain.Campaign
	evs, err := runJob(t, e, context.Background(), c, func(ev service.ContentEvent) {
		if ev.Type == service.EventDone {
			v, err := e.svc.Get(context.Background(), c.ID)
			require.NoError(t, err)
			seenAtDone = v.Campaign
		}
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"field", "done"}, evs.types())
	done := evs[len(evs)-1]
	assert.True(t, done.Valid)
	assert.Equal(t, c.Version+1, done.Version)
	require.NotNil(t, trContent(seenAtDone).SMSBody, "done is sent after the campaign is saved")
	assert.Equal(t, evs.lastText("tr.sms_body"), *trContent(seenAtDone).SMSBody)
	assert.Equal(t, evs.lastText("tr.email_body"), *trContent(seenAtDone).EmailBody)
	assert.Nil(t, seenAtDone.ContentErrors)
	assert.Equal(t, 1, e.generations(t, c.ID))
	types := eventTypes(t, e, c.ID)
	assert.Equal(t, domain.EventContentGenerated, types[len(types)-1])
}

func TestContentJob_InvalidAfterRepairSavedWithErrors(t *testing.T) {
	e := newEnv(t, fake.New(fake.OverLimit))
	c := e.withSegmentCampaign(t, "b", "sms")
	evs, err := runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	done := evs[len(evs)-1]
	assert.Equal(t, "done", done.Type)
	assert.False(t, done.Valid)
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.NotNil(t, trContent(got.Campaign).SMSBody)
	assert.Contains(t, string(got.ContentErrors), "too_long")
	assert.Equal(t, 2, e.generations(t, c.ID))
}

func TestContentJob_ClearsStale(t *testing.T) {
	e := newEnv(t, fake.New(fake.Valid))
	c := e.withSegmentCampaign(t, "b", "sms")
	c = e.setState(t, c, func(c *domain.Campaign) { c.EnsureContent("tr").SMSBody, c.ContentStale = s("eski"), true })
	_, err := runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	got, _ := e.svc.Get(context.Background(), c.ID)
	assert.False(t, got.ContentStale)
	assert.NotEqual(t, "eski", *trContent(got.Campaign).SMSBody)
}

func TestContentJob_RefusalKeepsCampaign(t *testing.T) {
	e := newEnv(t, fake.New(fake.Refusal))
	c := e.withSegmentCampaign(t, "b", "sms")
	evs, err := runJob(t, e, context.Background(), c, nil)
	assert.ErrorIs(t, err, service.ErrLLMRefused)
	assert.Equal(t, "llm_refused", evs[len(evs)-1].Code)
	got, _ := e.svc.Get(context.Background(), c.ID)
	assert.Equal(t, c.Version, got.Version)
	assert.Nil(t, trContent(got.Campaign).SMSBody)
	assert.Equal(t, 1, e.generations(t, c.ID))
}

func TestContentJob_ClientGoneSavesAttemptsOnly(t *testing.T) {
	e := newEnv(t, fake.Demo(2*time.Millisecond))
	c := e.withSegmentCampaign(t, demoBrief(t, "normal"), "sms")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := runJob(t, e, ctx, c, func(ev service.ContentEvent) {
		if ev.Type == service.EventField {
			cancel()
		}
	})
	assert.ErrorIs(t, err, context.Canceled)
	got, _ := e.svc.Get(context.Background(), c.ID)
	assert.Equal(t, c.Version, got.Version)
	assert.Nil(t, trContent(got.Campaign).SMSBody)
	assert.Equal(t, 1, e.generations(t, c.ID), "the canceled attempt is recorded")
}

func TestContentJob_EditDuringStreamIsConflict(t *testing.T) {
	var e *env
	var c domain.Campaign
	e = newEnv(t, hook{Client: fake.New(fake.Valid), fn: func() {
		_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("baska sekme")})
		require.NoError(t, err)
	}})
	c = e.withSegmentCampaign(t, "b", "sms")
	evs, err := runJob(t, e, context.Background(), c, nil)
	assert.ErrorIs(t, err, service.ErrVersionConflict)
	last := evs[len(evs)-1]
	assert.Equal(t, "error", last.Type)
	assert.Equal(t, "version_conflict", last.Code)
	for _, ev := range evs {
		assert.NotEqual(t, "done", ev.Type, "no done for content that was not saved")
	}
	got, _ := e.svc.Get(context.Background(), c.ID)
	assert.Nil(t, trContent(got.Campaign).SMSBody)
	assert.Equal(t, 1, e.generations(t, c.ID))
}

func TestPrepareContent_Preconditions(t *testing.T) {
	rec := &recording{Client: fake.New(fake.Valid)}
	e := newEnv(t, rec)
	ctx := context.Background()

	noSegment := e.withBrief(t, "ayse", "b", "sms")
	_, err := e.svc.PrepareContent(ctx, e.users["ayse"], noSegment.ID, noSegment.Version)
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "segment")

	unmapped := e.setState(t, e.withSegmentCampaign(t, "b", "sms"), func(c *domain.Campaign) {
		c.Unmapped = json.RawMessage(`[{"phrase":"vip","reason":"r","suggestion":null}]`)
	})
	_, err = e.svc.PrepareContent(ctx, e.users["ayse"], unmapped.ID, unmapped.Version)
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "unmapped")

	ok := e.withSegmentCampaign(t, "b", "sms")
	_, err = e.svc.PrepareContent(ctx, e.users["can"], ok.ID, ok.Version)
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = e.svc.PrepareContent(ctx, e.users["ayse"], ok.ID, ok.Version+1)
	assert.ErrorIs(t, err, service.ErrVersionConflict)

	approved := e.submitted(t, "ayse")
	approved, err = e.svc.Approve(ctx, e.users["mehmet"], approved.ID, approved.Version)
	require.NoError(t, err)
	_, err = e.svc.PrepareContent(ctx, e.users["ayse"], approved.ID, approved.Version)
	assert.ErrorIs(t, err, service.ErrInvalidState)
	assert.Empty(t, rec.content, "no LLM call before the checks pass")
}

var _ llm.Client = hook{}
