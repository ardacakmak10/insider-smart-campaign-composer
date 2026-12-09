package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// A/B varyantlari (D67).

func tr(b bool) *bool { return &b }

func withAB(c *domain.Campaign) {
	c.ABTest = true
	c.EnsureContentAt("tr", domain.VariantB).SMSBody = s("Son sans {{first_name}}")
}

func TestEdit_ABToggleOffDropsB(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withLanguages("tr")(c)
		withAB(c)
		c.ContentErrors = []byte(`[{"field":"tr.B.sms_body","code":"too_long","message":"m"}]`)
	})
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, ABTest: tr(false)})
	require.NoError(t, err)
	assert.False(t, got.ABTest)
	assert.Nil(t, got.ContentAt("tr", domain.VariantB))
	assert.NotNil(t, got.ContentFor("tr"))
	assert.NotContains(t, string(got.ContentErrors), "tr.B")

	got, err = e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: got.Version, ABTest: tr(true)})
	require.NoError(t, err)
	assert.True(t, got.ABTest)
	assert.False(t, got.ContentStale, "turning A/B on does not make the content stale")
}

func TestEdit_RejectsUnknownVariant(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) { withLanguages("tr")(c); c.ABTest = true })
	_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Contents: []service.ContentEdit{{Language: "tr", Variant: "C", SMSBody: s("x")}}})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "contents")
}

func TestEdit_RejectsBWhenABOff(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, withLanguages("tr"))
	_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Contents: []service.ContentEdit{{Language: "tr", Variant: "B", SMSBody: s("x")}}})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "contents")

	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version, ABTest: tr(true),
		Contents: []service.ContentEdit{{Language: "tr", Variant: "B", SMSBody: s("B {{first_name}}")}}})
	require.NoError(t, err, "turning A/B on in the same request allows B")
	assert.Equal(t, "B {{first_name}}", *got.ContentAt("tr", "B").SMSBody)
}

func TestEdit_EditsBRow(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) { withLanguages("tr")(c); withAB(c) })
	long := strings.Repeat("a", 161)
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Contents: []service.ContentEdit{{Language: "tr", Variant: "B", SMSBody: &long}}})
	require.NoError(t, err)
	assert.Equal(t, long, *got.ContentAt("tr", "B").SMSBody)
	assert.Equal(t, "Merhaba {{first_name}}", *got.ContentFor("tr").SMSBody, "A is kept")
	assert.Contains(t, string(got.ContentErrors), `"tr.B.sms_body"`)
}

func TestSubmit_ABRequiresB(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) { withLanguages("tr")(c); c.ABTest = true })
	_, err := e.svc.Submit(context.Background(), e.users["ayse"], c.ID, c.Version)
	var blocked *service.SubmitBlockedError
	require.ErrorAs(t, err, &blocked)
	assert.Equal(t, service.BlockMissing, blocked.Reasons["content"])
}

func TestGenerateContent_ABWritesBothVariants(t *testing.T) {
	e := newEnv(t, fake.New(fake.Valid))
	c := e.withSegmentCampaign(t, "b", "sms")
	c = e.setState(t, c, func(c *domain.Campaign) { withLanguages("tr", "en")(c); c.ABTest = true })
	evs, err := runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	assert.True(t, evs[len(evs)-1].Valid)

	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Len(t, got.Contents, 4)
	b := got.ContentAt("tr", domain.VariantB)
	require.NotNil(t, b)
	assert.True(t, strings.HasPrefix(*b.SMSBody, "Son "), *b.SMSBody)
	assert.True(t, strings.HasPrefix(*got.ContentAt("en", domain.VariantB).SMSBody, "Last "))
	assert.Equal(t, *b.SMSBody, evs.lastText("tr.B.sms_body"))
	assert.Equal(t, *got.ContentFor("en").SMSBody, evs.lastText("en.sms_body"))
}

type variantRow struct {
	customer                     int64
	channel, variant, lang, body string
}

func variantRows(t *testing.T, e *env, id int64) []variantRow {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT d.customer_id, d.channel, d.variant, c.language, d.rendered_body
		FROM deliveries d JOIN customers c ON c.id = d.customer_id WHERE d.campaign_id = $1 ORDER BY d.customer_id`, id)
	require.NoError(t, err)
	defer rows.Close()
	var out []variantRow
	for rows.Next() {
		var r variantRow
		require.NoError(t, rows.Scan(&r.customer, &r.channel, &r.variant, &r.lang, &r.body))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

// Review Focus 1: the same customer gets the same variant on both channels; both variants are used.
func TestApprove_ABSplitStablePerCustomer(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submittedWith(t, []string{"sms", "email"}, func(c *domain.Campaign) {
		withLanguages("tr", "en")(c)
		c.ABTest = true
		for _, lang := range []string{"tr", "en"} {
			for _, v := range []string{"A", "B"} {
				row := c.EnsureContentAt(lang, v)
				row.SMSBody, row.EmailSubject, row.EmailBody = s(lang+v+" sms"), s(lang+v+" konu"), s(lang+v+" govde")
			}
		}
	})
	_, err := e.svc.Approve(context.Background(), e.users["mehmet"], c.ID, c.Version)
	require.NoError(t, err)

	byCustomer := map[int64]string{}
	seen := map[string]int{}
	for _, r := range variantRows(t, e, c.ID) {
		if v, ok := byCustomer[r.customer]; ok {
			assert.Equal(t, v, r.variant, "customer %d", r.customer)
		}
		byCustomer[r.customer] = r.variant
		seen[r.variant]++
		if r.channel == "sms" {
			assert.Equal(t, r.lang+r.variant+" sms", r.body)
		}
	}
	assert.Positive(t, seen["A"])
	assert.Positive(t, seen["B"])
	for id, v := range byCustomer {
		assert.Equal(t, v, service.VariantFor(c.ID, id), "the split is a pure function of campaign and customer")
	}
}

func TestApprove_ABOffAllA(t *testing.T) {
	e := newEnv(t, nil)
	c := e.submittedWith(t, []string{"sms"}, func(c *domain.Campaign) {
		withLanguages("tr", "en")(c)
		c.EnsureContent("tr").SMSBody = s("Merhaba")
		c.EnsureContent("en").SMSBody = s("Hi")
		c.EnsureContentAt("tr", domain.VariantB).SMSBody = s("kalinti B")
	})
	_, err := e.svc.Approve(context.Background(), e.users["mehmet"], c.ID, c.Version)
	require.NoError(t, err)
	for _, r := range variantRows(t, e, c.ID) {
		assert.Equal(t, "A", r.variant)
		assert.NotEqual(t, "kalinti B", r.body)
	}
}

func TestRepairPath(t *testing.T) {
	tr, two := []string{"tr"}, []string{"tr", "en"}
	assert.Equal(t, "sms_body", service.RepairPath("tr.sms_body", tr, false))
	assert.Equal(t, "en.sms_body", service.RepairPath("en.sms_body", two, false))
	assert.Equal(t, "A.sms_body", service.RepairPath("tr.sms_body", tr, true))
	assert.Equal(t, "B.sms_body", service.RepairPath("tr.B.sms_body", tr, true))
	assert.Equal(t, "en.B.sms_body", service.RepairPath("en.B.sms_body", two, true))
	assert.Equal(t, "tr.A.sms_body", service.RepairPath("tr.sms_body", two, true))
	assert.Equal(t, "en.B", service.RepairPath("en.B", two, true), "a variant that is not an object")
	assert.Equal(t, "", service.RepairPath("", tr, true))
}
