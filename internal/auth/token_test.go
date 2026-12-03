package auth_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
)

func TestSessionToken_IsRandomAndHashed(t *testing.T) {
	raw1, h1, err := auth.NewSessionToken()
	require.NoError(t, err)
	raw2, _, err := auth.NewSessionToken()
	require.NoError(t, err)

	assert.Len(t, raw1, 43, "32 bayt base64url (dolgusuz)")
	assert.NotEqual(t, raw1, raw2)
	assert.Len(t, h1, 32, "sha256")
	assert.Equal(t, h1, auth.HashToken(raw1))
	assert.NotEqual(t, auth.HashToken(raw1), auth.HashToken(raw2))
}
