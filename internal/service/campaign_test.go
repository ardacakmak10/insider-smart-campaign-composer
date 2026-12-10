package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

var campNow = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

// Segments used by the tests. ageAll matches every seeded customer, ageNone nobody.
const (
	ageAll  = `{"conditions":[{"kind":"attribute","field":"age","op":"gte","value":18}]}`
	ageNone = `{"conditions":[{"kind":"attribute","field":"age","op":"between","value":[119,120]}]}`
)

type env struct {
	svc   *service.CampaignService
	store repository.CampaignStore
	pool  *pgxpool.Pool
	clk   *clock.Fake
	users map[string]domain.User
	logs  *bytes.Buffer
}

// newEnv seeds 300 customers and the demo account, adds the role test users and wires the service
// with client (nil: no LLM calls expected).
func newEnv(t *testing.T, client llm.Client) *env {
	t.Helper()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	clk := clock.NewFake(campNow)
	_, err := seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clk, DemoPassword: "test-pass", Customers: 300}.
		Run(context.Background(), false)
	require.NoError(t, err)
	dbtest.AddUsers(t, pool, "test-pass")

	users := map[string]domain.User{}
	us := repository.NewUserStore(pool)
	for _, name := range []string{"ayse", "can", "mehmet", "zeynep"} {
		u, _, err := us.ByEmail(context.Background(), name+"@demo")
		require.NoError(t, err)
		users[name] = u
	}
	loc, err := time.LoadLocation("Europe/Istanbul")
	require.NoError(t, err)
	store := repository.NewCampaignStore(pool)
	logs := &bytes.Buffer{}
	var seg *service.SegmentGenerator
	var con *service.ContentGenerator
	if client != nil {
		seg, con = service.NewSegmentGenerator(client, clk), service.NewContentGenerator(client, clk)
	}
	svc := service.NewCampaignService(store, service.NewAudienceService(repository.NewAudienceStore(pool), clk, loc),
		seg, con, clk, slog.New(slog.NewJSONHandler(logs, nil)))
	return &env{svc: svc, store: store, pool: pool, clk: clk, users: users, logs: logs}
}

func (e *env) create(t *testing.T, who string, channels ...string) domain.Campaign {
	t.Helper()
	c, err := e.svc.Create(context.Background(), e.users[who], service.CreateInput{Channels: channels, Brief: "brief"})
	require.NoError(t, err)
	return c
}

// setState writes fields directly through the store (stands in for LLM steps
// that later tasks cover) and returns the saved campaign.
func (e *env) setState(t *testing.T, c domain.Campaign, mod func(*domain.Campaign)) domain.Campaign {
	t.Helper()
	mod(&c)
	out, err := e.store.Save(context.Background(), c, c.Version, c.Status,
		repository.NewEvent{ActorID: c.CreatedBy, Type: domain.EventEdited}, campNow)
	require.NoError(t, err)
	return out
}

func withSegment(seg string, aud map[string]int) func(*domain.Campaign) {
	return func(c *domain.Campaign) {
		c.Segment = json.RawMessage(seg)
		c.SegmentDescription = "desc"
		a := &domain.Audience{AsOf: campNow, Channels: map[string]domain.ChannelCount{}}
		for ch, n := range aud {
			a.Channels[ch] = domain.ChannelCount{Eligible: n}
		}
		c.Audience = a
	}
}

func s(v string) *string { return &v }

// withLanguages sets the audience languages (a campaign made after D66).
func withLanguages(langs ...string) func(*domain.Campaign) {
	return func(c *domain.Campaign) { c.Audience.Languages = langs }
}

// ready returns a campaign of who that can be submitted: segment, SMS content.
func (e *env) ready(t *testing.T, who string) domain.Campaign {
	t.Helper()
	c := e.create(t, who, "sms")
	return e.setState(t, c, func(c *domain.Campaign) {
		withSegment(ageAll, map[string]int{"sms": 10})(c)
		c.EnsureContent("tr").SMSBody = s("Merhaba {{first_name}}")
	})
}

