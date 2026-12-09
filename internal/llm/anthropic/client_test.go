package anthropic_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/anthropic"
)

const testKey = "sk-ant-test-0123456789"

// fakeAPI is a stand-in for the Messages API. It records every request and
// answers with the handler the test sets.
type fakeAPI struct {
	*httptest.Server
	mu       sync.Mutex
	bodies   []map[string]any
	headers  []http.Header
	response func(w http.ResponseWriter, n int)
}

func newFakeAPI(t *testing.T, response func(w http.ResponseWriter, n int)) *fakeAPI {
	t.Helper()
	f := &fakeAPI{response: response}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		f.headers = append(f.headers, r.Header.Clone())
		n := len(f.bodies)
		f.mu.Unlock()
		f.response(w, n)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAPI) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.bodies)
}

func (f *fakeAPI) body(i int) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[i]
}

// sse writes a streamed message: a thinking block, then the text chunks.
func sse(model string, stop llm.StopReason, chunks ...string) func(w http.ResponseWriter, n int) {
	return func(w http.ResponseWriter, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		ev := func(name string, data any) {
			b, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		}
		ev("message_start", map[string]any{"type": "message_start", "message": map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": model, "content": []any{},
			"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 321, "output_tokens": 1}}})
		ev("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "thinking", "thinking": "", "signature": ""}})
		ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "thinking_delta", "thinking": "THINKING-TEXT"}})
		ev("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		ev("content_block_start", map[string]any{"type": "content_block_start", "index": 1, "content_block": map[string]any{"type": "text", "text": ""}})
		for _, c := range chunks {
			ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": 1, "delta": map[string]any{"type": "text_delta", "text": c}})
		}
		ev("content_block_stop", map[string]any{"type": "content_block_stop", "index": 1})
		ev("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": string(stop), "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 45}})
		ev("message_stop", map[string]any{"type": "message_stop"})
	}
}

func status(code int) func(w http.ResponseWriter, n int) {
	return func(w http.ResponseWriter, _ int) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("retry-after-ms", "1")
		w.WriteHeader(code)
		fmt.Fprintf(w, `{"type":"error","error":{"type":"api_error","message":"status %d"}}`, code)
	}
}

func newClient(f *fakeAPI, mod func(*anthropic.Options)) *anthropic.Client {
	o := anthropic.Options{
		APIKey: testKey, Model: "claude-opus-5-5", BaseURL: f.URL,
		SegmentEffort: "low", ContentEffort: "medium", MaxRetries: 2, Timeout: 5 * time.Second,
	}
	if mod != nil {
		mod(&o)
	}
	return anthropic.New(o)
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func TestSegment_RequestBody(t *testing.T) {
	f := newFakeAPI(t, sse("claude-opus-5-5", llm.StopEndTurn, `{"a":1}`))
	_, err := newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "son 30 gun", MaxTokens: 8000})
	require.NoError(t, err)
	require.Equal(t, 1, f.requests())
	b := f.body(0)

	assert.Equal(t, "claude-opus-5-5", b["model"])
	assert.EqualValues(t, 8000, b["max_tokens"])
	assert.Equal(t, true, b["stream"])
	oc := b["output_config"].(map[string]any)
	assert.Equal(t, "low", oc["effort"])
	format := oc["format"].(map[string]any)
	assert.Equal(t, "json_schema", format["type"])
	assert.JSONEq(t, string(llm.SegmentSchema()), asJSON(t, format["schema"]))

	system := b["system"].([]any)
	require.Len(t, system, 1)
	assert.Equal(t, llm.SegmentSystemPrompt(), system[0].(map[string]any)["text"])

	msgs := b["messages"].([]any)
	require.Len(t, msgs, 1)
	m := msgs[0].(map[string]any)
	assert.Equal(t, "user", m["role"])
	content := m["content"].([]any)
	require.Len(t, content, 1)
	assert.Equal(t, llm.SegmentUserMessage(llm.SegmentRequest{Brief: "son 30 gun"}), content[0].(map[string]any)["text"])

	for _, k := range []string{"thinking", "temperature", "fallbacks", "tools", "tool_choice"} {
		assert.NotContains(t, b, k)
	}
}

func TestContent_StreamsTextDeltas(t *testing.T) {
	chunks := []string{`{"sms_`, `body":"Mer`, `haba"}`}
	f := newFakeAPI(t, sse("claude-opus-5-5", llm.StopEndTurn, chunks...))
	var got []string
	resp, err := newClient(f, nil).StreamContent(context.Background(),
		llm.ContentRequest{Brief: "b", Channels: []string{"sms"}, MaxTokens: 16000},
		func(c string) { got = append(got, c) })
	require.NoError(t, err)
	assert.Equal(t, chunks, got, "thinking deltas never reach onText")
	assert.Equal(t, strings.Join(chunks, ""), resp.Raw)

	b := f.body(0)
	oc := b["output_config"].(map[string]any)
	assert.Equal(t, "medium", oc["effort"])
	raw, err := llm.ContentSchema([]string{"sms"}, nil)
	require.NoError(t, err)
	assert.JSONEq(t, string(raw), asJSON(t, oc["format"].(map[string]any)["schema"]))
	assert.Equal(t, llm.ContentSystemPrompt(), b["system"].([]any)[0].(map[string]any)["text"])
}

