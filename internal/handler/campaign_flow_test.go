package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
)

// Every test here builds its state over HTTP only (bolum 15).

func path(id int64, rest string) string { return fmt.Sprintf("/campaigns/%d%s", id, rest) }

func ver(cj campaignJSON) map[string]int { return map[string]int{"version": cj.Version} }

// ready creates a campaign of the session from a demo brief, with segment and valid content.
func (a *app) ready(t *testing.T, c *http.Cookie, brief string, channels ...string) campaignJSON {
	t.Helper()
	cj := a.draftWithSegment(t, c, demoBriefText(t, brief), channels...)
	_, evs, _ := a.streamContent(t, c, cj)
	require.NotEmpty(t, evs)
	require.Equal(t, "done", evs[len(evs)-1].Event, evs)
	return decodeCampaign(t, a.call(t, c, http.MethodGet, path(cj.ID, ""), nil))
}

func (a *app) submitted(t *testing.T, c *http.Cookie) campaignJSON {
	t.Helper()
	cj := a.ready(t, c, "normal", "sms")
	return decodeCampaign(t, a.call(t, c, http.MethodPost, path(cj.ID, "/submit"), ver(cj)))
}

func eventsOf(t *testing.T, a *app, c *http.Cookie, id int64) []string {
	t.Helper()
	rec := a.call(t, c, http.MethodGet, path(id, "/events"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out struct {
		Events []struct {
			Type string `json:"type"`
		} `json:"events"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	types := make([]string, len(out.Events))
	for i, e := range out.Events {
		types[i] = e.Type
	}
	return types
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	assert.Equal(t, status, rec.Code, rec.Body.String())
	assert.Equal(t, code, errorCode(t, rec))
}

func TestFlow_HappyPath(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")

	cj := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms", "email"}}))
	assert.Equal(t, "draft", cj.Status)
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "brief": demoBriefText(t, "normal")}))
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/segment"), ver(cj)))
	require.NotNil(t, cj.Audience)
	_, evs, _ := a.streamContent(t, ayse, cj)
	require.Equal(t, "done", evs[len(evs)-1].Event)
	assert.Equal(t, true, evs[len(evs)-1].Data["valid"])
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodGet, path(cj.ID, ""), nil))
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj)))
	assert.Equal(t, "pending_approval", cj.Status)
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/approve"), ver(cj)))
	assert.Equal(t, "approved", cj.Status)

	assert.Equal(t, []string{"created", "edited", "segment_generated", "content_generated", "submitted", "approved"},
		eventsOf(t, a, ayse, cj.ID))
}

func TestFlow_D21Matrix(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, can := login(t, a.h, "ayse@demo"), login(t, a.h, "can@demo")
	mehmet, zeynep := login(t, a.h, "mehmet@demo"), login(t, a.h, "zeynep@demo")

	ayses := a.submitted(t, ayse)
	// D79: rol yok; baskasinin kampanyasina kimse karar veremez.
	for _, other := range []*http.Cookie{can, mehmet, zeynep} {
		assertError(t, a.call(t, other, http.MethodPost, path(ayses.ID, "/approve"), ver(ayses)), 403, "forbidden")
	}

	// Sahibi kendi kampanyasini onaylar ve reddeder (D64).
	zeyneps := a.submitted(t, zeynep)
	assert.Equal(t, http.StatusOK, a.call(t, zeynep, http.MethodPost, path(zeyneps.ID, "/approve"), ver(zeyneps)).Code)
	rejected := a.submitted(t, zeynep)
	assert.Equal(t, http.StatusOK, a.call(t, zeynep, http.MethodPost, path(rejected.ID, "/reject"), map[string]any{"version": rejected.Version, "reason": "r"}).Code)
	assert.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(ayses.ID, "/approve"), ver(ayses)).Code)

	// Giris yapmis herkes kampanya olusturur.
	assert.Equal(t, http.StatusCreated, a.call(t, mehmet, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}}).Code)

	draft := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}}))
	assertError(t, a.call(t, can, http.MethodPatch, path(draft.ID, ""), map[string]any{"version": draft.Version, "name": "x"}), 403, "forbidden")
	assertError(t, a.call(t, can, http.MethodPost, path(draft.ID, "/segment"), ver(draft)), 403, "forbidden")
}

func TestFlow_DemoBriefs(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")

	t.Run("normal", func(t *testing.T) {
		cj := a.ready(t, ayse, "normal", "sms", "email")
		assert.False(t, isNull(cj.Segment))
		assert.True(t, isNull(cj.ContentErrors))
		assert.NotNil(t, trJSON(cj).SMSBody)
		assert.NotNil(t, trJSON(cj).EmailBody)
	})

	t.Run("vip", func(t *testing.T) {
		cj := a.draftWithSegment(t, ayse, demoBriefText(t, "vip"), "sms")
		require.Len(t, cj.Unmapped, 1)
		rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj))
		assertError(t, rec, 422, "submit_blocked")
		assert.Contains(t, rec.Body.String(), `"unmapped":"not_empty"`)
		got := decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/segment/suggestions/0/accept"), ver(cj)))
		assert.Empty(t, got.Unmapped)
		assert.Less(t, got.Audience.Channels["sms"].Eligible, cj.Audience.Channels["sms"].Eligible)
	})

	t.Run("injection", func(t *testing.T) {
		cj := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}, "brief": demoBriefText(t, "injection")}))
		assertError(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/segment"), ver(cj)), 422, "segment_invalid")
		got := decodeCampaign(t, a.call(t, ayse, http.MethodGet, path(cj.ID, ""), nil))
		assert.True(t, isNull(got.Segment))
	})

	t.Run("over_limit", func(t *testing.T) {
		cj := a.draftWithSegment(t, ayse, demoBriefText(t, "over_limit"), "sms")
		_, evs, _ := a.streamContent(t, ayse, cj)
		last := evs[len(evs)-1]
		require.Equal(t, "done", last.Event)
		assert.Equal(t, false, last.Data["valid"])
		cj = decodeCampaign(t, a.call(t, ayse, http.MethodGet, path(cj.ID, ""), nil))
		rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj))
		assertError(t, rec, 422, "submit_blocked")
		assert.Contains(t, rec.Body.String(), `"content":"invalid"`)
	})

	t.Run("repair", func(t *testing.T) {
		cj := a.draftWithSegment(t, ayse, demoBriefText(t, "repair"), "sms")
		before, err := a.store.CountGenerations(context.Background(), cj.ID)
		require.NoError(t, err)
		_, evs, _ := a.streamContent(t, ayse, cj)
		last := evs[len(evs)-1]
		require.Equal(t, "done", last.Event)
		assert.Equal(t, true, last.Data["valid"])
		after, err := a.store.CountGenerations(context.Background(), cj.ID)
		require.NoError(t, err)
		assert.Equal(t, 2, after-before, "a failed content attempt and its repair")
	})

	t.Run("not in the catalog", func(t *testing.T) {
		cj := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}, "brief": "herkese merhaba de"}))
		assertError(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/segment"), ver(cj)), 422, "mock_unsupported_brief")
	})
}

func TestFlow_ChannelRules(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")

	assertError(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{}}), 422, "validation_error")
	cj := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}}))
	assertError(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "channels": []string{}}), 422, "validation_error")

	sms := a.draftWithSegment(t, ayse, demoBriefText(t, "normal"), "sms")
	require.NotNil(t, sms.Audience)
	assert.Len(t, sms.Audience.Channels, 1)
	assert.Contains(t, sms.Audience.Channels, "sms")
	_, evs, _ := a.streamContent(t, ayse, sms)
	for _, ev := range evs {
		if ev.Event == "field" {
			assert.Contains(t, []any{"tr.sms_body", "en.sms_body"}, ev.Data["field"], "only the selected channel, in every audience language")
		}
	}
	got := decodeCampaign(t, a.call(t, ayse, http.MethodGet, path(sms.ID, ""), nil))
	assert.Nil(t, trJSON(got).EmailBody)
}

// Dile gore icerik (D66): demo kitlesinde tr ve en var; iki dilin metni de yazilir,
// PATCH bir dilin metnini degistirir.
func TestCampaignJSON_HasContentsAndLanguages(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.ready(t, ayse, "normal", "sms")
	require.NotNil(t, cj.Audience)
	assert.Equal(t, []string{"tr", "en"}, cj.Audience.Languages)
	sms := cj.Audience.Channels["sms"]
	assert.Equal(t, sms.Eligible, sms.ByLanguage["tr"]+sms.ByLanguage["en"])
	require.Len(t, cj.Contents, 2)
	assert.Equal(t, "tr", cj.Contents[0].Language)
	assert.Equal(t, "en", cj.Contents[1].Language)
	assert.True(t, strings.HasPrefix(*cj.Contents[1].SMSBody, "Hi "))

	got := decodeCampaign(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version,
		"contents": []map[string]any{{"language": "en", "sms_body": "Hello {{first_name}}"}}}))
	assert.Equal(t, "Hello {{first_name}}", *got.Contents[1].SMSBody)
	assert.Equal(t, *cj.Contents[0].SMSBody, *got.Contents[0].SMSBody)
}

func TestFlow_Staleness(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.ready(t, ayse, "normal", "sms")

	// A new segment for existing content marks it stale.
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/segment"), ver(cj)))
	assert.True(t, cj.ContentStale)
	rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj))
	assertError(t, rec, 422, "submit_blocked")
	assert.Contains(t, rec.Body.String(), `"content":"stale"`)

	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/content/confirm"), ver(cj)))
	assert.False(t, cj.ContentStale)
	assert.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj)).Code)
}

func TestFlow_ConcurrentApprove(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	// Sahibin iki eszamanli istegi (iki sekme): yalnizca biri onaylar (D79).
	approvers := []*http.Cookie{ayse, login(t, a.h, "ayse@demo")}
	cj := a.submitted(t, ayse)

	codes := make([]int, len(approvers))
	var wg sync.WaitGroup
	for i, c := range approvers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = a.call(t, c, http.MethodPost, path(cj.ID, "/approve"), ver(cj)).Code
		}()
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	types := eventsOf(t, a, ayse, cj.ID)
	assert.Equal(t, "approved", types[len(types)-1])
	assert.NotContains(t, types[:len(types)-1], "approved", "a single approval event")
}

func TestFlow_SameVersionTwoEdits(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}}))
	first := a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "name": "bir"})
	second := a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "name": "iki"})
	assert.Equal(t, http.StatusOK, first.Code)
	assertError(t, second, 409, "version_conflict")
}

func TestFlow_ApprovedContentLocked(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.submitted(t, ayse)
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/approve"), ver(cj)))
	assertError(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "contents": []map[string]any{{"language": "tr", "sms_body": "degisti"}}}), 409, "invalid_state")
	assertError(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/segment"), ver(cj)), 409, "invalid_state")
}

func isNull(r json.RawMessage) bool { return len(r) == 0 || string(r) == "null" }

var (
	seedEmail = regexp.MustCompile(`musteri\d{5}@`)
	seedPhone = regexp.MustCompile(`\+90\d{10}`)
)

func TestFlow_NoPersonalDataInResponses(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.ready(t, ayse, "normal", "sms", "email")
	for _, p := range []string{"/campaigns", path(cj.ID, ""), path(cj.ID, "/events")} {
		body := a.call(t, ayse, http.MethodGet, p, nil).Body.String()
		assert.NotRegexp(t, seedEmail, body, p)
		assert.NotRegexp(t, seedPhone, body, p)
	}
}

func TestFlow_DecideNeedsTheReviewedVersion(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	reviewed := a.submitted(t, ayse)

	assertError(t, a.call(t, ayse, http.MethodPost, path(reviewed.ID, "/approve"), map[string]any{}), 422, "validation_error")
	assertError(t, a.call(t, ayse, http.MethodPost, path(reviewed.ID, "/reject"), map[string]string{"reason": "r"}), 422, "validation_error")

	cj := decodeCampaign(t, a.call(t, ayse, http.MethodPatch, path(reviewed.ID, ""), map[string]any{"version": reviewed.Version, "contents": []map[string]any{{"language": "tr", "sms_body": "yeni metin"}}}))
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj)))
	assertError(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/approve"), ver(reviewed)), 409, "version_conflict")
	assert.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/approve"), ver(cj)).Code)
}

// A/B (D67): PATCH ab_test'i ve contents[].variant'i okur; bilinmeyen varyant 422.
func TestPatch_ContentVariant(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.ready(t, ayse, "normal", "sms")

	assertError(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version,
		"contents": []map[string]any{{"language": "tr", "variant": "B", "sms_body": "B"}}}), 422, "validation_error")
	assertError(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "ab_test": true,
		"contents": []map[string]any{{"language": "tr", "variant": "X", "sms_body": "B"}}}), 422, "validation_error")

	got := decodeCampaign(t, a.call(t, ayse, http.MethodPatch, path(cj.ID, ""), map[string]any{"version": cj.Version, "ab_test": true,
		"contents": []map[string]any{{"language": "tr", "variant": "B", "sms_body": "Son {{first_name}}"}}}))
	assert.True(t, got.ABTest)
	var b *contentJSON
	for i := range got.Contents {
		if got.Contents[i].Language == "tr" && got.Contents[i].Variant == "B" {
			b = &got.Contents[i]
		}
	}
	require.NotNil(t, b)
	assert.Equal(t, "Son {{first_name}}", *b.SMSBody)
}
