package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

// Icerik stream olay turleri (bolum 9.2). Plan 05 bunlari SSE olarak yazar.
const (
	EventField    = "field"
	EventRetrying = "retrying"
	EventDone     = "done"
	EventError    = "error"
)

// ContentEvent icerik uretimi sirasinda istemciye giden olaydir.
//   - field: Field alaninin o ana kadarki metni (Text). Field dil oneklidir: tr.sms_body (D66).
//   - retrying: ikinci deneme basliyor; Code "invalid" ya da "max_tokens".
//     Istemci alanlari bosaltir, yeni field olaylari bastan gelir.
//   - done: Valid ve gecersizse Errors. Version, kampanya kaydedildikten
//     sonra ContentJob'un yazdigi yeni surumdur.
//   - error: Code (llm_refused, llm_truncated, llm_unavailable, llm_timeout,
//     mock_unsupported_brief, canceled).
//
// JSON etiketi yok: SSE yukunu olay turune gore plan 05 kurar.
type ContentEvent struct {
	Type    string
	Field   string
	Text    string
	Valid   bool
	Errors  []content.FieldError
	Code    string
	Version int
}

// ContentInput icerik uretiminin girdisidir. Lengths limit kontrolu icindir (D20).
// Languages metnin yazilacagi dillerdir; bos ise tr (D66).
type ContentInput struct {
	Brief              string
	SegmentDescription string
	Channels           []string
	Languages          []string
	// Variants A/B testinde ["A","B"]; bos ise tek varyant (D67).
	Variants []string
	Lengths  content.Lengths
}

// ContentOutcome icerik uretiminin sonucudur. Errors doluysa icerik gecersiz
// olarak kaydedilir ve editor duzeltir (D16). Attempts her durumda doludur.
// Contents slot (tr, tr.B) basina metinlerdir; Errors'un yollari slot oneklidir.
type ContentOutcome struct {
	Contents map[string]content.Content
	Errors   []content.FieldError
	Attempts []llm.Attempt
}

// ContentGenerator icerigi stream ederek uretir ve D16 politikasini uygular.
type ContentGenerator struct {
	client llm.Client
	clk    clock.Clock
}

func NewContentGenerator(c llm.Client, clk clock.Clock) *ContentGenerator {
	return &ContentGenerator{client: c, clk: clk}
}

// Stream icerigi uretir ve olaylari emit'e verir. Gecersiz girdi icin hicbir
// olay gondermeden ValidationError doner. LLM hatasinda once error olayi
// gider, sonra hata doner. Onarimdan sonra da gecersiz icerik hata degildir.
func (g *ContentGenerator) Stream(ctx context.Context, in ContentInput, emit func(ContentEvent)) (ContentOutcome, error) {
	var out ContentOutcome
	if err := validateBrief(in.Brief); err != nil {
		return out, err
	}
	if err := validateChannels(in.Channels); err != nil {
		return out, err
	}

	langs := in.Languages
	if len(langs) == 0 {
		langs = []string{domain.LanguageTR}
	}
	req := llm.ContentRequest{
		Brief: in.Brief, SegmentDescription: in.SegmentDescription, Channels: in.Channels, Languages: langs,
		Variants: in.Variants, Lengths: in.Lengths, MaxTokens: contentMaxTokens,
	}
	retried, repaired := false, false
	fail := func(err error) (ContentOutcome, error) {
		emit(ContentEvent{Type: EventError, Code: errorCode(err)})
		return out, err
	}
	for {
		att, resp, err := g.call(ctx, req, len(out.Attempts)+1, emit)
		if err != nil {
			out.Attempts = append(out.Attempts, att)
			return fail(err)
		}

		switch resp.StopReason {
		case llm.StopRefusal:
			att.ValidationStatus = llm.StatusRefused
			out.Attempts = append(out.Attempts, att)
			return fail(ErrLLMRefused)
		case llm.StopMaxTokens:
			att.ValidationStatus = llm.StatusInvalid
			att.ValidationErrors = codeJSON("max_tokens")
			out.Attempts = append(out.Attempts, att)
			if retried {
				return fail(ErrLLMTruncated)
			}
			retried = true
			req.MaxTokens = contentRetryMaxTokens
			emit(ContentEvent{Type: EventRetrying, Code: "max_tokens"})
			continue
		}

		// Bir dilin hatasi tum ciktiyi gecersiz sayar; onarim butun dilleri yeniden ister (D16).
		cs, errs := content.ParseSlots([]byte(resp.Raw), in.Channels, langs, in.Variants)
		if len(errs) == 0 {
			errs = content.ValidateLangs(cs, in.Channels, domain.Slots(langs, len(in.Variants) > 1), in.Lengths)
		}
		out.Contents = cs
		if len(errs) == 0 {
			att.ValidationStatus = llm.StatusValid
			out.Attempts = append(out.Attempts, att)
			out.Errors = nil
			emit(ContentEvent{Type: EventDone, Valid: true})
			return out, nil
		}
		att.ValidationStatus = llm.StatusInvalid
		att.ValidationErrors, _ = json.Marshal(errs)
		out.Attempts = append(out.Attempts, att)
		if repaired {
			out.Errors = errs
			emit(ContentEvent{Type: EventDone, Valid: false, Errors: errs})
			return out, nil
		}
		repaired = true
		req.Repair = &llm.Repair{PreviousOutput: resp.Raw, Errors: contentErrorLines(errs, langs, len(in.Variants) > 1)}
		emit(ContentEvent{Type: EventRetrying, Code: "invalid"})
	}
}

