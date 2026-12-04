package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
)

func TestNewLLMClient_FollowsMode(t *testing.T) {
	cfg, err := config.Load(func(string) string { return "" })
	require.NoError(t, err)
	assert.Equal(t, llm.ModeMock, newLLMClient(cfg.LLM).Mode())

	cfg, err = config.Load(func(k string) string {
		if k == "ANTHROPIC_API_KEY" {
			return "sk-test"
		}
		return ""
	})
	require.NoError(t, err)
	c := newLLMClient(cfg.LLM)
	assert.Equal(t, llm.ModeAnthropic, c.Mode())
	assert.Equal(t, "claude-opus-5-5", c.Model())
}
