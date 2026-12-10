package fake

import _ "embed"

// parser_eval.json brief -> beklenen kural tablosudur (D71). Mock'un parser testi
// ve `scc eval` (D75) ayni dosyayi okur; imajda dosya yolu gerekmesin diye gomulur.
//
//go:embed data/parser_eval.json
var evalJSON []byte

// EvalCasesJSON eval tablosunun ham JSON'udur.
func EvalCasesJSON() []byte { return evalJSON }
