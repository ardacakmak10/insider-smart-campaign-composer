package fake

// Brief ayristiricisinin kriter tanicilari (D71): sure, uyelik, tekrar sayisi,
// olaylar, sehir, yas ve dil. Tanidiklari kosula, emin olamadiklari unmapped'e gider.

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// --- sure ("son N gun") ---

func (p *briefParse) findWindows() {
	for i := 0; i < len(p.toks); i++ {
		t, ok := p.word(i)
		if !ok {
			continue
		}
		start, numAt := -1, -1
		if t.base == "son" {
			start, numAt = i, i+1
		} else if _, _, isNum := p.number(i); isNum {
			start, numAt = i, i
		}
		if start < 0 {
			continue
		}
		n, w, ok := p.number(numAt)
		if !ok {
			continue
		}
		u, ok := p.word(numAt + w)
		if !ok {
			continue
		}
		mult, unclear, ok := unit(u)
		if !ok {
			continue
		}
		end := numAt + w + 1
		tail := false
		if nt, ok := p.word(end); ok && slices.Contains(lex.WindowTail, nt.base) {
			end++
			tail = true
		}
		// "son"suz bir sure yalnizca "icinde" gibi bir ekle sure sayilir ("30 gun icinde").
		if t.base != "son" && !tail {
			continue
		}
		p.windows = append(p.windows, window{start: start, end: end, days: n * mult, unclear: unclear})
		i = end - 1
	}
}

// --- uyelik suresi ---

func (p *briefParse) findMembership() {
	for wi := range p.windows {
		w := &p.windows[wi]
		// "son 30 gun icinde uye olan": uyelik suresi en fazla N gun.
		m, ok1 := p.word(w.end)
		b, ok2 := p.word(w.end + 1)
		if ok1 && ok2 && strings.HasPrefix(m.base, lex.MemberWord) && strings.HasPrefix(b.base, lex.MemberBecome) {
			w.used = true
			if w.unclear {
				p.addUnmapped(w.start, w.end+2, "window_unclear")
				continue
			}
			p.setAttr(w.start, w.end+2, segment.FieldMembershipDays, segment.OpLte, w.days)
		}
	}
	for i := range p.toks {
		// "en az 30 gundur uye": uyelik suresi en az N gun.
		t, ok := p.word(i)
		if !ok || p.toks[i].used || t.base != "en" {
			continue
		}
		if a, ok := p.word(i + 1); !ok || a.base != "az" {
			continue
		}
		n, w, ok := p.number(i + 2)
		if !ok {
			continue
		}
		u, ok := p.word(i + 2 + w)
		if !ok {
			continue
		}
		mult, unclear, ok := unit(u)
		m, okm := p.word(i + 3 + w)
		if !ok || !okm || !strings.HasPrefix(m.base, lex.MemberWord) {
			continue
		}
		end := i + 4 + w
		if unclear {
			p.addUnmapped(i, end, "window_unclear")
			continue
		}
		p.setAttr(i, end, segment.FieldMembershipDays, segment.OpGte, n*mult)
	}
}

// setAttr bir alan kosulu ekler; ayni alan ikinci kez gecerse ifade belirsizdir.
func (p *briefParse) setAttr(from, to int, field, op string, value any) {
	if _, dup := p.attrs[field]; dup {
		p.addUnmapped(from, to, "no_catalog")
		return
	}
	if !inRange(field, value) {
		reason := "no_catalog"
		if field == segment.FieldAge {
			reason = "age_range"
		}
		p.addUnmapped(from, to, reason)
		return
	}
	raw, _ := json.Marshal(value)
	p.attrs[field] = segment.Condition{Kind: "attribute", Field: field, Op: op, Value: raw}
	p.use(from, to)
}

