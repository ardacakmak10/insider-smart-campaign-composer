package service

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// MaxRejectionReasonRunes ret gerekcesinin en fazla karakter sayisidir.
const MaxRejectionReasonRunes = 500

// CampaignService kampanya akisinin is kurallaridir: yetki (D21), durum
// makinesi ve degisiklik sonrasi gecerlilik (bolum 7, D36), onaya gonderme
// kosullari ve onay (D2, D64). Yazma repository'de, surum ve durum
// kosuluyla yapilir.
type CampaignService struct {
	store repository.CampaignStore
	aud   *AudienceService
	seg   *SegmentGenerator
	con   *ContentGenerator
	clk   clock.Clock
	log   *slog.Logger
}

func NewCampaignService(store repository.CampaignStore, aud *AudienceService, seg *SegmentGenerator,
	con *ContentGenerator, clk clock.Clock, log *slog.Logger) *CampaignService {
	return &CampaignService{store: store, aud: aud, seg: seg, con: con, clk: clk, log: log}
}

// CampaignView kampanya detayidir. PlaceholderMax arayuzdeki canli sayacin
// her placeholder icin saydigi uzunluktur (D20).
type CampaignView struct {
	domain.Campaign
	PlaceholderMax content.Lengths `json:"placeholder_max"`
}

type CreateInput struct {
	Channels []string
	Brief    string
}

// EditInput PATCH govdesidir; nil alan degismez. Channels nil ise degismez,
// bos dizi ise "son kanal kaldirilamaz" hatasidir.
type EditInput struct {
	Version  int
	Name     *string
	Brief    *string
	Channels []string
	// ABTest A/B testini acar ya da kapatir; kapatmak B satirlarini siler (D67).
	ABTest   *bool
	Contents []ContentEdit
}

// ContentEdit bir dil x varyantin metin duzenlemesidir; nil alan degismez (D66).
// Variant bossa A'dir (D67).
type ContentEdit struct {
	Language     string
	Variant      string
	SMSBody      *string
	EmailSubject *string
	EmailBody    *string
}

func (s *CampaignService) Create(ctx context.Context, u domain.User, in CreateInput) (domain.Campaign, error) {
	if !canCreate(u) {
		return domain.Campaign{}, ErrForbidden
	}
	chans, err := canonicalChannels(in.Channels)
	if err != nil {
		return domain.Campaign{}, err
	}
	if err := checkBriefLength(in.Brief); err != nil {
		return domain.Campaign{}, err
	}
	return s.store.Create(ctx, domain.Campaign{CreatedBy: u.ID, Channels: chans, Brief: in.Brief},
		repository.NewEvent{ActorID: u.ID, Type: domain.EventCreated}, s.clk.Now())
}

func (s *CampaignService) Get(ctx context.Context, id int64) (CampaignView, error) {
	c, err := s.load(ctx, id)
	if err != nil {
		return CampaignView{}, err
	}
	var l content.Lengths
	if v, ok := validSegment(c); ok {
		if l, err = s.aud.PlaceholderLengths(ctx, v); err != nil {
			return CampaignView{}, err
		}
	}
	return CampaignView{Campaign: c, PlaceholderMax: content.EffectiveLengths(l)}, nil
}

func (s *CampaignService) List(ctx context.Context, status string) ([]domain.Campaign, error) {
	if status != "" && !slices.Contains(domain.Statuses(), status) {
		return nil, &ValidationError{Fields: map[string]string{"status": "gecersiz"}}
	}
	return s.store.List(ctx, status)
}

func (s *CampaignService) Events(ctx context.Context, id int64) ([]domain.CampaignEvent, error) {
	if _, err := s.load(ctx, id); err != nil {
		return nil, err
	}
	return s.store.Events(ctx, id)
}

