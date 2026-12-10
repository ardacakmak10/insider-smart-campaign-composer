package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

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

type campaignStore struct{ db *gorm.DB }

func NewCampaignStore(db *gorm.DB) CampaignStore { return &campaignStore{db: db} }

// usedContentsJSON onay anlik goruntusundeki icerik listesidir: yalnizca
// gonderimde kullanilan dil (@languages) x varyant (@variants) satirlari, dil
// sirasiyla (tr, en) ve varyantla (D66, D67). campaigns'in takma adi "c" olmalidir.
const usedContentsJSON = `coalesce((SELECT jsonb_agg(jsonb_build_object(
		'language', cc.language, 'variant', cc.variant, 'sms_body', cc.sms_body,
		'email_subject', cc.email_subject, 'email_body', cc.email_body)
		ORDER BY array_position(ARRAY['tr', 'en'], cc.language), cc.variant)
	FROM campaign_contents cc
	WHERE cc.campaign_id = c.id AND cc.language = ANY(@languages) AND cc.variant = ANY(@variants)), '[]'::jsonb)`

// withCampaign kampanya okumalarinin ortak kurulumudur: olusturanin adi
// (Creator) ve icerik satirlari dil sirasiyla (tr, en) ve varyantla.
func withCampaign(tx *gorm.DB) *gorm.DB {
	return tx.Joins("Creator").Preload("Contents", func(db *gorm.DB) *gorm.DB {
		return db.Order("array_position(ARRAY['tr', 'en'], language), variant")
	})
}

func get(tx *gorm.DB, id int64) (domain.Campaign, error) {
	var row campaignRow
	if err := withCampaign(tx).Where("campaigns.id = ?", id).Take(&row).Error; err != nil {
		return domain.Campaign{}, notFound(err)
	}
	return row.domain()
}

func (s *campaignStore) Get(ctx context.Context, id int64) (domain.Campaign, error) {
	return get(s.db.WithContext(ctx), id)
}

func (s *campaignStore) List(ctx context.Context, status string) ([]domain.Campaign, error) {
	q := withCampaign(s.db.WithContext(ctx)).Order("campaigns.updated_at DESC, campaigns.id DESC")
	if status != "" {
		q = q.Where("campaigns.status = ?", status)
	}
	var rows []campaignRow
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Campaign, 0, len(rows))
	for _, r := range rows {
		c, err := r.domain()
		if err != nil {
			return nil, err
		}
		out = append(out, c)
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
	var progress []struct {
		CampaignID  int64
		Total, Done int
	}
	err := s.db.WithContext(ctx).Model(&deliveryRow{}).
		Select(`campaign_id, count(*) AS total,
			count(*) FILTER (WHERE status IN ('sent', 'failed', 'skipped_no_consent', 'cancelled', 'unknown')) AS done`).
		Where("campaign_id IN ?", ids).Group("campaign_id").Scan(&progress).Error
	if err != nil {
		return err
	}
	for _, id := range ids {
		cs[idx[id]].Progress = &domain.Progress{}
	}
	for _, p := range progress {
		*cs[idx[p.CampaignID]].Progress = domain.Progress{Total: p.Total, Done: p.Done}
	}
	return nil
}

// change bir kampanya degisikligini tek transaction'da calistirir: update
// kosullu yazar (hicbir satir etkilenmezse ErrConflict), olay yazilir ve
// kampanyanin son hali doner.
func (s *campaignStore) change(ctx context.Context, id int64, update func(tx *gorm.DB) (*gorm.DB, error), ev func() NewEvent, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res, err := update(tx)
		if err != nil {
			return err
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrConflict
		}
		if err := insertEvent(tx, id, ev(), at); err != nil {
			return err
		}
		out, err = get(tx, id)
		return err
	})
	return out, err
}