func inRange(field string, value any) bool {
	lo, hi, ok := segment.Range(field)
	if !ok {
		return true
	}
	check := func(v int) bool { return v >= lo && v <= hi }
	switch v := value.(type) {
	case int:
		return check(v)
	case []int:
		return len(v) == 2 && check(v[0]) && check(v[1]) && v[0] <= v[1]
	}
	return true
}

// --- tekrar sayisi ("en az 3 kez") ---

func (p *briefParse) findCounts() {
	for i := range p.toks {
		if p.toks[i].used {
			continue
		}
		start := i
		at := i
		if t, ok := p.word(i); ok && t.base == "en" {
			if a, ok := p.word(i + 1); ok && a.base == "az" {
				at = i + 2
			}
		}
		n, w, ok := p.number(at)
		if !ok {
			continue
		}
		c, ok := p.word(at + w)
		if !ok || !hasPrefixAny(c.base, lex.CountWords) {
			continue
		}
		p.counts = append(p.counts, count{start: start, end: at + w + 1, n: n})
		p.use(start, at+w+1)
	}
}

// --- olaylar ---

// verb t'nin stem fiili olup olmadigini ve olumsuz olup olmadigini soyler:
// "almayan" -> olumsuz, "alan"/"almis"/"alip" -> olumlu.
func verb(t token, stem string) (match, negative bool) {
	if !strings.HasPrefix(t.base, stem) {
		return false, false
	}
	rest := t.base[len(stem):]
	return true, strings.HasPrefix(rest, "ma") || strings.HasPrefix(rest, "me")
}

func (p *briefParse) findEvents() {
	for _, def := range lex.Events {
		for i := range p.toks {
			t, ok := p.word(i)
			if !ok || p.toks[i].used {
				continue
			}
			from, verbAt, negative := -1, -1, false
			if len(def.Triggers) == 0 {
				// Fiil tek basina olayi anlatir ("goruntuleyen"); onundeki "urun" ona aittir.
				for _, v := range def.Verbs {
					if m, neg := verb(t, v); m {
						from, verbAt, negative = i, i, neg
						if prev, ok := p.word(i - 1); ok && !p.toks[i-1].used && slices.Contains(lex.EventFillers, prev.base) {
							from = i - 1
						}
						break
					}
				}
			} else if hasPrefixAny(t.base, def.Triggers) {
				// Tetikleyiciden sonraki 3 kelime icinde fiili ara; listedeki ilk fiil once
				// aranir ("satin alma yapmayan": "yap", "alma"dan once gelir).
			search:
				for _, v := range def.Verbs {
					for j := i + 1; j <= i+3; j++ {
						u, ok := p.word(j)
						if !ok || p.toks[j].used {
							break
						}
						if m, neg := verb(u, v); m {
							from, verbAt, negative = i, j, neg
							break search
						}
						if !slices.Contains(lex.EventFillers, u.base) {
							break
						}
					}
				}
			}
			if verbAt < 0 {
				continue
			}
			p.addEvent(def.Event, from, verbAt+1, negative)
		}
	}
}

