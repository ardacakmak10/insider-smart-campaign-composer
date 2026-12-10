package db_test

import (
	"context"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var updateGolden = flag.Bool("update", false, "testdata/schema.golden dosyasini yeniden yazar")

const goldenPath = "testdata/schema.golden"

// schemaQueries semanin tam dokumunu deterministik sirada uretir: kolonlar
// (tip, null'luk, varsayilan, identity), tum kisitlar (ad + tanim) ve tum
// index'ler. schema_migrations surum tablosudur, semaya dahil degildir (plan 20).
var schemaQueries = []string{
	`SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || udt_name ||
	        ' null=' || is_nullable || ' default=' || coalesce(column_default, '') ||
	        ' identity=' || is_identity || ' ' || coalesce(identity_generation, '')
	   FROM information_schema.columns
	  WHERE table_schema = 'public' AND table_name <> 'schema_migrations'
	  ORDER BY table_name, ordinal_position`,
	`SELECT 'constraint ' || conrelid::regclass::text || ' ' || conname || ' ' || pg_get_constraintdef(oid)
	   FROM pg_constraint
	  WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text <> 'schema_migrations'
	  ORDER BY conrelid::regclass::text, conname`,
	`SELECT 'index ' || tablename || ' ' || indexname || ' ' || indexdef
	   FROM pg_indexes
	  WHERE schemaname = 'public' AND tablename <> 'schema_migrations'
	  ORDER BY tablename, indexname`,
}

func dumpSchema(t *testing.T, g *gorm.DB) string {
	t.Helper()
	var b strings.Builder
	for _, q := range schemaQueries {
		rows, err := g.WithContext(context.Background()).Raw(q).Rows()
		require.NoError(t, err)
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			b.WriteString(line)
			b.WriteByte('\n')
		}
		require.NoError(t, rows.Err())
		rows.Close()
	}
	return b.String()
}

func goldenSchema(t *testing.T) string {
	t.Helper()
	want, err := os.ReadFile(goldenPath)
	require.NoError(t, err)
	return string(want)
}

// TestSchema_MatchesGolden migration'larin kurdugu semanin golden dokumle birebir
// ayni oldugunu dogrular. Golden, plan 20'den once SQL migration'larindan alindi;
// GORM adimlari hicbir kolonu, kisiti ya da index'i sessizce degistirmesin diye.
func TestSchema_MatchesGolden(t *testing.T) {
	got := dumpSchema(t, migrated(t))
	if *updateGolden {
		require.NoError(t, os.WriteFile(goldenPath, []byte(got), 0o644))
	}
	require.Equal(t, goldenSchema(t), got)
}
