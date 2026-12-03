// Package migrations, SQL migration dosyalarini binary'nin icine gomer;
// boylece imajda ayrica dosya kopyalamak gerekmez.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
