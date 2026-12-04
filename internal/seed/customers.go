package seed

import (
	_ "embed"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// DefaultCustomers: `scc seed`in yazdigi musteri sayisi (D42).
const DefaultCustomers = 5000

// rngSeed: sabit tohum; ayni anchor ile her calisma ayni veriyi uretir (D27).
const rngSeed = 20261203

type (
	Customer = repository.SeedCustomer
	Event    = repository.SeedEvent
)

type Dataset struct {
	Customers []Customer
	Events    []Event
}

//go:embed data/first_names_tr.txt
var firstNamesTR string

//go:embed data/first_names_en.txt
var firstNamesEN string

//go:embed data/last_names.txt
var lastNamesTxt string

//go:embed data/long_first_names.txt
var longFirstNamesTxt string

var (
	namesTR   = lines(firstNamesTR)
	namesEN   = lines(firstNamesEN)
	lastNames = lines(lastNamesTxt)
	longNames = lines(longFirstNamesTxt)
)

func lines(s string) []string {
	var out []string
	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

const day = 24 * time.Hour

// Musteri profilleri. Oranlar tasarim dokumani bolum 16.1 ve plan 02 Task 6'dan.
const (
	profileRegular = iota
	profileVIP     // son 90 gunde 5-8 satin alma; yarisi son 30 gunde sepeti terk etmis
	profileAbandon // son 30 gunde sepete ekleyip son 30 gunde satin almayan
)

// longNameEvery: her 250. musteri (id%250 == 7) SMS uzunluk sinirini zorlayan
// uzun bir ada sahiptir; 5.000 musteride 20 kisi.
const longNameEvery = 250

// Generate, n musteri ve olaylarini uretir. Saf fonksiyondur: ayni n ve anchor
// her zaman ayni sonucu verir. Tum olaylar anchor'dan oncedir.
func Generate(n int, anchor time.Time) Dataset {
	rng := rand.New(rand.NewPCG(rngSeed, rngSeed))
	cities := domain.KnownCities()
	weights := domain.CityWeights()
	totalWeight := 0
	for _, c := range cities {
		totalWeight += weights[c]
	}
	pickCity := func() string {
		x := rng.IntN(totalWeight)
		for _, c := range cities {
			if x < weights[c] {
				return c
			}
			x -= weights[c]
		}
		return cities[0]
	}
	// before, anchor'dan [min, max) kadar onceki bir ani doner (saniye hassasiyetinde).
	before := func(minAgo, maxAgo time.Duration) time.Time {
		span := int64((maxAgo - minAgo) / time.Second)
		return anchor.Add(-minAgo - time.Duration(rng.Int64N(span))*time.Second)
	}

	d := Dataset{Customers: make([]Customer, 0, n)}
	phones := map[string]bool{}
	for i := 1; i <= n; i++ {
		id := int64(i)
		c := Customer{ID: id, Language: "tr"}
		if rng.Float64() < 0.08 {
			c.Language = "en"
		}
		switch {
		case i%longNameEvery == 7:
			c.FirstName = longNames[rng.IntN(len(longNames))]
		case rng.Float64() < 0.02:
			c.FirstName = ""
		case c.Language == "en":
			c.FirstName = namesEN[rng.IntN(len(namesEN))]
		default:
			c.FirstName = namesTR[rng.IntN(len(namesTR))]
		}
		c.LastName = lastNames[rng.IntN(len(lastNames))]

		c.Email = fmt.Sprintf("musteri%05d@example.com", id)
		if rng.Float64() < 0.01 {
			c.Email = fmt.Sprintf("musteri%05d@%s", id, domain.InvalidEmailDomain)
		}
		invalidPhone := rng.Float64() < 0.01
		for {
			if invalidPhone {
				c.Phone = fmt.Sprintf("%s%07d", domain.InvalidPhonePrefix, rng.IntN(10_000_000))
			} else {
				c.Phone = fmt.Sprintf("+905%d%08d", 3+rng.IntN(3), rng.IntN(100_000_000))
			}
			if !phones[c.Phone] {
				phones[c.Phone] = true
				break
			}
		}

		c.City = pickCity()
		c.BirthDate = before(18*365*day, 70*365*day).Truncate(day)
		c.CreatedAt = before(30*day, 4*365*day)
		c.ConsentUpdatedAt = c.CreatedAt.Add(time.Duration(rng.Int64N(int64(anchor.Sub(c.CreatedAt)/time.Second))) * time.Second)
		c.SMSConsent = rng.Float64() >= 0.12
		c.EmailConsent = rng.Float64() >= 0.12
		d.Customers = append(d.Customers, c)

		profile := profileRegular
		switch x := rng.Float64(); {
		case x < 0.03:
			profile = profileVIP
		case x < 0.23:
			profile = profileAbandon
		}

		add := func(typ string, at time.Time) {
			e := Event{CustomerID: id, Type: typ, OccurredAt: at}
			if typ == "purchase" {
				e.AmountCents = 5_000 + rng.Int64N(495_000) // 50 - 5.000 TL
			}
			d.Events = append(d.Events, e)
		}

		for range rng.IntN(9) {
			add("product_view", before(time.Minute, 180*day))
		}
		switch profile {
		case profileVIP:
			// Yarisi "uzaklasan VIP": satin almalari 31-89 gun once, son 30 gunde
			// sepete ekleyip almamis. VIP ornek brief'i oneriyle bos kalmasin (bolum 16.1).
			if rng.Float64() < 0.5 {
				for range 5 + rng.IntN(4) {
					add("purchase", before(31*day, 89*day))
				}
				for range 1 + rng.IntN(2) {
					add("cart_add", before(time.Hour, 29*day))
				}
				break
			}
			for range 5 + rng.IntN(4) {
				add("purchase", before(time.Hour, 89*day))
			}
		case profileAbandon:
			for range 1 + rng.IntN(3) {
				add("cart_add", before(time.Hour, 29*day))
			}
			// Eski satin almalar olabilir; son 30 gunde olmaz.
			for range rng.IntN(3) {
				add("purchase", before(31*day, 180*day))
			}
		default:
			// Son 30 gundeki sepete ekleme her zaman bir satin almayla biter;
			// boylece "sepeti terk eden" kitlesi profileAbandon ve uzaklasan VIP'lerdir.
			for range rng.IntN(3) {
				at := before(2*time.Hour, 180*day)
				add("cart_add", at)
				if anchor.Sub(at) < 31*day || rng.Float64() < 0.5 {
					ago := anchor.Sub(at)
					add("purchase", anchor.Add(-time.Minute-time.Duration(rng.Int64N(int64((ago-2*time.Minute)/time.Second)))*time.Second))
				}
			}
		}
	}
	return d
}
