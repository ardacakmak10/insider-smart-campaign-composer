package domain_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

func str(s string) *string { return &s }

func TestCampaign_HasContent(t *testing.T) {
	assert.False(t, domain.Campaign{Channels: []string{"sms"}}.HasContent())
	with := func(chans []string, ct domain.Content) domain.Campaign {
		ct.Language, ct.Variant = "tr", "A"
		return domain.Campaign{Channels: chans, Contents: []domain.Content{ct}}
	}
	assert.False(t, with([]string{"sms"}, domain.Content{SMSBody: str("")}).HasContent(), "empty string is no content")
	assert.False(t, with([]string{"sms"}, domain.Content{EmailBody: str("x")}).HasContent(), "unselected channel does not count")
	assert.True(t, with([]string{"sms"}, domain.Content{SMSBody: str("x")}).HasContent())
	assert.True(t, with([]string{"sms", "email"}, domain.Content{EmailSubject: str("x")}).HasContent())
	en := domain.Campaign{Channels: []string{"sms"}, Contents: []domain.Content{{Language: "en", Variant: "A", SMSBody: str("x")}}}
	assert.True(t, en.HasContent(), "any language counts")
}

func TestCampaign_ContentFor(t *testing.T) {
	c := domain.Campaign{Contents: []domain.Content{
		{Language: "tr", Variant: "A", SMSBody: str("tr")},
		{Language: "en", Variant: "A", SMSBody: str("en")},
	}}
	require.NotNil(t, c.ContentFor("en"))
	assert.Equal(t, "en", *c.ContentFor("en").SMSBody)
	assert.Nil(t, domain.Campaign{}.ContentFor("tr"))

	added := c.EnsureContent("tr")
	assert.Same(t, &c.Contents[0], added, "existing row is returned")
	empty := domain.Campaign{}
	row := empty.EnsureContent("en")
	assert.Equal(t, domain.Content{Language: "en", Variant: "A"}, *row)
	assert.Len(t, empty.Contents, 1)
}

// The language and variant CHECK lists of campaign_contents match the domain lists.
func TestLanguages_MatchMigrationCheck(t *testing.T) {
	sql := readMigration(t, "0006_campaign_contents.up.sql")
	assert.Equal(t, domain.Languages(), checkList(t, sql, "language"))
}

// checkList returns the quoted values of the IN (...) list that follows column in the migration.
func checkList(t *testing.T, sql, column string) []string {
	t.Helper()
	m := regexp.MustCompile(`\s` + column + `\s+text NOT NULL[^\n]*CHECK \(` + column + ` IN \(([^)]*)\)\)`).FindStringSubmatch(sql)
	require.NotNil(t, m, column)
	var out []string
	for _, v := range strings.Split(m[1], ",") {
		out = append(out, strings.Trim(strings.TrimSpace(v), "'"))
	}
	return out
}

// addedCheckList returns the IN (...) list of an ADD CONSTRAINT ... CHECK on column.
func addedCheckList(t *testing.T, sql, column string) []string {
	t.Helper()
	m := regexp.MustCompile(`ADD CONSTRAINT \S+ CHECK \(` + column + ` IN \(([^)]*)\)\)`).FindStringSubmatch(sql)
	require.NotNil(t, m, column)
	var out []string
	for _, v := range strings.Split(m[1], ",") {
		out = append(out, strings.Trim(strings.TrimSpace(v), "'"))
	}
	return out
}

func readMigration(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../migrations/" + name)
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(b)), " ")
	return strings.ReplaceAll(sql, "( ", "(")
}

// The latest CHECK lists (0005 adds paused, D65) match the domain lists.
func TestStatusesAndEvents_MatchMigrationCheck(t *testing.T) {
	// Durum listesi en son 0005'te, olay listesi en son 0008'de (D72) degisti.
	assert.Equal(t, domain.Statuses(), addedCheckList(t, readMigration(t, "0005_pause.up.sql"), "status"))
	assert.Equal(t, domain.EventTypes(), addedCheckList(t, readMigration(t, "0008_segment_edit_events.up.sql"), "type"))
}

func TestRequiredLanguages(t *testing.T) {
	assert.Equal(t, []string{"tr"}, domain.RequiredLanguages(nil), "no audience")
	assert.Equal(t, []string{"tr"}, domain.RequiredLanguages(&domain.Audience{}), "old campaign without languages")
	assert.Equal(t, []string{"en"}, domain.RequiredLanguages(&domain.Audience{Languages: []string{"en"}}))
	assert.Equal(t, []string{"tr", "en"}, domain.RequiredLanguages(&domain.Audience{Languages: []string{"tr", "en"}}))
}

func TestSlots(t *testing.T) {
	assert.Equal(t, []string{"tr"}, domain.Slots([]string{"tr"}, false))
	assert.Equal(t, []string{"tr", "tr.B", "en", "en.B"}, domain.Slots([]string{"tr", "en"}, true))
	assert.Equal(t, "en", domain.Slot("en", domain.VariantA))
	assert.Equal(t, "en.B", domain.Slot("en", domain.VariantB))
	assert.Equal(t, []string{"A"}, domain.Campaign{}.Variants())
	assert.Equal(t, []string{"A", "B"}, domain.Campaign{ABTest: true}.Variants())
}

func TestCampaign_ContentAt(t *testing.T) {
	var c domain.Campaign
	c.EnsureContentAt("tr", domain.VariantB).SMSBody = str("b")
	assert.Nil(t, c.ContentFor("tr"))
	assert.Equal(t, "b", *c.ContentAt("tr", domain.VariantB).SMSBody)
	c.EnsureContent("tr").SMSBody = str("a")
	assert.Equal(t, "a", *c.ContentAt("tr", domain.VariantA).SMSBody)
}
