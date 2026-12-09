package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func conGen(c llm.Client) *service.ContentGenerator {
	return service.NewContentGenerator(c, clock.NewFake(genNow))
}

func input(chans ...string) service.ContentInput {
	return service.ContentInput{Brief: "b", SegmentDescription: "Sehir Ankara", Channels: chans}
}

type events []service.ContentEvent

func (e events) types() []string {
	var out []string
	for _, ev := range e {
		if len(out) > 0 && out[len(out)-1] == ev.Type && ev.Type == "field" {
			continue // collapse runs of field events
		}
		out = append(out, ev.Type)
	}
	return out
}

func (e events) lastText(field string) string {
	text := ""
	for _, ev := range e {
		if ev.Type == "field" && ev.Field == field {
			text = ev.Text
		}
	}
	return text
}

func run(t *testing.T, g *service.ContentGenerator, ctx context.Context, in service.ContentInput) (service.ContentOutcome, events, error) {
	t.Helper()
	var evs events
	out, err := g.Stream(ctx, in, func(e service.ContentEvent) { evs = append(evs, e) })
	return out, evs, err
}

func TestContent_ValidStream(t *testing.T) {
	c := scenario(fake.Valid)
	out, evs, err := run(t, conGen(c), context.Background(), input("sms", "email"))
	require.NoError(t, err)
	assert.Equal(t, []string{"field", "done"}, evs.types())
	assert.True(t, evs[len(evs)-1].Valid)
	assert.Empty(t, out.Errors)
	assert.Equal(t, out.Contents["tr"].SMSBody, evs.lastText("tr.sms_body"))
	assert.Equal(t, out.Contents["tr"].EmailSubject, evs.lastText("tr.email_subject"))
	assert.Equal(t, out.Contents["tr"].EmailBody, evs.lastText("tr.email_body"))
	assert.NotEmpty(t, out.Contents["tr"].EmailBody)

	// A field event is sent only when the field's text changed.
	seen := map[string]string{}
	for _, ev := range evs {
		if ev.Type == "field" {
			assert.NotEqual(t, seen[ev.Field], ev.Text)
			seen[ev.Field] = ev.Text
		}
	}

	require.Len(t, out.Attempts, 1)
	a := out.Attempts[0]
	assert.Equal(t, llm.KindContent, a.Kind)
	assert.Equal(t, llm.ContentPromptVersion, a.PromptVersion)
	assert.Equal(t, llm.StatusValid, a.ValidationStatus)
	require.Len(t, c.content, 1)
	assert.Equal(t, 8000, c.content[0].MaxTokens)
	assert.Equal(t, "Sehir Ankara", c.content[0].SegmentDescription)
}

func TestContent_OnlySelectedChannelFields(t *testing.T) {
	out, evs, err := run(t, conGen(scenario(fake.Valid)), context.Background(), input("sms"))
	require.NoError(t, err)
	for _, ev := range evs {
		if ev.Type == "field" {
			assert.Equal(t, "tr.sms_body", ev.Field)
		}
	}
	assert.Empty(t, out.Contents["tr"].EmailBody)
}

func TestContent_RepairEmitsRetrying(t *testing.T) {
	c := scenario(fake.Repair)
	out, evs, err := run(t, conGen(c), context.Background(), input("sms"))
	require.NoError(t, err)
	assert.Equal(t, []string{"field", "retrying", "field", "done"}, evs.types())
	assert.True(t, evs[len(evs)-1].Valid)
	require.Len(t, c.content, 2)
	require.NotNil(t, c.content[1].Repair)
	assert.Contains(t, c.content[1].Repair.Errors[0], "sms_body: ")
	assert.Equal(t, []string{llm.StatusInvalid, llm.StatusValid}, statuses(out.Attempts))
	assert.NotContains(t, out.Contents["tr"].SMSBody, "vip_level")
}

