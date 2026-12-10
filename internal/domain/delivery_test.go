package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

func TestDeliveryStatuses_MatchMigrationCheck(t *testing.T) {
	// Durum listesi en son 0009'da (D76) degisti.
	assert.Equal(t, domain.DeliveryStatuses(), schemaCheckList(t, "deliveries_status_check"))
}
