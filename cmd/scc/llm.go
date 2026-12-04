package main

import (
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/anthropic"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
)

// demoChunkDelay mock modunda icerik parcalari arasindaki beklemedir; demoda
// stream gorunsun diye.
const demoChunkDelay = 40 * time.Millisecond

// newLLMClient key varsa gercek adapter'i, yoksa ornek brief'leri cozen mock'u
// kurar (D18, D35). Mock modunda SDK hic cagrilmaz.
func newLLMClient(c config.LLMConfig) llm.Client {
	if c.Mode != config.LLMModeAnthropic {
		return fake.Demo(demoChunkDelay)
	}
	return anthropic.New(anthropic.Options{
		APIKey: c.APIKey, Model: c.Model,
		SegmentEffort: c.SegmentEffort, ContentEffort: c.ContentEffort,
		MaxRetries: c.MaxRetries, Timeout: c.Timeout, ServerFallback: c.ServerFallback,
	})
}
