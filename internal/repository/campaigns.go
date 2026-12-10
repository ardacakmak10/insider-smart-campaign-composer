package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
)

// ErrConflict kosullu bir UPDATE hicbir satiri etkilemediginde doner: surum,
// durum ya da sahiplik kosulu tutmadi. Nedeni service ayirir (bolum 7).
var ErrConflict = errors.New("kosullu guncelleme eslesmedi")

// NewEvent audit log'a yazilacak olaydir. Payload JSON'a cevrilir; nil ise {}.
type NewEvent struct {
	ActorID int64
	Type    string
	Payload any
}

// CampaignStore kampanyalari, audit log'u ve LLM kayitlarini tutar. Her
// degisiklik olayiyla ayni transaction'da yazilir.
type CampaignStore interface {
	Create(ctx context.Context, c domain.Campaign, ev NewEvent, at time.Time) (domain.Campaign, error)
	// Get kampanyayi doner; yoksa ErrNotFound.
	Get(ctx context.Context, id int64) (domain.Campaign, error)
	// List status bos ise tum kampanyalari, en son guncellenen once doner.
	List(ctx context.Context, status string) ([]domain.Campaign, error)
	// Save c'nin duzenlenebilir alanlarini yazar. Kosul: id, expectVersion ve
	// expectStatus tutmali; tutmazsa ErrConflict ve hicbir sey yazilmaz.
	// Basarida version bir artar, updated_at = at.
	Save(ctx context.Context, c domain.Campaign, expectVersion int, expectStatus string, ev NewEvent, at time.Time) (domain.Campaign, error)
	// Approve onaylar ve gonderim satirlarini ayni transaction'da yazar (D6, D20).
	// Kosul tek UPDATE'tedir: surum tutmali, durum pending_approval ve kampanya
	// actor'un degil (D2); tutmazsa ErrConflict. Render hata donerse ya da secili
	// bir kanalda izinli alici yoksa (EmptyAudienceError) her sey geri alinir.
	Approve(ctx context.Context, in ApproveInput) (domain.Campaign, error)
	// Start onaylanmis kampanyanin gonderimini baslatir: durum approved ve
	// kampanya actor'un degil (D2). Tutmazsa ErrConflict.
	Start(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error)
	// Schedule onaylanmis kampanyayi scheduledAt'e zamanlar (D44). Kosullar Start
	// ile ayni: durum approved ve kampanya actor'un degil; tutmazsa ErrConflict.
	Schedule(ctx context.Context, id, actor int64, scheduledAt, at time.Time) (domain.Campaign, error)
	// Stop gonderimi iptal eder: durum sending, scheduled ya da paused olmali. Ayni tx'te
	// pending satirlar cancelled olur; in_flight satirlar normal tamamlanir (D22, D65).
	// Yetki service'te.
	Stop(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error)
	// Pause gonderimi duraklatir: sending -> paused. Satirlara dokunulmaz; worker
	// pending satirlari almaz (D65). Tutmazsa ErrConflict.
	Pause(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error)
	// Resume duraklatilmis gonderimi ayni satirlarla surdurur: paused -> sending.
	// Tutmazsa ErrConflict.
	Resume(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error)
	// Reject reddeder; kosullar Approve ile ayni.
	Reject(ctx context.Context, id, actor int64, version int, reason string, at time.Time) (domain.Campaign, error)
	// Events audit log'u eklenme sirasiyla doner.
	Events(ctx context.Context, id int64) ([]domain.CampaignEvent, error)
	// AddGenerations LLM denemelerini yazar (D19); yalnizca eklenir.
	AddGenerations(ctx context.Context, campaignID int64, atts []llm.Attempt, at time.Time) error
	CountGenerations(ctx context.Context, campaignID int64) (int, error)
	Count(ctx context.Context) (int, error)
}

type campaignStore struct{ pool *pgxpool.Pool }

