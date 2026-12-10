package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
)

// D72: PUT /campaigns/{id}/segment kurali elle yazar; dismiss anlasilmayan ifadeyi kapatir.
func TestFlow_EditRuleAndDismiss(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	rule := json.RawMessage(`{"conditions":[{"kind":"attribute","field":"age","op":"gte","value":60}]}`)

	t.Run("from scratch", func(t *testing.T) {
		draft := decodeCampaign(t, a.call(t, ayse, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}}))
		got := decodeCampaign(t, a.call(t, ayse, http.MethodPut, path(draft.ID, "/segment"),
			map[string]any{"version": draft.Version, "segment": rule}))
		assert.False(t, isNull(got.Segment))
		assert.Positive(t, got.Audience.Channels["sms"].Eligible)

		assertError(t, a.call(t, ayse, http.MethodPut, path(draft.ID, "/segment"),
			map[string]any{"version": draft.Version, "segment": rule}), 409, "version_conflict")
		assertError(t, a.call(t, ayse, http.MethodPut, path(draft.ID, "/segment"),
			map[string]any{"version": got.Version}), 422, "validation_error")
		rec := a.call(t, ayse, http.MethodPut, path(draft.ID, "/segment"), map[string]any{"version": got.Version,
			"segment": json.RawMessage(`{"conditions":[{"kind":"attribute","field":"1=1; DROP TABLE users","op":"eq","value":"x"}]}`)})
		assertError(t, rec, 422, "rule_invalid")
		assert.Contains(t, rec.Body.String(), `"conditions[0].field"`)
	})

	t.Run("dismiss", func(t *testing.T) {
		cj := a.draftWithSegment(t, ayse, demoBriefText(t, "vip"), "sms")
		require.Len(t, cj.Unmapped, 1)
		got := decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/unmapped/0/dismiss"), ver(cj)))
		assert.Empty(t, got.Unmapped)
		assertError(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/unmapped/0/dismiss"), ver(got)), 422, "validation_error")
	})
}
