package domain_test

import (
	"os"
	"regexp"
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

// The language CHECK list of campaign_contents matches the domain list.
func TestLanguages_MatchMigrationCheck(t *testing.T) {
	assert.Equal(t, domain.Languages(), schemaCheckList(t, "campaign_contents_language_check"))
}

// schemaCheckList, migration'larin kurdugu semanin golden dokumunden (plan 20)
// adi verilen CHECK kisitinin IN listesini sirasiyla doner.
func schemaCheckList(t *testing.T, constraint string) []string {
	t.Helper()
	b, err := os.ReadFile("../platform/db/testdata/schema.golden")
	require.NoError(t, err)
	line := regexp.MustCompile(`(?m)^constraint \S+ ` + constraint + ` CHECK .*$`).Find(b)
	require.NotNil(t, line, constraint)
	var out []string
	for _, m := range regexp.MustCompile(`'([^']*)'::text`).FindAllSubmatch(line, -1) {
		out = append(out, string(m[1]))
	}
	return out
}

// The latest CHECK lists (0005 adds paused, D65; 0008 adds edit events, D72) match the domain lists.
func TestStatusesAndEvents_MatchMigrationCheck(t *testing.T) {
	assert.Equal(t, domain.Statuses(), schemaCheckList(t, "campaigns_status_check"))
	assert.Equal(t, domain.EventTypes(), schemaCheckList(t, "campaign_events_type_check"))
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
