package service_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func publicJSON(t *testing.T, env map[string]string) (service.PublicConfig, string) {
	t.Helper()
	cfg, err := config.Load(func(k string) string { return env[k] })
	require.NoError(t, err)
	pub := service.NewConfigService(cfg).Public()
	b, err := json.Marshal(pub)
	require.NoError(t, err)
	return pub, string(b)
}

// Giris ekrani demo sifresini yalnizca varsayilan kullaniliyorsa gosterir;
// sifrenin kendisi hicbir durumda /api/config'ten gecmez.
func TestPublicConfig_ReportsWhetherDemoPasswordIsDefault(t *testing.T) {
	pub, body := publicJSON(t, nil)
	assert.True(t, pub.DemoPasswordIsDefault)
	assert.Contains(t, body, `"demo_password_is_default":true`)
	assert.NotContains(t, body, config.DefaultDemoPassword)

	pub, body = publicJSON(t, map[string]string{"SEED_DEMO_PASSWORD": "ozel-sifre-42"})
	assert.False(t, pub.DemoPasswordIsDefault)
	assert.NotContains(t, body, "ozel-sifre-42")
}

// Arayuz varsayilan sifreyi kendi sabitinden gosterir; iki taraf kopmasin.
func TestDefaultDemoPassword_MatchesFrontendConstant(t *testing.T) {
	b, err := os.ReadFile("../../web/src/stores/config.ts")
	require.NoError(t, err)
	assert.Contains(t, string(b), "DEFAULT_DEMO_PASSWORD = '"+config.DefaultDemoPassword+"'")
}

func TestPublicConfig_IncludesDemoBriefs(t *testing.T) {
	for _, env := range []map[string]string{nil, {"ANTHROPIC_API_KEY": "sk-x"}} {
		pub, body := publicJSON(t, env)
		require.Len(t, pub.DemoBriefs, 5, "listed in both modes (D35)")
		assert.Contains(t, body, `"demo_briefs":[{"id":"normal","title":`)
		assert.NotContains(t, body, "segment", "only id, title and brief are public")
	}
}