// Edit bolum 7'deki gecerlilik tablosunu uygular.
func (s *CampaignService) Edit(ctx context.Context, u domain.User, id int64, in EditInput) (domain.Campaign, error) {
	orig, err := s.editable(ctx, u, id, in.Version)
	if err != nil {
		return domain.Campaign{}, err
	}
	c := orig
	// Satirlar kopyalanir: alanlar isaretci degistirilerek yazilir, orig'in satirlari degismez.
	c.Contents = slices.Clone(orig.Contents)
	var fields, cleared []string

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if utf8.RuneCountInString(name) > segment.MaxCampaignNameRunes {
			return domain.Campaign{}, &ValidationError{Fields: map[string]string{"name": fmt.Sprintf("en fazla %d karakter", segment.MaxCampaignNameRunes)}}
		}
		if name != c.Name {
			c.Name = name
			fields = append(fields, "name")
		}
	}

	if in.Brief != nil {
		if err := checkBriefLength(*in.Brief); err != nil {
			return domain.Campaign{}, err
		}
		if *in.Brief != c.Brief {
			fields = append(fields, "brief")
			c.Brief = *in.Brief
			if c.Segment != nil {
				cleared = append(cleared, "segment")
			}
			if c.HasContent() {
				cleared = append(cleared, "content")
			}
			clearSegment(&c)
			clearContent(&c)
		}
	}

	contentTouched := false
	if in.Channels != nil {
		chans, err := canonicalChannels(in.Channels)
		if err != nil {
			return domain.Campaign{}, err
		}
		if !slices.Equal(chans, c.Channels) {
			fields = append(fields, "channels")
			c.Channels = chans
			dropUnselectedContent(&c)
			contentTouched = true
			if err := s.refreshAudience(ctx, &c); err != nil {
				return domain.Campaign{}, err
			}
		}
	}

	if in.ABTest != nil && *in.ABTest != c.ABTest {
		c.ABTest = *in.ABTest
		fields = append(fields, "ab_test")
		if !c.ABTest {
			c.Contents = slices.DeleteFunc(c.Contents, func(ct domain.Content) bool { return ct.Variant == domain.VariantB })
			contentTouched = true
		}
	}

	for _, e := range in.Contents {
		if !slices.Contains(domain.RequiredLanguages(c.Audience), e.Language) {
			return domain.Campaign{}, &ValidationError{Fields: map[string]string{"contents": "bu dil kitlede yok"}}
		}
		variant := e.Variant
		if variant == "" {
			variant = domain.VariantA
		}
		if variant != domain.VariantA && variant != domain.VariantB {
			return domain.Campaign{}, &ValidationError{Fields: map[string]string{"contents": "gecersiz varyant"}}
		}
		if variant == domain.VariantB && !c.ABTest {
			return domain.Campaign{}, &ValidationError{Fields: map[string]string{"contents": "A/B testi kapali"}}
		}
		row := c.EnsureContentAt(e.Language, variant)
		for _, f := range []struct {
			name string
			val  *string
		}{
			{content.FieldSMSBody, e.SMSBody},
			{content.FieldEmailSubject, e.EmailSubject},
			{content.FieldEmailBody, e.EmailBody},
		} {
			if f.val == nil {
				continue
			}
			path := domain.Slot(e.Language, variant) + "." + f.name
			if !slices.Contains(content.Fields(c.Channels), f.name) {
				return domain.Campaign{}, &ValidationError{Fields: map[string]string{path: "bu kanal secili degil"}}
			}
			dst := contentField(row, f.name)
			if *dst != nil && **dst == *f.val {
				continue
			}
			v := *f.val
			*dst = &v
			fields = append(fields, path)
			contentTouched = true
		}
	}
	if contentTouched {
		if err := s.revalidateContent(ctx, &c); err != nil {
			return domain.Campaign{}, err
		}
	}

	if len(fields) == 0 {
		// Hicbir deger degismedi: surum, durum ve gecmis oldugu gibi kalir.
		// Aksi halde onay bekleyen kampanya bos bir kayitla taslaga donerdi.
		return orig, nil
	}
	payload := map[string]any{"fields": fields}
	if len(cleared) > 0 {
		payload["cleared"] = cleared
	}
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventEdited, Payload: payload})
}

// ConfirmContent segment degistikten sonra icerigi "hala uygun" sayar (D36).
func (s *CampaignService) ConfirmContent(ctx context.Context, u domain.User, id int64, version int) (domain.Campaign, error) {
	orig, err := s.editable(ctx, u, id, version)
	if err != nil {
		return domain.Campaign{}, err
	}
	if !orig.ContentStale {
		return domain.Campaign{}, ErrInvalidState
	}
	// Yeni eklenen bir dilin metni yoksa icerik "hala uygun" sayilamaz; tek yol yeniden uretmek (D66).
	for _, lang := range domain.RequiredLanguages(orig.Audience) {
		if orig.ContentFor(lang) == nil {
			return domain.Campaign{}, ErrInvalidState
		}
	}
	c := orig
	c.ContentStale = false
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventContentConfirmed})
}

