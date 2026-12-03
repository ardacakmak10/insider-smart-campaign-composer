package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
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
