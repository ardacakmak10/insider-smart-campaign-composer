package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

// maxBodyBytes, JSON govdelerinin ust siniridir. nginx 1m'de keser; bu ikinci
// savunma hattidir (api dogrudan cagrildiginda da gecerli).
const maxBodyBytes = 1 << 20

// decodeJSON, govdeyi v'ye okur. Bozuk ya da cok buyuk govdede 400
// invalid_json yazar ve false doner.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
		return false
	}
	return true
}

// emptyBody alan beklemeyen uclar icindir: govde yok, bos ya da {} olabilir.
// Bozuk JSON 400 invalid_json, bilinen olmayan her alan 422 validation_error.
func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
		return false
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return true
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
		return false
	}
	if len(fields) > 0 {
		out := map[string]string{}
		for k := range fields {
			out[k] = "desteklenmiyor"
		}
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", out)
		return false
	}
	return true
}

// clientIP, istegi yapan istemcinin IP'sidir. nginx X-Forwarded-For'u
// $remote_addr ile ezer (istemcinin gonderdigi deger gecmez); api dogrudan
// cagrilirsa RemoteAddr kullanilir.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
