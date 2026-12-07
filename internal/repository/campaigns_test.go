package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

func sp(s string) *string { return &s }

func newCampaign(t *testing.T, pool *pgxpool.Pool, owner int64, channels ...string) (repository.CampaignStore, domain.Campaign) {
	t.Helper()
	store := repository.NewCampaignStore(pool)
	c, err := store.Create(context.Background(), domain.Campaign{CreatedBy: owner, Channels: channels, Brief: "b"},
		repository.NewEvent{ActorID: owner, Type: domain.EventCreated}, t0)
	require.NoError(t, err)
	return store, c
}

func TestCampaigns_CreateGetRoundTrip(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	store, c := newCampaign(t, pool, owner, "sms", "email")

	assert.Equal(t, 1, c.Version)
	assert.Equal(t, domain.StatusDraft, c.Status)
	assert.Equal(t, "Test ayse@demo", c.CreatedByName)

	c.Name = "Kampanya"
	c.Segment = json.RawMessage(`{"conditions":[{"kind":"attribute","field":"city","op":"eq","value":"Ankara"}]}`)
	c.Unmapped = json.RawMessage(`[{"phrase":"vip","reason":"r","suggestion":null}]`)
	c.SegmentDescription = "Sehir Ankara"
	c.Audience = &domain.Audience{AsOf: t0, Channels: map[string]domain.ChannelCount{"sms": {Eligible: 3, ExcludedNoConsent: 1}}}
	ct := c.EnsureContent("tr")
	ct.SMSBody, ct.EmailSubject, ct.EmailBody = sp("s"), sp("k"), sp("g")
	c.ContentErrors = json.RawMessage(`[{"field":"sms_body","code":"too_long","message":"m"}]`)
	c.ContentStale = true
	saved, err := store.Save(ctx, c, 1, domain.StatusDraft, repository.NewEvent{ActorID: owner, Type: domain.EventEdited, Payload: map[string]any{"fields": []string{"name"}}}, t0.Add(time.Minute))
	require.NoError(t, err)

	got, err := store.Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, saved, got)
	assert.Equal(t, 2, got.Version)
	assert.Equal(t, "Kampanya", got.Name)
	assert.JSONEq(t, string(c.Segment), string(got.Segment))
	assert.JSONEq(t, string(c.Unmapped), string(got.Unmapped))
	assert.Equal(t, 3, got.Audience.Channels["sms"].Eligible)
	assert.True(t, got.Audience.AsOf.Equal(t0))
	assert.Equal(t, "g", *trContent(got).EmailBody)
	assert.True(t, got.ContentStale)
	assert.True(t, got.UpdatedAt.Equal(t0.Add(time.Minute)))
	assert.True(t, got.CreatedAt.Equal(t0))

	evs, err := store.Events(ctx, c.ID)
	require.NoError(t, err)
	require.Len(t, evs, 2)
	assert.Equal(t, domain.EventCreated, evs[0].Type)
	assert.Equal(t, domain.EventEdited, evs[1].Type)
	assert.Equal(t, "Test ayse@demo", evs[1].ActorName)
	assert.JSONEq(t, `{"fields":["name"]}`, string(evs[1].Payload))

	_, err = store.Get(ctx, c.ID+100)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestCampaigns_NullFieldsStayNull(t *testing.T) {
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	store, c := newCampaign(t, pool, owner, "sms")
	got, err := store.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Segment)
	assert.Nil(t, got.Audience)
	assert.Nil(t, trContent(got).SMSBody)
	assert.Nil(t, got.ContentErrors)
	assert.JSONEq(t, `[]`, string(got.Unmapped))
}

func TestCampaigns_SaveStaleVersionIsConflict(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	store, c := newCampaign(t, pool, owner, "sms")

	c.Name = "x"
	_, err := store.Save(ctx, c, 7, domain.StatusDraft, repository.NewEvent{ActorID: owner, Type: domain.EventEdited}, t0)
	assert.ErrorIs(t, err, repository.ErrConflict)
	_, err = store.Save(ctx, c, 1, domain.StatusPendingApproval, repository.NewEvent{ActorID: owner, Type: domain.EventEdited}, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "wrong status")

	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, "", got.Name)
	assert.Equal(t, 1, got.Version)
	evs, _ := store.Events(ctx, c.ID)
	assert.Len(t, evs, 1, "no event for a failed save")
}

func TestCampaigns_ConcurrentSaveOneWins(t *testing.T) {
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	store, c := newCampaign(t, pool, owner, "sms")

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cc := c
			cc.Name = []string{"a", "b"}[i]
			_, errs[i] = store.Save(context.Background(), cc, 1, domain.StatusDraft, repository.NewEvent{ActorID: owner, Type: domain.EventEdited}, t0)
		}()
	}
	wg.Wait()
	conflicts := 0
	for _, err := range errs {
		if errors.Is(err, repository.ErrConflict) {
			conflicts++
		} else {
			assert.NoError(t, err)
		}
	}
	assert.Equal(t, 1, conflicts)
}

func pending(t *testing.T, store repository.CampaignStore, c domain.Campaign) domain.Campaign {
	t.Helper()
	c.Segment = json.RawMessage(`{"conditions":[{"kind":"attribute","field":"language","op":"eq","value":"tr"}]}`)
	c.SegmentDescription = "Dil tr"
	c.EnsureContent("tr").SMSBody = sp("Merhaba")
	c.Status = domain.StatusPendingApproval
	at := t0.Add(time.Hour)
	c.SubmittedAt = &at
	out, err := store.Save(context.Background(), c, c.Version, domain.StatusDraft, repository.NewEvent{ActorID: c.CreatedBy, Type: domain.EventSubmitted}, at)
	require.NoError(t, err)
	return out
}

