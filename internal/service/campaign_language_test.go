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

// Dile gore icerik (D66).

func contentLangs(c domain.Campaign) []string {
	var out []string
	for _, ct := range c.Contents {
		out = append(out, ct.Language)
	}
	return out
}

func TestGenerateContent_TwoLanguages(t *testing.T) {
	e := newEnv(t, fake.New(fake.Valid))
	c := e.withSegmentCampaign(t, "b", "sms", "email")
	c = e.setState(t, c, withLanguages("tr", "en"))
	evs, err := runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	assert.True(t, evs[len(evs)-1].Valid)

	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"tr", "en"}, contentLangs(got.Campaign))
	assert.Nil(t, got.ContentErrors)
	assert.True(t, strings.HasPrefix(*got.ContentFor("tr").SMSBody, "Merhaba"))
	assert.True(t, strings.HasPrefix(*got.ContentFor("en").SMSBody, "Hi"))
	assert.NotEmpty(t, evs.lastText("tr.email_body"))
	assert.Equal(t, *got.ContentFor("en").EmailBody, evs.lastText("en.email_body"))
}

func TestGenerateContent_EnglishOnlyAudience(t *testing.T) {
	e := newEnv(t, fake.New(fake.Valid))
	c := e.withSegmentCampaign(t, "b", "sms")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withLanguages("en")(c)
		c.EnsureContent("tr").SMSBody = s("eski turkce metin")
	})
	// Generate kitleyi yeniden sayar: kitle gercekten yalnizca Ingilizce olmali.
	_, err := e.pool.Exec(context.Background(), `UPDATE customers SET sms_consent = false WHERE language = 'tr'`)
	require.NoError(t, err)
	_, err = runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"en"}, contentLangs(got.Campaign), "rows of languages no longer needed are dropped")
	assert.True(t, strings.HasPrefix(*got.ContentFor("en").SMSBody, "Hi"))
}

func TestGenerateContent_OverLimitInEnglishIsReported(t *testing.T) {
	e := newEnv(t, fake.New(fake.OverLimit))
	c := e.withSegmentCampaign(t, "b", "sms")
	c = e.setState(t, c, withLanguages("tr", "en"))
	evs, err := runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	done := evs[len(evs)-1]
	assert.False(t, done.Valid)
	var fields []string
	for _, fe := range done.Errors {
		fields = append(fields, fe.Field)
	}
	assert.Contains(t, fields, "en.sms_body")
	assert.Contains(t, fields, "tr.sms_body")
}

func TestEdit_UnknownLanguage422(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse") // eski kampanya: yalnizca tr
	_, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Contents: []service.ContentEdit{{Language: "en", SMSBody: s("Hi")}}})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "contents")

	c = e.setState(t, c, withLanguages("tr", "en"))
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Contents: []service.ContentEdit{{Language: "en", SMSBody: s("Hi {{first_name}}")}}})
	require.NoError(t, err)
	assert.Equal(t, "Hi {{first_name}}", *got.ContentFor("en").SMSBody)
	assert.Equal(t, "Merhaba {{first_name}}", *got.ContentFor("tr").SMSBody, "the other language is kept")
}

func TestAudienceRefresh_NewLanguageMarksStale(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, withLanguages("tr"))
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Channels: []string{"sms", "email"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"tr", "en"}, got.Audience.Languages, "the seed has English speakers")
	assert.True(t, got.ContentStale, "a new language makes the content stale")

	_, err = e.svc.ConfirmContent(context.Background(), e.users["ayse"], got.ID, got.Version)
	assert.ErrorIs(t, err, service.ErrInvalidState, "English text is missing: only Generate helps")
}

func TestConfirmContent_LanguageDroppedIsOK(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withLanguages("tr")(c)
		c.EnsureContent("en").SMSBody = s("Hi")
		c.ContentStale = true
	})
	got, err := e.svc.ConfirmContent(context.Background(), e.users["ayse"], c.ID, c.Version)
	require.NoError(t, err)
	assert.False(t, got.ContentStale)
}

// Review fix: Generate recounts the audience, so a language that appeared since the
// last count (seen only by a blocked submit) is written and saved, not looped on.
func TestGenerateContent_UsesRecountedLanguages(t *testing.T) {
	e := newEnv(t, fake.New(fake.Valid))
	c := e.withSegmentCampaign(t, "b", "sms")
	c = e.setState(t, c, withLanguages("tr"))
	_, err := runJob(t, e, context.Background(), c, nil)
	require.NoError(t, err)
	got, err := e.svc.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"tr", "en"}, got.Audience.Languages, "the seed has English speakers")
	assert.Equal(t, []string{"tr", "en"}, contentLangs(got.Campaign))

	_, err = e.svc.Submit(context.Background(), e.users["ayse"], got.ID, got.Version)
	assert.NoError(t, err)
}

