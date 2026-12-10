package db_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

func TestMigrateUp_AppliesAllAndReportsClean(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	require.NoError(t, db.MigrateUp(url, migrations.FS))

	cur, latest, dirty, err := db.MigrationStatus(ctx, pool, migrations.FS)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, latest, uint(1))
	assert.Equal(t, latest, cur)
	assert.False(t, dirty)
}

func TestMigrateUp_IsIdempotent(t *testing.T) {
	url, _ := dbtest.New(t)

	require.NoError(t, db.MigrateUp(url, migrations.FS))
	require.NoError(t, db.MigrateUp(url, migrations.FS), "ikinci calistirma hata vermemeli")
}

func TestMigrationStatus_FreshDBIsBehind(t *testing.T) {
	ctx := context.Background()
	_, pool := dbtest.New(t)

	cur, latest, dirty, err := db.MigrationStatus(ctx, pool, migrations.FS)
	require.NoError(t, err)
	assert.Equal(t, uint(0), cur)
	assert.GreaterOrEqual(t, latest, uint(1))
	assert.False(t, dirty)
}

func TestUsersRolesCheck_RejectsUnknownRole(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	// Rol kolonu 0010'da kalkti (D79); kisit 0009'a kadarki semada test edilir.
	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(9))

	insert := func(email, roles string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (email, name, password_hash, roles, created_at)
			 VALUES ($1, 'Test', 'x', $2::text[], '2026-12-03T09:00:00Z')`, email, roles)
		return err
	}

	assert.Error(t, insert("a@demo", "{admin}"), "bilinmeyen rol reddedilmeli")
	assert.Error(t, insert("b@demo", "{}"), "rolsuz kullanici reddedilmeli")
	assert.Error(t, insert("d@demo", "{{editor}}"), "iki boyutlu rol dizisi reddedilmeli")
	assert.NoError(t, insert("c@demo", "{editor,approver}"))
}

func TestUsersEmail_IsUniqueAndLowercase(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	insert := func(email string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (email, name, password_hash, created_at)
			 VALUES ($1, 'Test', 'x', '2026-12-03T09:00:00Z')`, email)
		return err
	}

	require.NoError(t, insert("ayse@demo"))
	assert.Error(t, insert("ayse@demo"), "ayni e-posta ikinci kez eklenmemeli")
	assert.Error(t, insert("Ayse@Demo"), "buyuk harfli e-posta reddedilmeli; uygulama kucuk harfe cevirir")
	assert.Error(t, insert(""), "bos e-posta reddedilmeli")
}

func TestUsersPasswordHash_RejectsEmpty(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	_, err := pool.Exec(ctx,
		`INSERT INTO users (email, name, password_hash, created_at)
		 VALUES ('a@demo', 'Test', '', '2026-12-03T09:00:00Z')`)
	assert.Error(t, err, "bos sifre ozeti reddedilmeli")
}

func TestMigrationStatus_ReportsDirty(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	// Yarim kalmis bir migration'i taklit et: /readyz bu durumda hazir dememeli.
	_, err := pool.Exec(ctx, `UPDATE schema_migrations SET dirty = true`)
	require.NoError(t, err)

	_, _, dirty, err := db.MigrationStatus(ctx, pool, migrations.FS)
	require.NoError(t, err)
	assert.True(t, dirty)
}

func TestMigrations_UpDownUp(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()

	require.NoError(t, m.Up())
	require.NoError(t, m.Down(), "down migration'lari hatasiz calismali")

	var tables int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name IN ('users', 'sessions', 'customers', 'customer_events', 'campaigns', 'campaign_events', 'llm_generations', 'deliveries', 'channel_status')`).Scan(&tables))
	assert.Equal(t, 0, tables, "down tum tablolari silmeli")

	require.NoError(t, m.Up(), "down'dan sonra up tekrar calismali")

	var channels string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT string_agg(channel, ',' ORDER BY channel) FROM channel_status`).Scan(&channels))
	assert.Equal(t, "email,sms", channels, "channel_status her kanal icin bir satirla baslar")
}

