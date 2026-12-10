package db_test

import (
	"context"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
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

func dumpSchema(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var b strings.Builder
	for _, q := range schemaQueries {
		rows, err := pool.Query(context.Background(), q)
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

// TestSchema_MatchesGolden migration'larin kurdugu semanin golden dokumle birebir
// ayni oldugunu dogrular. Migration'lar GORM adimlarina tasinirken (plan 20)
// hicbir kolon, kisit ya da index sessizce kaybolmasin diye.
func TestSchema_MatchesGolden(t *testing.T) {
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	got := dumpSchema(t, pool)
	if *updateGolden {
		require.NoError(t, os.WriteFile(goldenPath, []byte(got), 0o644))
	}
	want, err := os.ReadFile(goldenPath)
	require.NoError(t, err)
	require.Equal(t, string(want), got)
}
