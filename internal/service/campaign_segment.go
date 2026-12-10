package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// SuggestionInvalidError: oneri yok ya da mevcut segmentle birlikte gecersiz.
// Kampanya degismez.
type SuggestionInvalidError struct {
	Errors segment.Errors
}

func (e *SuggestionInvalidError) Error() string {
	return fmt.Sprintf("oneri kabul edilemez: %d hata", len(e.Errors))
}

// GenerateSegment kampanyanin brief'inden segment uretir (bolum 9.1). Denemeler
// sonuc ne olursa olsun once llm_generations'a yazilir (D19); kampanya sonra,
// cagri basladigindaki surum kosuluyla yazilir. Arada kampanya duzenlendiyse
// sonuc atilir ve ErrVersionConflict doner.
func (s *CampaignService) GenerateSegment(ctx context.Context, u domain.User, id int64, version int) (domain.Campaign, error) {
	orig, err := s.editable(ctx, u, id, version)
	if err != nil {
		return domain.Campaign{}, err
	}
	if err := validateBrief(orig.Brief); err != nil {
		return domain.Campaign{}, err
	}
	if s.seg == nil {
		return domain.Campaign{}, errors.New("segment generator yok")
	}

	out, genErr := s.seg.Generate(ctx, orig.Brief)
	// Kullanici vazgecse de denemeler yazilir.
	if err := s.store.AddGenerations(context.WithoutCancel(ctx), orig.ID, out.Attempts, s.clk.Now()); err != nil {
		return domain.Campaign{}, err
	}
	if genErr != nil {
		return domain.Campaign{}, genErr
	}
	for _, d := range out.Dropped {
		codes := make([]string, len(d.Errors))
		for i, e := range d.Errors {
			codes[i] = e.Code
		}
		// Brief ve oneri metni loglanmaz; indeks ve kodlar yeter (bolum 9.4).
		s.log.Warn("gecersiz oneri dusuruldu", "campaign_id", orig.ID, "index", d.Index, "codes", codes)
	}

	c := orig
	if c.Segment, err = json.Marshal(out.Output.Segment); err != nil {
		return domain.Campaign{}, err
	}
	unmapped := out.Output.Unmapped
	if unmapped == nil {
		unmapped = []segment.Unmapped{}
	}
	if c.Unmapped, err = json.Marshal(unmapped); err != nil {
		return domain.Campaign{}, err
	}
	if c.Name == "" {
		c.Name = out.Output.CampaignName
	}
	if err := s.afterSegmentChange(ctx, &c); err != nil {
		return domain.Campaign{}, err
	}
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventSegmentGenerated, Payload: map[string]any{
		"attempts": len(out.Attempts), "unmapped": len(unmapped), "dropped_suggestions": len(out.Dropped),
	}})
}

// AcceptSuggestion unmapped[index]'in onerisini segmente ekler (D5). Kayitli
// oneri yeniden dogrulanir: mevcut kosullarla birlikte segment.Parse'tan gecmezse
// hicbir sey degismez.
func (s *CampaignService) AcceptSuggestion(ctx context.Context, u domain.User, id int64, index, version int) (domain.Campaign, error) {
	orig, err := s.editable(ctx, u, id, version)
	if err != nil {
		return domain.Campaign{}, err
	}
	var items []struct {
		Phrase     string          `json:"phrase"`
		Reason     string          `json:"reason"`
		Suggestion json.RawMessage `json:"suggestion"`
	}
	if err := json.Unmarshal(orig.Unmapped, &items); err != nil {
		return domain.Campaign{}, fmt.Errorf("unmapped okunamadi: %w", err)
	}
	if index < 0 || index >= len(items) {
		return domain.Campaign{}, &ValidationError{Fields: map[string]string{"index": "boyle bir anlasilmayan ifade yok"}}
	}
	item := items[index]
	if len(item.Suggestion) == 0 || string(item.Suggestion) == "null" {
		return domain.Campaign{}, &SuggestionInvalidError{Errors: segment.Errors{{Path: "suggestion", Code: "missing", Message: "no suggestion"}}}
	}
	var seg struct {
		Conditions []json.RawMessage `json:"conditions"`
	}
	if err := json.Unmarshal(orig.Segment, &seg); err != nil || len(seg.Conditions) == 0 {
		return domain.Campaign{}, &SuggestionInvalidError{Errors: segment.Errors{{Path: "segment", Code: "missing", Message: "no segment"}}}
	}
	seg.Conditions = append(seg.Conditions, item.Suggestion)
	raw, err := json.Marshal(seg)
	if err != nil {
		return domain.Campaign{}, err
	}
	v, errs := segment.Parse(raw)
	if len(errs) > 0 {
		return domain.Campaign{}, &SuggestionInvalidError{Errors: errs}
	}

	c := orig
	if c.Segment, err = json.Marshal(v); err != nil {
		return domain.Campaign{}, err
	}
	rest := append(items[:index:index], items[index+1:]...)
	if c.Unmapped, err = json.Marshal(rest); err != nil {
		return domain.Campaign{}, err
	}
	if err := s.afterSegmentChange(ctx, &c); err != nil {
		return domain.Campaign{}, err
	}
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventSuggestionAccepted,
		Payload: map[string]any{"phrase": item.Phrase}})
}