func (e *env) submitted(t *testing.T, who string) domain.Campaign {
	t.Helper()
	c := e.ready(t, who)
	c, err := e.svc.Submit(context.Background(), e.users[who], c.ID, c.Version)
	require.NoError(t, err)
	return c
}

func eventTypes(t *testing.T, e *env, id int64) []string {
	t.Helper()
	evs, err := e.svc.Events(context.Background(), id)
	require.NoError(t, err)
	var out []string
	for _, ev := range evs {
		out = append(out, ev.Type)
	}
	return out
}

// D79: rol yok; giris yapmis herkes olusturur, kanal yine zorunludur.
func TestCreate_RequiresChannel(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	_, err := e.svc.Create(ctx, e.users["mehmet"], service.CreateInput{Channels: []string{"sms"}})
	require.NoError(t, err)

	for _, chans := range [][]string{nil, {}, {"fax"}, {"sms", "sms"}} {
		_, err := e.svc.Create(ctx, e.users["ayse"], service.CreateInput{Channels: chans})
		var ve *service.ValidationError
		require.ErrorAs(t, err, &ve, "%v", chans)
		assert.Contains(t, ve.Fields, "channels")
	}
	_, err = e.svc.Create(ctx, e.users["ayse"], service.CreateInput{Channels: []string{"sms"}, Brief: strings.Repeat("a", 2001)})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "brief")

	c, err := e.svc.Create(ctx, e.users["zeynep"], service.CreateInput{Channels: []string{"email", "sms"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"sms", "email"}, c.Channels, "channels are stored in catalog order")
	assert.Equal(t, domain.StatusDraft, c.Status)
	assert.Equal(t, []string{"created"}, eventTypes(t, e, c.ID))
}

func TestList_ValidatesStatus(t *testing.T) {
	e := newEnv(t, nil)
	e.create(t, "ayse", "sms")
	all, err := e.svc.List(context.Background(), "")
	require.NoError(t, err)
	assert.Len(t, all, 1)
	_, err = e.svc.List(context.Background(), "nope")
	var ve *service.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestGet_NotFoundAndPlaceholderMax(t *testing.T) {
	e := newEnv(t, nil)
	_, err := e.svc.Get(context.Background(), 999)
	assert.ErrorIs(t, err, service.ErrNotFound)

	c := e.create(t, "ayse", "sms")
	v, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, 18, v.PlaceholderMax.FirstName, "no segment: fallback length")

	c = e.setState(t, c, withSegment(ageAll, map[string]int{"sms": 1}))
	v, err = e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, v.PlaceholderMax.FirstName, 18)
	assert.GreaterOrEqual(t, v.PlaceholderMax.City, 10)
}

func TestEdit_NotOwnerForbidden(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms")
	for _, who := range []string{"can", "mehmet", "zeynep"} {
		_, err := e.svc.Edit(context.Background(), e.users[who], c.ID, service.EditInput{Version: c.Version, Name: s("x")})
		assert.ErrorIs(t, err, service.ErrForbidden, who)
	}
}

func TestEdit_StaleVersionConflict(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms")
	_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version + 1, Name: s("x")})
	assert.ErrorIs(t, err, service.ErrVersionConflict)
}

func TestEdit_ApprovedIsInvalidState(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	c, err := e.svc.Approve(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	_, err = e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Contents: []service.ContentEdit{{Language: "tr", SMSBody: s("yeni")}}})
	assert.ErrorIs(t, err, service.ErrInvalidState)
}

func TestEdit_NameAndBriefLimits(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms")
	for _, in := range []service.EditInput{
		{Version: c.Version, Name: s(strings.Repeat("a", 101))},
		{Version: c.Version, Brief: s(strings.Repeat("a", 2001))},
	} {
		_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, in)
		var ve *service.ValidationError
		assert.ErrorAs(t, err, &ve)
	}
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("  Yaz  ")})
	require.NoError(t, err)
	assert.Equal(t, "Yaz", got.Name)
}

