// Package content, SMS ve e-posta iceriginin kurallarini tasir: izinli
// placeholder'lar, karakter limitleri (rune), yedek metinler ve render (bolum 9.4, D20).
package content

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Karakter limitleri; rune olarak sayilir (D20).
const (
	MaxSMS     = 160
	MaxSubject = 80
	MaxBody    = 5000
)

// Izinli placeholder adlari.
const (
	PlaceholderFirstName = "first_name"
	PlaceholderCity      = "city"
)

// Icerik alan adlari (LLM ciktisindaki JSON anahtarlari).
const (
	FieldSMSBody      = "sms_body"
	FieldEmailSubject = "email_subject"
	FieldEmailBody    = "email_body"
)

// Hata kodlari.
const (
	CodeInvalidJSON        = "invalid_json"
	CodeRequired           = "required"
	CodeInvalidType        = "invalid_type"
	CodeUnknownField       = "unknown_field"
	CodeEmpty              = "empty"
	CodeTooLong            = "too_long"
	CodeUnknownPlaceholder = "unknown_placeholder"
)

const (
	channelSMS   = "sms"
	channelEmail = "email"
)

// Content secili kanallarin metinleridir. Secili olmayan kanalin alani bostur.
type Content struct {
	SMSBody      string `json:"sms_body,omitempty"`
	EmailSubject string `json:"email_subject,omitempty"`
	EmailBody    string `json:"email_body,omitempty"`
}

// Lengths segment kitlesindeki en uzun placeholder degerlerinin rune sayisidir.
type Lengths struct {
	FirstName int `json:"first_name"`
	City      int `json:"city"`
}

// FieldError bir icerik alanindaki dogrulama hatasidir. Message ASCII'dir.
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Fields secili kanallarin alanlarini sabit sirayla doner.
func Fields(channels []string) []string {
	var out []string
	if slices.Contains(channels, channelSMS) {
		out = append(out, FieldSMSBody)
	}
	if slices.Contains(channels, channelEmail) {
		out = append(out, FieldEmailSubject, FieldEmailBody)
	}
	return out
}

// Parse LLM'in icerik ciktisini yapisal olarak okur: yalnizca secili
// kanallarin alanlari olmali ve hepsi string olmali. Anlam kontrolu Validate'tedir.
func Parse(raw []byte, channels []string) (Content, []FieldError) {
	var top map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&top); err != nil || top == nil || dec.More() {
		return Content{}, []FieldError{{Field: "", Code: CodeInvalidJSON, Message: "output is not a json object"}}
	}

	want := Fields(channels)
	var errs []FieldError
	keys := make([]string, 0, len(top))
	for k := range top {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if !slices.Contains(want, k) {
			errs = append(errs, FieldError{Field: quoteField(k), Code: CodeUnknownField, Message: "field is not allowed for the selected channels"})
		}
	}

	var c Content
	for _, f := range want {
		v, ok := top[f]
		if !ok || string(bytes.TrimSpace(v)) == "null" {
			errs = append(errs, FieldError{Field: f, Code: CodeRequired, Message: f + " is required"})
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			errs = append(errs, FieldError{Field: f, Code: CodeInvalidType, Message: f + " must be a string"})
			continue
		}
		c.set(f, s)
	}
	return c, errs
}

// ParseLangs icerik ciktisini dillere gore okur (D66). Tek dilde cikti duz
// sekildedir ({"sms_body": ...}) ve o dile atanir; cok dilde dil anahtarli
// ic ice sekildedir ({"tr": {...}, "en": {...}}). Fazladan dil anahtari ve
// eksik dil hatadir. Hata yollari dil oneklidir (en.sms_body); ust duzeyde
// gecersiz JSON'un yolu bostur.
func ParseLangs(raw []byte, channels, langs []string) (map[string]Content, []FieldError) {
	out := map[string]Content{}
	if len(langs) == 1 {
		c, errs := Parse(raw, channels)
		out[langs[0]] = c
		return out, PrefixErrors(langs[0], errs)
	}
	errs := parseKeyed(raw, langs, "language", func(lang string) []FieldError {
		return requiredAll(lang, channels)
	}, func(lang string, v json.RawMessage) []FieldError {
		c, ferrs := Parse(v, channels)
		out[lang] = c
		for i := range ferrs {
			if ferrs[i].Field == "" {
				ferrs[i].Field = lang // dilin degeri nesne degil
				continue
			}
			ferrs[i].Field = lang + "." + ferrs[i].Field
		}
		return ferrs
	})
	return out, errs
}