func (s *campaignStore) Create(ctx context.Context, c domain.Campaign, ev NewEvent, at time.Time) (domain.Campaign, error) {
	var out domain.Campaign
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := campaignRow{Name: c.Name, CreatedBy: c.CreatedBy, CreatedAt: at, UpdatedAt: at,
			Channels: textArray(c.Channels), Brief: c.Brief}
		// Yalnizca bu kolonlar yazilir; digerleri tablonun varsayilanini alir.
		if err := tx.Select("Name", "CreatedBy", "CreatedAt", "UpdatedAt", "Channels", "Brief").Create(&row).Error; err != nil {
			return err
		}
		if err := insertEvent(tx, row.ID, ev, at); err != nil {
			return err
		}
		var err error
		out, err = get(tx, row.ID)
		return err
	})
	return out, err
}

func (s *campaignStore) Save(ctx context.Context, c domain.Campaign, expectVersion int, expectStatus string, ev NewEvent, at time.Time) (domain.Campaign, error) {
	var audience jsonb
	if c.Audience != nil {
		var err error
		if audience, err = jsonValue(c.Audience); err != nil {
			return domain.Campaign{}, err
		}
	}
	unmapped := jsonb(c.Unmapped)
	if len(unmapped) == 0 {
		unmapped = jsonb(`[]`)
	}
	update := func(tx *gorm.DB) (*gorm.DB, error) {
		res := tx.Model(&campaignRow{}).
			Where("id = ? AND version = ? AND status = ?", c.ID, expectVersion, expectStatus).
			Updates(map[string]any{
				"name": c.Name, "channels": textArray(c.Channels), "brief": c.Brief,
				"segment": jsonb(c.Segment), "unmapped": unmapped, "segment_description": c.SegmentDescription,
				"audience": audience, "content_errors": jsonb(c.ContentErrors), "content_stale": c.ContentStale,
				"status": c.Status, "submitted_at": c.SubmittedAt, "approved_by": c.ApprovedBy,
				"approved_at": c.ApprovedAt,
				// Onay geri alininca (approved_by NULL) onay anlik goruntusu de silinir.
				"approved_snapshot": gorm.Expr("CASE WHEN ?::bigint IS NULL THEN NULL ELSE approved_snapshot END", c.ApprovedBy),
				"rejected_by":       c.RejectedBy, "rejection_reason": c.RejectionReason, "ab_test": c.ABTest,
				"version": gorm.Expr("version + 1"), "updated_at": at,
			})
		if res.Error != nil || res.RowsAffected == 0 {
			return res, nil
		}
		return res, replaceContents(tx, c.ID, c.Contents)
	}
	return s.change(ctx, c.ID, update, func() NewEvent { return ev }, at)
}

// decided onay ve retin ortak kosuludur: surum tutmali ve durum pending_approval.
// Sahibi de karar verebilir (D64); yetki service'te kontrol edilir.
func decided(tx *gorm.DB, id int64, version int) *gorm.DB {
	return tx.Model(&campaignRow{}).Where("id = ? AND version = ? AND status = ?", id, version, domain.StatusPendingApproval)
}

func (s *campaignStore) Reject(ctx context.Context, id, actor int64, version int, reason string, at time.Time) (domain.Campaign, error) {
	return s.change(ctx, id, func(tx *gorm.DB) (*gorm.DB, error) {
		return decided(tx, id, version).Updates(map[string]any{
			"status": domain.StatusRejected, "rejected_by": actor, "rejection_reason": reason,
			"version": gorm.Expr("version + 1"), "updated_at": at,
		}), nil
	}, func() NewEvent {
		return NewEvent{ActorID: actor, Type: domain.EventRejected, Payload: map[string]string{"reason": reason}}
	}, at)
}

