package seed_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
)

var anchor = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func TestGenerate_IsDeterministic(t *testing.T) {
	a := seed.Generate(500, anchor)
	b := seed.Generate(500, anchor)
	assert.Equal(t, a, b)
}

func between(t *testing.T, name string, got, n int, lo, hi float64) {
	t.Helper()
	r := float64(got) / float64(n)
	assert.True(t, r >= lo && r <= hi, "%s orani %.3f, beklenen [%.2f, %.2f]", name, r, lo, hi)
}

func TestGenerate_HasRequiredEdgeCases(t *testing.T) {
	const n = 5000
	d := seed.Generate(n, anchor)
	require.Len(t, d.Customers, n)

	phoneRe := regexp.MustCompile(`^\+905[0-9]{9}$`)
	known := map[string]bool{}
	for _, c := range domain.KnownCities() {
		known[c] = true
	}
	var emptyName, noSMS, noEmail, en, long, badPhone, badEmail, istanbul int
	phones := map[string]bool{}
	for i, c := range d.Customers {
		require.Equal(t, int64(i+1), c.ID)
		require.Regexp(t, phoneRe, c.Phone)
		require.True(t, known[c.City], c.City)
		require.Contains(t, []string{"tr", "en"}, c.Language)
		require.False(t, phones[c.Phone], "telefon tekrar etmemeli: %s", c.Phone)
		phones[c.Phone] = true
		require.False(t, c.ConsentUpdatedAt.Before(c.CreatedAt))
		require.True(t, c.ConsentUpdatedAt.Before(anchor))

		if c.FirstName == "" {
			emptyName++
		}
		if !c.SMSConsent {
			noSMS++
		}
		if !c.EmailConsent {
			noEmail++
		}
		if c.Language == "en" {
			en++
		}
		if utf8.RuneCountInString(c.FirstName) >= 25 {
			long++
		}
		if domain.IsInvalidRecipient("sms", c.Phone) {
			badPhone++
		}
		if domain.IsInvalidRecipient("email", c.Email) {
			badEmail++
			assert.Equal(t, fmt.Sprintf("musteri%05d@%s", c.ID, domain.InvalidEmailDomain), c.Email)
		} else {
			assert.Equal(t, fmt.Sprintf("musteri%05d@example.com", c.ID), c.Email)
		}
		if c.City == "\u0130stanbul" {
			istanbul++
		}
	}
	between(t, "bos first_name", emptyName, n, 0.01, 0.03)
	between(t, "SMS izni yok", noSMS, n, 0.09, 0.15)
	between(t, "e-posta izni yok", noEmail, n, 0.09, 0.15)
	between(t, "en dili", en, n, 0.06, 0.10)
	assert.Equal(t, 20, long, "uzun isimli musteri sayisi")
	between(t, "gecersiz telefon", badPhone, n, 0.005, 0.015)
	between(t, "gecersiz e-posta", badEmail, n, 0.005, 0.015)
	between(t, "Istanbul", istanbul, n, 0.35, 0.45)

	// Olay profilleri: son 90 gunde 5+ satin alma (VIP) ve son 30 gunde sepete
	// ekleyip son 30 gunde satin almayanlar (ornek brief).
	purch90 := map[int64]int{}
	cart30 := map[int64]bool{}
	purch30 := map[int64]bool{}
	for _, e := range d.Events {
		age := anchor.Sub(e.OccurredAt)
		switch e.Type {
		case "purchase":
			if age <= 90*24*time.Hour {
				purch90[e.CustomerID]++
			}
			if age <= 30*24*time.Hour {
				purch30[e.CustomerID] = true
			}
		case "cart_add":
			if age <= 30*24*time.Hour {
				cart30[e.CustomerID] = true
			}
		}
	}
	vip := 0
	for _, k := range purch90 {
		if k >= 5 {
			vip++
		}
	}
	abandoned := 0
	for id := range cart30 {
		if !purch30[id] {
			abandoned++
		}
	}
	between(t, "VIP", vip, n, 0.02, 0.04)
	between(t, "sepeti terk eden", abandoned, n, 0.17, 0.23)
}

func TestGenerate_EventsAreBeforeAnchor(t *testing.T) {
	d := seed.Generate(2000, anchor)
	require.NotEmpty(t, d.Events)
	types := map[string]int{}
	for _, e := range d.Events {
		require.True(t, e.OccurredAt.Before(anchor), "olay anchor'dan once olmali: %v", e.OccurredAt)
		require.True(t, e.CustomerID >= 1 && e.CustomerID <= 2000)
		types[e.Type]++
		if e.Type == "purchase" {
			require.Positive(t, e.AmountCents)
		} else {
			require.Zero(t, e.AmountCents)
		}
	}
	for _, typ := range []string{"product_view", "cart_add", "purchase"} {
		assert.Positive(t, types[typ], typ)
	}
	assert.False(t, strings.Contains(fmt.Sprint(types), "refund"))
}
