package repository_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// D27: zaman her zaman parametre olarak gelir; repository SQL'inde now() olmaz.
func TestRepositorySQL_DoesNotUseNow(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	nowCall := regexp.MustCompile(`(?i)\bnow\s*\(\s*\)`)
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		checked++
		assert.False(t, nowCall.Match(b), "%s icinde now() var; zamani parametre olarak gecin", f)
	}
	assert.Positive(t, checked)
}
