package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
)

type statsJSON struct {
	CampaignID int64  `json:"campaign_id"`
	Status     string `json:"status"`
	Total      int    `json:"total"`
	Sent       int    `json:"sent"`
	Queued     int    `json:"queued"`
	Channels   []struct {
		Channel   string `json:"channel"`
		PerSecond []int  `json:"per_second"`
	} `json:"channels"`
	RecentErrors []any `json:"recent_errors"`
}

func TestStatsHandler_OKAnd404(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet, can := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo"), login(t, a.h, "can@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	require.Equal(t, http.StatusOK, a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), nil).Code)

	rec := a.call(t, can, http.MethodGet, path(cj.ID, "/stats"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var st statsJSON
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &st))
	assert.Equal(t, cj.ID, st.CampaignID)
	assert.Equal(t, "sending", st.Status)
	assert.Positive(t, st.Total)
	assert.Equal(t, st.Total, st.Queued)
	require.Len(t, st.Channels, len(cj.Channels))
	assert.Len(t, st.Channels[0].PerSecond, 60)
	assert.NotNil(t, st.RecentErrors, "an empty list, not null")

	assertError(t, a.call(t, can, http.MethodGet, path(999999, "/stats"), nil), http.StatusNotFound, "not_found")
	assertError(t, a.call(t, nil, http.MethodGet, path(cj.ID, "/stats"), nil), http.StatusUnauthorized, "unauthenticated")
}