func (p *briefParse) addEvent(event string, from, to int, negative bool) {
	sentence := p.toks[from].sentence
	// Sure: ayni cumlede olaydan onceki en yakin sure; yoksa sonraki en yakin.
	wi := -1
	for k := range p.windows {
		w := p.windows[k]
		if p.toks[w.start].sentence != sentence || (w.used && w.days == 0) {
			continue
		}
		if p.isMembershipWindow(k) {
			continue
		}
		if w.start < from && (wi < 0 || w.start > p.windows[wi].start || p.windows[wi].start > from) {
			wi = k
		} else if w.start > from && wi < 0 {
			wi = k
		}
	}
	// Tekrar sayisi: olayin hemen onunde.
	minCount := 1
	ci := -1
	for k, c := range p.counts {
		if c.end <= from && from-c.end <= 1 && p.toks[c.start].sentence == sentence {
			ci = k
			minCount = c.n
		}
	}
	unmappedFrom := from
	if ci >= 0 {
		unmappedFrom = min(unmappedFrom, p.counts[ci].start)
	}
	switch {
	case wi < 0:
		p.addUnmapped(unmappedFrom, to, "window_missing")
		return
	case p.windows[wi].unclear:
		p.windows[wi].used = true
		p.addUnmapped(min(unmappedFrom, p.windows[wi].start), max(to, p.windows[wi].end), "window_unclear")
		return
	case negative && ci >= 0:
		p.addUnmapped(unmappedFrom, to, "count_negated")
		return
	}
	w := &p.windows[wi]
	lo, hi, _ := segment.Range("within_days")
	cmin, cmax, _ := segment.Range("min_count")
	if w.days < lo || w.days > hi || minCount < cmin || minCount > cmax {
		w.used = true
		p.addUnmapped(min(unmappedFrom, w.start), max(to, w.end), "window_range")
		return
	}
	w.used = true
	p.use(w.start, w.end)
	p.use(unmappedFrom, to)

	mode := segment.ModeDid
	var mc *int
	if negative {
		mode = segment.ModeDidNot
	} else {
		mc = &minCount
	}
	for _, e := range p.events {
		if e.Event == event && e.Mode == mode && e.WithinDays == w.days {
			return
		}
	}
	p.events = append(p.events, segment.Condition{Kind: "event", Event: event, Mode: mode, WithinDays: w.days, MinCount: mc})
	p.eventKinds = append(p.eventKinds, event+":"+mode)
}

// isMembershipWindow sure uyelik kosulunda kullanildiysa olaya verilmez.
func (p *briefParse) isMembershipWindow(k int) bool {
	w := p.windows[k]
	m, ok := p.word(w.end)
	return ok && strings.HasPrefix(m.base, lex.MemberWord) && w.used
}

// --- sehir ---

type cityHit struct {
	name     string
	from, to int
	negated  bool
}

func cityOf(t token) (string, bool) {
	for _, c := range domain.KnownCities() {
		key := fold(c)
		if t.base == key {
			return c, true
		}
		if t.suf == "" && strings.HasPrefix(t.base, key) && slices.Contains(lex.CitySuffixes, t.base[len(key):]) {
			return c, true
		}
	}
	return "", false
}

func (p *briefParse) findCities() {
	var hits []cityHit
	for i := range p.toks {
		t, ok := p.word(i)
		if !ok || p.toks[i].used {
			continue
		}
		name, ok := cityOf(t)
		if !ok {
			continue
		}
		h := cityHit{name: name, from: i, to: i + 1}
		if n, ok := p.word(i + 1); ok && hasPrefixAny(n.base, lex.CityNegation) {
			h.negated, h.to = true, i+2
		}
		hits = append(hits, h)
	}
	if len(hits) == 0 {
		return
	}
	// "Ankara ve Izmir disindaki": olumsuzluk listenin sonundaysa hepsine uygulanir.
	last := hits[len(hits)-1]
	if last.negated {
		for k := range hits {
			if hits[k].to <= last.from && p.toks[hits[k].from].sentence == p.toks[last.from].sentence {
				hits[k].negated = true
			}
		}
	}
	var in, out []string
	for _, h := range hits {
		if h.negated {
			if !slices.Contains(out, h.name) {
				out = append(out, h.name)
			}
		} else if !slices.Contains(in, h.name) {
			in = append(in, h.name)
		}
	}
	first, end := hits[0].from, hits[len(hits)-1].to
	switch {
	case len(in) > 0 && len(out) > 0:
		p.addUnmapped(first, end, "city_mixed")
	case len(in) > segment.MaxInValues || len(out) > segment.MaxInValues:
		p.addUnmapped(first, end, "no_catalog")
	case len(in) == 1:
		p.setAttr(first, end, segment.FieldCity, segment.OpEq, in[0])
	case len(in) > 1:
		p.setAttr(first, end, segment.FieldCity, segment.OpIn, in)
	case len(out) == 1:
		p.setAttr(first, end, segment.FieldCity, segment.OpNeq, out[0])
	default:
		p.setAttr(first, end, segment.FieldCity, segment.OpNotIn, out)
	}
	// Sehirlerin arasindaki baglaclar ("ve", ",") da kosula aittir.
	for _, h := range hits {
		p.use(h.from, h.to)
	}
}