func NewCampaignStore(pool *pgxpool.Pool) CampaignStore { return &campaignStore{pool: pool} }

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const campaignColumns = `c.id, c.name, c.created_by, u.name, c.created_at, c.updated_at, c.version,
	c.channels, c.brief, c.segment, c.unmapped, c.segment_description, c.audience, ` + contentsJSON + `,
	c.content_errors, c.content_stale, c.ab_test, c.status, c.submitted_at,
	c.approved_by, c.approved_at, c.rejected_by, c.rejection_reason, c.scheduled_at, c.started_at, c.stopped_at, c.completed_at`

// contentsJSON kampanyanin icerik satirlarini dil sirasiyla (tr, en) ve varyantla
// JSON dizisi olarak kurar; satir yoksa bos dizi (D66). campaigns tablosunun
// takma adi "c" olmalidir.
const contentsJSON = `coalesce((SELECT jsonb_agg(jsonb_build_object(
		'language', cc.language, 'variant', cc.variant, 'sms_body', cc.sms_body,
		'email_subject', cc.email_subject, 'email_body', cc.email_body)
		ORDER BY array_position(ARRAY['tr', 'en'], cc.language), cc.variant)
	FROM campaign_contents cc WHERE cc.campaign_id = c.id), '[]'::jsonb)`

// usedContentsJSON contentsJSON'un onaydaki halidir: yalnizca gonderimde kullanilan
// dil ($5) x varyant ($6) satirlari (D67).
var usedContentsJSON = strings.Replace(contentsJSON, "WHERE cc.campaign_id = c.id",
	"WHERE cc.campaign_id = c.id AND cc.language = ANY($5) AND cc.variant = ANY($6)", 1)

const campaignFrom = ` FROM campaigns c JOIN users u ON u.id = c.created_by`

func scanCampaign(row pgx.Row) (domain.Campaign, error) {
	var c domain.Campaign
	var segment, unmapped, audience, contents, contentErrors []byte
	err := row.Scan(&c.ID, &c.Name, &c.CreatedBy, &c.CreatedByName, &c.CreatedAt, &c.UpdatedAt, &c.Version,
		&c.Channels, &c.Brief, &segment, &unmapped, &c.SegmentDescription, &audience, &contents, &contentErrors, &c.ContentStale, &c.ABTest, &c.Status, &c.SubmittedAt,
		&c.ApprovedBy, &c.ApprovedAt, &c.RejectedBy, &c.RejectionReason, &c.ScheduledAt, &c.StartedAt, &c.StoppedAt, &c.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Campaign{}, ErrNotFound
	}
	if err != nil {
		return domain.Campaign{}, err
	}
	c.Segment, c.Unmapped, c.ContentErrors = rawOrNil(segment), rawOrNil(unmapped), rawOrNil(contentErrors)
	if err := json.Unmarshal(contents, &c.Contents); err != nil {
		return domain.Campaign{}, fmt.Errorf("icerik okunamadi: %w", err)
	}
	if audience != nil {
		var a domain.Audience
		if err := json.Unmarshal(audience, &a); err != nil {
			return domain.Campaign{}, fmt.Errorf("audience okunamadi: %w", err)
		}
		c.Audience = &a
	}
	return c, nil
}

func rawOrNil(b []byte) json.RawMessage {
	if b == nil {
		return nil
	}
	return json.RawMessage(b)
}

