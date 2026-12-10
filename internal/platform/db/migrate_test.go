package db_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	url, _ := dbtest.New(t)
	return dbtest.NewGORM(t, url)
}

func migrated(t *testing.T) *gorm.DB {
	t.Helper()
	g := newDB(t)
	require.NoError(t, db.MigrateUp(context.Background(), g))
	return g
}

func scalar[T any](t *testing.T, g *gorm.DB, q string, args ...any) T {
	t.Helper()
	var v T
	require.NoError(t, g.Raw(q, args...).Row().Scan(&v))
	return v
}

func TestMigrations_StepsAreSequentialWithUpAndDown(t *testing.T) {
	steps := migrations.All()
	require.NotEmpty(t, steps)
	for i, s := range steps {
		assert.Equal(t, uint(i+1), s.Version, "surumler 1'den baslayip ardisik olmali")
		assert.NotEmpty(t, s.Name)
		assert.NotNil(t, s.Up, "%04d: Up yok", s.Version)
		assert.NotNil(t, s.Down, "%04d: Down yok", s.Version)
	}
}

func TestMigrateUp_AppliesAllAndReportsClean(t *testing.T) {
	g := migrated(t)

	cur, latest, dirty, err := db.MigrationStatus(context.Background(), g)
	require.NoError(t, err)
	assert.Equal(t, uint(len(migrations.All())), latest)
	assert.Equal(t, latest, cur)
	assert.False(t, dirty)
}

func TestMigrateUp_IsIdempotent(t *testing.T) {
	g := migrated(t)
	require.NoError(t, db.MigrateUp(context.Background(), g), "ikinci calistirma hata vermemeli")
}

func TestMigrationStatus_FreshDBIsBehind(t *testing.T) {
	cur, latest, dirty, err := db.MigrationStatus(context.Background(), newDB(t))
	require.NoError(t, err)
	assert.Equal(t, uint(0), cur)
	assert.GreaterOrEqual(t, latest, uint(1))
	assert.False(t, dirty)
}

// golang-migrate ile kurulmus bir veritabani (schema_migrations'ta version=10,
// dirty=false) oldugu gibi benimsenir: hicbir adim yeniden calismaz.
func TestMigrate_AdoptsGolangMigrateTable(t *testing.T) {
	ctx := context.Background()
	g := migrated(t)
	before := dumpSchema(t, g)
	require.NoError(t, g.Exec(`DROP TABLE schema_migrations`).Error)
	require.NoError(t, g.Exec(`CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)`).Error)
	require.NoError(t, g.Exec(`INSERT INTO schema_migrations (version, dirty) VALUES (10, false)`).Error)

	require.NoError(t, db.MigrateUp(ctx, g))
	assert.Equal(t, before, dumpSchema(t, g))
	cur, _, dirty, err := db.MigrationStatus(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, uint(10), cur)
	assert.False(t, dirty)
}

func TestMigrateUp_RefusesDirtyDB(t *testing.T) {
	g := migrated(t)
	require.NoError(t, g.Exec(`UPDATE schema_migrations SET dirty = true`).Error)
	assert.Error(t, db.MigrateUp(context.Background(), g), "yarim kalmis migration'in ustune devam edilmez")
}

func TestUsersRolesCheck_RejectsUnknownRole(t *testing.T) {
	g := newDB(t)
	// Rol kolonu 0010'da kalkti (D79); kisit 0009'a kadarki semada test edilir.
	require.NoError(t, db.MigrateTo(context.Background(), g, 9))

	insert := func(email, roles string) error {
		return g.Exec(`INSERT INTO users (email, name, password_hash, roles, created_at)
			VALUES (?, 'Test', 'x', ?::text[], '2026-12-03T09:00:00Z')`, email, roles).Error
	}
	assert.Error(t, insert("a@demo", "{admin}"), "bilinmeyen rol reddedilmeli")
	assert.Error(t, insert("b@demo", "{}"), "rolsuz kullanici reddedilmeli")
	assert.Error(t, insert("d@demo", "{{editor}}"), "iki boyutlu rol dizisi reddedilmeli")
	assert.NoError(t, insert("c@demo", "{editor,approver}"))
}

func TestUsersEmail_IsUniqueAndLowercase(t *testing.T) {
	g := migrated(t)
	insert := func(email string) error {
		return g.Exec(`INSERT INTO users (email, name, password_hash, created_at)
			VALUES (?, 'Test', 'x', '2026-12-03T09:00:00Z')`, email).Error
	}
	require.NoError(t, insert("ayse@demo"))
	assert.Error(t, insert("ayse@demo"), "ayni e-posta ikinci kez eklenmemeli")
	assert.Error(t, insert("Ayse@Demo"), "buyuk harfli e-posta reddedilmeli; uygulama kucuk harfe cevirir")
	assert.Error(t, insert(""), "bos e-posta reddedilmeli")
}