// ParseSlots ParseLangs'in A/B halidir (D67). Tek varyantta ParseLangs'tir. Iki
// varyantta her dil nesnesi (tek dilde kok) {"A": {...}, "B": {...}} seklindedir.
// Sonucun anahtarlari ve hata yollari slot bicimindedir: A icin dil (tr.sms_body),
// B icin dil.B (tr.B.sms_body); JSON'daki A yolda gorunmez.
func ParseSlots(raw []byte, channels, langs, variants []string) (map[string]Content, []FieldError) {
	if len(variants) <= 1 {
		return ParseLangs(raw, channels, langs)
	}
	out := map[string]Content{}
	perLang := func(lang string, v []byte, root bool) []FieldError {
		cs, errs := ParseLangs(v, channels, variants)
		for vr, c := range cs {
			out[slotKey(lang, vr)] = c
		}
		for i, e := range errs {
			head, rest, _ := strings.Cut(e.Field, ".")
			switch {
			case e.Field == "" && root:
			case e.Field == "":
				errs[i].Field = lang
			case slices.Contains(variants, head):
				errs[i].Field = slotKey(lang, head)
				if rest != "" {
					errs[i].Field += "." + rest
				}
			default:
				errs[i].Field = lang + "." + e.Field
			}
		}
		return errs
	}
	if len(langs) == 1 {
		return out, perLang(langs[0], raw, true)
	}
	errs := parseKeyed(raw, langs, "language", func(lang string) []FieldError {
		var errs []FieldError
		for _, vr := range variants {
			errs = append(errs, requiredAll(slotKey(lang, vr), channels)...)
		}
		return errs
	}, func(lang string, v json.RawMessage) []FieldError { return perLang(lang, v, false) })
	return out, errs
}

// slotKey domain.Slot'un aynisidir (content domain'i import etmez).
func slotKey(lang, variant string) string {
	if variant == "B" {
		return lang + ".B"
	}
	return lang
}

// requiredAll on ekin altindaki her secili alan icin required hatasi doner.
func requiredAll(prefix string, channels []string) []FieldError {
	var errs []FieldError
	for _, f := range Fields(channels) {
		errs = append(errs, FieldError{Field: prefix + "." + f, Code: CodeRequired, Message: prefix + "." + f + " is required"})
	}
	return errs
}

// parseKeyed anahtarli bir ust nesneyi okur: fazladan anahtar hatadir (sirali),
// eksik anahtar icin missing, var olan icin one cagrilir. Ust duzeyde gecersiz
// JSON'un yolu bostur. what hata mesajindaki anahtar turudur.
func parseKeyed(raw []byte, keys []string, what string, missing func(string) []FieldError, one func(string, json.RawMessage) []FieldError) []FieldError {
	var top map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&top); err != nil || top == nil || dec.More() {
		return []FieldError{{Field: "", Code: CodeInvalidJSON, Message: "output is not a json object"}}
	}
	var errs []FieldError
	got := make([]string, 0, len(top))
	for k := range top {
		got = append(got, k)
	}
	slices.Sort(got)
	for _, k := range got {
		if !slices.Contains(keys, k) {
			errs = append(errs, FieldError{Field: quoteField(k), Code: CodeUnknownField, Message: what + " is not allowed"})
		}
	}
	for _, k := range keys {
		v, ok := top[k]
		if !ok {
			errs = append(errs, missing(k)...)
			continue
		}
		errs = append(errs, one(k, v)...)
	}
	return errs
}

// ValidateLangs her dilin icerigini Validate ile kontrol eder; eksik dil bos
// icerik sayilir. Hata yollari dil oneklidir.
func ValidateLangs(cs map[string]Content, channels, langs []string, l Lengths) []FieldError {
	var errs []FieldError
	for _, lang := range langs {
		errs = append(errs, PrefixErrors(lang, Validate(cs[lang], channels, l))...)
	}
	return errs
}

// PrefixErrors hata alan yollarina dili ekler: sms_body -> tr.sms_body.
// Alansiz hata (ust duzeyde invalid_json) oldugu gibi kalir.
func PrefixErrors(lang string, errs []FieldError) []FieldError {
	if len(errs) == 0 {
		return nil
	}
	out := make([]FieldError, len(errs))
	for i, e := range errs {
		if e.Field != "" {
			e.Field = lang + "." + e.Field
		}
		out[i] = e
	}
	return out
}