// RuleInvalidError: elle yazilan kural katalogla uyusmuyor (D72). Kampanya degismez.
type RuleInvalidError struct {
	Errors segment.Errors
}

func (e *RuleInvalidError) Error() string {
	return fmt.Sprintf("kural gecersiz: %d hata", len(e.Errors))
}

// EditSegment kurali elle yazar (D72). Kural LLM ciktisiyla ayni dogrulamadan
// (segment.Parse) gecer; SQL'i yine derleyici uretir. Segment yokken de calisir:
// pazarlamaci kurali sifirdan kurabilir. Anlasilmayan ifadeler silinmez; onlari
// pazarlamaci DismissUnmapped ile acikca kapatir (D5).
func (s *CampaignService) EditSegment(ctx context.Context, u domain.User, id int64, version int, raw json.RawMessage) (domain.Campaign, error) {
	orig, err := s.editable(ctx, u, id, version)
	if err != nil {
		return domain.Campaign{}, err
	}
	v, errs := segment.Parse(raw)
	if len(errs) > 0 {
		return domain.Campaign{}, &RuleInvalidError{Errors: errs}
	}
	c := orig
	if c.Segment, err = json.Marshal(v); err != nil {
		return domain.Campaign{}, err
	}
	// Ayni kural tekrar kaydedilirse hicbir sey degismez: surum artmaz, icerik
	// eskimez, olay yazilmaz.
	if old, oerrs := segment.Parse(orig.Segment); len(oerrs) == 0 && len(orig.Segment) > 0 {
		if prev, err := json.Marshal(old); err == nil && string(prev) == string(c.Segment) {
			return orig, nil
		}
	}
	if len(c.Unmapped) == 0 || string(c.Unmapped) == "null" {
		c.Unmapped = json.RawMessage(`[]`)
	}
	if err := s.afterSegmentChange(ctx, &c); err != nil {
		return domain.Campaign{}, err
	}
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventSegmentEdited,
		Payload: map[string]any{"conditions": len(v.Segment().Conditions)}})
}

// DismissUnmapped anlasilmayan bir ifadeyi kapatir: pazarlamaci ifadeyi kurali
// elle duzenleyerek karsiladigini onaylar (D72). Kapatma bir insan eylemidir ve
// olay olarak gecmise yazilir; sessiz atlama yoktur (D5).
func (s *CampaignService) DismissUnmapped(ctx context.Context, u domain.User, id int64, index, version int) (domain.Campaign, error) {
	orig, err := s.editable(ctx, u, id, version)
	if err != nil {
		return domain.Campaign{}, err
	}
	var items []json.RawMessage
	if len(orig.Unmapped) > 0 {
		if err := json.Unmarshal(orig.Unmapped, &items); err != nil {
			return domain.Campaign{}, fmt.Errorf("unmapped okunamadi: %w", err)
		}
	}
	if index < 0 || index >= len(items) {
		return domain.Campaign{}, &ValidationError{Fields: map[string]string{"index": "boyle bir anlasilmayan ifade yok"}}
	}
	var item struct {
		Phrase string `json:"phrase"`
	}
	if err := json.Unmarshal(items[index], &item); err != nil {
		return domain.Campaign{}, fmt.Errorf("unmapped okunamadi: %w", err)
	}
	c := orig
	rest := append(items[:index:index], items[index+1:]...)
	if c.Unmapped, err = json.Marshal(rest); err != nil {
		return domain.Campaign{}, err
	}
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventUnmappedDismissed,
		Payload: map[string]any{"phrase": item.Phrase}})
}

// afterSegmentChange segment degisince aciklamayi ve kitleyi yeniler; icerik
// varsa "eski" isaretler ve yeni kitlenin uzunluklarina gore yeniden dogrular (D36, D20).
func (s *CampaignService) afterSegmentChange(ctx context.Context, c *domain.Campaign) error {
	// Yeni segmentin kitlesi bastan cikarilir; diller de yeniden hesaplanir (D66).
	c.Audience = nil
	if err := s.refreshAudience(ctx, c); err != nil {
		return err
	}
	if c.HasContent() {
		c.ContentStale = true
	}
	return s.revalidateContent(ctx, c)
}