func TestMigrations_CustomerChecks(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	customer := func(id int, first, phone, lang string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date, language,
			   created_at, sms_consent, email_consent, consent_updated_at)
			 VALUES ($1, $2, 'Test', $5, $3, 'Ankara', '1990-01-01', $4,
			   '2026-01-01T00:00:00Z', true, true, '2026-01-01T00:00:00Z')`,
			id, first, phone, lang, fmt.Sprintf("m%d@example.com", id))
		return err
	}
	require.NoError(t, customer(1, "", "+905321234567", "tr"), "bos first_name kabul edilmeli")
	assert.Error(t, customer(2, "Ali", "+905321234568", "de"), "gecersiz dil reddedilmeli")
	assert.Error(t, customer(3, "Ali", "05321234569", "tr"), "E.164 olmayan telefon reddedilmeli")

	event := func(typ string, amount any) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO customer_events (customer_id, type, occurred_at, amount)
			 VALUES (1, $1, '2026-11-20T10:00:00Z', $2::numeric)`, typ, amount)
		return err
	}
	assert.NoError(t, event("purchase", "149.90"))
	assert.Error(t, event("purchase", nil), "tutarsiz purchase reddedilmeli")
	assert.Error(t, event("purchase", "0"), "sifir tutarli purchase reddedilmeli")
	assert.Error(t, event("cart_add", "10"), "purchase disinda tutar reddedilmeli")
	assert.Error(t, event("refund", nil), "gecersiz olay tipi reddedilmeli")
	assert.NoError(t, event("product_view", nil))

	_, err := pool.Exec(ctx, `DELETE FROM customers WHERE id = 1`)
	require.NoError(t, err)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM customer_events`).Scan(&n))
	assert.Equal(t, 0, n, "musteri silinince olaylari da silinmeli")
}

func TestMigrations_CampaignTables(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))

	var userID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash, created_at)
		 VALUES ('a@demo', 'A', 'x', '2026-12-03T09:00:00Z') RETURNING id`).Scan(&userID))

	insert := func(status, channels string) error {
		_, err := pool.Exec(ctx,
			`INSERT INTO campaigns (created_by, created_at, updated_at, channels, status)
			 VALUES ($1, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', $2::text[], $3)`, userID, channels, status)
		return err
	}
	assert.NoError(t, insert("draft", "{sms}"))
	assert.NoError(t, insert("pending_approval", "{sms,email}"))
	assert.Error(t, insert("unknown", "{sms}"), "unknown status")
	assert.Error(t, insert("draft", "{}"), "no channel")
	assert.Error(t, insert("draft", "{fax}"), "unknown channel")
	assert.Error(t, insert("draft", "{{sms}}"), "two dimensional channels")

	var id int64
	var version int
	var stale bool
	var unmapped string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT id, version, content_stale, unmapped::text FROM campaigns ORDER BY id LIMIT 1`).Scan(&id, &version, &stale, &unmapped))
	assert.Equal(t, 1, version)
	assert.False(t, stale)
	assert.Equal(t, "[]", unmapped)

	_, err := pool.Exec(ctx, `INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
		VALUES ($1, $2, 'teleported', '{}', '2026-12-03T09:00:00Z')`, id, userID)
	assert.Error(t, err, "unknown event type")
	_, err = pool.Exec(ctx, `INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
		VALUES ($1, $2, 'created', '{}', '2026-12-03T09:00:00Z')`, id, userID)
	assert.NoError(t, err)

	gen := func(kind, status, mode string) error {
		_, err := pool.Exec(ctx, `INSERT INTO llm_generations (campaign_id, kind, attempt, llm_mode, model_requested,
			model_actual, prompt_version, input, raw_output, stop_reason, validation_status, validation_errors,
			input_tokens, output_tokens, latency_ms, created_at)
			VALUES ($1, $2, 1, $3, 'm', 'm', 'segment-v2', '{}', '', 'end_turn', $4, NULL, 0, 0, 5, '2026-12-03T09:00:00Z')`,
			id, kind, mode, status)
		return err
	}
	assert.NoError(t, gen("segment", "valid", "mock"))
	assert.Error(t, gen("image", "valid", "mock"))
	assert.Error(t, gen("segment", "maybe", "mock"))
	assert.Error(t, gen("segment", "valid", "openai"))
}

// TestMigration0006_CopiesContent: icerik campaigns sutunlarindan campaign_contents
// tablosuna (tr, A) olarak kayipsiz tasinir; down sutunlari geri doldurur (D66).
func TestMigration0006_CopiesContent(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(5))

	var userID, draft, approved, empty int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash, roles, created_at)
		 VALUES ('a@demo', 'A', 'x', '{editor}', '2026-12-03T09:00:00Z') RETURNING id`).Scan(&userID))
	insert := func(args ...any) int64 {
		var id int64
		require.NoError(t, pool.QueryRow(ctx,
			`INSERT INTO campaigns (created_by, created_at, updated_at, channels, sms_body, email_subject, email_body,
			   content_errors, status, approved_snapshot)
			 VALUES ($1, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', '{sms,email}', $2, $3, $4, $5, $6, $7)
			 RETURNING id`, append([]any{userID}, args...)...).Scan(&id))
		return id
	}
	draft = insert("Merhaba {{first_name}}", "Konu", "Govde",
		`[{"field":"sms_body","code":"too_long","message":"m"},{"field":"","code":"invalid_json","message":"m"}]`, "draft", nil)
	approved = insert("Onayli sms", nil, nil, nil, "approved",
		`{"segment":{"mode":"all"},"channels":["sms"],"sms_body":"Onayli sms","email_subject":null,"email_body":null,"audience":null}`)
	empty = insert(nil, nil, nil, nil, "draft", nil)

	require.NoError(t, m.Migrate(6))

	var sms, subject, body *string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT sms_body, email_subject, email_body FROM campaign_contents
		 WHERE campaign_id = $1 AND language = 'tr' AND variant = 'A'`, draft).Scan(&sms, &subject, &body))
	assert.Equal(t, "Merhaba {{first_name}}", *sms)
	assert.Equal(t, "Konu", *subject)
	assert.Equal(t, "Govde", *body)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM campaign_contents WHERE campaign_id = $1`, empty).Scan(&n))
	assert.Equal(t, 0, n, "icerigi olmayan kampanyaya satir yazilmaz")

	var errs string
	require.NoError(t, pool.QueryRow(ctx, `SELECT content_errors::text FROM campaigns WHERE id = $1`, draft).Scan(&errs))
	assert.JSONEq(t, `[{"field":"tr.sms_body","code":"too_long","message":"m"},{"field":"","code":"invalid_json","message":"m"}]`, errs)

	var snap string
	require.NoError(t, pool.QueryRow(ctx, `SELECT approved_snapshot::text FROM campaigns WHERE id = $1`, approved).Scan(&snap))
	assert.JSONEq(t, `{"segment":{"mode":"all"},"channels":["sms"],"audience":null,
		"contents":[{"language":"tr","variant":"A","sms_body":"Onayli sms","email_subject":null,"email_body":null}]}`, snap)

	_, err = pool.Exec(ctx, `INSERT INTO campaign_contents (campaign_id, language, variant) VALUES ($1, 'de', 'A')`, draft)
	assert.Error(t, err, "bilinmeyen dil reddedilmeli")
	_, err = pool.Exec(ctx, `INSERT INTO campaign_contents (campaign_id, language, variant) VALUES ($1, 'en', 'C')`, draft)
	assert.Error(t, err, "bilinmeyen varyant reddedilmeli")

	require.NoError(t, m.Migrate(5))
	var downSMS *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT sms_body, content_errors::text, (SELECT approved_snapshot::text FROM campaigns WHERE id = $2)
		FROM campaigns WHERE id = $1`, draft, approved).Scan(&downSMS, &errs, &snap))
	assert.Equal(t, "Merhaba {{first_name}}", *downSMS)
	assert.JSONEq(t, `[{"field":"sms_body","code":"too_long","message":"m"},{"field":"","code":"invalid_json","message":"m"}]`, errs)
	assert.JSONEq(t, `{"segment":{"mode":"all"},"channels":["sms"],"sms_body":"Onayli sms","email_subject":null,"email_body":null,"audience":null}`, snap)
}

// TestMigration0007_DefaultsVariantA: mevcut kampanyalar A/B kapali, gonderim
// satirlari A varyantli olur; down B icerik satirlarini siler (D67).
func TestMigration0007_DefaultsVariantA(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(6))

	var userID, id int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash, roles, created_at)
		 VALUES ('a@demo', 'A', 'x', '{editor}', '2026-12-03T09:00:00Z') RETURNING id`).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO campaigns (created_by, created_at, updated_at, channels, status)
		 VALUES ($1, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', '{sms}', 'draft') RETURNING id`, userID).Scan(&id))

	require.NoError(t, m.Migrate(7))

	var ab bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT ab_test FROM campaigns WHERE id = $1`, id).Scan(&ab))
	assert.False(t, ab)
	var def string
	require.NoError(t, pool.QueryRow(ctx, `SELECT column_default FROM information_schema.columns
		WHERE table_name = 'deliveries' AND column_name = 'variant'`).Scan(&def))
	assert.Contains(t, def, "'A'")
	_, err = pool.Exec(ctx, `INSERT INTO campaign_contents (campaign_id, language, variant, sms_body) VALUES ($1, 'tr', 'A', 'a'), ($1, 'tr', 'B', 'b')`, id)
	require.NoError(t, err)

	require.NoError(t, m.Migrate(6))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM campaign_contents WHERE campaign_id = $1`, id).Scan(&n))
	assert.Equal(t, 1, n, "down B satirlarini siler")
}