// Review fix: a dropped language leaves every needed text in place; the content stays
// fresh (the UI has no confirm button, so stale would force a regeneration).
func TestAudienceRefresh_DroppedLanguageKeepsContentFresh(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, func(c *domain.Campaign) {
		withLanguages("tr", "en")(c)
		c.EnsureContent("en").SMSBody = s("Hi {{first_name}}")
	})
	_, err := e.pool.Exec(context.Background(), `UPDATE customers SET sms_consent = false, email_consent = false WHERE language = 'en'`)
	require.NoError(t, err)
	got, err := e.svc.Edit(context.Background(), e.users["ayse"], c.ID, service.EditInput{Version: c.Version,
		Channels: []string{"sms", "email"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"tr"}, got.Audience.Languages)
	assert.False(t, got.ContentStale, "only a dropped language: the remaining text is still valid")
}

func TestSubmit_MissingLanguageBlocks(t *testing.T) {
	e := newEnv(t, nil)
	c := e.ready(t, "ayse")
	c = e.setState(t, c, withLanguages("tr", "en"))
	_, err := e.svc.Submit(context.Background(), e.users["ayse"], c.ID, c.Version)
	var blocked *service.SubmitBlockedError
	require.ErrorAs(t, err, &blocked)
	assert.Equal(t, service.BlockMissing, blocked.Reasons["content"])
}

// deliveriesByLanguage returns the rendered SMS bodies of an approved campaign keyed by customer language and name.
func deliveriesByLanguage(t *testing.T, e *env, id int64) map[string][]string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT c.language, c.first_name, d.rendered_body
		FROM deliveries d JOIN customers c ON c.id = d.customer_id WHERE d.campaign_id = $1 ORDER BY c.id`, id)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var lang, first, body string
		require.NoError(t, rows.Scan(&lang, &first, &body))
		out[lang] = append(out[lang], body)
		if strings.TrimSpace(first) == "" {
			out[lang+"-noname"] = append(out[lang+"-noname"], body)
		}
	}
	require.NoError(t, rows.Err())
	return out
}

func blankFirstName(t *testing.T, e *env, lang string) {
	t.Helper()
	_, err := e.pool.Exec(context.Background(), `UPDATE customers SET first_name = '' WHERE id =
		(SELECT id FROM customers WHERE language = $1 AND sms_consent ORDER BY id LIMIT 1)`, lang)
	require.NoError(t, err)
}

func TestApprove_RendersByRecipientLanguage(t *testing.T) {
	e := newEnv(t, nil)
	blankFirstName(t, e, "en")
	blankFirstName(t, e, "tr")
	c := e.submittedWith(t, []string{"sms"}, func(c *domain.Campaign) {
		withLanguages("tr", "en")(c)
		c.EnsureContent("tr").SMSBody = s("Merhaba {{first_name}}")
		c.EnsureContent("en").SMSBody = s("Hi {{first_name}}")
	})
	_, err := e.svc.Approve(context.Background(), e.users["mehmet"], c.ID, c.Version)
	require.NoError(t, err)

	got := deliveriesByLanguage(t, e, c.ID)
	require.NotEmpty(t, got["en"])
	require.NotEmpty(t, got["tr"])
	for _, b := range got["en"] {
		assert.True(t, strings.HasPrefix(b, "Hi "), b)
	}
	for _, b := range got["tr"] {
		assert.True(t, strings.HasPrefix(b, "Merhaba "), b)
	}
	allEqual(t, "Hi Valued Customer", got["en-noname"])
	allEqual(t, "Merhaba De\u011ferli M\u00fc\u015fterimiz", got["tr-noname"])
}

// Review Focus 2: an old campaign (only tr) still sends to English speakers, in Turkish, never empty.
func TestApprove_RecipientLanguageWithoutContentFallsBack(t *testing.T) {
	e := newEnv(t, nil)
	blankFirstName(t, e, "en")
	c := e.submittedWith(t, []string{"sms"}, func(c *domain.Campaign) { c.EnsureContent("tr").SMSBody = s("Merhaba {{first_name}}") })
	assert.Empty(t, c.Audience.Languages, "an old campaign keeps no languages through the submit recount")
	_, err := e.svc.Approve(context.Background(), e.users["mehmet"], c.ID, c.Version)
	require.NoError(t, err)

	got := deliveriesByLanguage(t, e, c.ID)
	require.NotEmpty(t, got["en"])
	for _, b := range got["en"] {
		assert.True(t, strings.HasPrefix(b, "Merhaba "), b)
	}
	allEqual(t, "Merhaba De\u011ferli M\u00fc\u015fterimiz", got["en-noname"]) // the fallback follows the text's language
}

// allEqual checks that got is not empty and every element is want.
func allEqual(t *testing.T, want string, got []string) {
	t.Helper()
	require.NotEmpty(t, got)
	for _, g := range got {
		assert.Equal(t, want, g)
	}
}