// Submit kosullari kontrol eder ve kampanyayi onaya gonderir. Kitle once
// yeniden hesaplanir (D37); engelleyen tum nedenler birlikte doner.
func (s *CampaignService) Submit(ctx context.Context, u domain.User, id int64, version int) (domain.Campaign, error) {
	orig, err := s.load(ctx, id)
	if err != nil {
		return domain.Campaign{}, err
	}
	if !canEdit(u, orig) {
		return domain.Campaign{}, ErrForbidden
	}
	if orig.Status != domain.StatusDraft {
		return domain.Campaign{}, ErrInvalidState
	}
	if orig.Version != version {
		return domain.Campaign{}, ErrVersionConflict
	}
	c := orig
	if err := s.refreshAudience(ctx, &c); err != nil {
		return domain.Campaign{}, err
	}

	reasons := map[string]string{}
	if _, ok := validSegment(c); !ok {
		reasons["segment"] = BlockMissing
	}
	if unmappedCount(c) > 0 {
		reasons["unmapped"] = BlockNotEmpty
	}
	switch {
	case !contentComplete(c):
		reasons["content"] = BlockMissing
	case len(c.ContentErrors) > 0:
		reasons["content"] = BlockInvalid
	case c.ContentStale:
		reasons["content"] = BlockStale
	}
	if c.Audience != nil {
		for _, ch := range c.Channels {
			if c.Audience.Channels[ch].Eligible == 0 {
				reasons["audience."+ch] = BlockEmpty
			}
		}
	}
	if len(reasons) > 0 {
		return domain.Campaign{}, &SubmitBlockedError{Reasons: reasons}
	}

	now := s.clk.Now()
	c.Status = domain.StatusPendingApproval
	c.SubmittedAt = &now
	return s.save(ctx, c, orig, repository.NewEvent{ActorID: u.ID, Type: domain.EventSubmitted,
		Payload: map[string]any{"audience": c.Audience}})
}

// Approve ve Reject onaylayicinin inceledigi surumu alir: arada kampanya
// duzenlenip yeniden gonderildiyse karar reddedilir (D53).
func (s *CampaignService) Approve(ctx context.Context, u domain.User, id int64, version int) (domain.Campaign, error) {
	return s.decide(ctx, u, id, version, true, "")
}

func (s *CampaignService) Reject(ctx context.Context, u domain.User, id int64, version int, reason string) (domain.Campaign, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > MaxRejectionReasonRunes {
		return domain.Campaign{}, &ValidationError{Fields: map[string]string{
			"reason": fmt.Sprintf("bos olamaz, en fazla %d karakter", MaxRejectionReasonRunes)}}
	}
	return s.decide(ctx, u, id, version, false, reason)
}

// Start onaylanmis kampanyanin gonderimini baslatir. Surume bagli degildir:
// onaydan sonra kampanyanin icerigi degisemez (D55).
func (s *CampaignService) Start(ctx context.Context, u domain.User, id int64) (domain.Campaign, error) {
	return s.transition(ctx, u, id, canStart, []string{domain.StatusApproved}, s.store.Start)
}

// maxScheduleAhead zamanlamanin en uzak noktasidir (bolum 7, D44).
const maxScheduleAhead = 30 * 24 * time.Hour

// Schedule onaylanmis kampanyayi ileri bir saate zamanlar; yetki Start ile aynidir.
// Saat gelecekte ve en fazla 30 gun sonra olmali.
func (s *CampaignService) Schedule(ctx context.Context, u domain.User, id int64, at time.Time) (domain.Campaign, error) {
	// Saat, yetki ve durumdan sonra bakilir: 403/404/409 gizlenmez.
	return s.transition(ctx, u, id, canStart, []string{domain.StatusApproved},
		func(ctx context.Context, id, actor int64, now time.Time) (domain.Campaign, error) {
			switch {
			case !at.After(now):
				return domain.Campaign{}, &ValidationError{Fields: map[string]string{"scheduled_at": "gecmis"}}
			case at.After(now.Add(maxScheduleAhead)):
				return domain.Campaign{}, &ValidationError{Fields: map[string]string{"scheduled_at": "en fazla 30 gun"}}
			}
			return s.store.Schedule(ctx, id, actor, at.UTC(), now)
		})
}

