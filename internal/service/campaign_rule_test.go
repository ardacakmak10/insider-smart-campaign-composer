package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// D72: pazarlamaci kurali elle yazar; kural LLM ciktisiyla ayni dogrulamadan gecer.

const age60 = `{"conditions":[{"kind":"attribute","field":"age","op":"gte","value":60}]}`

func (e *env) editSegment(t *testing.T, c domain.Campaign, raw string) (domain.Campaign, error) {
	t.Helper()
	return e.svc.EditSegment(context.Background(), e.users["ayse"], c.ID, c.Version, json.RawMessage(raw))
}

func TestEditSegment_WritesAndRecounts(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	got, err := e.editSegment(t, c, age60)
	require.NoError(t, err)
	assert.Equal(t, 1, conditions(t, got))
	assert.NotEqual(t, c.SegmentDescription, got.SegmentDescription)
	require.NotNil(t, got.Audience)
	assert.Less(t, got.Audience.Channels["sms"].Eligible, 300)
	types := eventTypes(t, e, c.ID)
	assert.Equal(t, domain.EventSegmentEdited, types[len(types)-1])
}

func TestEditSegment_FromScratch(t *testing.T) {
	e := newEnv(t, nil)
	c := e.create(t, "ayse", "sms")
	require.Nil(t, c.Segment)
	got, err := e.editSegment(t, c, age60)
	require.NoError(t, err)
	assert.Equal(t, 1, conditions(t, got))
	assert.JSONEq(t, `[]`, string(got.Unmapped))
	assert.NotEmpty(t, got.SegmentDescription)
}

// Review Focus 1: katalog disi alan, SQL parcasi ve asiri uzun in listesi reddedilir.
func TestEditSegment_RejectsInvalidAndKeepsCampaign(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	eleven := `"Ankara","Ankara","Ankara","Ankara","Ankara","Ankara","Ankara","Ankara","Ankara","Ankara","Ankara"`
	for _, raw := range []string{
		`{"conditions":[{"kind":"attribute","field":"1=1; DROP TABLE users","op":"eq","value":"x"}]}`,
		`{"conditions":[{"kind":"attribute","field":"city","op":"eq","value":"x' OR '1'='1"}]}`,
		`{"conditions":[{"kind":"attribute","field":"city","op":"in","value":[` + eleven + `]}]}`,
		`{"conditions":[]}`,
		`not json`,
	} {
		_, err := e.editSegment(t, c, raw)
		var ri *service.RuleInvalidError
		require.ErrorAs(t, err, &ri, raw)
		assert.NotEmpty(t, ri.Errors, raw)
	}
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, c.Version, got.Version, "nothing changes")
}

func TestEditSegment_KeepsUnmapped(t *testing.T) {
	e := newEnv(t, nil)
	c := e.setState(t, e.ready(t, "ayse"), func(c *domain.Campaign) {
		c.Unmapped = json.RawMessage(`[{"phrase":"VIP","reason":"r","suggestion":null}]`)
	})
	got, err := e.editSegment(t, c, age60)
	require.NoError(t, err)
	assert.Equal(t, 1, unmappedLen(t, got), "saving a rule does not dismiss phrases (D5)")
}

// Review Focus 3: kural degisince icerik eski sayilir.
func TestEditSegment_MarksContentStale(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	got, err := e.editSegment(t, c, age60)
	require.NoError(t, err)
	assert.True(t, got.ContentStale)
}

// Review Focus 2: onaylanmis kampanyanin kurali yazilamaz.
func TestEditSegment_NotEditableAfterApprove(t *testing.T) {
	e := newEnv(t, nil)
	c := e.approved(t, "ayse")
	_, err := e.editSegment(t, c, age60)
	assert.ErrorIs(t, err, service.ErrInvalidState)
}

func TestEditSegment_PendingReturnsToDraft(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submitted(t, "ayse")
	got, err := e.editSegment(t, c, age60)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDraft, got.Status)
}

func TestEditSegment_OthersForbidden(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	_, err := e.svc.EditSegment(context.Background(), e.users["can"], c.ID, c.Version, json.RawMessage(age60))
	assert.ErrorIs(t, err, service.ErrForbidden)
}

func TestDismissUnmapped_RemovesAndRecordsPhrase(t *testing.T) {
	e := newEnv(t, nil)
	c := e.setState(t, e.ready(t, "ayse"), func(c *domain.Campaign) {
		c.Unmapped = json.RawMessage(`[{"phrase":"VIP","reason":"r","suggestion":null},{"phrase":"yeni","reason":"r","suggestion":null}]`)
	})
	got, err := e.svc.DismissUnmapped(context.Background(), e.users["ayse"], c.ID, 0, c.Version)
	require.NoError(t, err)
	assert.Equal(t, 1, unmappedLen(t, got))
	assert.True(t, strings.Contains(string(got.Unmapped), "yeni"))
	evs, err := e.store.Events(context.Background(), c.ID)
	require.NoError(t, err)
	last := evs[len(evs)-1]
	assert.Equal(t, domain.EventUnmappedDismissed, last.Type)
	assert.JSONEq(t, `{"phrase":"VIP"}`, string(last.Payload))
}

func TestDismissUnmapped_BadIndex(t *testing.T) {
	e := newEnv(t, nil)
	c := e.setState(t, e.ready(t, "ayse"), func(c *domain.Campaign) {
		c.Unmapped = json.RawMessage(`[{"phrase":"VIP","reason":"r","suggestion":null}]`)
	})
	for _, i := range []int{-1, 1} {
		_, err := e.svc.DismissUnmapped(context.Background(), e.users["ayse"], c.ID, i, c.Version)
		var ve *service.ValidationError
		assert.ErrorAs(t, err, &ve, "%d", i)
	}
}

// Plan 17: ayni kurali tekrar kaydetmek surum artirmaz, icerigi eskitmez, olay yazmaz.
func TestEditSegment_SameRuleIsNoOp(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	got, err := e.editSegment(t, c, age60)
	require.NoError(t, err)
	again, err := e.svc.EditSegment(context.Background(), e.users["ayse"], got.ID, got.Version, json.RawMessage(age60))
	require.NoError(t, err)
	assert.Equal(t, got.Version, again.Version)
	n := len(eventTypes(t, e, c.ID))
	assert.Equal(t, domain.EventSegmentEdited, eventTypes(t, e, c.ID)[n-1])
	assert.Equal(t, n, len(eventTypes(t, e, again.ID)))
}