func TestContent_OverLimitTwice_SavedWithErrors(t *testing.T) {
	c := scenario(fake.OverLimit)
	out, evs, err := run(t, conGen(c), context.Background(), input("sms"))
	require.NoError(t, err, "invalid content after repair is saved, not an error (D16)")
	assert.Len(t, c.content, 2)
	last := evs[len(evs)-1]
	assert.Equal(t, "done", last.Type)
	assert.False(t, last.Valid)
	require.Len(t, last.Errors, 1)
	assert.Equal(t, content.FieldError{Field: "tr.sms_body", Code: content.CodeTooLong}, content.FieldError{Field: last.Errors[0].Field, Code: last.Errors[0].Code})
	assert.Equal(t, last.Errors, out.Errors)
	assert.NotEmpty(t, out.Contents["tr"].SMSBody, "the last attempt is kept for the editor to fix")
}

func TestContent_RefusalAfterFields(t *testing.T) {
	c := scenario(fake.Refusal)
	out, evs, err := run(t, conGen(c), context.Background(), input("sms"))
	assert.ErrorIs(t, err, service.ErrLLMRefused)
	assert.Equal(t, []string{"field", "error"}, evs.types())
	assert.Equal(t, "llm_refused", evs[len(evs)-1].Code)
	assert.Len(t, c.content, 1, "no retry after a refusal")
	assert.Equal(t, []string{llm.StatusRefused}, statuses(out.Attempts))
}

func TestContent_MaxTokensRetriedOnce(t *testing.T) {
	c := scenario(fake.MaxTokens)
	_, evs, err := run(t, conGen(c), context.Background(), input("sms"))
	assert.ErrorIs(t, err, service.ErrLLMTruncated)
	require.Len(t, c.content, 2)
	assert.Equal(t, 16000, c.content[1].MaxTokens)
	assert.Equal(t, []string{"field", "retrying", "field", "error"}, evs.types())
	assert.Equal(t, "llm_truncated", evs[len(evs)-1].Code)
}

func TestContent_ContextCanceledMidStream_NoRetry(t *testing.T) {
	c := &recording{Client: fake.Demo(2 * time.Millisecond)}
	brief := fake.DemoBriefs()[0].Brief
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var evs events
	out, err := conGen(c).Stream(ctx, service.ContentInput{Brief: brief, Channels: []string{"sms"}}, func(e service.ContentEvent) {
		evs = append(evs, e)
		if e.Type == "field" {
			cancel()
		}
	})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Len(t, c.content, 1)
	assert.Equal(t, "error", evs[len(evs)-1].Type)
	assert.Equal(t, "canceled", evs[len(evs)-1].Code)
	assert.Equal(t, []string{llm.StatusError}, statuses(out.Attempts))
}

func TestContent_ErrorsFromClient(t *testing.T) {
	for in, want := range map[error]string{
		llm.ErrUnavailable:          "llm_unavailable",
		llm.ErrTimeout:              "llm_timeout",
		llm.ErrMockUnsupportedBrief: "mock_unsupported_brief",
	} {
		c := &recording{Client: failing{Client: fake.New(fake.Valid), err: in}}
		_, evs, err := run(t, conGen(c), context.Background(), input("sms"))
		require.Error(t, err)
		assert.Len(t, c.content, 1)
		assert.Equal(t, []string{"error"}, evs.types())
		assert.Equal(t, want, evs[0].Code)
	}
}

func TestContent_InputValidation(t *testing.T) {
	bad := []service.ContentInput{
		{Brief: "b"},
		{Brief: "b", Channels: []string{"fax"}},
		{Brief: "b", Channels: []string{"sms", "fax"}},
		{Brief: "  ", Channels: []string{"sms"}},
	}
	for _, in := range bad {
		c := scenario(fake.Valid)
		_, evs, err := run(t, conGen(c), context.Background(), in)
		var ve *service.ValidationError
		require.ErrorAs(t, err, &ve, "%+v", in)
		assert.Empty(t, c.content)
		assert.Empty(t, evs)
	}
}
