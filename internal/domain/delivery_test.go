package domain_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

func TestDeliveryStatuses_MatchMigrationCheck(t *testing.T) {
	b, err := os.ReadFile("../../migrations/0004_deliveries.up.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(b)), " ")
	sql = strings.ReplaceAll(sql, "( ", "(")
	assert.Equal(t, domain.DeliveryStatuses(), checkList(t, sql, "status"))
}
