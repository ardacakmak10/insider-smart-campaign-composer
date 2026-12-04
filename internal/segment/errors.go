package segment

import (
	"strconv"
	"strings"
)

// Hata kodlari. LLM'e geri bildirim ve API cevabi bu kodlari kullanir.
const (
	CodeInvalidJSON  = "invalid_json"
	CodeRequired     = "required"
	CodeInvalidType  = "invalid_type"
	CodeUnknownField = "unknown_field"
	CodeNotAllowed   = "not_allowed"
	CodeEmpty        = "empty"
	CodeTooMany      = "too_many"
	CodeTooFew       = "too_few"
	CodeUnknownValue = "unknown_value"
	CodeOutOfRange   = "out_of_range"
)

// Error tek bir dogrulama hatasidir. Path hatali yeri gosterir:
// "conditions[2].any_of[0].value". Kok icin bos dizedir.
type Error struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Errors bir segmentteki tum hatalardir; Parse ilk hatada durmaz.
type Errors []Error

func (e Errors) Error() string {
	parts := make([]string, len(e))
	for i, err := range e {
		parts[i] = err.Path + ": " + err.Code + ": " + err.Message
	}
	return strings.Join(parts, "; ")
}

func (e *Errors) add(path, code, message string) {
	*e = append(*e, Error{Path: path, Code: code, Message: message})
}

func key(path, k string) string {
	if path == "" {
		return k
	}
	return path + "." + k
}

func index(path string, i int) string {
	return path + "[" + strconv.Itoa(i) + "]"
}
