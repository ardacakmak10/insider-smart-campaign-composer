package repository_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

const eventIndex = "customer_events_customer_type_time_idx"

type planNode struct {
	NodeType     string     `json:"Node Type"`
	RelationName string     `json:"Relation Name"`
	IndexName    string     `json:"Index Name"`
	Plans        []planNode `json:"Plans"`
}

func walkPlan(n planNode, visit func(planNode)) {
	visit(n)
	for _, c := range n.Plans {
		walkPlan(c, visit)
	}
}

// indexesOf bir taramanin kullandigi indeksleri doner. Index Scan adi kendisi
// tasir; Bitmap Heap Scan ise altindaki Bitmap Index Scan'lerde tasir.
func indexesOf(n planNode) []string {
	var names []string
	walkPlan(n, func(c planNode) {
		if c.IndexName != "" {
			names = append(names, c.IndexName)
		}
	})
	return names
}

// exampleQuery spec 14 segmentinin kitle sorgusudur (repository'nin calistirdigi metin).
func exampleQuery(t *testing.T) (string, []any) {
	q := segment.Compile(mustParse(t, exampleSegment()), anchor, istanbulLoc(t))
	return repository.AudienceSQL + q.Where + repository.AudienceGroupBy, q.Args
}

func analyzedDB(t *testing.T) *pgxpool.Pool {
	pool := seededDB(t)
	_, err := pool.Exec(context.Background(), "ANALYZE customers, customer_events")
	require.NoError(t, err)
	return pool
}

// Indeks sorgunun bicimine uyar: sirali tarama kapatilinca planlayici
// customer_events'e yalnizca bu indeksle ulasir. (Kucuk veride planlayici
// sirali taramayi secebilir; gercek plan spec bolum 14'te.)
func TestAudienceQuery_CanUseEventIndex(t *testing.T) {
	pool := analyzedDB(t)
	ctx := context.Background()
	sql, args := exampleQuery(t)

	var raw []byte
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+sql, args...).Scan(&raw)
	})
	require.NoError(t, err)

	var plans []struct {
		Plan planNode `json:"Plan"`
	}
	require.NoError(t, json.Unmarshal(raw, &plans))
	require.Len(t, plans, 1)

	var eventScans []planNode
	walkPlan(plans[0].Plan, func(n planNode) {
		if n.RelationName == "customer_events" {
			eventScans = append(eventScans, n)
		}
	})
	require.NotEmpty(t, eventScans, "%s", raw)
	for _, n := range eventScans {
		assert.NotEqual(t, "Seq Scan", n.NodeType, "%s", raw)
		assert.Equal(t, []string{eventIndex}, indexesOf(n), "customer_events %s ile okunuyor: %s", n.NodeType, raw)
	}
}

// Spec bolum 14'e kopyalanmak icin gercek plani yazar; assert yok.
// go test -run LogsExplainAnalyze -v ./internal/repository/
func TestAudienceQuery_LogsExplainAnalyze(t *testing.T) {
	pool := analyzedDB(t)
	sql, args := exampleQuery(t)
	rows, err := pool.Query(context.Background(), "EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) "+sql, args...)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		t.Log(line)
	}
	require.NoError(t, rows.Err())
}