// Stop gonderimi, zamanlamayi ya da duraklatilmis gonderimi iptal eder; yeniden
// baslatilamaz (D22, D65).
func (s *CampaignService) Stop(ctx context.Context, u domain.User, id int64) (domain.Campaign, error) {
	return s.transition(ctx, u, id, canStop,
		[]string{domain.StatusSending, domain.StatusScheduled, domain.StatusPaused}, s.store.Stop)
}

// Pause gonderimi duraklatir; bekleyen mesajlar kalir (D65). Yetki durdurmayla ayni.
func (s *CampaignService) Pause(ctx context.Context, u domain.User, id int64) (domain.Campaign, error) {
	return s.transition(ctx, u, id, canStop, []string{domain.StatusSending}, s.store.Pause)
}

// Resume duraklatilmis gonderimi ayni satirlarla surdurur (D65).
func (s *CampaignService) Resume(ctx context.Context, u domain.User, id int64) (domain.Campaign, error) {
	return s.transition(ctx, u, id, canStop, []string{domain.StatusPaused}, s.store.Resume)
}

// transition gonderim gecislerinin ortak kontroludur: yetki, durum, sonra
// store'un kosullu UPDATE'i. Kosul tutmazsa arada durum degismistir.
func (s *CampaignService) transition(ctx context.Context, u domain.User, id int64,
	allowed func(domain.User, domain.Campaign) bool, from []string,
	apply func(context.Context, int64, int64, time.Time) (domain.Campaign, error)) (domain.Campaign, error) {
	c, err := s.load(ctx, id)
	if err != nil {
		return domain.Campaign{}, err
	}
	if !allowed(u, c) {
		return domain.Campaign{}, ErrForbidden
	}
	if !slices.Contains(from, c.Status) {
		return domain.Campaign{}, ErrInvalidState
	}
	out, err := apply(ctx, id, u.ID, s.clk.Now())
	if errors.Is(err, repository.ErrConflict) {
		return domain.Campaign{}, ErrInvalidState
	}
	return out, err
}

// decide onay ve reddi yapar. Asil garanti store'un kosullu
// UPDATE'idir; buradaki kontroller dogru hata kodunu vermek icindir.
func (s *CampaignService) decide(ctx context.Context, u domain.User, id int64, version int, approve bool, reason string) (domain.Campaign, error) {
	c, err := s.load(ctx, id)
	if err != nil {
		return domain.Campaign{}, err
	}
	if !canDecide(u, c) {
		return domain.Campaign{}, ErrForbidden
	}
	if c.Status != domain.StatusPendingApproval {
		return domain.Campaign{}, ErrInvalidState
	}
	if c.Version != version {
		return domain.Campaign{}, ErrVersionConflict
	}
	at := s.clk.Now()
	var out domain.Campaign
	if approve {
		out, err = s.approve(ctx, u, c, at)
	} else {
		out, err = s.store.Reject(ctx, id, u.ID, version, reason, at)
	}
	if errors.Is(err, repository.ErrConflict) {
		// Arada baska biri karar verdi ya da kampanya duzenlendi.
		if now, lerr := s.load(ctx, id); lerr == nil && now.Status == domain.StatusPendingApproval {
			return domain.Campaign{}, ErrVersionConflict
		}
		return domain.Campaign{}, ErrInvalidState
	}
	return out, err
}

// approve kampanyayi onaylar ve her izinli alicinin mesajini onay anindaki
// kitleyle render eder (D20'nin ikinci kontrolu). c, surumu kontrol edilmis
// kampanyadir; store ayni surum kosuluyla yazdigi icin render edilen icerik
// onaylanan icerikle aynidir.
func (s *CampaignService) approve(ctx context.Context, u domain.User, c domain.Campaign, at time.Time) (domain.Campaign, error) {
	v, ok := validSegment(c)
	if !ok {
		return domain.Campaign{}, ErrInvalidState
	}
	var sms *repository.SMSSummary
	if slices.Contains(c.Channels, domain.ChannelSMS) {
		l, err := s.aud.PlaceholderLengths(ctx, v)
		if err != nil {
			return domain.Campaign{}, err
		}
		sms = smsSummary(c, l)
	}
	render := renderer(c)
	if sms != nil {
		// Kesin toplam: render edilen her SMS'in gercek parca sayisi (placeholder yok).
		base := render
		render = func(r repository.Recipient) (repository.NewDelivery, error) {
			d, err := base(r)
			if err == nil && r.Channel == domain.ChannelSMS {
				sms.Total += content.SMSParts(d.Body, content.Lengths{}).Parts
			}
			return d, err
		}
	}
	out, err := s.store.Approve(ctx, repository.ApproveInput{
		ID: c.ID, Actor: u.ID, Version: c.Version, At: at, Channels: c.Channels,
		Audience:  s.aud.CompileAt(v, at),
		Render:    render,
		Languages: domain.RequiredLanguages(c.Audience), Variants: c.Variants(),
		SMS: sms,
	})
	var empty *repository.EmptyAudienceError
	if errors.As(err, &empty) {
		return domain.Campaign{}, &AudienceEmptyError{Channel: empty.Channel}
	}
	return out, err
}

