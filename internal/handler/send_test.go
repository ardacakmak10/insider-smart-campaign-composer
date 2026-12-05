package handler_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
)

// approvedVia submits a campaign of owner and has approver approve it, all through the API.
func (a *app) approvedVia(t *testing.T, owner, approver *http.Cookie) campaignJSON {
	t.Helper()
	cj := a.submitted(t, owner)
	rec := a.call(t, approver, http.MethodPost, path(cj.ID, "/approve"), ver(cj))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeCampaign(t, rec)
}

func TestStartHandler_Schedule(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	start := path(cj.ID, "/start")

	assertError(t, a.call(t, mehmet, http.MethodPost, start, map[string]any{"scheduled_at": "dun"}),
		http.StatusUnprocessableEntity, "validation_error")
	rec := a.call(t, mehmet, http.MethodPost, start, map[string]any{"foo": 1})
	assertError(t, rec, http.StatusUnprocessableEntity, "validation_error")
	assert.Contains(t, rec.Body.String(), `"foo"`)
	rec = a.call(t, mehmet, http.MethodPost, start, map[string]any{"scheduled_at": handlerT0.Add(-time.Hour).Format(time.RFC3339)})
	assertError(t, rec, http.StatusUnprocessableEntity, "validation_error")
	assert.Contains(t, rec.Body.String(), `"scheduled_at"`)

	rec = a.call(t, mehmet, http.MethodPost, start, map[string]any{"scheduled_at": handlerT0.Add(time.Hour).Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "scheduled", decodeCampaign(t, rec).Status)
	assert.Contains(t, rec.Body.String(), `"scheduled_at":"`)
}

func TestStartHandler_NullScheduleStartsNow(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	rec := a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), map[string]any{"scheduled_at": nil})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "sending", decodeCampaign(t, rec).Status)
}

func TestStartHandler_EmptyBodyOK(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	rec := a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assertError(t, a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), nil), http.StatusConflict, "invalid_state")
}

func TestStartHandler_EditorForbidden(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet, can := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo"), login(t, a.h, "can@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	assertError(t, a.call(t, can, http.MethodPost, path(cj.ID, "/start"), nil), http.StatusForbidden, "forbidden")
}

func TestStopHandler_OwnerEditorAllowed(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet, can := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo"), login(t, a.h, "can@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	require.Equal(t, http.StatusOK, a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), nil).Code)

	assertError(t, a.call(t, can, http.MethodPost, path(cj.ID, "/stop"), nil), http.StatusForbidden, "forbidden")
	rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/stop"), map[string]any{})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "stopped", decodeCampaign(t, rec).Status)
	types := eventsOf(t, a, ayse, cj.ID)
	assert.Equal(t, []string{"approved", "started", "stopped"}, types[len(types)-3:])
}

func TestStartHandler_OwnerApproverStartsAndStopsOwn(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	zeynep, can := login(t, a.h, "zeynep@demo"), login(t, a.h, "can@demo")
	cj := a.approvedVia(t, zeynep, zeynep)
	assertError(t, a.call(t, can, http.MethodPost, path(cj.ID, "/start"), nil), http.StatusForbidden, "forbidden")
	require.Equal(t, http.StatusOK, a.call(t, zeynep, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	require.Equal(t, http.StatusOK, a.call(t, zeynep, http.MethodPost, path(cj.ID, "/stop"), nil).Code)
}

// Review Focus 5: a second pause is a 409, a body is refused like start and stop.
func TestPauseResumeHandler(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.approvedVia(t, ayse, ayse)
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/start"), nil).Code)

	rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/pause"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "paused", decodeCampaign(t, rec).Status)
	assertError(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/pause"), nil), http.StatusConflict, "invalid_state")
	assert.Equal(t, http.StatusUnprocessableEntity, a.call(t, ayse, http.MethodPost, path(cj.ID, "/resume"), map[string]any{"x": 1}).Code)

	rec = a.call(t, ayse, http.MethodPost, path(cj.ID, "/resume"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "sending", decodeCampaign(t, rec).Status)
	types := eventsOf(t, a, ayse, cj.ID)
	assert.Equal(t, []string{"started", "paused", "resumed"}, types[len(types)-3:])
}