// jsonParam bos JSON'u NULL olarak yazar.
func jsonParam(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

func get(ctx context.Context, q queryRower, id int64) (domain.Campaign, error) {
	return scanCampaign(q.QueryRow(ctx, `SELECT `+campaignColumns+campaignFrom+` WHERE c.id = $1`, id))
}

func (s *campaignStore) Get(ctx context.Context, id int64) (domain.Campaign, error) {
	return get(ctx, s.pool, id)
}

func (s *campaignStore) List(ctx context.Context, status string) ([]domain.Campaign, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+campaignColumns+campaignFrom+`
		WHERE $1 = '' OR c.status = $1 ORDER BY c.updated_at DESC, c.id DESC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Campaign{}
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.addProgress(ctx, out)
}

// addProgress gonderimi baslamis kampanyalarin ilerlemesini tek sorguyla doldurur.
func (s *campaignStore) addProgress(ctx context.Context, cs []domain.Campaign) error {
	idx := map[int64]int{}
	var ids []int64
	for i, c := range cs {
		switch c.Status {
		case domain.StatusSending, domain.StatusPaused, domain.StatusStopped, domain.StatusCompleted:
			idx[c.ID] = i
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `SELECT campaign_id, count(*),
		count(*) FILTER (WHERE status IN ('sent', 'failed', 'skipped_no_consent', 'cancelled', 'unknown'))
		FROM deliveries WHERE campaign_id = ANY($1) GROUP BY campaign_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for _, id := range ids {
		cs[idx[id]].Progress = &domain.Progress{}
	}
	for rows.Next() {
		var id int64
		var p domain.Progress
		if err := rows.Scan(&id, &p.Total, &p.Done); err != nil {
			return err
		}
		*cs[idx[id]].Progress = p
	}
	return rows.Err()
}

func (s *campaignStore) Create(ctx context.Context, c domain.Campaign, ev NewEvent, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO campaigns (name, created_by, created_at, updated_at, channels, brief)
			 VALUES ($1, $2, $3, $3, $4, $5) RETURNING id`,
			c.Name, c.CreatedBy, at, c.Channels, c.Brief).Scan(&id); err != nil {
			return err
		}
		if err := insertEvent(ctx, tx, id, ev, at); err != nil {
			return err
		}
		var err error
		out, err = get(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *campaignStore) Save(ctx context.Context, c domain.Campaign, expectVersion int, expectStatus string, ev NewEvent, at time.Time) (domain.Campaign, error) {
	var audience any
	if c.Audience != nil {
		b, err := json.Marshal(c.Audience)
		if err != nil {
			return domain.Campaign{}, err
		}
		audience = string(b)
	}
	unmapped := c.Unmapped
	if len(unmapped) == 0 {
		unmapped = json.RawMessage(`[]`)
	}
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET
			name = $4, channels = $5, brief = $6, segment = $7, unmapped = $8, segment_description = $9,
			audience = $10, content_errors = $11,
			content_stale = $12, status = $13, submitted_at = $14, approved_by = $15, approved_at = $16,
			approved_snapshot = CASE WHEN $15::bigint IS NULL THEN NULL ELSE approved_snapshot END,
			rejected_by = $17, rejection_reason = $18, ab_test = $20, version = version + 1, updated_at = $19
			WHERE id = $1 AND version = $2 AND status = $3`,
			c.ID, expectVersion, expectStatus, c.Name, c.Channels, c.Brief, jsonParam(c.Segment), string(unmapped),
			c.SegmentDescription, audience, jsonParam(c.ContentErrors),
			c.ContentStale, c.Status, c.SubmittedAt, c.ApprovedBy, c.ApprovedAt, c.RejectedBy, c.RejectionReason, at, c.ABTest)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		if err := replaceContents(ctx, tx, c.ID, c.Contents); err != nil {
			return err
		}
		if err := insertEvent(ctx, tx, c.ID, ev, at); err != nil {
			return err
		}
		out, err = get(ctx, tx, c.ID)
		return err
	})
	return out, err
}

// decideWhere onay ve retin ortak kosuludur: $1 id, $4 version. Sahibi de karar
// verebilir (D64); yetki service'te kontrol edilir.
const decideWhere = `WHERE id = $1 AND version = $4 AND status = 'pending_approval'`