func TestEdit_BriefClearsSegmentAndContentKeepsGenerations(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) {
		c.Unmapped = json.RawMessage(`[{"phrase":"vip","reason":"r","suggestion":null}]`)
		c.ContentStale = true
	})
	require.NoError(t, e.store.AddGenerations(context.Background(), c.ID, []llm.Attempt{{Kind: llm.KindSegment, Number: 1,
		Mode: llm.ModeMock, ValidationStatus: llm.StatusValid}}, campNow))

	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Brief: s("yeni brief")})
	require.NoError(t, err)
	assert.Equal(t, "yeni brief", got.Brief)
	assert.Nil(t, got.Segment)
	assert.JSONEq(t, `[]`, string(got.Unmapped))
	assert.Empty(t, got.SegmentDescription)
	assert.Nil(t, got.Audience)
	assert.Nil(t, trContent(got).SMSBody)
	assert.Nil(t, got.ContentErrors)
	assert.False(t, got.ContentStale)
	n, err := e.store.CountGenerations(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "generations stay (D36)")

	evs, err := e.svc.Events(context.Background(), c.ID)
	require.NoError(t, err)
	last := evs[len(evs)-1]
	assert.Equal(t, domain.EventEdited, last.Type)
	assert.JSONEq(t, `{"fields":["brief"],"cleared":["segment","content"]}`, string(last.Payload))
}

func TestEdit_SameBriefClearsNothing(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Brief: s(c.Brief)})
	require.NoError(t, err)
	assert.NotNil(t, got.Segment)
}

func TestEdit_ManualContentRevalidatesKeepsStale(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) { c.ContentStale = true })

	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Contents: []service.ContentEdit{{Language: "tr", SMSBody: s("Merhaba {{name}}")}}})
	require.NoError(t, err)
	assert.True(t, got.ContentStale, "manual edit does not clear the stale flag (D36)")
	assert.Contains(t, string(got.ContentErrors), "unknown_placeholder")

	got, err = e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: got.Version, Contents: []service.ContentEdit{{Language: "tr", SMSBody: s("Merhaba {{city}}")}}})
	require.NoError(t, err)
	assert.Nil(t, got.ContentErrors)
	assert.True(t, got.ContentStale)

	_, err = e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: got.Version, Contents: []service.ContentEdit{{Language: "tr", EmailBody: s("x")}}})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve, "email field on an sms-only campaign")
	assert.Contains(t, ve.Fields, "tr.email_body")
}

func TestEdit_RemoveLastChannelRejected(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms")
	_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Channels: []string{}})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "channels")
}

func TestEdit_ChannelsWithoutSegment(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms")
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Channels: []string{"sms", "email"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"sms", "email"}, got.Channels)
	assert.Nil(t, got.Audience)
	assert.Empty(t, got.SegmentDescription)
}

func TestEdit_ChannelsRecountAndRedescribe(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Channels: []string{"sms", "email"}})
	require.NoError(t, err)
	require.NotNil(t, got.Audience)
	assert.Len(t, got.Audience.Channels, 2)
	assert.Positive(t, got.Audience.Channels["email"].Eligible)
	assert.NotEqual(t, "desc", got.SegmentDescription, "description is regenerated with the channels (D48)")
	assert.Contains(t, string(got.ContentErrors), "email_subject", "the new channel's empty fields are reported")
}

func TestEdit_RemoveChannelDropsItsContent(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms", "email")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withSegment(ageAll, map[string]int{"sms": 1, "email": 1})(c)
		ct := c.EnsureContent("tr")
		ct.SMSBody, ct.EmailSubject, ct.EmailBody = s("sms"), s("konu"), s("govde")
	})
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Channels: []string{"sms"}})
	require.NoError(t, err)
	assert.Nil(t, trContent(got).EmailSubject)
	assert.Nil(t, trContent(got).EmailBody)
	assert.Equal(t, "sms", *trContent(got).SMSBody)
	assert.Len(t, got.Audience.Channels, 1)
	assert.Nil(t, got.ContentErrors)
}

