package repository

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
)

type roundTripRow struct {
	ID   int64 `gorm:"primaryKey"`
	Tags textArray
	Doc  jsonb
	At   time.Time
}

func (roundTripRow) TableName() string { return "round_trip" }

// GORM modellerinin ozel tipleri (text[], jsonb) ve timestamptz yazilip
// okununca degismez.
func TestModels_RoundTrip(t *testing.T) {
	_, gdb := dbtest.New(t)
	require.NoError(t, gdb.Exec(`CREATE TABLE round_trip (id bigserial PRIMARY KEY, tags text[] NOT NULL, doc jsonb,
		at timestamptz NOT NULL)`).Error)
	ist := time.FixedZone("TRT", 3*60*60)
	at := time.Date(2026, 12, 3, 12, 30, 45, 123456000, ist)

	cases := []struct {
		name string
		tags textArray
		doc  jsonb
		want []string
	}{
		{"bos dizi ve NULL json", nil, nil, []string{}},
		{"dolu dizi ve json", textArray{"sms", "email"}, jsonb(`{"a":[1,2],"b":"x"}`), []string{"sms", "email"}},
		{"ozel karakterler", textArray{`a,b`, `"q"`, `back\slash`, "\u0130stanbul", ""}, jsonb(`[]`),
			[]string{`a,b`, `"q"`, `back\slash`, "\u0130stanbul", ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			in := roundTripRow{Tags: c.tags, Doc: c.doc, At: at}
			require.NoError(t, gdb.WithContext(ctx).Create(&in).Error)
			var out roundTripRow
			require.NoError(t, gdb.WithContext(ctx).Take(&out, in.ID).Error)
			assert.Equal(t, c.want, []string(out.Tags))
			if c.doc == nil {
				assert.Nil(t, out.Doc)
			} else {
				assert.JSONEq(t, string(c.doc), string(out.Doc))
			}
			assert.True(t, out.At.Equal(at), "%s != %s", out.At, at)
		})
	}
}
