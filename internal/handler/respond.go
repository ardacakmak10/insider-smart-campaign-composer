// Package handler, HTTP katmanidir: istegi okur, service'i cagirir, cevabi yazar.
// Is mantigi ve SQL burada olmaz.
package handler

import (
	"encoding/json"
	"net/http"
)

// errorBody, tum hata cevaplarinin tek formatidir (tasarim dokumani bolum 8):
// { "error": { "code": "...", "message": "...", "fields": { ... } } }
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	WriteJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message, Fields: fields}})
}
