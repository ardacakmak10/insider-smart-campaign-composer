package llm

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
)

// Semalar statik dosyalardir; calisma aninda uretilmez (bolum 9.2). Kurallar
// (D14): recursive degil, tum alanlar required, additionalProperties false.
// TestSegmentSchema_EnumsMatchCatalog enum'larin katalogla ayni kalmasini saglar.
//
//go:embed schemas/*.json
var schemaFS embed.FS

func mustSchema(name string) json.RawMessage {
	b, err := schemaFS.ReadFile("schemas/" + name)
	if err != nil || !json.Valid(b) {
		panic("llm: sema okunamadi: " + name)
	}
	return b
}

var (
	segmentSchema      = mustSchema("segment.json")
	contentSchemaSMS   = mustSchema("content_sms.json")
	contentSchemaEmail = mustSchema("content_email.json")
	contentSchemaBoth  = mustSchema("content_both.json")
)

// SegmentSchema segment cagrisinin cikti semasidir.
func SegmentSchema() json.RawMessage { return slices.Clone(segmentSchema) }

// ContentSchema secili kanallarin ve dillerin icerik semasidir (D32, D66).
// Tek dilde (ya da dil yoksa) kanal semasinin kendisidir; cok dilde her dil
// anahtari ayni kanal semasini tasir ve hepsi zorunludur. Kanal listesi bos
// olamaz ve yalnizca "sms" ve "email" icerebilir; diller "tr" ve "en". Iki
// varyantta (D67) her dilin (tek dilde kokun) semasi {"A": ..., "B": ...} olur.
func ContentSchema(channels, langs []string, variants ...string) (json.RawMessage, error) {
	one, err := channelSchema(channels)
	if err == nil && len(variants) > 1 {
		props := map[string]json.RawMessage{}
		for _, v := range variants {
			props[v] = one
		}
		one, err = json.Marshal(map[string]any{
			"type": "object", "additionalProperties": false, "required": variants, "properties": props,
		})
	}
	if err != nil || len(langs) <= 1 {
		return one, err
	}
	props := map[string]json.RawMessage{}
	for _, lang := range langs {
		if lang != "tr" && lang != "en" {
			return nil, fmt.Errorf("llm: unknown language %q", lang)
		}
		props[lang] = one
	}
	return json.Marshal(map[string]any{
		"type": "object", "additionalProperties": false, "required": langs, "properties": props,
	})
}

func channelSchema(channels []string) (json.RawMessage, error) {
	if len(channels) == 0 {
		return nil, fmt.Errorf("llm: no channel selected")
	}
	for _, ch := range channels {
		if ch != "sms" && ch != "email" {
			return nil, fmt.Errorf("llm: unknown channel %q", ch)
		}
	}
	sms, email := slices.Contains(channels, "sms"), slices.Contains(channels, "email")
	switch {
	case sms && email:
		return slices.Clone(contentSchemaBoth), nil
	case sms:
		return slices.Clone(contentSchemaSMS), nil
	default:
		return slices.Clone(contentSchemaEmail), nil
	}
}
