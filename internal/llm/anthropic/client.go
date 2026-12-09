// Package anthropic, llm.Client'in gercek Claude API uygulamasidir (resmi Go
// SDK'si). Gercek API ile denenmedi; httptest sahte sunucusuyla test edilir (D34).
package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
)

const fallbackBeta = "server-side-fallback-2026-07-01"

// Options adapter ayarlaridir. BaseURL bos ise gercek API kullanilir; yalnizca
// testte doldurulur.
type Options struct {
	APIKey         string
	Model          string
	BaseURL        string
	SegmentEffort  string
	ContentEffort  string
	MaxRetries     int
	Timeout        time.Duration
	ServerFallback bool
}

// Client llm.Client'i uygular.
type Client struct {
	sdk  sdk.Client
	opts Options
}

var _ llm.Client = (*Client)(nil)

// New istemciyi kurar. Ortam degiskenlerinden (ANTHROPIC_BASE_URL, profil vb.)
// hicbir ayar okunmaz: tum ayarlar config paketinden gelir.
func New(o Options) *Client {
	opts := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(o.APIKey),
		option.WithMaxRetries(o.MaxRetries),
	}
	if o.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(o.BaseURL))
	}
	return &Client{sdk: sdk.NewClient(opts...), opts: o}
}

func (c *Client) Mode() string  { return llm.ModeAnthropic }
func (c *Client) Model() string { return c.opts.Model }

func (c *Client) GenerateSegment(ctx context.Context, r llm.SegmentRequest) (llm.Response, error) {
	var schema map[string]any
	if err := json.Unmarshal(llm.SegmentSchema(), &schema); err != nil {
		return llm.Response{}, err
	}
	return c.run(ctx, llm.SegmentSystemPrompt(), llm.SegmentUserMessage(r), schema, c.opts.SegmentEffort, r.MaxTokens, nil)
}

func (c *Client) StreamContent(ctx context.Context, r llm.ContentRequest, onText func(string)) (llm.Response, error) {
	raw, err := llm.ContentSchema(r.Channels, r.Languages, r.Variants...)
	if err != nil {
		return llm.Response{}, err
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return llm.Response{}, err
	}
	return c.run(ctx, llm.ContentSystemPrompt(), llm.ContentUserMessage(r), schema, c.opts.ContentEffort, r.MaxTokens, onText)
}

// run tek bir stream'li Messages istegi yapar. Thinking parametresi
// gonderilmez (Opus 5.5'te her zaman adaptive). Cikti structured outputs ile
// semaya baglanir (D12). Retry yalnizca SDK'dadir (D16).
func (c *Client) run(ctx context.Context, system, user string, schema map[string]any, effort string, maxTokens int, onText func(string)) (llm.Response, error) {
	callCtx := ctx
	if c.opts.Timeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, c.opts.Timeout)
		defer cancel()
	}

	params := sdk.MessageNewParams{
		Model:     c.opts.Model,
		MaxTokens: int64(maxTokens),
		System:    []sdk.TextBlockParam{{Text: system}},
		Messages:  []sdk.MessageParam{sdk.NewUserMessage(sdk.NewTextBlock(user))},
		OutputConfig: sdk.OutputConfigParam{
			Effort: sdk.OutputConfigEffort(effort),
			Format: sdk.JSONOutputFormatParam{Schema: schema},
		},
	}
	var reqOpts []option.RequestOption
	if c.opts.ServerFallback {
		reqOpts = append(reqOpts,
			option.WithHeaderAdd("anthropic-beta", fallbackBeta),
			option.WithJSONSet("fallbacks", "default"))
	}

	stream := c.sdk.Messages.NewStreaming(callCtx, params, reqOpts...)
	defer stream.Close()

	var msg sdk.Message
	var text strings.Builder
	stopped := false
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return llm.Response{}, fmt.Errorf("llm: stream decode: %w", err)
		}
		if _, ok := ev.AsAny().(sdk.MessageStopEvent); ok {
			stopped = true
		}
		if d, ok := ev.AsAny().(sdk.ContentBlockDeltaEvent); ok {
			if td, ok := d.Delta.AsAny().(sdk.TextDelta); ok {
				text.WriteString(td.Text)
				if onText != nil {
					onText(td.Text)
				}
			}
		}
	}
	if err := stream.Err(); err != nil {
		return llm.Response{}, mapError(ctx, callCtx, err)
	}
	if !stopped {
		// SDK temiz bir EOF'ta hata vermez. message_stop gelmeden biten stream
		// bir aktarim hatasidir; yarim metin model ciktisi sayilmaz (D50).
		return llm.Response{}, fmt.Errorf("%w: stream ended early", llm.ErrUnavailable)
	}
	return llm.Response{
		Raw:          text.String(),
		StopReason:   llm.StopReason(msg.StopReason),
		Model:        string(msg.Model),
		InputTokens:  int(msg.Usage.InputTokens),
		OutputTokens: int(msg.Usage.OutputTokens),
	}, nil
}

// mapError SDK hatasini llm hatalarina cevirir. SDK hatasi sarilmaz: mesaji
// istek ayrintilari icerebilir; yalnizca durum kodu ve API'nin mesaji tasinir.
func mapError(parent, call context.Context, err error) error {
	if parent.Err() != nil {
		return parent.Err() // kullanici vazgecti; timeout degil
	}
	if call.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return llm.ErrTimeout
	}
	var apiErr *sdk.Error
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == 429 || apiErr.StatusCode >= 500 {
			return fmt.Errorf("%w: status %d", llm.ErrUnavailable, apiErr.StatusCode)
		}
		return fmt.Errorf("llm: request rejected: status %d: %s", apiErr.StatusCode, apiErr.Message)
	}
	return fmt.Errorf("%w: network error", llm.ErrUnavailable)
}