// approveWhere decideWhere'in "c" takma adli halidir: snapshot'taki icerik alt
// sorgusu kampanyayi c.id ile bulur.
const approveWhere = `WHERE c.id = $1 AND c.version = $4 AND c.status = 'pending_approval'`

func (s *campaignStore) Reject(ctx context.Context, id, actor int64, version int, reason string, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'rejected', rejected_by = $2, rejection_reason = $5,
			version = version + 1, updated_at = $3 `+decideWhere, id, actor, at, version, reason)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		ev := NewEvent{ActorID: actor, Type: domain.EventRejected, Payload: map[string]string{"reason": reason}}
		if err := insertEvent(ctx, tx, id, ev, at); err != nil {
			return err
		}
		out, err = get(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *campaignStore) Approve(ctx context.Context, in ApproveInput) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Snapshot ayni UPDATE'te satirin kendisinden kurulur: onaylanan, o anki
		// satirdir; okuma ile yazma arasinda degisemez.
		tag, err := tx.Exec(ctx, `UPDATE campaigns c SET status = 'approved', approved_by = $2, approved_at = $3,
			approved_snapshot = jsonb_build_object(
				'segment', segment, 'segment_description', segment_description,
				'channels', to_jsonb(channels), 'contents', `+usedContentsJSON+`, 'audience', audience,
				'ab_test', ab_test),
			version = version + 1, updated_at = $3 `+approveWhere, in.ID, in.Actor, in.At, in.Version, in.Languages, in.Variants)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		counts, variants, err := insertDeliveries(ctx, tx, in)
		if err != nil {
			return err
		}
		payload := map[string]any{"deliveries": counts}
		if len(in.Variants) > 1 {
			payload["variants"] = variants
		}
		if in.SMS != nil {
			payload["sms"] = in.SMS
		}
		ev := NewEvent{ActorID: in.Actor, Type: domain.EventApproved, Payload: payload}
		if err := insertEvent(ctx, tx, in.ID, ev, in.At); err != nil {
			return err
		}
		out, err = get(ctx, tx, in.ID)
		return err
	})
	return out, err
}

func (s *campaignStore) Start(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'sending', started_at = $2,
			version = version + 1, updated_at = $2
			WHERE id = $1 AND status = 'approved'`, id, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		if err := insertEvent(ctx, tx, id, NewEvent{ActorID: actor, Type: domain.EventStarted}, at); err != nil {
			return err
		}
		out, err = get(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *campaignStore) Schedule(ctx context.Context, id, actor int64, scheduledAt, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'scheduled', scheduled_at = $2,
			version = version + 1, updated_at = $3
			WHERE id = $1 AND status = 'approved'`, id, scheduledAt, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		ev := NewEvent{ActorID: actor, Type: domain.EventScheduled,
			Payload: map[string]string{"scheduled_at": scheduledAt.UTC().Format(time.RFC3339)}}
		if err := insertEvent(ctx, tx, id, ev, at); err != nil {
			return err
		}
		out, err = get(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *campaignStore) Stop(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = 'stopped', stopped_by = $2, stopped_at = $3,
			version = version + 1, updated_at = $3
			WHERE id = $1 AND status IN ('sending', 'scheduled', 'paused')`, id, actor, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		tag, err = tx.Exec(ctx, `UPDATE deliveries SET status = 'cancelled', updated_at = $2
			WHERE campaign_id = $1 AND status = 'pending'`, id, at)
		if err != nil {
			return err
		}
		ev := NewEvent{ActorID: actor, Type: domain.EventStopped, Payload: map[string]int64{"cancelled": tag.RowsAffected()}}
		if err := insertEvent(ctx, tx, id, ev, at); err != nil {
			return err
		}
		out, err = get(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *campaignStore) Pause(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error) {
	return s.setSendStatus(ctx, id, actor, at, domain.StatusSending, domain.StatusPaused, domain.EventPaused)
}

func (s *campaignStore) Resume(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error) {
	return s.setSendStatus(ctx, id, actor, at, domain.StatusPaused, domain.StatusSending, domain.EventResumed)
}

// setSendStatus durumu from'dan to'ya kosullu gecirir ve olayi yazar; delivery
// satirlarina dokunmaz.
func (s *campaignStore) setSendStatus(ctx context.Context, id, actor int64, at time.Time, from, to, event string) (domain.Campaign, error) {
	var out domain.Campaign
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET status = $2, version = version + 1, updated_at = $4
			WHERE id = $1 AND status = $3`, id, to, from, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		if err := insertEvent(ctx, tx, id, NewEvent{ActorID: actor, Type: event}, at); err != nil {
			return err
		}
		out, err = get(ctx, tx, id)
		return err
	})
	return out, err
}

// replaceContents kampanyanin icerik satirlarini verilenlerle degistirir. Uc
// alani da nil olan satir yazilmaz.
func replaceContents(ctx context.Context, tx pgx.Tx, id int64, cs []domain.Content) error {
	if _, err := tx.Exec(ctx, `DELETE FROM campaign_contents WHERE campaign_id = $1`, id); err != nil {
		return err
	}
	for _, ct := range cs {
		if ct.SMSBody == nil && ct.EmailSubject == nil && ct.EmailBody == nil {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO campaign_contents (campaign_id, language, variant, sms_body,
			email_subject, email_body) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, ct.Language, ct.Variant, ct.SMSBody, ct.EmailSubject, ct.EmailBody); err != nil {
			return err
		}
	}
	return nil
}

func insertEvent(ctx context.Context, tx pgx.Tx, campaignID int64, ev NewEvent, at time.Time) error {
	payload := []byte(`{}`)
	if ev.Payload != nil {
		b, err := json.Marshal(ev.Payload)
		if err != nil {
			return err
		}
		payload = b
	}
	var actor any
	if ev.ActorID != 0 {
		actor = ev.ActorID
	}
	_, err := tx.Exec(ctx, `INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
		VALUES ($1, $2, $3, $4, $5)`, campaignID, actor, ev.Type, string(payload), at)
	return err
}

func (s *campaignStore) Events(ctx context.Context, id int64) ([]domain.CampaignEvent, error) {
	rows, err := s.pool.Query(ctx, `SELECT e.id, e.campaign_id, e.actor_id, coalesce(u.name, ''),
		e.type, e.payload, e.created_at
		FROM campaign_events e LEFT JOIN users u ON u.id = e.actor_id
		WHERE e.campaign_id = $1 ORDER BY e.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.CampaignEvent{}
	for rows.Next() {
		var e domain.CampaignEvent
		var payload []byte
		if err := rows.Scan(&e.ID, &e.CampaignID, &e.ActorID, &e.ActorName, &e.Type, &payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Payload = payload
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *campaignStore) AddGenerations(ctx context.Context, campaignID int64, atts []llm.Attempt, at time.Time) error {
	if len(atts) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, a := range atts {
			input := a.Input
			if len(input) == 0 {
				input = json.RawMessage(`{}`)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO llm_generations (campaign_id, kind, attempt, llm_mode,
				model_requested, model_actual, prompt_version, input, raw_output, stop_reason, validation_status,
				validation_errors, input_tokens, output_tokens, latency_ms, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
				campaignID, string(a.Kind), a.Number, a.Mode, a.ModelRequested, a.ModelActual, a.PromptVersion,
				string(input), a.RawOutput, string(a.StopReason), a.ValidationStatus, jsonParam(a.ValidationErrors),
				a.InputTokens, a.OutputTokens, a.Latency.Milliseconds(), at); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *campaignStore) CountGenerations(ctx context.Context, campaignID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM llm_generations WHERE campaign_id = $1`, campaignID).Scan(&n)
	return n, err
}

func (s *campaignStore) Count(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM campaigns`).Scan(&n)
	return n, err
}
