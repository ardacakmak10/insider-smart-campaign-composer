package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRunHealthcheck(t *testing.T) {
	ctx := context.Background()
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	t.Cleanup(ok.Close)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	t.Cleanup(bad.Close)

	assert.NoError(t, runHealthcheck(ctx, ok.URL, 2*time.Second))
	assert.Error(t, runHealthcheck(ctx, bad.URL, 2*time.Second))
	assert.Error(t, runHealthcheck(ctx, "http://127.0.0.1:1", 2*time.Second))
}