func TestEdit_PendingReturnsToDraft(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("x")})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDraft, got.Status)
	assert.Nil(t, got.SubmittedAt)
}

func TestEdit_RejectedReturnsToDraftClearsRejection(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	c, err := e.svc.Reject(context.Background(), e.users["ayse"], c.ID, c.Version, "ton")
	require.NoError(t, err)
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("x")})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDraft, got.Status)
	assert.Nil(t, got.RejectedBy)
	assert.Nil(t, got.RejectionReason)
	assert.Contains(t, eventTypes(t, e, c.ID), domain.EventRejected, "the reason stays in the audit log")
}

func TestSubmit_BlockedReasonsAllAtOnce(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms", "email")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withSegment(ageNone, map[string]int{"sms": 5, "email": 5})(c)
		c.Unmapped = json.RawMessage(`[{"phrase":"vip","reason":"r","suggestion":null}]`)
		ct := c.EnsureContent("tr")
		ct.SMSBody, ct.EmailSubject, ct.EmailBody = s("a"), s("b"), s("c")
		c.ContentStale = true
	})
	_, err := e.svc.Submit(context.Background(), e.users["ayse"], c.ID, c.Version)
	var be *service.SubmitBlockedError
	require.ErrorAs(t, err, &be)
	assert.Equal(t, map[string]string{
		"unmapped": "not_empty", "content": "stale", "audience.sms": "empty", "audience.email": "empty",
	}, be.Reasons, "audience is recounted at submit (D37), stale stored counts do not help")

	c2 := e.create(t, "ayse", "sms")
	_, err = e.svc.Submit(context.Background(), e.users["ayse"], c2.ID, c2.Version)
	require.ErrorAs(t, err, &be)
	assert.Equal(t, map[string]string{"segment": "missing", "content": "missing"}, be.Reasons)

	c3 := e.setState(t, e.ready(t, "ayse"), func(c *domain.Campaign) {
		c.ContentErrors = json.RawMessage(`[{"field":"sms_body","code":"too_long","message":"m"}]`)
	})
	_, err = e.svc.Submit(context.Background(), e.users["ayse"], c3.ID, c3.Version)
	require.ErrorAs(t, err, &be)
	assert.Equal(t, map[string]string{"content": "invalid"}, be.Reasons)
}

func TestSubmit_OKRecountsAudience(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	got, err := e.svc.Submit(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)
	require.NotNil(t, got.SubmittedAt)
	assert.NotEqual(t, 10, got.Audience.Channels["sms"].Eligible, "recounted from the database")
	assert.Positive(t, got.Audience.Channels["sms"].Eligible)

	_, err = e.svc.Submit(context.Background(), e.users["ayse"], c.ID, got.Version)
	assert.ErrorIs(t, err, service.ErrInvalidState)
	_, err = e.svc.Submit(context.Background(), e.users["can"], c.ID, got.Version)
	assert.ErrorIs(t, err, service.ErrForbidden)
}

// The owner with the approver role decides on their own campaign (D64).
func TestApprove_OwnerApproverOK(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "zeynep")
	got, err := e.svc.Approve(context.Background(), e.users["zeynep"], c.ID, c.Version)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, got.Status)
	r := e.submitted(t, "zeynep")
	_, err = e.svc.Reject(context.Background(), e.users["zeynep"], r.ID, r.Version, "x")
	require.NoError(t, err)
}

func TestApprove_EditorForbidden(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	_, err := e.svc.Approve(context.Background(), e.users["can"], c.ID, c.Version)
	assert.ErrorIs(t, err, service.ErrForbidden)
}

