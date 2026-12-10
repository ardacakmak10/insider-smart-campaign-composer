package service

// Onay: mesajlarin onay anindaki kitleyle render edilmesi, A/B bolmesi ve SMS
// ozeti (D20, D67, D74). campaign.go'dan sorumluluga gore ayrildi.

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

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