// call tek bir stream'li cagri yapar; gelen parcalari kismi JSON olarak cozer
// ve degisen her secili alan icin field olayi gonderir.
func (g *ContentGenerator) call(ctx context.Context, req llm.ContentRequest, n int, emit func(ContentEvent)) (llm.Attempt, llm.Response, error) {
	att := newAttempt(g.client, llm.KindContent, n, llm.ContentPromptVersion, map[string]any{
		"brief": req.Brief, "segment_description": req.SegmentDescription, "channels": req.Channels,
		"languages": req.Languages, "variants": req.Variants,
		"lengths":    map[string]int{"first_name": req.Lengths.FirstName, "city": req.Lengths.City},
		"max_tokens": req.MaxTokens, "repair": req.Repair != nil,
	})
	// Izlenen yollar ciktinin JSON yoludur: tek dilde duz (sms_body), cok dilde
	// ic ice (tr.sms_body), A/B'de bir duzey daha (A.sms_body, tr.B.sms_body).
	// Olayin alani her zaman slot yoludur (tr.sms_body, tr.B.sms_body).
	ab := len(req.Variants) > 1
	type watched struct{ key, path string }
	var fields []watched
	for _, lang := range req.Languages {
		for _, v := range variantsOr(req.Variants) {
			for _, f := range content.Fields(req.Channels) {
				fields = append(fields, watched{key: jsonPath(req.Languages, ab, lang, v) + f,
					path: domain.Slot(lang, v) + "." + f})
			}
		}
	}
	depth := 0
	if len(req.Languages) > 1 {
		depth++
	}
	if ab {
		depth++
	}
	sent := map[string]string{}
	var buf strings.Builder
	onText := func(chunk string) {
		buf.WriteString(chunk)
		var partial map[string]string
		if depth == 0 {
			partial = llm.PartialStrings(buf.String())
		} else {
			partial = llm.PartialDeep(buf.String(), depth)
		}
		for _, f := range fields {
			if v, ok := partial[f.key]; ok && v != sent[f.path] {
				sent[f.path] = v
				emit(ContentEvent{Type: EventField, Field: f.path, Text: v})
			}
		}
	}

	start := g.clk.Now()
	resp, err := g.client.StreamContent(ctx, req, onText)
	att.Latency = g.clk.Now().Sub(start)
	fillResponse(&att, resp)
	if err != nil {
		att.ValidationStatus = llm.StatusError
		mapped := mapLLMError(err)
		att.ValidationErrors = codeJSON(errorCode(mapped))
		return att, resp, mapped
	}
	return att, resp, nil
}

func validateChannels(channels []string) error {
	if len(channels) == 0 {
		return &ValidationError{Fields: map[string]string{"channels": "en az bir kanal secilmeli"}}
	}
	for _, ch := range channels {
		if !slices.Contains(domain.Channels(), ch) {
			return &ValidationError{Fields: map[string]string{"channels": "gecersiz"}}
		}
	}
	return nil
}

// contentErrorLines onarim mesajinin hata satirlaridir; yol ciktinin JSON yoludur.
// Tek dilde cikti duz oldugu icin yol dil onekisiz yazilir (sms_body), cok dilde
// onekli (en.sms_body); A/B'de varyant da yazilir (A.sms_body, en.B.sms_body).
func contentErrorLines(errs []content.FieldError, langs []string, ab bool) []string {
	out := make([]string, len(errs))
	for i, e := range errs {
		out[i] = repairPath(e.Field, langs, ab) + ": " + e.Message
	}
	return out
}

// repairPath slot yolunu ciktinin JSON yoluna cevirir: tr.B.sms_body -> B.sms_body
// (tek dil), tr.sms_body -> tr.A.sms_body (iki dil, A/B). Eslesmeyen yol aynen kalir.
func repairPath(field string, langs []string, ab bool) string {
	for _, lang := range langs {
		// B once denenir: "tr.B.x" "tr" slotuyla da baslar.
		for _, v := range []string{domain.VariantB, domain.VariantA} {
			slot := domain.Slot(lang, v)
			if (v == domain.VariantB && !ab) || (field != slot && !strings.HasPrefix(field, slot+".")) {
				continue
			}
			return strings.TrimSuffix(jsonPath(langs, ab, lang, v)+strings.TrimPrefix(strings.TrimPrefix(field, slot), "."), ".")
		}
	}
	return field
}

// jsonPath bir dil x varyantin ciktidaki JSON on ekidir ("" , "tr.", "A.", "tr.B.").
func jsonPath(langs []string, ab bool, lang, variant string) string {
	p := ""
	if len(langs) > 1 {
		p = lang + "."
	}
	if ab {
		p += variant + "."
	}
	return p
}

func variantsOr(vs []string) []string {
	if len(vs) == 0 {
		return []string{domain.VariantA}
	}
	return vs
}
