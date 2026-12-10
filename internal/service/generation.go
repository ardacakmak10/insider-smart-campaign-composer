package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// MaxBriefRunes brief'in en fazla karakter sayisidir (D17).
const MaxBriefRunes = 2000

// max_tokens: ilk deneme ve kesik cevaptan sonraki tek retry (D16). Timeout
// bunlardan once gelebilir; yavas modelde retry llm_timeout ile biter (D50).
const (
	segmentMaxTokens      = 4000
	segmentRetryMaxTokens = 8000
	contentMaxTokens      = 8000
	contentRetryMaxTokens = 16000
)

// LLM uretim hatalari. Handler bunlari HTTP koduna ve tr.json mesajina cevirir (plan 05).
var (
	ErrLLMRefused           = errors.New("llm refused the request")
	ErrLLMTruncated         = errors.New("llm output was cut off twice")
	ErrLLMUnavailable       = errors.New("llm service unavailable")
	ErrLLMTimeout           = errors.New("llm timeout")
	ErrMockUnsupportedBrief = errors.New("mock mode found no catalog criteria in the brief")
)

// SegmentInvalidError: onarimdan sonra da gecersiz segment. Kampanyaya segment yazilmaz.
type SegmentInvalidError struct {
	Errors segment.Errors
}

func (e *SegmentInvalidError) Error() string {
	return fmt.Sprintf("segment invalid after repair: %d errors", len(e.Errors))
}

// SegmentOutcome segment uretiminin sonucudur. Attempts hata durumunda da
// doludur; her biri llm_generations'a yazilir (D19).
type SegmentOutcome struct {
	Output   segment.Output
	Dropped  []segment.DroppedSuggestion
	Attempts []llm.Attempt
}

// SegmentGenerator brief'ten segment uretir ve D16 politikasini uygular:
// refusal'da retry yok, kesik cevapta yuksek limitle tek retry, dogrulama
// hatasinda tek onarim. Iki hak birbirinden bagimsizdir; en fazla 3 cagri.
type SegmentGenerator struct {
	client llm.Client
	clk    clock.Clock
}

func NewSegmentGenerator(c llm.Client, clk clock.Clock) *SegmentGenerator {
	return &SegmentGenerator{client: c, clk: clk}
}

func (g *SegmentGenerator) Generate(ctx context.Context, brief string) (SegmentOutcome, error) {
	var out SegmentOutcome
	if err := validateBrief(brief); err != nil {
		return out, err
	}

	req := llm.SegmentRequest{Brief: brief, MaxTokens: segmentMaxTokens}
	retried, repaired := false, false
	for {
		att, resp, err := g.call(ctx, req, len(out.Attempts)+1)
		if err != nil {
			out.Attempts = append(out.Attempts, att)
			return out, err
		}

		switch resp.StopReason {
		case llm.StopRefusal:
			att.ValidationStatus = llm.StatusRefused
			out.Attempts = append(out.Attempts, att)
			return out, ErrLLMRefused
		case llm.StopMaxTokens:
			att.ValidationStatus = llm.StatusInvalid
			att.ValidationErrors = codeJSON("max_tokens")
			out.Attempts = append(out.Attempts, att)
			if retried {
				return out, ErrLLMTruncated
			}
			retried = true
			req.MaxTokens = segmentRetryMaxTokens
			continue
		}

		parsed, dropped, errs := segment.ParseOutput([]byte(resp.Raw))
		if len(errs) == 0 {
			att.ValidationStatus = llm.StatusValid
			out.Attempts = append(out.Attempts, att)
			out.Output, out.Dropped = parsed, dropped
			return out, nil
		}
		att.ValidationStatus = llm.StatusInvalid
		att.ValidationErrors, _ = json.Marshal(errs)
		out.Attempts = append(out.Attempts, att)
		if repaired {
			return out, &SegmentInvalidError{Errors: errs}
		}
		repaired = true
		req.Repair = &llm.Repair{PreviousOutput: resp.Raw, Errors: segmentErrorLines(errs)}
	}
}

// call tek bir cagri yapar ve denemenin kaydini hazirlar. Hata donerse kayit
// "error" durumundadir ve hata service hatasina cevrilmistir.
func (g *SegmentGenerator) call(ctx context.Context, req llm.SegmentRequest, n int) (llm.Attempt, llm.Response, error) {
	att := newAttempt(g.client, llm.KindSegment, n, llm.SegmentPromptVersion, map[string]any{
		"brief": req.Brief, "max_tokens": req.MaxTokens, "repair": req.Repair != nil,
	})
	start := g.clk.Now()
	resp, err := g.client.GenerateSegment(ctx, req)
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

func newAttempt(c llm.Client, kind llm.Kind, n int, version string, input map[string]any) llm.Attempt {
	in, _ := json.Marshal(input)
	return llm.Attempt{
		Kind: kind, Number: n, Mode: c.Mode(), ModelRequested: c.Model(),
		PromptVersion: version, Input: in,
	}
}

func fillResponse(att *llm.Attempt, resp llm.Response) {
	att.ModelActual = resp.Model
	att.RawOutput = resp.Raw
	att.StopReason = resp.StopReason
	att.InputTokens = resp.InputTokens
	att.OutputTokens = resp.OutputTokens
}

func validateBrief(brief string) error {
	switch {
	case strings.TrimSpace(brief) == "":
		return &ValidationError{Fields: map[string]string{"brief": "bos olamaz"}}
	case utf8.RuneCountInString(brief) > MaxBriefRunes:
		return &ValidationError{Fields: map[string]string{"brief": fmt.Sprintf("en fazla %d karakter", MaxBriefRunes)}}
	}
	return nil
}

// mapLLMError llm hatalarini service hatalarina cevirir. Kullanicinin iptali
// (context.Canceled) oldugu gibi doner.
func mapLLMError(err error) error {
	switch {
	case errors.Is(err, llm.ErrMockUnsupportedBrief):
		return ErrMockUnsupportedBrief
	case errors.Is(err, llm.ErrTimeout):
		return ErrLLMTimeout
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, llm.ErrUnavailable):
		return ErrLLMUnavailable
	}
	return fmt.Errorf("%w: %v", ErrLLMUnavailable, err)
}

// errorCode kayit ve SSE error olayi icin hata kodudur.
func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrLLMRefused):
		return "llm_refused"
	case errors.Is(err, ErrLLMTruncated):
		return "llm_truncated"
	case errors.Is(err, ErrLLMTimeout):
		return "llm_timeout"
	case errors.Is(err, ErrMockUnsupportedBrief):
		return "mock_unsupported_brief"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "canceled"
	}
	return "llm_unavailable"
}

func codeJSON(code string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"code": code})
	return b
}

func segmentErrorLines(errs segment.Errors) []string {
	out := make([]string, len(errs))
	for i, e := range errs {
		out[i] = e.Path + ": " + e.Message
	}
	return out
}