func (s *campaignStore) Approve(ctx context.Context, in ApproveInput) (domain.Campaign, error) {
	var payload map[string]any
	return s.change(ctx, in.ID, func(tx *gorm.DB) (*gorm.DB, error) {
		// Snapshot ayni UPDATE'te satirin kendisinden kurulur: onaylanan, o anki
		// satirdir; okuma ile yazma arasinda degisemez.
		res := tx.Exec(`UPDATE campaigns c SET status = 'approved', approved_by = @actor, approved_at = @at,
			approved_snapshot = jsonb_build_object(
				'segment', segment, 'segment_description', segment_description,
				'channels', to_jsonb(channels), 'contents', `+usedContentsJSON+`, 'audience', audience,
				'ab_test', ab_test),
			version = version + 1, updated_at = @at
			WHERE c.id = @id AND c.version = @version AND c.status = 'pending_approval'`,
			map[string]any{"id": in.ID, "actor": in.Actor, "at": in.At, "version": in.Version,
				"languages": textArray(in.Languages), "variants": textArray(in.Variants)})
		if res.Error != nil || res.RowsAffected == 0 {
			return res, nil
		}
		counts, variants, err := insertDeliveries(tx, in)
		if err != nil {
			return nil, err
		}
		payload = map[string]any{"deliveries": counts}
		if len(in.Variants) > 1 {
			payload["variants"] = variants
		}
		if in.SMS != nil {
			payload["sms"] = in.SMS
		}
		return res, nil
	}, func() NewEvent {
		return NewEvent{ActorID: in.Actor, Type: domain.EventApproved, Payload: payload}
	}, in.At)
}

func (s *campaignStore) Start(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error) {
	return s.change(ctx, id, func(tx *gorm.DB) (*gorm.DB, error) {
		return tx.Model(&campaignRow{}).Where("id = ? AND status = ?", id, domain.StatusApproved).
			Updates(map[string]any{"status": domain.StatusSending, "started_at": at,
				"version": gorm.Expr("version + 1"), "updated_at": at}), nil
	}, func() NewEvent { return NewEvent{ActorID: actor, Type: domain.EventStarted} }, at)
}

func (s *campaignStore) Schedule(ctx context.Context, id, actor int64, scheduledAt, at time.Time) (domain.Campaign, error) {
	return s.change(ctx, id, func(tx *gorm.DB) (*gorm.DB, error) {
		return tx.Model(&campaignRow{}).Where("id = ? AND status = ?", id, domain.StatusApproved).
			Updates(map[string]any{"status": domain.StatusScheduled, "scheduled_at": scheduledAt,
				"version": gorm.Expr("version + 1"), "updated_at": at}), nil
	}, func() NewEvent {
		return NewEvent{ActorID: actor, Type: domain.EventScheduled,
			Payload: map[string]string{"scheduled_at": scheduledAt.UTC().Format(time.RFC3339)}}
	}, at)
}

func (s *campaignStore) Stop(ctx context.Context, id, actor int64, at time.Time) (domain.Campaign, error) {
	var cancelled int64
	return s.change(ctx, id, func(tx *gorm.DB) (*gorm.DB, error) {
		res := tx.Model(&campaignRow{}).
			Where("id = ? AND status IN ?", id, []string{domain.StatusSending, domain.StatusScheduled, domain.StatusPaused}).
			Updates(map[string]any{"status": domain.StatusStopped, "stopped_by": actor, "stopped_at": at,
				"version": gorm.Expr("version + 1"), "updated_at": at})
		if res.Error != nil || res.RowsAffected == 0 {
			return res, nil
		}
		// Bekleyen satirlar iptal edilir; in_flight satirlar normal tamamlanir (D22).
		del := tx.Model(&deliveryRow{}).Where("campaign_id = ? AND status = ?", id, domain.DeliveryPending).
			Updates(map[string]any{"status": domain.DeliveryCancelled, "updated_at": at})
		if del.Error != nil {
			return nil, del.Error
		}
		cancelled = del.RowsAffected
		return res, nil
	}, func() NewEvent {
		return NewEvent{ActorID: actor, Type: domain.EventStopped, Payload: map[string]int64{"cancelled": cancelled}}
	}, at)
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
	return s.change(ctx, id, func(tx *gorm.DB) (*gorm.DB, error) {
		return tx.Model(&campaignRow{}).Where("id = ? AND status = ?", id, from).
			Updates(map[string]any{"status": to, "version": gorm.Expr("version + 1"), "updated_at": at}), nil
	}, func() NewEvent { return NewEvent{ActorID: actor, Type: event} }, at)
}

