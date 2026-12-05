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
	sql := readMigration(t, "0005_pause.up.sql")
	assert.Equal(t, domain.Statuses(), addedCheckList(t, sql, "status"))
	assert.Equal(t, domain.EventTypes(), addedCheckList(t, sql, "type"))
}