// renderer kampanyanin icerigini bir aliciya uygular ve limitleri rune olarak
// kontrol eder. Ilk limit asimi onayi durdurur.
//
// Her alici kendi dilinin metnini alir. Kampanyada o dil gerekmiyorsa ya da
// metni yoksa ilk gereken dilin metni kullanilir; bos metin yazilmaz. Yedek
// metin, kullanilan metnin dilindedir (D66). A/B acikken alicinin varyanti
// variantFor'dur (D67).
func renderer(c domain.Campaign) func(repository.Recipient) (repository.NewDelivery, error) {
	required := domain.RequiredLanguages(c.Audience)
	texts := map[string]content.Content{}
	for _, lang := range required {
		for _, v := range c.Variants() {
			if ct := c.ContentAt(lang, v); ct != nil {
				texts[domain.Slot(lang, v)] = contentOf(ct)
			}
		}
	}
	return func(r repository.Recipient) (repository.NewDelivery, error) {
		lang := r.Language
		if _, ok := texts[lang]; !ok {
			lang = required[0]
		}
		variant := domain.VariantA
		if c.ABTest {
			variant = variantFor(c.ID, r.CustomerID)
		}
		slot := domain.Slot(lang, variant)
		ct := texts[slot]
		v := content.Values{FirstName: r.FirstName, City: r.City, Language: lang}
		d := repository.NewDelivery{CustomerID: r.CustomerID, Channel: r.Channel, To: r.To, Variant: variant}
		if r.Channel == domain.ChannelEmail {
			subject := content.Render(ct.EmailSubject, v)
			if err := checkLimit(slot+"."+content.FieldEmailSubject, subject, content.MaxSubject); err != nil {
				return d, err
			}
			d.Subject = &subject
			d.Body = content.Render(ct.EmailBody, v)
			return d, checkLimit(slot+"."+content.FieldEmailBody, d.Body, content.MaxBody)
		}
		d.Body = content.Render(ct.SMSBody, v)
		return d, checkLimit(slot+"."+content.FieldSMSBody, d.Body, content.MaxSMS)
	}
}

// smsSummary her dilin SMS metninin (varyantlarin en kotusu) en kotu durumdaki
// parca sayisini hesaplar (D74). Bir dilin metni yoksa renderer gibi ilk gereken
// dilin metni sayilir. Kesin toplam approve'da render sirasinda doldurulur.
func smsSummary(c domain.Campaign, l content.Lengths) *repository.SMSSummary {
	required := domain.RequiredLanguages(c.Audience)
	partsOf := func(lang string) int {
		n := 0
		for _, v := range c.Variants() {
			if ct := c.ContentAt(lang, v); ct != nil && ct.SMSBody != nil {
				n = max(n, content.SMSParts(*ct.SMSBody, l).Parts)
			}
		}
		return n
	}
	out := &repository.SMSSummary{PartsByLanguage: map[string]int{}}
	if c.Audience == nil {
		return out
	}
	for lang := range c.Audience.Channels[domain.ChannelSMS].ByLanguage {
		p := partsOf(lang)
		if p == 0 && len(required) > 0 {
			p = partsOf(required[0])
		}
		out.PartsByLanguage[lang] = p
	}
	return out
}

