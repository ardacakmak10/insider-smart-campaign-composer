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

// dbClock, veritabaninin kendi saatini okuyan SQL ifadeleri.
var dbClock = regexp.MustCompile(`(?i)\bnow\s*\(\s*\)|\bcurrent_(timestamp|date|time)\b|\blocaltime(stamp)?\b|\b(clock|statement|transaction)_timestamp\s*\(`)

// sqlComment: migration'lardaki "--" yorumlari taranmaz. Uygulanmis bir
// migration duzenlenmez; 0001'in yorumunda kuralin kendisi ("now() yok") yazar.
var sqlComment = regexp.MustCompile(`--[^\n]*`)

func TestDBClockPattern_CatchesAllClockFunctions(t *testing.T) {
	for _, sql := range []string{
		"SELECT now()", "expires_at > NOW ( )", "DEFAULT CURRENT_TIMESTAMP", "current_date - 30",
		"current_time", "LOCALTIMESTAMP", "localtime", "clock_timestamp()", "statement_timestamp ()",
		"transaction_timestamp()",
	} {
		assert.True(t, dbClock.MatchString(sql), "yakalanmali: %s", sql)
	}
	for _, sql := range []string{"expires_at > $2", "nowhere", "known()", "created_at", "current_user"} {
		assert.False(t, dbClock.MatchString(sql), "yakalanmamali: %s", sql)
	}
}

// D27: zaman her zaman parametre olarak gelir; ne repository SQL'i, ne segment
// derleyicisinin urettigi SQL, ne de migration'lar (ornegin DEFAULT now())
// veritabaninin saatini kullanir.
func TestSQL_DoesNotUseDatabaseClock(t *testing.T) {
	goFiles, err := filepath.Glob("*.go")
	require.NoError(t, err)
	segmentFiles, err := filepath.Glob("../segment/*.go")
	require.NoError(t, err)
	require.NotEmpty(t, segmentFiles)
	goFiles = append(goFiles, segmentFiles...)
	sqlFiles, err := filepath.Glob("../../migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, sqlFiles)

	checked := 0
	for _, f := range append(goFiles, sqlFiles...) {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		if strings.HasSuffix(f, ".sql") {
			b = sqlComment.ReplaceAll(b, nil)
		}
		checked++
		if m := dbClock.Find(b); m != nil {
			t.Errorf("%s icinde %q var; zamani parametre olarak gecin (D27)", f, m)
		}
	}
	assert.Greater(t, checked, len(sqlFiles))
}