func TestResponse_ModelStopReasonUsage(t *testing.T) {
	for _, stop := range []llm.StopReason{llm.StopEndTurn, llm.StopRefusal, llm.StopMaxTokens} {
		f := newFakeAPI(t, sse("claude-opus-4-8", stop, `{"x"`))
		resp, err := newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
		require.NoError(t, err, "refusal and max_tokens are stop reasons, not errors")
		assert.Equal(t, stop, resp.StopReason)
		assert.Equal(t, "claude-opus-4-8", resp.Model, "the model that answered, not the one requested")
		assert.Equal(t, 321, resp.InputTokens)
		assert.Equal(t, 45, resp.OutputTokens)
		assert.Equal(t, `{"x"`, resp.Raw)
	}
}

func TestServerError_RetriedBySDKThenUnavailable(t *testing.T) {
	for _, code := range []int{529, 500, 429} {
		f := newFakeAPI(t, status(code))
		_, err := newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
		assert.ErrorIs(t, err, llm.ErrUnavailable, "status %d", code)
		assert.Equal(t, 3, f.requests(), "MaxRetries=2 means 3 requests and no second retry layer (status %d)", code)
	}
}

func TestServerError_RecoversOnRetry(t *testing.T) {
	ok := sse("claude-opus-5-5", llm.StopEndTurn, `{}`)
	f := newFakeAPI(t, func(w http.ResponseWriter, n int) {
		if n == 1 {
			status(529)(w, n)
			return
		}
		ok(w, n)
	})
	_, err := newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
	require.NoError(t, err)
	assert.Equal(t, 2, f.requests())
}

func TestBadRequest_NotRetried(t *testing.T) {
	f := newFakeAPI(t, status(400))
	_, err := newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
	require.Error(t, err)
	assert.NotErrorIs(t, err, llm.ErrUnavailable)
	assert.Contains(t, err.Error(), "400")
	assert.Equal(t, 1, f.requests())
}

func TestTimeout_ReturnsErrTimeout(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, _ int) { time.Sleep(500 * time.Millisecond) })
	start := time.Now()
	_, err := newClient(f, func(o *anthropic.Options) { o.Timeout = 50 * time.Millisecond; o.MaxRetries = 0 }).
		GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
	assert.ErrorIs(t, err, llm.ErrTimeout)
	assert.Less(t, time.Since(start), 400*time.Millisecond)
}

func TestCanceledContext_IsNotATimeout(t *testing.T) {
	f := newFakeAPI(t, func(w http.ResponseWriter, _ int) { time.Sleep(500 * time.Millisecond) })
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	_, err := newClient(f, nil).GenerateSegment(ctx, llm.SegmentRequest{Brief: "b", MaxTokens: 100})
	assert.ErrorIs(t, err, context.Canceled)
	assert.NotErrorIs(t, err, llm.ErrTimeout)
}

func TestServerFallback_OnlyWhenEnabled(t *testing.T) {
	f := newFakeAPI(t, sse("claude-opus-5-5", llm.StopEndTurn, `{}`))
	_, err := newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
	require.NoError(t, err)
	assert.NotContains(t, f.body(0), "fallbacks")
	assert.NotContains(t, strings.Join(f.headers[0].Values("anthropic-beta"), ","), "server-side-fallback")

	_, err = newClient(f, func(o *anthropic.Options) { o.ServerFallback = true }).
		GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
	require.NoError(t, err)
	assert.Equal(t, "default", f.body(1)["fallbacks"])
	assert.Contains(t, strings.Join(f.headers[1].Values("anthropic-beta"), ","), "server-side-fallback-2026-07-01")
}

func TestAPIKey_SentButNeverInErrors(t *testing.T) {
	for _, code := range []int{400, 401, 500} {
		f := newFakeAPI(t, status(code))
		_, err := newClient(f, func(o *anthropic.Options) { o.MaxRetries = 0 }).
			GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 100})
		require.Error(t, err)
		assert.NotContains(t, err.Error(), testKey)
		assert.NotContains(t, fmt.Sprintf("%+v", err), testKey)
		h := f.headers[0]
		assert.Contains(t, h.Get("x-api-key")+h.Get("authorization"), testKey, "the key is used for the request")
	}
}

func TestClient_ModeAndModel(t *testing.T) {
	c := anthropic.New(anthropic.Options{APIKey: testKey, Model: "claude-opus-5-5"})
	assert.Equal(t, llm.ModeAnthropic, c.Mode())
	assert.Equal(t, "claude-opus-5-5", c.Model())
	var _ llm.Client = c
	assert.False(t, errors.Is(nil, llm.ErrTimeout))
}

// cut writes the start of a message and a few text deltas, then closes the
// connection cleanly without message_delta or message_stop (a proxy idle-close).
func cut(chunks ...string) func(w http.ResponseWriter, n int) {
	return func(w http.ResponseWriter, _ int) {
		w.Header().Set("Content-Type", "text/event-stream")
		ev := func(name string, data any) {
			b, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		}
		ev("message_start", map[string]any{"type": "message_start", "message": map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5", "content": []any{},
			"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1}}})
		ev("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
		for _, c := range chunks {
			ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": c}})
		}
	}
}

func TestStreamEndedEarly_IsUnavailable(t *testing.T) {
	f := newFakeAPI(t, cut(`{"sms_body":"Mer`, `haba`))
	var got []string
	_, err := newClient(f, nil).StreamContent(context.Background(),
		llm.ContentRequest{Brief: "b", Channels: []string{"sms"}, MaxTokens: 8000},
		func(s string) { got = append(got, s) })
	assert.ErrorIs(t, err, llm.ErrUnavailable, "a cut stream is a transport failure, not model output")
	assert.Len(t, got, 2, "text that arrived was still streamed")

	_, err = newClient(f, nil).GenerateSegment(context.Background(), llm.SegmentRequest{Brief: "b", MaxTokens: 4000})
	assert.ErrorIs(t, err, llm.ErrUnavailable)
}
