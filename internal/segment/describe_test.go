package segment_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// Turkce beklentiler testdata/describe_cases.json'dadir (kod dosyalari ASCII).
func TestDescribe_Cases(t *testing.T) {
	b, err := os.ReadFile("testdata/describe_cases.json")
	require.NoError(t, err)
	var cases []struct {
		Name     string          `json:"name"`
		Segment  json.RawMessage `json:"segment"`
		Channels []string        `json:"channels"`
		Want     string          `json:"want"`
	}
	require.NoError(t, json.Unmarshal(b, &cases))
	require.NotEmpty(t, cases)

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			v := requireValid(t, tc.Segment)
			assert.Equal(t, tc.Want, segment.Describe(v, tc.Channels))
		})
	}
}

func TestDescribe_EveryCatalogEntryHasTemplate(t *testing.T) {
	assert.Empty(t, segment.MissingTemplates(), "describe_tr.json'da eksik sablon")
}