// replaceContents kampanyanin icerik satirlarini verilenlerle degistirir. Uc
// alani da nil olan satir yazilmaz.
func replaceContents(tx *gorm.DB, id int64, cs []domain.Content) error {
	if err := tx.Where("campaign_id = ?", id).Delete(&contentRow{}).Error; err != nil {
		return err
	}
	var rows []contentRow
	for _, ct := range cs {
		if ct.SMSBody == nil && ct.EmailSubject == nil && ct.EmailBody == nil {
			continue
		}
		rows = append(rows, contentRow{CampaignID: id, Language: ct.Language, Variant: ct.Variant,
			SMSBody: ct.SMSBody, EmailSubject: ct.EmailSubject, EmailBody: ct.EmailBody})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

func insertEvent(tx *gorm.DB, campaignID int64, ev NewEvent, at time.Time) error {
	payload := jsonb(`{}`)
	if ev.Payload != nil {
		var err error
		if payload, err = jsonValue(ev.Payload); err != nil {
			return err
		}
	}
	row := campaignEventRow{CampaignID: campaignID, Type: ev.Type, Payload: payload, CreatedAt: at}
	if ev.ActorID != 0 {
		row.ActorID = &ev.ActorID
	}
	return tx.Omit("Actor").Create(&row).Error
}

func (s *campaignStore) Events(ctx context.Context, id int64) ([]domain.CampaignEvent, error) {
	var rows []campaignEventRow
	err := s.db.WithContext(ctx).Joins("Actor").
		Where("campaign_events.campaign_id = ?", id).Order("campaign_events.id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.CampaignEvent, 0, len(rows))
	for _, r := range rows {
		e := domain.CampaignEvent{ID: r.ID, CampaignID: r.CampaignID, ActorID: r.ActorID, Type: r.Type,
			Payload: r.Payload.raw(), CreatedAt: r.CreatedAt}
		if r.Actor != nil {
			e.ActorName = r.Actor.Name
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *campaignStore) AddGenerations(ctx context.Context, campaignID int64, atts []llm.Attempt, at time.Time) error {
	if len(atts) == 0 {
		return nil
	}
	rows := make([]generationRow, len(atts))
	for i, a := range atts {
		input := jsonb(a.Input)
		if len(input) == 0 {
			input = jsonb(`{}`)
		}
		rows[i] = generationRow{CampaignID: campaignID, Kind: string(a.Kind), Attempt: a.Number, LLMMode: a.Mode,
			ModelRequested: a.ModelRequested, ModelActual: a.ModelActual, PromptVersion: a.PromptVersion,
			Input: input, RawOutput: a.RawOutput, StopReason: string(a.StopReason),
			ValidationStatus: a.ValidationStatus, ValidationErrors: jsonb(a.ValidationErrors),
			InputTokens: a.InputTokens, OutputTokens: a.OutputTokens, LatencyMs: a.Latency.Milliseconds(),
			CreatedAt: at}
	}
	// Tek INSERT, tek transaction: denemeler ya hep ya hic yazilir.
	return s.db.WithContext(ctx).Create(&rows).Error
}

func (s *campaignStore) CountGenerations(ctx context.Context, campaignID int64) (int, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&generationRow{}).Where("campaign_id = ?", campaignID).Count(&n).Error
	return int(n), err
}

func (s *campaignStore) Count(ctx context.Context) (int, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&campaignRow{}).Count(&n).Error
	return int(n), err
}