// variantFor A/B bolmesidir: kampanya ve musteri no'sunun FNV-1a ozetinin son biti
// (0 -> A, 1 -> B). Kanal ve dilden bagimsizdir; yeniden onayda ayni sonucu verir.
// Toplama yerine ozet: her kampanyada farkli bir karisim cikar (D67).
func variantFor(campaignID, customerID int64) string {
	var b [16]byte
	binary.BigEndian.PutUint64(b[:8], uint64(campaignID))
	binary.BigEndian.PutUint64(b[8:], uint64(customerID))
	h := fnv.New64a()
	_, _ = h.Write(b[:])
	if h.Sum64()&1 == 0 {
		return domain.VariantA
	}
	return domain.VariantB
}

func checkLimit(field, text string, limit int) error {
	if n := utf8.RuneCountInString(text); n > limit {
		return &RenderLimitError{Field: field, Length: n, Limit: limit}
	}
	return nil
}

func (s *CampaignService) load(ctx context.Context, id int64) (domain.Campaign, error) {
	c, err := s.store.Get(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.Campaign{}, ErrNotFound
	}
	return c, err
}

// editable duzenleme turu islemlerin ortak kontroludur: yetki, durum, surum.
func (s *CampaignService) editable(ctx context.Context, u domain.User, id int64, version int) (domain.Campaign, error) {
	c, err := s.load(ctx, id)
	if err != nil {
		return domain.Campaign{}, err
	}
	if !canEdit(u, c) {
		return domain.Campaign{}, ErrForbidden
	}
	switch c.Status {
	case domain.StatusDraft, domain.StatusPendingApproval, domain.StatusRejected:
	default:
		return domain.Campaign{}, ErrInvalidState
	}
	if c.Version != version {
		return domain.Campaign{}, ErrVersionConflict
	}
	return c, nil
}

// save degisikligi orig'in surum ve durum kosuluyla yazar. Onay bekleyen ya
// da reddedilmis kampanya her degisiklikte taslaga doner ve onay/ret
// alanlari temizlenir (D2).
func (s *CampaignService) save(ctx context.Context, c, orig domain.Campaign, ev repository.NewEvent) (domain.Campaign, error) {
	if c.Status == orig.Status && (orig.Status == domain.StatusPendingApproval || orig.Status == domain.StatusRejected) {
		c.Status = domain.StatusDraft
		c.SubmittedAt = nil
	}
	if c.Status == domain.StatusDraft {
		c.ApprovedBy, c.ApprovedAt, c.RejectedBy, c.RejectionReason = nil, nil, nil, nil
	}
	out, err := s.store.Save(ctx, c, orig.Version, orig.Status, ev, s.clk.Now())
	if errors.Is(err, repository.ErrConflict) {
		return domain.Campaign{}, ErrVersionConflict
	}
	return out, err
}

// refreshAudience segment varsa aciklamayi secili kanallarla (D48) ve kitleyi
// yeniden hesaplar; segment yoksa ikisini de bosaltir.
func (s *CampaignService) refreshAudience(ctx context.Context, c *domain.Campaign) error {
	v, ok := validSegment(*c)
	if !ok {
		c.SegmentDescription, c.Audience = "", nil
		return nil
	}
	aud, err := s.aud.Count(ctx, v, c.Channels)
	if err != nil {
		return err
	}
	prev := c.Audience
	if prev != nil && len(prev.Languages) == 0 {
		// Eski kampanya (D66 oncesi) segment yeniden cikarilana kadar yalnizca tr ister.
		aud.Languages = nil
	}
	// Yalnizca yeni bir dil eklenince icerik eskir; dil dusunce kalan metinler gecerlidir.
	if c.HasContent() && slices.ContainsFunc(domain.RequiredLanguages(&aud), func(l string) bool {
		return !slices.Contains(domain.RequiredLanguages(prev), l)
	}) {
		c.ContentStale = true
	}
	c.SegmentDescription = segment.Describe(v, c.Channels)
	c.Audience = &aud
	return nil
}

// revalidateContent icerigi backend'de yeniden dogrular; icerik yoksa hata
// listesi bostur.
func (s *CampaignService) revalidateContent(ctx context.Context, c *domain.Campaign) error {
	if !c.HasContent() {
		c.ContentErrors = nil
		return nil
	}
	var l content.Lengths
	if v, ok := validSegment(*c); ok {
		var err error
		if l, err = s.aud.PlaceholderLengths(ctx, v); err != nil {
			return err
		}
	}
	// Satiri hic olmayan B kontrol edilmez: eksikligini tamlik kontrolu soyler (D67).
	cs := map[string]content.Content{}
	var slots []string
	for _, lang := range domain.RequiredLanguages(c.Audience) {
		for _, v := range c.Variants() {
			ct := c.ContentAt(lang, v)
			if ct == nil && v == domain.VariantB {
				continue
			}
			slots = append(slots, domain.Slot(lang, v))
			cs[domain.Slot(lang, v)] = contentOf(ct)
		}
	}
	return setContentErrors(c, content.ValidateLangs(cs, c.Channels, slots, l))
}

