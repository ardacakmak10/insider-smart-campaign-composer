package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

func TestIsInvalidRecipient(t *testing.T) {
	assert.True(t, domain.IsInvalidRecipient("sms", "+905001234567"))
	assert.False(t, domain.IsInvalidRecipient("sms", "+905321234567"))
	assert.True(t, domain.IsInvalidRecipient("email", "musteri00001@invalid.example"))
	assert.True(t, domain.IsInvalidRecipient("email", "Musteri00001@INVALID.example"))
	assert.False(t, domain.IsInvalidRecipient("email", "musteri00001@example.com"))
	assert.False(t, domain.IsInvalidRecipient("email", "x@notinvalid.example"))
	assert.False(t, domain.IsInvalidRecipient("push", "+905001234567"), "bilinmeyen kanal gecersiz sayilmaz")
}

func TestCities_IstanbulWeightedAndKnown(t *testing.T) {
	cities := domain.KnownCities()
	assert.Equal(t, "\u0130stanbul", cities[0])
	w := domain.CityWeights()
	assert.Len(t, w, len(cities))
	total := 0
	for _, c := range cities {
		assert.Positive(t, w[c], c)
		total += w[c]
	}
	assert.Equal(t, 100, total)
	assert.GreaterOrEqual(t, w["\u0130stanbul"], 35)
}
