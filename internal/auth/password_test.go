package auth_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
)

func TestPassword_RoundTrip(t *testing.T) {
	h, err := auth.HashPassword("demo1234")
	require.NoError(t, err)
	assert.NotEqual(t, "demo1234", h)
	assert.True(t, auth.CheckPassword(h, "demo1234"))
	assert.False(t, auth.CheckPassword(h, "demo12345"))
	assert.False(t, auth.CheckPassword("bozuk-hash", "demo1234"))
}

func TestPassword_SameInputGivesDifferentHashes(t *testing.T) {
	// bcrypt her hash'e ayri tuz koyar.
	a, err := auth.HashPassword("demo1234")
	require.NoError(t, err)
	b, err := auth.HashPassword("demo1234")
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
}

func TestDummyCheck_DoesNotPanic(t *testing.T) {
	assert.NotPanics(t, func() { auth.DummyCheck("herhangi") })
}
