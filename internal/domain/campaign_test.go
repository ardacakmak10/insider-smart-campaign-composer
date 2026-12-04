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
	assert.False(t, domain.Campaign{Channels: []string{"sms"}, SMSBody: str("")}.HasContent(), "empty string is no content")
	assert.False(t, domain.Campaign{Channels: []string{"sms"}, EmailBody: str("x")}.HasContent(), "unselected channel does not count")
	assert.True(t, domain.Campaign{Channels: []string{"sms"}, SMSBody: str("x")}.HasContent())
	assert.True(t, domain.Campaign{Channels: []string{"sms", "email"}, EmailSubject: str("x")}.HasContent())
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

func TestStatusesAndEvents_MatchMigrationCheck(t *testing.T) {
	b, err := os.ReadFile("../../migrations/0003_campaigns.up.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(b)), " ")
	sql = strings.ReplaceAll(sql, "( ", "(")
	assert.Equal(t, domain.Statuses(), checkList(t, sql, "status"))
	assert.Equal(t, domain.EventTypes(), checkList(t, sql, "type"))
}
