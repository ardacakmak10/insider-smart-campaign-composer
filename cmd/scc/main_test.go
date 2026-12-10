package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
)

func noEnv(string) string { return "" }

func TestRun_UnknownCommandPrintsUsage(t *testing.T) {
	var out bytes.Buffer
	code := run(context.Background(), []string{"zzz"}, noEnv, &out)
	assert.Equal(t, 2, code)
	assert.Contains(t, out.String(), "kullanim")
}

func TestRun_NoCommandPrintsUsage(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 2, run(context.Background(), nil, noEnv, &out))
	assert.Contains(t, out.String(), "kullanim")
}

// DATABASE_URL bos verilirse pgx sessizce localhost:5432'yi dener; container
// icinde bu anlasilmaz bir hataya donusur. Komut bunun yerine acikca soylemeli.
func TestRun_APIRequiresDatabaseURL(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 1, run(context.Background(), []string{"api"}, noEnv, &out))
	assert.Contains(t, out.String(), "DATABASE_URL")
}

func TestRun_MigrateRequiresDatabaseURL(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 1, run(context.Background(), []string{"migrate"}, noEnv, &out))
	assert.Contains(t, out.String(), "DATABASE_URL")
}

func TestRun_HealthcheckRequiresURL(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 2, run(context.Background(), []string{"healthcheck"}, noEnv, &out))
}

func TestRun_APIFailsFastWhenPortBusy(t *testing.T) {
	// Port doluysa sunucu "basladi" demeden ve DB'ye gitmeden hata vermeli.
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = busy.Close() })
	env := map[string]string{
		"DATABASE_URL": "postgres://u:p@127.0.0.1:1/x?sslmode=disable",
		"HTTP_ADDR":    busy.Addr().String(),
	}
	var out bytes.Buffer

	code := run(context.Background(), []string{"api"}, func(k string) string { return env[k] }, &out)

	assert.Equal(t, 1, code)
	assert.Contains(t, out.String(), "address already in use")
}

func TestNewHTTPServer_SetsTimeouts(t *testing.T) {
	srv := newHTTPServer(":0", http.NotFoundHandler())
	assert.Positive(t, srv.ReadHeaderTimeout)
	// ReadTimeout bilerek yok: Go'da uzun SSE cevaplarinda istegin context'ini
	// iptal edebilir. Yavas govdeye karsi nginx istegi tamponlar.
	assert.Zero(t, srv.ReadTimeout)
	assert.Positive(t, srv.IdleTimeout)
	assert.Zero(t, srv.WriteTimeout, "SSE uzun sureli yazar; yazma suresi sinirlanmamali")
}

func TestRun_SeedRequiresDatabaseURL(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 1, run(context.Background(), []string{"seed"}, noEnv, &out))
	assert.Contains(t, out.String(), "DATABASE_URL")
}

func TestRun_SeedRejectsUnknownFlag(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 2, run(context.Background(), []string{"seed", "--hepsi"}, noEnv, &out))
	assert.Contains(t, out.String(), "kullanim")
}

func TestRun_WorkerRequiresDatabaseURL(t *testing.T) {
	var out bytes.Buffer
	assert.Equal(t, 1, run(context.Background(), []string{"worker"}, noEnv, &out))
	assert.Contains(t, out.String(), "DATABASE_URL")
}

func TestRun_UsageListsWorker(t *testing.T) {
	var out bytes.Buffer
	run(context.Background(), nil, noEnv, &out)
	assert.Contains(t, out.String(), "worker")
}

func TestRun_DemoUsage(t *testing.T) {
	env := func(k string) string {
		if k == "DATABASE_URL" {
			return "postgres://u:p@127.0.0.1:1/x?sslmode=disable"
		}
		return ""
	}
	for _, args := range [][]string{
		{"demo"},
		{"demo", "zzz"},
		{"demo", "withdraw-consent"},
		{"demo", "withdraw-consent", "abc"},
		{"demo", "withdraw-consent", "0"},
		{"demo", "withdraw-consent", "7", "0"},
		{"demo", "withdraw-consent", "7", "101"},
		{"demo", "withdraw-consent", "7", "x"},
		{"demo", "withdraw-consent", "7", "6", "fazla"},
	} {
		var out bytes.Buffer
		assert.Equal(t, 2, run(context.Background(), args, env, &out), "%v", args)
		assert.Contains(t, out.String(), "withdraw-consent", "%v: usage names the demo command", args)
	}
}

// D75: scc eval tabloyu mock'la kosar, satir satir yazar ve hepsi gecince 0 doner.
func TestRunEval_MockPassesAll(t *testing.T) {
	var out bytes.Buffer
	code := runEval(context.Background(), &out, fake.Demo(0))
	assert.Equal(t, 0, code, out.String())
	assert.Contains(t, out.String(), "PASS case_sample")
	assert.Contains(t, out.String(), "SKIP demo_injection")
	assert.Contains(t, out.String(), "toplam: 18 gecti, 0 kaldi, 5 atlandi")
}