func setContentErrors(c *domain.Campaign, errs []content.FieldError) error {
	if len(errs) == 0 {
		c.ContentErrors = nil
		return nil
	}
	b, err := json.Marshal(errs)
	c.ContentErrors = b
	return err
}

// validSegment kayitli segmenti Valid'e cevirir. Kayitli segment yazilirken
// dogrulandigi icin hata beklenmez; yine de dogrulanmadan derlenmez.
func validSegment(c domain.Campaign) (segment.Valid, bool) {
	if len(c.Segment) == 0 {
		return segment.Valid{}, false
	}
	v, errs := segment.Parse(c.Segment)
	return v, len(errs) == 0
}

func unmappedCount(c domain.Campaign) int {
	var items []json.RawMessage
	_ = json.Unmarshal(c.Unmapped, &items)
	return len(items)
}

// contentOf bir icerik satirini dogrulama ve render icin duz metne cevirir; nil satir bos icerik demektir.
func contentOf(ct *domain.Content) content.Content {
	if ct == nil {
		return content.Content{}
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	return content.Content{SMSBody: deref(ct.SMSBody), EmailSubject: deref(ct.EmailSubject), EmailBody: deref(ct.EmailBody)}
}

// contentField satirin alanini adiyla doner.
func contentField(ct *domain.Content, f string) **string {
	switch f {
	case content.FieldSMSBody:
		return &ct.SMSBody
	case content.FieldEmailSubject:
		return &ct.EmailSubject
	default:
		return &ct.EmailBody
	}
}

// contentComplete gereken her dil x varyantta secili kanallarin tum icerik alanlari dolu mu soyler.
func contentComplete(c domain.Campaign) bool {
	for _, lang := range domain.RequiredLanguages(c.Audience) {
		for _, v := range c.Variants() {
			ct := c.ContentAt(lang, v)
			if ct == nil {
				return false
			}
			for _, f := range content.Fields(c.Channels) {
				if p := *contentField(ct, f); p == nil || *p == "" {
					return false
				}
			}
		}
	}
	return true
}

func clearSegment(c *domain.Campaign) {
	c.Segment, c.Unmapped, c.SegmentDescription, c.Audience = nil, nil, "", nil
}

func clearContent(c *domain.Campaign) {
	c.Contents, c.ContentErrors, c.ContentStale = nil, nil, false
}

// dropUnselectedContent secili olmayan kanalin icerik alanlarini siler (D36).
func dropUnselectedContent(c *domain.Campaign) {
	for i := range c.Contents {
		if !slices.Contains(c.Channels, domain.ChannelSMS) {
			c.Contents[i].SMSBody = nil
		}
		if !slices.Contains(c.Channels, domain.ChannelEmail) {
			c.Contents[i].EmailSubject, c.Contents[i].EmailBody = nil, nil
		}
	}
}

// canonicalChannels kanallari dogrular ve katalog sirasina koyar.
func canonicalChannels(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, &ValidationError{Fields: map[string]string{"channels": "en az bir kanal secilmeli"}}
	}
	var out []string
	for _, ch := range domain.Channels() {
		if n := countOf(in, ch); n > 1 {
			return nil, &ValidationError{Fields: map[string]string{"channels": "gecersiz"}}
		} else if n == 1 {
			out = append(out, ch)
		}
	}
	if len(out) != len(in) {
		return nil, &ValidationError{Fields: map[string]string{"channels": "gecersiz"}}
	}
	return out, nil
}

func countOf(xs []string, x string) int {
	n := 0
	for _, v := range xs {
		if v == x {
			n++
		}
	}
	return n
}

func checkBriefLength(brief string) error {
	if utf8.RuneCountInString(brief) > MaxBriefRunes {
		return &ValidationError{Fields: map[string]string{"brief": fmt.Sprintf("en fazla %d karakter", MaxBriefRunes)}}
	}
	return nil
}