// D72: kural duzenleme ve anlasilmayan ifadeyi kapatma olaylari 0008'den sonra yazilabilir.
func TestMigration0008_AllowsSegmentEditEvents(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)

	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(7))

	var userID, id int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash, roles, created_at)
		 VALUES ('a@demo', 'A', 'x', '{editor}', '2026-12-03T09:00:00Z') RETURNING id`).Scan(&userID))
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO campaigns (created_by, created_at, updated_at, channels, status)
		 VALUES ($1, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', '{sms}', 'draft') RETURNING id`, userID).Scan(&id))
	insert := func(typ string) error {
		_, err := pool.Exec(ctx, `INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			VALUES ($1, $2, $3, '{}', '2026-12-03T09:00:00Z')`, id, userID, typ)
		return err
	}
	require.Error(t, insert("segment_edited"))

	require.NoError(t, m.Migrate(8))
	require.NoError(t, insert("segment_edited"))
	require.NoError(t, insert("unmapped_dismissed"))
	require.Error(t, insert("unknown_event"))
}

// D79: rol kolonu kalkar; kullanici e-posta, ad ve sifreyle yazilir. Geri alinca
// herkes editor+approver olur (tek hesapli demoda esdeger).
func TestMigration0010_DropsRoles(t *testing.T) {
	ctx := context.Background()
	url, pool := dbtest.New(t)
	source, err := iofs.New(migrations.FS, ".")
	require.NoError(t, err)
	m, err := migrate.NewWithSourceInstance("iofs", source, "pgx5://"+strings.TrimPrefix(url, "postgres://"))
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(10))

	_, err = pool.Exec(ctx, `INSERT INTO users (email, name, password_hash, created_at)
		VALUES ('a@demo', 'A', 'x', '2026-12-03T09:00:00Z')`)
	require.NoError(t, err)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'users' AND column_name = 'roles'`).Scan(&n))
	assert.Zero(t, n)

	require.NoError(t, m.Migrate(9))
	var roles []string
	require.NoError(t, pool.QueryRow(ctx, `SELECT roles FROM users WHERE email = 'a@demo'`).Scan(&roles))
	assert.Equal(t, []string{"editor", "approver"}, roles)
}
