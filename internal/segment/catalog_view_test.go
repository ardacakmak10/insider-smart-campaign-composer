package segment_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// Arayuzdeki kural editoru katalogu buradan alir; ayri bir kopya tutulmaz (D72).
func TestCatalog_MatchesCatalogFunctions(t *testing.T) {
	c := segment.Catalog()
	names := make([]string, len(c.Fields))
	for i, f := range c.Fields {
		names[i] = f.Name
		assert.Equal(t, segment.Ops(f.Name), f.Ops, f.Name)
	}
	assert.Equal(t, segment.Fields(), names)

	city := c.Fields[0]
	assert.Equal(t, "string", city.Kind)
	assert.Equal(t, domain.KnownCities(), city.Values)

	var age segment.FieldView
	for _, f := range c.Fields {
		if f.Name == segment.FieldAge {
			age = f
		}
	}
	require.Equal(t, "int", age.Kind)
	assert.Equal(t, 13, age.Min)
	assert.Equal(t, 120, age.Max)

	assert.Equal(t, segment.Events(), c.Events)
	assert.Equal(t, []string{segment.ModeDid, segment.ModeDidNot}, c.Modes)
	assert.Equal(t, [2]int{1, 365}, c.WithinDays)
	assert.Equal(t, [2]int{1, 1000}, c.MinCount)
	assert.Equal(t, segment.MaxConditions, c.MaxConditions)
	assert.Equal(t, segment.MaxInValues, c.MaxInValues)
}
