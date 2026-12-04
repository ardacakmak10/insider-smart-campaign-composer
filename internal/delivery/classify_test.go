package delivery_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
)

func TestClassify_Table(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		err    error
		kind   delivery.Kind
		code   string
		msgID  string
	}{
		{"accepted", 202, `{"message_id":"m1"}`, nil, delivery.KindSent, "", "m1"},
		{"duplicate", 200, `{"message_id":"m1","duplicate":true}`, nil, delivery.KindSent, "", "m1"},
		{"invalid recipient", 400, `{"error":"invalid_recipient"}`, nil, delivery.KindPermanent, "http_400", ""},
		{"not found", 404, ``, nil, delivery.KindPermanent, "http_404", ""},
		{"rate limited", 429, ``, nil, delivery.KindRateLimited, "http_429", ""},
		{"server error", 500, ``, nil, delivery.KindRetry, "http_500", ""},
		{"unavailable", 503, ``, nil, delivery.KindRetry, "http_503", ""},
		{"network", 0, ``, errors.New("dial tcp: connection refused"), delivery.KindRetry, "network", ""},
		{"timeout", 0, ``, fmt.Errorf("post: %w", context.DeadlineExceeded), delivery.KindRetry, "timeout", ""},
	}
	for _, tc := range cases {
		o := delivery.Classify(tc.status, http.Header{}, []byte(tc.body), tc.err, t0)
		assert.Equal(t, tc.kind, o.Kind, tc.name)
		assert.Equal(t, tc.code, o.Code, tc.name)
		assert.Equal(t, tc.msgID, o.MessageID, tc.name)
		if tc.kind != delivery.KindSent {
			assert.NotEmpty(t, o.Message, tc.name)
		}
	}
}

// Review Focus 3.
func TestClassify_RetryAfterForms(t *testing.T) {
	cases := []struct {
		header string
		has    bool
		want   time.Duration
	}{
		{"5", true, 5 * time.Second},
		{" 0 ", true, 0},
		{t0.Add(3 * time.Second).Format(http.TimeFormat), true, 3 * time.Second},
		{t0.Add(-time.Hour).Format(http.TimeFormat), true, 0},
		{"-1", false, 0},
		{"abc", false, 0},
		{"1.5", false, 0},
		{"", false, 0},
		// Final review, Minor 1: a huge value must not overflow to a negative wait.
		{"10000000000", true, time.Duration(math.MaxInt64)},
		{"99999999999999999999", true, time.Duration(math.MaxInt64)},
	}
	for _, tc := range cases {
		h := http.Header{}
		if tc.header != "" {
			h.Set("Retry-After", tc.header)
		}
		o := delivery.Classify(http.StatusTooManyRequests, h, nil, nil, t0)
		assert.Equal(t, delivery.KindRateLimited, o.Kind, tc.header)
		assert.Equal(t, tc.has, o.HasRetryAfter, tc.header)
		assert.Equal(t, tc.want, o.RetryAfter, tc.header)
	}
}
