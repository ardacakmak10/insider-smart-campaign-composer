package service

import (
	"context"
	"errors"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// ContentJob kontrolleri gecmis bir icerik uretimidir (bolum 9.2). Handler
// once PrepareContent'i cagirir; hata normal JSON hata olarak doner. Ancak
// ondan sonra SSE akisini acip Run'i cagirir.
type ContentJob struct {
	s    *CampaignService
	user domain.User
	orig domain.Campaign
	// fresh, orig'in yeniden sayilmis kitlesiyle kopyasidir: dil karisimi son sayimdan
	// beri degistiyse uretim guncel dilleri yazar ve kitleyi kaydeder.
	fresh   domain.Campaign
	lengths content.Lengths
}

// PrepareContent icerik uretiminin on kosullarini kontrol eder: yetki, durum,
// surum, gecerli segment ve bos unmapped.
func (s *CampaignService) PrepareContent(ctx context.Context, u domain.User, id int64, version int) (*ContentJob, error) {
	orig, err := s.editable(ctx, u, id, version)
	if err != nil {
		return nil, err
	}
	if err := validateBrief(orig.Brief); err != nil {
		return nil, err
	}
	v, ok := validSegment(orig)
	if !ok {
		return nil, &ValidationError{Fields: map[string]string{"segment": "once segment uretilmeli"}}
	}
	if unmappedCount(orig) > 0 {
		return nil, &ValidationError{Fields: map[string]string{"unmapped": "anlasilmayan ifadeler cozulmeli"}}
	}
	if s.con == nil {
		return nil, errors.New("content generator yok")
	}
	l, err := s.aud.PlaceholderLengths(ctx, v)
	if err != nil {
		return nil, err
	}
	fresh := orig
	if err := s.refreshAudience(ctx, &fresh); err != nil {
		return nil, err
	}
	return &ContentJob{s: s, user: u, orig: orig, fresh: fresh, lengths: l}, nil
}

// Run icerigi stream eder ve olaylari emit'e verir. Denemeler her durumda
// yazilir. done olayi kampanya kaydedildikten sonra, yeni surumle gider; kayit
// surum catismasina duserse done yerine error{version_conflict} gider.
func (j *ContentJob) Run(ctx context.Context, emit func(ContentEvent)) error {
	s, orig := j.s, j.orig
	langs := domain.RequiredLanguages(j.fresh.Audience)
	var done *ContentEvent
	out, genErr := s.con.Stream(ctx, ContentInput{
		Brief: orig.Brief, SegmentDescription: j.fresh.SegmentDescription, Channels: orig.Channels,
		Languages: langs, Variants: j.fresh.Variants(), Lengths: j.lengths,
	}, func(ev ContentEvent) {
		if ev.Type == EventDone {
			done = &ev
			return
		}
		emit(ev)
	})
	if err := s.store.AddGenerations(context.WithoutCancel(ctx), orig.ID, out.Attempts, s.clk.Now()); err != nil {
		emit(ContentEvent{Type: EventError, Code: "internal"})
		return err
	}
	if genErr != nil {
		return genErr // error olayini generator gonderdi
	}

	// Uretim gereken butun dil x varyantlari birlikte yazar; artik gerekmeyen satir silinir (D66, D67).
	c := j.fresh
	c.Contents = nil
	for _, lang := range langs {
		for _, variant := range c.Variants() {
			row := domain.Content{Language: lang, Variant: variant}
			for _, f := range content.Fields(c.Channels) {
				v := fieldOf(out.Contents[domain.Slot(lang, variant)], f)
				*contentField(&row, f) = &v
			}
			c.Contents = append(c.Contents, row)
		}
	}
	c.ContentStale = false
	errs := out.Errors
	if err := setContentErrors(&c, errs); err != nil {
		return err
	}
	saved, err := s.save(ctx, c, orig, repository.NewEvent{ActorID: j.user.ID, Type: domain.EventContentGenerated,
		Payload: map[string]any{"valid": len(out.Errors) == 0, "attempts": len(out.Attempts)}})
	if err != nil {
		code := "internal"
		if errors.Is(err, ErrVersionConflict) {
			code = "version_conflict"
		}
		emit(ContentEvent{Type: EventError, Code: code})
		return err
	}
	if done == nil {
		done = &ContentEvent{Type: EventDone, Valid: len(errs) == 0, Errors: errs}
	}
	done.Version = saved.Version
	emit(*done)
	return nil
}

func fieldOf(c content.Content, f string) string {
	switch f {
	case content.FieldSMSBody:
		return c.SMSBody
	case content.FieldEmailSubject:
		return c.EmailSubject
	default:
		return c.EmailBody
	}
}
