// Package seed, demo verisini (kullanicilar ve sonraki adimda musteriler)
// veritabanina yazar. Turkce metinler kod dosyasinda degil, data/ altindaki
// UTF-8 veri dosyalarindadir.
package seed

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

// Account, bir demo hesabidir. Sifre burada yoktur: hepsi SEED_DEMO_PASSWORD'u kullanir.
type Account struct {
	Email   string   `json:"email"`
	Name    string   `json:"name"`
	Roles   []string `json:"roles"`
	Purpose string   `json:"purpose"`
}

//go:embed data/demo_accounts.json
var demoAccountsJSON []byte

var demoAccounts = mustParseAccounts(demoAccountsJSON)

func mustParseAccounts(b []byte) []Account {
	var accs []Account
	if err := json.Unmarshal(b, &accs); err != nil {
		panic(fmt.Sprintf("seed: demo_accounts.json okunamadi: %v", err))
	}
	return accs
}

// DemoAccounts, gomulu demo hesaplarinin bir kopyasini doner.
func DemoAccounts() []Account {
	out := make([]Account, len(demoAccounts))
	for i, a := range demoAccounts {
		a.Roles = slices.Clone(a.Roles)
		out[i] = a
	}
	return out
}
