package service_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// submittedWith is a submitted campaign of ayse (segment ageAll) with the given content.
func (e *env) submittedWith(t *testing.T, channels []string, mod func(*domain.Campaign)) domain.Campaign {
	t.Helper()
	c := e.create(t, "ayse", channels...)
	aud := map[string]int{}
	for _, ch := range channels {
		aud[ch] = 10
	}
	c = e.setState(t, c, func(c *domain.Campaign) {
		withSegment(ageAll, aud)(c)
		mod(c)
	})
	c, err := e.svc.Submit(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	return c
}

func (e *env) setFirstName(t *testing.T, customerID int64, name string) {
	t.Helper()
	err := e.gdb.Exec(`UPDATE customers SET first_name = $2 WHERE id = $1`, customerID, name).Error
	require.NoError(t, err)
}

// Review Focus 1: approve-time render is content.Render, not a second copy of it.
func TestApprove_RendersLikeContentRender(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	body := "Merhaba {{first_name}}, {{city}} icin"
	c := e.submittedWith(t, []string{"sms"}, func(c *domain.Campaign) { c.EnsureContent("tr").SMSBody = s(body) })

	var ids []int64
	rows, err := e.gdb.WithContext(ctx).Raw(`SELECT id FROM customers WHERE sms_consent ORDER BY id LIMIT 3`).Rows()
	require.NoError(t, err)
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	require.Len(t, ids, 3)
	e.setFirstName(t, ids[0], "  ")
	e.setFirstName(t, ids[1], "{{city}}")
	e.setFirstName(t, ids[2], "\u015eule")

	_, err = e.svc.Approve(ctx, e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)

	rs, err := e.gdb.WithContext(ctx).Raw(`SELECT c.first_name, c.city, d.rendered_body, d.recipient, c.phone
		FROM deliveries d JOIN customers c ON c.id = d.customer_id WHERE d.campaign_id = $1`, c.ID).Rows()
	require.NoError(t, err)
	defer rs.Close()
	n := 0
	seen := map[string]string{}
	for rs.Next() {
		var first, city, rendered, to, phone string
		require.NoError(t, rs.Scan(&first, &city, &rendered, &to, &phone))
		assert.Equal(t, content.Render(body, content.Values{FirstName: first, City: city}), rendered)
		assert.Equal(t, phone, to)
		seen[first] = rendered
		n++
	}
	require.NoError(t, rs.Err())
	assert.Positive(t, n)
	assert.Contains(t, seen["  "], content.Fallback("tr", content.PlaceholderFirstName))
	assert.True(t, strings.HasPrefix(seen["{{city}}"], "Merhaba {{city}},"), "a value is never substituted again: %q", seen["{{city}}"])
	assert.True(t, strings.HasPrefix(seen["\u015eule"], "Merhaba \u015eule,"))
}

// Deferred minor 4 of plan 05: the real longest name is checked at approve time.
func TestApprove_RenderedTooLongIsRejected(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	c := e.submittedWith(t, []string{"sms"}, func(c *domain.Campaign) { c.EnsureContent("tr").SMSBody = s("Merhaba {{first_name}}") })
	var id int64
	require.NoError(t, e.gdb.WithContext(ctx).Raw(`SELECT id FROM customers WHERE sms_consent ORDER BY id LIMIT 1`).Row().Scan(&id))
	e.setFirstName(t, id, strings.Repeat("\u00c7", 160))

	_, err := e.svc.Approve(ctx, e.users["ayse"], c.ID, c.Version)
	var le *service.RenderLimitError
	require.ErrorAs(t, err, &le)
	assert.Equal(t, "tr."+content.FieldSMSBody, le.Field)
	assert.Equal(t, content.MaxSMS, le.Limit)
	assert.Equal(t, 168, le.Length, "counted in runes")

	got, err := e.svc.Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)
	var n int
	require.NoError(t, e.gdb.WithContext(ctx).Raw(`SELECT count(*) FROM deliveries`).Row().Scan(&n))
	assert.Zero(t, n)
}