// Validate secili kanallarin alanlarini kontrol eder: bos olamaz, yalnizca
// izinli placeholder'lar kullanilir, en kotu durum uzunlugu limiti asmaz.
func Validate(c Content, channels []string, l Lengths) []FieldError {
	var errs []FieldError
	for _, f := range Fields(channels) {
		text := c.get(f)
		if strings.TrimSpace(text) == "" {
			errs = append(errs, FieldError{Field: f, Code: CodeEmpty, Message: f + " must not be empty"})
			continue
		}
		if bad, ok := firstUnknownPlaceholder(text); ok {
			errs = append(errs, FieldError{Field: f, Code: CodeUnknownPlaceholder,
				Message: fmt.Sprintf("placeholder %s is not allowed; use {{first_name}} or {{city}}", quoteInput(bad))})
		}
		if n, max := WorstCaseLength(text, l), limit(f); n > max {
			errs = append(errs, FieldError{Field: f, Code: CodeTooLong,
				Message: fmt.Sprintf("%s is %d characters in the worst case; limit is %d", f, n, max)})
		}
	}
	return errs
}

// WorstCaseLength metnin rune sayisidir; her izinli placeholder yerine
// max(kitledeki en uzun deger, yedek metin) uzunlugu sayilir (D20).
func WorstCaseLength(text string, l Lengths) int {
	eff := EffectiveLengths(l)
	n := 0
	for _, part := range split(text) {
		switch part.placeholder {
		case PlaceholderFirstName:
			n += eff.FirstName
		case PlaceholderCity:
			n += eff.City
		default:
			n += utf8.RuneCountInString(part.text)
		}
	}
	return n
}

func limit(field string) int {
	switch field {
	case FieldSMSBody:
		return MaxSMS
	case FieldEmailSubject:
		return MaxSubject
	default:
		return MaxBody
	}
}

func (c *Content) set(field, v string) {
	switch field {
	case FieldSMSBody:
		c.SMSBody = v
	case FieldEmailSubject:
		c.EmailSubject = v
	case FieldEmailBody:
		c.EmailBody = v
	}
}

func (c Content) get(field string) string {
	switch field {
	case FieldSMSBody:
		return c.SMSBody
	case FieldEmailSubject:
		return c.EmailSubject
	case FieldEmailBody:
		return c.EmailBody
	}
	return ""
}

// part metnin bir parcasidir: duz metin ya da izinli bir placeholder.
type part struct {
	text        string
	placeholder string
}

// split metni duz metin ve izinli placeholder parcalarina boler. Izinsiz ya da
// kapanmamis "{{...}}" duz metin olarak kalir.
func split(text string) []part {
	var parts []part
	for {
		i := strings.Index(text, "{{")
		if i < 0 {
			break
		}
		j := strings.Index(text[i+2:], "}}")
		if j < 0 {
			break
		}
		name := text[i+2 : i+2+j]
		if name != PlaceholderFirstName && name != PlaceholderCity {
			parts = append(parts, part{text: text[:i+2]})
			text = text[i+2:]
			continue
		}
		if i > 0 {
			parts = append(parts, part{text: text[:i]})
		}
		parts = append(parts, part{placeholder: name})
		text = text[i+2+j+2:]
	}
	if text != "" {
		parts = append(parts, part{text: text})
	}
	return parts
}

// firstUnknownPlaceholder "{{" ile baslayan ilk izinsiz ya da kapanmamis diziyi doner.
func firstUnknownPlaceholder(text string) (string, bool) {
	for {
		i := strings.Index(text, "{{")
		if i < 0 {
			return "", false
		}
		rest := text[i+2:]
		j := strings.Index(rest, "}}")
		if j < 0 {
			return text[i:], true
		}
		name := rest[:j]
		if name != PlaceholderFirstName && name != PlaceholderCity {
			return "{{" + name + "}}", true
		}
		text = rest[j+2:]
	}
}

const maxEcho = 64

// quoteInput kullanici/LLM girdisini kisaltip ASCII olarak tirnaklar.
func quoteInput(s string) string {
	if utf8.RuneCountInString(s) > maxEcho {
		s = string([]rune(s)[:maxEcho]) + "..."
	}
	return strconv.QuoteToASCII(s)
}

// quoteField bilinmeyen bir anahtari, duz bir tanimlayici degilse tirnaklar.
func quoteField(k string) string {
	if k != "" && len(k) <= maxEcho && strings.Trim(k, "abcdefghijklmnopqrstuvwxyz_0123456789") == "" {
		return k
	}
	return quoteInput(k)
}