// The owner may decide on their own campaign (D64); the role is checked in the service.
func TestCampaigns_DecideOwnerMatches(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "zeynep@demo", "editor", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	got, err := store.Approve(ctx, approveInput(t, c, owner, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, got.Status)
	assert.Equal(t, &owner, got.ApprovedBy)
}

func TestCampaigns_ApproveSnapshotFromRow(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	got, err := store.Approve(ctx, approveInput(t, c, approver, t0.Add(2*time.Hour)))
	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, got.Status)
	assert.Equal(t, approver, *got.ApprovedBy)
	assert.True(t, got.ApprovedAt.Equal(t0.Add(2*time.Hour)))
	assert.Equal(t, c.Version+1, got.Version)

	var snap map[string]any
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT approved_snapshot FROM campaigns WHERE id = $1`, c.ID).Scan(&raw))
	require.NoError(t, json.Unmarshal(raw, &snap))
	assert.Equal(t, []any{map[string]any{"language": "tr", "variant": "A", "sms_body": "Merhaba", "email_subject": nil, "email_body": nil}}, snap["contents"])
	assert.NotContains(t, snap, "sms_body")
	assert.Equal(t, "Dil tr", snap["segment_description"])
	assert.Equal(t, []any{"sms"}, snap["channels"])
	assert.NotNil(t, snap["segment"])

	evs, _ := store.Events(ctx, c.ID)
	assert.Equal(t, domain.EventApproved, evs[len(evs)-1].Type)
	require.NotNil(t, evs[len(evs)-1].ActorID)
	assert.Equal(t, approver, *evs[len(evs)-1].ActorID)
}

func TestCampaigns_RejectWritesReason(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	got, err := store.Reject(ctx, c.ID, approver, c.Version, "ton uygun degil", t0)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusRejected, got.Status)
	assert.Equal(t, "ton uygun degil", *got.RejectionReason)
	assert.Equal(t, approver, *got.RejectedBy)
	evs, _ := store.Events(ctx, c.ID)
	assert.JSONEq(t, `{"reason":"ton uygun degil"}`, string(evs[len(evs)-1].Payload))
}

func TestCampaigns_ConcurrentApproveOneWins(t *testing.T) {
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	a1 := insertUser(t, pool, "mehmet@demo", "approver")
	a2 := insertUser(t, pool, "zeynep@demo", "editor", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, a := range []int64{a1, a2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = store.Approve(context.Background(), approveInput(t, c, a, t0))
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			assert.ErrorIs(t, err, repository.ErrConflict)
		}
	}
	assert.Equal(t, 1, ok)
	evs, _ := store.Events(context.Background(), c.ID)
	approved := 0
	for _, e := range evs {
		if e.Type == domain.EventApproved {
			approved++
		}
	}
	assert.Equal(t, 1, approved)
}

func TestCampaigns_ListFiltersStatus(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	store, c1 := newCampaign(t, pool, owner, "sms")
	_, c2 := newCampaign(t, pool, owner, "email")
	pending(t, store, c1)

	all, err := store.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, c1.ID, all[0].ID, "most recently updated first")

	drafts, err := store.List(ctx, domain.StatusDraft)
	require.NoError(t, err)
	require.Len(t, drafts, 1)
	assert.Equal(t, c2.ID, drafts[0].ID)

	n, err := store.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
}

func TestCampaigns_AddGenerationsAppendOnly(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	store, c := newCampaign(t, pool, owner, "sms")

	atts := []llm.Attempt{
		{Kind: llm.KindSegment, Number: 1, Mode: llm.ModeMock, ModelRequested: "mock", ModelActual: "mock",
			PromptVersion: llm.SegmentPromptVersion, Input: json.RawMessage(`{"brief":"b"}`), RawOutput: "{}",
			StopReason: llm.StopEndTurn, ValidationStatus: llm.StatusInvalid,
			ValidationErrors: json.RawMessage(`{"code":"x"}`), InputTokens: 10, OutputTokens: 20, Latency: 1500 * time.Millisecond},
		{Kind: llm.KindSegment, Number: 2, Mode: llm.ModeMock, ModelRequested: "mock", PromptVersion: llm.SegmentPromptVersion,
			Input: json.RawMessage(`{"brief":"b"}`), ValidationStatus: llm.StatusError},
	}
	require.NoError(t, store.AddGenerations(ctx, c.ID, atts, t0))
	require.NoError(t, store.AddGenerations(ctx, c.ID, atts[:1], t0))
	n, err := store.CountGenerations(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, n)

	var latency, attempt int
	var status string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT latency_ms, attempt, validation_status FROM llm_generations WHERE campaign_id = $1 ORDER BY id LIMIT 1`, c.ID).
		Scan(&latency, &attempt, &status))
	assert.Equal(t, 1500, latency)
	assert.Equal(t, 1, attempt)
	assert.Equal(t, "invalid", status)
}

// The approver decides on the version they reviewed (D53).
func TestCampaigns_DecideStaleVersionIsConflict(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	addCustomer(t, pool, "Ali", "Ankara", true, true)
	in := approveInput(t, c, approver, t0)
	in.Version = c.Version - 1
	_, err := store.Approve(ctx, in)
	assert.ErrorIs(t, err, repository.ErrConflict)
	_, err = store.Reject(ctx, c.ID, approver, c.Version-1, "r", t0)
	assert.ErrorIs(t, err, repository.ErrConflict)
	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)
	assert.Equal(t, c.Version, got.Version)
}

// trContent kampanyanin tr satirini doner; yoksa bos satir.
func trContent(c domain.Campaign) domain.Content {
	if ct := c.ContentFor("tr"); ct != nil {
		return *ct
	}
	return domain.Content{}
}