// --- yas ---

func (p *briefParse) findAge() {
	for i := range p.toks {
		t, ok := p.word(i)
		if !ok || p.toks[i].used || !strings.HasPrefix(t.base, lex.AgeWord) {
			continue
		}
		// Onundeki sayi(lar): "25 yas", "18-25 yas", "18 ile 25 yas".
		n2, w2, ok := p.number(i - 1)
		if !ok || w2 != 1 {
			continue
		}
		from := i - 1
		n1, rangeForm := n2, false
		if sep, ok := p.tokenAt(i - 2); ok && (sep.punct == '-' || sep.low == "ile" || sep.low == "ve") {
			if v, _, ok := p.number(i - 3); ok {
				n1, from, rangeForm = v, i-3, true
			}
		}
		// Arkasindaki niteleyici: "ve uzeri", "uzeri", "ve alti", "alti", "buyuk", "kucuk", "arasi".
		j := i + 1
		inclusiveAnd := false
		if a, ok := p.word(j); ok && a.base == "ve" {
			inclusiveAnd = true
			j++
		}
		q, ok := p.word(j)
		to := j + 1
		switch {
		case rangeForm && ok && hasPrefixAny(q.base, lex.AgeRange):
			p.setAttr(from, to, segment.FieldAge, segment.OpBetween, []int{n1, n2})
		case rangeForm:
			p.setAttr(from, i+1, segment.FieldAge, segment.OpBetween, []int{n1, n2})
		case ok && hasPrefixAny(q.base, lex.AgeGte):
			p.setAttr(from, to, segment.FieldAge, segment.OpGte, n2)
		case ok && hasPrefixAny(q.base, lex.AgeLteInclusive) && inclusiveAnd:
			p.setAttr(from, to, segment.FieldAge, segment.OpLte, n2)
		case ok && hasPrefixAny(q.base, lex.AgeLteInclusive):
			p.setAttr(from, to, segment.FieldAge, segment.OpLte, n2-1)
		case ok && hasPrefixAny(q.base, lex.AgeGreater):
			p.setAttr(from, to, segment.FieldAge, segment.OpGte, n2+1)
		case ok && hasPrefixAny(q.base, lex.AgeLess):
			p.setAttr(from, to, segment.FieldAge, segment.OpLte, n2-1)
		default:
			// "25 yasindaki": tek bir yas.
			p.setAttr(from, i+1, segment.FieldAge, segment.OpBetween, []int{n2, n2})
		}
	}
}

func (p *briefParse) tokenAt(i int) (token, bool) {
	if i < 0 || i >= len(p.toks) {
		return token{}, false
	}
	return p.toks[i], true
}

// --- dil ---

func (p *briefParse) findLanguage() {
	for i := range p.toks {
		t, ok := p.word(i)
		if !ok || p.toks[i].used {
			continue
		}
		for code, words := range lex.Languages {
			if !slices.Contains(words, t.base) {
				continue
			}
			// "Ingilizce konusan" ya da "dili Ingilizce olan".
			if n, ok := p.word(i + 1); ok && hasPrefixAny(n.base, lex.LanguageMarkers) {
				p.setAttr(i, i+2, segment.FieldLanguage, segment.OpEq, code)
			} else if prev, ok := p.word(i - 1); ok && prev.base == lex.LanguagePrefix {
				to := i + 1
				if n, ok := p.word(i + 1); ok && n.base == "olan" {
					to = i + 2
				}
				p.setAttr(i-1, to, segment.FieldLanguage, segment.OpEq, code)
			}
		}
	}
}
