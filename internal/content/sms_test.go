package content

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// smsCase web/src/content/sms_cases.json'un bir satiridir. Ayni dosyayi
// web/src/content/sms.test.ts de okur; iki uygulama ayrisirsa ikisi de duser (D74).
type smsCase struct {
	Name      string `json:"name"`
	Text      string `json:"text"`
	FirstName int    `json:"first_name"`
	City      int    `json:"city"`
	Encoding  string `json:"encoding"`
	Units     int    `json:"units"`
	Parts     int    `json:"parts"`
}

func TestSMSParts_Vectors(t *testing.T) {
	b, err := os.ReadFile("../../web/src/content/sms_cases.json")
	require.NoError(t, err)
	var cases []smsCase
	require.NoError(t, json.Unmarshal(b, &cases))
	require.GreaterOrEqual(t, len(cases), 10)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := SMSParts(c.Text, Lengths{FirstName: c.FirstName, City: c.City})
			assert.Equal(t, SMSInfo{Encoding: c.Encoding, Units: c.Units, Parts: c.Parts}, got)
		})
	}
}