// D79: baskasinin kampanyasini kimse onaylayamaz ya da reddedemez; sahibi onaylar.
func TestApprove_OthersForbiddenOwnerOK(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	for _, who := range []string{"zeynep", "mehmet"} {
		_, err := e.svc.Approve(context.Background(), e.users[who], c.ID, c.Version)
		assert.ErrorIs(t, err, service.ErrForbidden, who)
		_, err = e.svc.Reject(context.Background(), e.users[who], c.ID, c.Version, "x")
		assert.ErrorIs(t, err, service.ErrForbidden, who)
	}
	got, err := e.svc.Approve(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, got.Status)
	assert.Equal(t, []string{"created", "edited", "submitted", "approved"}, eventTypes(t, e, c.ID))
}

func TestApprove_NotPendingIsInvalidState(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	_, err := e.svc.Approve(context.Background(), e.users["ayse"], c.ID, c.Version)
	assert.ErrorIs(t, err, service.ErrInvalidState)
	_, err = e.svc.Approve(context.Background(), e.users["ayse"], 999, 1)
	assert.ErrorIs(t, err, service.ErrNotFound)
}

func TestReject_RequiresReason(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	for _, r := range []string{"", "   ", strings.Repeat("a", 501)} {
		_, err := e.svc.Reject(context.Background(), e.users["ayse"], c.ID, c.Version, r)
		var ve *service.ValidationError
		require.ErrorAs(t, err, &ve)
		assert.Contains(t, ve.Fields, "reason")
	}
	got, err := e.svc.Reject(context.Background(), e.users["ayse"], c.ID, c.Version, "  ton uygun degil ")
	require.NoError(t, err)
	assert.Equal(t, "ton uygun degil", *got.RejectionReason)
}

func TestConfirmContent_OnlyWhenStale(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	_, err := e.svc.ConfirmContent(context.Background(), e.users["ayse"], c.ID, c.Version)
	assert.ErrorIs(t, err, service.ErrInvalidState)

	c = e.setState(t, c, func(c *domain.Campaign) { c.ContentStale = true })
	got, err := e.svc.ConfirmContent(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.False(t, got.ContentStale)
	types := eventTypes(t, e, c.ID)
	assert.Equal(t, domain.EventContentConfirmed, types[len(types)-1])
}

// The owner edits and resubmits while the approver still looks at the old
// version: the approver's decision is refused (D53).
func TestDecide_ResubmittedAfterReviewIsVersionConflict(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	reviewed := e.submitted(t, "ayse")
	c, err := e.svc.Edit(ctx, e.users["ayse"], reviewed.ID, service.EditInput{Version: reviewed.Version, Contents: []service.ContentEdit{{Language: "tr", SMSBody: s("baska metin")}}})
	require.NoError(t, err)
	c, err = e.svc.Submit(ctx, e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)

	_, err = e.svc.Approve(ctx, e.users["ayse"], reviewed.ID, reviewed.Version)
	assert.ErrorIs(t, err, service.ErrVersionConflict)
	_, err = e.svc.Reject(ctx, e.users["ayse"], reviewed.ID, reviewed.Version, "r")
	assert.ErrorIs(t, err, service.ErrVersionConflict)
	got, err := e.svc.Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)

	got2, err := e.svc.Approve(ctx, e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, got2.Status)
}

// Saving values that are already stored changes nothing: a pending campaign
// stays in approval, the version and the audit log stay as they are.
func TestEdit_NoChangeIsNoOp(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	before := eventTypes(t, e, c.ID)
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{
		Version: c.Version, Name: s(c.Name), Brief: s(c.Brief), Channels: c.Channels, Contents: []service.ContentEdit{{Language: "tr", SMSBody: trContent(c).SMSBody}},
	})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)
	assert.Equal(t, c.Version, got.Version)
	assert.Equal(t, before, eventTypes(t, e, c.ID))

	got, err = e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, Name: s("yeni ad")})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDraft, got.Status, "a real change still returns it to draft")
}

// trContent kampanyanin tr satirini doner; yoksa bos satir.
func trContent(c domain.Campaign) domain.Content {
	if ct := c.ContentFor("tr"); ct != nil {
		return *ct
	}
	return domain.Content{}
}