func TestApprove_EmailSubjectAndBodyRendered(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	c := e.submittedWith(t, []string{"sms", "email"}, func(c *domain.Campaign) {
		c.EnsureContent("tr").SMSBody = s("Merhaba {{first_name}}")
		c.EnsureContent("tr").EmailSubject = s("{{first_name}} icin firsat")
		c.EnsureContent("tr").EmailBody = s("Merhaba {{first_name}},\n{{city}} magazamizda")
	})
	_, err := e.svc.Approve(ctx, e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)

	var first, city, subject, body, to, email string
	require.NoError(t, e.gdb.WithContext(ctx).Raw(`SELECT c.first_name, c.city, d.rendered_subject, d.rendered_body, d.recipient, c.email
		FROM deliveries d JOIN customers c ON c.id = d.customer_id
		WHERE d.campaign_id = $1 AND d.channel = 'email' ORDER BY d.customer_id LIMIT 1`, c.ID).Row().
		Scan(&first, &city, &subject, &body, &to, &email))
	v := content.Values{FirstName: first, City: city}
	assert.Equal(t, content.Render("{{first_name}} icin firsat", v), subject)
	assert.Equal(t, content.Render("Merhaba {{first_name}},\n{{city}} magazamizda", v), body)
	assert.Equal(t, email, to)
}

func TestApprove_EmptyChannelIsAudienceEmpty(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	c := e.submittedWith(t, []string{"sms", "email"}, func(c *domain.Campaign) {
		ct := c.EnsureContent("tr")
		ct.SMSBody, ct.EmailSubject, ct.EmailBody = s("Merhaba"), s("Konu"), s("Govde")
	})
	err := e.gdb.WithContext(ctx).Exec(`UPDATE customers SET email_consent = false`).Error
	require.NoError(t, err)

	_, err = e.svc.Approve(ctx, e.users["ayse"], c.ID, c.Version)
	var ae *service.AudienceEmptyError
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, domain.ChannelEmail, ae.Channel)
}

// approvedPayload onay olayinin payload'udur.
func (e *env) approvedPayload(t *testing.T, id int64) map[string]any {
	t.Helper()
	evs, err := e.store.Events(context.Background(), id)
	require.NoError(t, err)
	for _, ev := range evs {
		if ev.Type == domain.EventApproved {
			var p map[string]any
			require.NoError(t, json.Unmarshal(ev.Payload, &p))
			return p
		}
	}
	t.Fatal("onay olayi yok")
	return nil
}

// D74: onay olayi SMS'in en kotu durumdaki parca sayisini ve render edilen metinlerden
// kesin toplam SMS'i tasir. 80 Turkce karakter UCS-2'de 2 parcadir.
func TestApprove_EventCarriesSMSParts(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submittedWith(t, []string{"sms"}, func(c *domain.Campaign) {
		c.EnsureContent("tr").SMSBody = s(strings.Repeat("\u015f", 80))
	})
	_, err := e.svc.Approve(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)

	p := e.approvedPayload(t, c.ID)
	sms, ok := p["sms"].(map[string]any)
	require.True(t, ok, "payload: %v", p)
	byLang := sms["parts_by_language"].(map[string]any)
	assert.Equal(t, float64(2), byLang["tr"])
	// Plan 17: toplam, render edilen gercek metinlerin parca sayisidir (kesin); her
	// SMS satiri 2 parca.
	var rows int
	require.NoError(t, e.gdb.Raw(
		`SELECT count(*) FROM deliveries WHERE campaign_id = $1 AND channel = 'sms'`, c.ID).Row().Scan(&rows))
	assert.Equal(t, float64(2*rows), sms["total"])
	assert.NotContains(t, sms, "total_max")
}

func TestApprove_EmailOnlyHasNoSMSParts(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submittedWith(t, []string{"email"}, func(c *domain.Campaign) {
		ct := c.EnsureContent("tr")
		ct.EmailSubject = s("Konu")
		ct.EmailBody = s("Govde")
	})
	_, err := e.svc.Approve(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	_, ok := e.approvedPayload(t, c.ID)["sms"]
	assert.False(t, ok)
}
