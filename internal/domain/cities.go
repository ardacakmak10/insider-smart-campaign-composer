package domain

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// cities.txt: seed'deki sehirler ve agirliklari. Segment DSL validator'i
// (plan 03) yalnizca bu sehirleri kabul eder. Turkce adlar UTF-8 veri
// dosyasindadir; kod dosyalari ASCII kalir.
//
//go:embed data/cities.txt
var citiesTxt string

var cityNames, cityWeights = parseCities(citiesTxt)

func parseCities(s string) ([]string, map[string]int) {
	var names []string
	weights := map[string]int{}
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.LastIndexByte(line, ' ')
		w, err := strconv.Atoi(line[i+1:])
		if i < 1 || err != nil || w <= 0 {
			panic(fmt.Sprintf("domain: cities.txt satiri hatali: %q", line))
		}
		name := strings.TrimSpace(line[:i])
		names = append(names, name)
		weights[name] = w
	}
	return names, weights
}

// KnownCities, sehirleri dosyadaki sirayla doner (ilk: en agir).
func KnownCities() []string { return slices.Clone(cityNames) }

// CityWeights, sehir -> agirlik.
func CityWeights() map[string]int { return maps.Clone(cityWeights) }
