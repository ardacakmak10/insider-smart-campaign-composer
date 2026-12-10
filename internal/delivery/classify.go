package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Kind provider cevabinin turudur (D10).
type Kind int

const (
	// KindSent: kabul edildi ya da ayni key daha once kabul edilmisti.
	KindSent Kind = iota
	// KindRetry: 5xx, ag hatasi, timeout. Ayni key ile tekrar denemek guvenli.
	KindRetry
	// KindRateLimited: 429; kanal Retry-After suresince durur.
	KindRateLimited
	// KindPermanent: diger 4xx; tekrar denenmez.
	KindPermanent
)

// Outcome bir gonderim denemesinin sonucudur. Message aliciyi icermez.
type Outcome struct {
	Kind          Kind
	MessageID     string
	RetryAfter    time.Duration
	HasRetryAfter bool
	Code          string
	Message       string
}

// Classify HTTP cevabini ya da istek hatasini Outcome'a cevirir. now,
// HTTP-date bicimindeki Retry-After'i sureye cevirmek icindir.
// codeTimeout zaman asimidir; son denemede satir teslimi belirsiz olur (D76).
const codeTimeout = "timeout"

func Classify(status int, h http.Header, body []byte, err error, now time.Time) Outcome {
	if err != nil {
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return Outcome{Kind: KindRetry, Code: codeTimeout, Message: "saglayici zamaninda cevap vermedi"}
		}
		return Outcome{Kind: KindRetry, Code: "network", Message: "saglayiciya baglanilamadi"}
	}
	var payload struct {
		MessageID string `json:"message_id"`
		Error     string `json:"error"`
	}
	_ = json.Unmarshal(body, &payload)
	code := "http_" + strconv.Itoa(status)
	msg := func(def string) string {
		if payload.Error != "" {
			return fmt.Sprintf("%s (%s)", def, truncate(payload.Error, 100))
		}
		return def
	}
	switch {
	case status >= 200 && status < 300:
		return Outcome{Kind: KindSent, MessageID: payload.MessageID}
	case status == http.StatusTooManyRequests:
		d, ok := retryAfter(h.Get("Retry-After"), now)
		return Outcome{Kind: KindRateLimited, Code: code, Message: msg("saglayici hiz siniri"), RetryAfter: d, HasRetryAfter: ok}
	case status >= 400 && status < 500:
		return Outcome{Kind: KindPermanent, Code: code, Message: msg("saglayici mesaji reddetti")}
	default:
		return Outcome{Kind: KindRetry, Code: code, Message: msg("saglayici hatasi")}
	}
}

// retryAfter saniye ya da HTTP-date kabul eder. Gecmis tarih 0'dir; bozuk ya
// da negatif deger "yok" sayilir.
func retryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		if n < 0 {
			return 0, false
		}
		// Cok buyuk deger Duration'i tasirmasin: en buyuk sure sayilir, cagiran
		// RetryAfterCap ile kirpar.
		if err != nil || n > math.MaxInt64/int64(time.Second) {
			return time.Duration(math.MaxInt64), true
		}
		return time.Duration(n) * time.Second, true
	}
	t, err := http.ParseTime(v)
	if err != nil {
		return 0, false
	}
	return max(t.Sub(now), 0), true
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