func TestUsersPasswordHash_RejectsEmpty(t *testing.T) {
	g := migrated(t)
	err := g.Exec(`INSERT INTO users (email, name, password_hash, created_at)
		VALUES ('a@demo', 'Test', '', '2026-12-03T09:00:00Z')`).Error
	assert.Error(t, err, "bos sifre ozeti reddedilmeli")
}

func TestMigrationStatus_ReportsDirty(t *testing.T) {
	g := migrated(t)
	// Yarim kalmis bir migration'i taklit et: /readyz bu durumda hazir dememeli.
	require.NoError(t, g.Exec(`UPDATE schema_migrations SET dirty = true`).Error)

	_, _, dirty, err := db.MigrationStatus(context.Background(), g)
	require.NoError(t, err)
	assert.True(t, dirty)
}

func TestMigrations_UpDownUp(t *testing.T) {
	ctx := context.Background()
	g := migrated(t)

	require.NoError(t, db.MigrateTo(ctx, g, 0), "down adimlari hatasiz calismali")
	tables := scalar[int](t, g, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name IN ('users', 'sessions', 'customers', 'customer_events', 'campaigns',
		  'campaign_events', 'llm_generations', 'deliveries', 'channel_status', 'campaign_contents')`)
	assert.Equal(t, 0, tables, "down tum tablolari silmeli")
	cur, _, _, err := db.MigrationStatus(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, uint(0), cur)

	require.NoError(t, db.MigrateUp(ctx, g), "down'dan sonra up tekrar calismali")
	channels := scalar[string](t, g, `SELECT string_agg(channel, ',' ORDER BY channel) FROM channel_status`)
	assert.Equal(t, "email,sms", channels, "channel_status her kanal icin bir satirla baslar")
	assert.Equal(t, goldenSchema(t), dumpSchema(t, g), "down + up ayni semayi kurmali")
}

func TestMigrations_CustomerChecks(t *testing.T) {
	g := migrated(t)

	customer := func(id int, first, phone, lang string) error {
		return g.Exec(`INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date, language,
			  created_at, sms_consent, email_consent, consent_updated_at)
			VALUES (?, ?, 'Test', ?, ?, 'Ankara', '1990-01-01', ?,
			  '2026-01-01T00:00:00Z', true, true, '2026-01-01T00:00:00Z')`,
			id, first, fmt.Sprintf("m%d@example.com", id), phone, lang).Error
	}
	require.NoError(t, customer(1, "", "+905321234567", "tr"), "bos first_name kabul edilmeli")
	assert.Error(t, customer(2, "Ali", "+905321234568", "de"), "gecersiz dil reddedilmeli")
	assert.Error(t, customer(3, "Ali", "05321234569", "tr"), "E.164 olmayan telefon reddedilmeli")

	event := func(typ string, amount any) error {
		return g.Exec(`INSERT INTO customer_events (customer_id, type, occurred_at, amount)
			VALUES (1, ?, '2026-11-20T10:00:00Z', ?::numeric)`, typ, amount).Error
	}
	assert.NoError(t, event("purchase", "149.90"))
	assert.Error(t, event("purchase", nil), "tutarsiz purchase reddedilmeli")
	assert.Error(t, event("purchase", "0"), "sifir tutarli purchase reddedilmeli")
	assert.Error(t, event("cart_add", "10"), "purchase disinda tutar reddedilmeli")
	assert.Error(t, event("refund", nil), "gecersiz olay tipi reddedilmeli")
	assert.NoError(t, event("product_view", nil))

	require.NoError(t, g.Exec(`DELETE FROM customers WHERE id = 1`).Error)
	assert.Equal(t, 0, scalar[int](t, g, `SELECT count(*) FROM customer_events`), "musteri silinince olaylari da silinmeli")
}

func TestMigrations_CampaignTables(t *testing.T) {
	g := migrated(t)
	userID := scalar[int64](t, g, `INSERT INTO users (email, name, password_hash, created_at)
		VALUES ('a@demo', 'A', 'x', '2026-12-03T09:00:00Z') RETURNING id`)

	insert := func(status, channels string) error {
		return g.Exec(`INSERT INTO campaigns (created_by, created_at, updated_at, channels, status)
			VALUES (?, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', ?::text[], ?)`, userID, channels, status).Error
	}
	assert.NoError(t, insert("draft", "{sms}"))
	assert.NoError(t, insert("pending_approval", "{sms,email}"))
	assert.Error(t, insert("unknown", "{sms}"), "unknown status")
	assert.Error(t, insert("draft", "{}"), "no channel")
	assert.Error(t, insert("draft", "{fax}"), "unknown channel")
	assert.Error(t, insert("draft", "{{sms}}"), "two dimensional channels")

	var row struct {
		ID           int64
		Version      int
		ContentStale bool
		Unmapped     string
	}
	require.NoError(t, g.Raw(`SELECT id, version, content_stale, unmapped::text AS unmapped FROM campaigns ORDER BY id LIMIT 1`).Scan(&row).Error)
	assert.Equal(t, 1, row.Version)
	assert.False(t, row.ContentStale)
	assert.Equal(t, "[]", row.Unmapped)
	id := row.ID

	event := func(typ string) error {
		return g.Exec(`INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			VALUES (?, ?, ?, '{}', '2026-12-03T09:00:00Z')`, id, userID, typ).Error
	}
	assert.Error(t, event("teleported"), "unknown event type")
	assert.NoError(t, event("created"))

	gen := func(kind, status, mode string) error {
		return g.Exec(`INSERT INTO llm_generations (campaign_id, kind, attempt, llm_mode, model_requested,
			model_actual, prompt_version, input, raw_output, stop_reason, validation_status, validation_errors,
			input_tokens, output_tokens, latency_ms, created_at)
			VALUES (?, ?, 1, ?, 'm', 'm', 'segment-v2', '{}', '', 'end_turn', ?, NULL, 0, 0, 5, '2026-12-03T09:00:00Z')`,
			id, kind, mode, status).Error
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
	g := newDB(t)
	require.NoError(t, db.MigrateTo(ctx, g, 5))

	userID := scalar[int64](t, g, `INSERT INTO users (email, name, password_hash, roles, created_at)
		VALUES ('a@demo', 'A', 'x', '{editor}', '2026-12-03T09:00:00Z') RETURNING id`)
	insert := func(args ...any) int64 {
		return scalar[int64](t, g, `INSERT INTO campaigns (created_by, created_at, updated_at, channels, sms_body, email_subject,
			  email_body, content_errors, status, approved_snapshot)
			VALUES (?, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', '{sms,email}', ?, ?, ?, ?::jsonb, ?, ?::jsonb)
			RETURNING id`, append([]any{userID}, args...)...)
	}
	draft := insert("Merhaba {{first_name}}", "Konu", "Govde",
		`[{"field":"sms_body","code":"too_long","message":"m"},{"field":"","code":"invalid_json","message":"m"}]`, "draft", nil)
	approved := insert("Onayli sms", nil, nil, nil, "approved",
		`{"segment":{"mode":"all"},"channels":["sms"],"sms_body":"Onayli sms","email_subject":null,"email_body":null,"audience":null}`)
	empty := insert(nil, nil, nil, nil, "draft", nil)

	require.NoError(t, db.MigrateTo(ctx, g, 6))

	var c struct{ SmsBody, EmailSubject, EmailBody *string }
	require.NoError(t, g.Raw(`SELECT sms_body, email_subject, email_body FROM campaign_contents
		WHERE campaign_id = ? AND language = 'tr' AND variant = 'A'`, draft).Scan(&c).Error)
	assert.Equal(t, "Merhaba {{first_name}}", *c.SmsBody)
	assert.Equal(t, "Konu", *c.EmailSubject)
	assert.Equal(t, "Govde", *c.EmailBody)

	assert.Equal(t, 0, scalar[int](t, g, `SELECT count(*) FROM campaign_contents WHERE campaign_id = ?`, empty),
		"icerigi olmayan kampanyaya satir yazilmaz")
	assert.JSONEq(t, `[{"field":"tr.sms_body","code":"too_long","message":"m"},{"field":"","code":"invalid_json","message":"m"}]`,
		scalar[string](t, g, `SELECT content_errors::text FROM campaigns WHERE id = ?`, draft))
	assert.JSONEq(t, `{"segment":{"mode":"all"},"channels":["sms"],"audience":null,
		"contents":[{"language":"tr","variant":"A","sms_body":"Onayli sms","email_subject":null,"email_body":null}]}`,
		scalar[string](t, g, `SELECT approved_snapshot::text FROM campaigns WHERE id = ?`, approved))

	assert.Error(t, g.Exec(`INSERT INTO campaign_contents (campaign_id, language, variant) VALUES (?, 'de', 'A')`, draft).Error,
		"bilinmeyen dil reddedilmeli")
	assert.Error(t, g.Exec(`INSERT INTO campaign_contents (campaign_id, language, variant) VALUES (?, 'en', 'C')`, draft).Error,
		"bilinmeyen varyant reddedilmeli")

	require.NoError(t, db.MigrateTo(ctx, g, 5))
	assert.Equal(t, "Merhaba {{first_name}}", scalar[string](t, g, `SELECT sms_body FROM campaigns WHERE id = ?`, draft))
	assert.JSONEq(t, `[{"field":"sms_body","code":"too_long","message":"m"},{"field":"","code":"invalid_json","message":"m"}]`,
		scalar[string](t, g, `SELECT content_errors::text FROM campaigns WHERE id = ?`, draft))
	assert.JSONEq(t, `{"segment":{"mode":"all"},"channels":["sms"],"sms_body":"Onayli sms","email_subject":null,"email_body":null,"audience":null}`,
		scalar[string](t, g, `SELECT approved_snapshot::text FROM campaigns WHERE id = ?`, approved))
}

// TestMigration0007_DefaultsVariantA: mevcut kampanyalar A/B kapali, gonderim
// satirlari A varyantli olur; down B icerik satirlarini siler (D67).
func TestMigration0007_DefaultsVariantA(t *testing.T) {
	ctx := context.Background()
	g := newDB(t)
	require.NoError(t, db.MigrateTo(ctx, g, 6))

	userID := scalar[int64](t, g, `INSERT INTO users (email, name, password_hash, roles, created_at)
		VALUES ('a@demo', 'A', 'x', '{editor}', '2026-12-03T09:00:00Z') RETURNING id`)
	id := scalar[int64](t, g, `INSERT INTO campaigns (created_by, created_at, updated_at, channels, status)
		VALUES (?, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', '{sms}', 'draft') RETURNING id`, userID)

	require.NoError(t, db.MigrateTo(ctx, g, 7))
	assert.False(t, scalar[bool](t, g, `SELECT ab_test FROM campaigns WHERE id = ?`, id))
	assert.Contains(t, scalar[string](t, g, `SELECT column_default FROM information_schema.columns
		WHERE table_name = 'deliveries' AND column_name = 'variant'`), "'A'")
	require.NoError(t, g.Exec(`INSERT INTO campaign_contents (campaign_id, language, variant, sms_body)
		VALUES (?, 'tr', 'A', 'a'), (?, 'tr', 'B', 'b')`, id, id).Error)

	require.NoError(t, db.MigrateTo(ctx, g, 6))
	assert.Equal(t, 1, scalar[int](t, g, `SELECT count(*) FROM campaign_contents WHERE campaign_id = ?`, id), "down B satirlarini siler")
}

// D72: kural duzenleme ve anlasilmayan ifadeyi kapatma olaylari 0008'den sonra yazilabilir.
func TestMigration0008_AllowsSegmentEditEvents(t *testing.T) {
	ctx := context.Background()
	g := newDB(t)
	require.NoError(t, db.MigrateTo(ctx, g, 7))

	userID := scalar[int64](t, g, `INSERT INTO users (email, name, password_hash, roles, created_at)
		VALUES ('a@demo', 'A', 'x', '{editor}', '2026-12-03T09:00:00Z') RETURNING id`)
	id := scalar[int64](t, g, `INSERT INTO campaigns (created_by, created_at, updated_at, channels, status)
		VALUES (?, '2026-12-03T09:00:00Z', '2026-12-03T09:00:00Z', '{sms}', 'draft') RETURNING id`, userID)
	insert := func(typ string) error {
		return g.Exec(`INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			VALUES (?, ?, ?, '{}', '2026-12-03T09:00:00Z')`, id, userID, typ).Error
	}
	require.Error(t, insert("segment_edited"))

	require.NoError(t, db.MigrateTo(ctx, g, 8))
	require.NoError(t, insert("segment_edited"))
	require.NoError(t, insert("unmapped_dismissed"))
	require.Error(t, insert("unknown_event"))
}

// D79: rol kolonu kalkar; kullanici e-posta, ad ve sifreyle yazilir. Geri alinca
// herkes editor+approver olur (tek hesapli demoda esdeger).
func TestMigration0010_DropsRoles(t *testing.T) {
	ctx := context.Background()
	g := migrated(t)

	require.NoError(t, g.Exec(`INSERT INTO users (email, name, password_hash, created_at)
		VALUES ('a@demo', 'A', 'x', '2026-12-03T09:00:00Z')`).Error)
	assert.Zero(t, scalar[int](t, g, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'users' AND column_name = 'roles'`))

	require.NoError(t, db.MigrateTo(ctx, g, 9))
	assert.Equal(t, "{editor,approver}", scalar[string](t, g, `SELECT roles::text FROM users WHERE email = 'a@demo'`))
}
