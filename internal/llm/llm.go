// Package llm, LLM cagrisinin sozlesmesidir: Client arayuzu, istek/cevap
// tipleri, cikti semalari ve prompt'lar. Bir Client tek bir cagri yapar ve
// politika bilmez; retry ve onarim service katmanindadir (D16).
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
)

// Kind bir uretim cagrisinin turudur.
type Kind string

const (
	KindSegment Kind = "segment"
	KindContent Kind = "content"
)

// StopReason modelin uretimi neden bitirdigidir.
type StopReason string

const (
	StopEndTurn   StopReason = "end_turn"
	StopMaxTokens StopReason = "max_tokens"
	StopRefusal   StopReason = "refusal"
)

// Client modlari.
const (
	ModeMock      = "mock"
	ModeAnthropic = "anthropic"
)

// Repair onarim denemesinin girdisidir: onceki cikti ve "path: message"
// bicimindeki dogrulama hatalari. Onarim yeni tek bir user mesajidir.
type Repair struct {
	PreviousOutput string
	Errors         []string
}

// SegmentRequest segment uretim cagrisidir. Brief guvenilmeyen girdidir (D17).
type SegmentRequest struct {
	Brief     string
	MaxTokens int
	Repair    *Repair
}

// ContentRequest icerik uretim cagrisidir. Channels secili kanallardir (D32).
// Languages metnin yazilacagi dillerdir (tr, en; D66); bos ise tr.
type ContentRequest struct {
	Brief              string
	SegmentDescription string
	Channels           []string
	Languages          []string
	// Variants A/B testinde ["A","B"]; bos ya da tek eleman tek varyanttir (D67).
	Variants  []string
	Lengths   content.Lengths
	MaxTokens int
	Repair    *Repair
}

// Response tek bir cagrinin ham sonucudur. Model cevaptaki gercek modeldir.
type Response struct {
	Raw          string
	StopReason   StopReason
	Model        string
	InputTokens  int
	OutputTokens int
}

// Client tek bir LLM cagrisi yapar.
type Client interface {
	// Mode "mock" ya da "anthropic".
	Mode() string
	// Model istenen modeldir.
	Model() string
	GenerateSegment(ctx context.Context, r SegmentRequest) (Response, error)
	// StreamContent metin parcalarini geldikce onText'e verir; Response.Raw
	// parcalarin birlesimidir.
	StreamContent(ctx context.Context, r ContentRequest, onText func(chunk string)) (Response, error)
}

var (
	// ErrUnavailable: SDK'nin kendi retry'larindan sonra da 429/5xx/ag hatasi.
	ErrUnavailable = errors.New("llm: service unavailable")
	// ErrTimeout: cagri zaman asimina ugradi.
	ErrTimeout = errors.New("llm: timeout")
	// ErrMockUnsupportedBrief: mock modu brief'te katalogdaki kriterlerden
	// hicbirini bulamadi; kural uydurulmaz (D71).
	ErrMockUnsupportedBrief = errors.New("llm: mock mode found no catalog criteria in the brief")
)

// Dogrulama sonucu (llm_generations.validation_status).
const (
	StatusValid   = "valid"
	StatusInvalid = "invalid"
	StatusRefused = "refused"
	StatusError   = "error"
)

// Attempt bir denemenin kaydidir; llm_generations satirina karsilik gelir
// (D19). API key hicbir alana girmez.
type Attempt struct {
	Kind             Kind
	Number           int
	Mode             string
	ModelRequested   string
	ModelActual      string
	PromptVersion    string
	Input            json.RawMessage
	RawOutput        string
	StopReason       StopReason
	ValidationStatus string
	ValidationErrors json.RawMessage
	InputTokens      int
	OutputTokens     int
	Latency          time.Duration
}
