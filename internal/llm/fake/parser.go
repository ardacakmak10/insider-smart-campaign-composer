package fake

// Kural tabanli brief ayristiricisi (D71). Mock modunda ornek brief'ler disindaki
// brief'leri segment DSL'ine cevirir. Kural:
//   - Kisi secen ifadeler yalnizca katalogda (internal/segment) karsiligi varsa
//     kosula donusur: sehir, dil, yas, uyelik suresi ve olaylar ("son N gun").
//   - Kisi secen ama karsiligi olmayan ya da emin olunamayan her ifade unmapped'e
//     girer ve onayi engeller (D5). Kitle hicbir zaman istenenden genis olmaz.
//   - Gerisi (indirim, ton, urun) icerigin konusudur; kurala girmez.
// Cikti gercek LLM ciktisiyla ayni JSON'dur ve ayni dogrulamadan gecer.
// Turkce kelimeler data/parser_lexicon.json'dadir; kod ASCII kalir.

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

//go:embed data/parser_lexicon.json
var lexiconJSON []byte

type eventDef struct {
	Event    string   `json:"event"`
	Triggers []string `json:"triggers"`
	Verbs    []string `json:"verbs"`
}

type lexicon struct {
	AudienceNouns     []string            `json:"audience_nouns"`
	EveryoneNouns     []string            `json:"everyone_nouns"`
	Quantifiers       []string            `json:"quantifiers"`
	Stopwords         []string            `json:"stopwords"`
	ParticipleEndings []string            `json:"participle_endings"`
	NumberWords       map[string]int      `json:"number_words"`
	DayUnits          map[string]int      `json:"day_units"`
	UnclearUnits      []string            `json:"unclear_units"`
	WindowTail        []string            `json:"window_tail"`
	CountWords        []string            `json:"count_words"`
	Events            []eventDef          `json:"events"`
	EventFillers      []string            `json:"event_fillers"`
	CitySuffixes      []string            `json:"city_suffixes"`
	CityNegation      []string            `json:"city_negation"`
	AgeWord           string              `json:"age_word"`
	AgeGte            []string            `json:"age_gte"`
	AgeLteInclusive   []string            `json:"age_lte_inclusive"`
	AgeGreater        []string            `json:"age_greater"`
	AgeLess           []string            `json:"age_less"`
	AgeRange          []string            `json:"age_range"`
	Languages         map[string][]string `json:"languages"`
	LanguageMarkers   []string            `json:"language_markers"`
	LanguagePrefix    string              `json:"language_prefix"`
	MemberWord        string              `json:"member_word"`
	MemberBecome      string              `json:"member_become"`
	MemberMore        []string            `json:"member_more"`
	Reasons           map[string]string   `json:"reasons"`
}

var lex = loadLexicon()

func loadLexicon() lexicon {
	l := mustUnmarshal[lexicon](lexiconJSON, "parser_lexicon.json")
	foldAll := func(ss []string) []string {
		out := make([]string, len(ss))
		for i, s := range ss {
			out[i] = fold(s)
		}
		return out
	}
	foldMap := func(m map[string]int) map[string]int {
		out := make(map[string]int, len(m))
		for k, v := range m {
			out[fold(k)] = v
		}
		return out
	}
	l.AudienceNouns, l.EveryoneNouns = foldAll(l.AudienceNouns), foldAll(l.EveryoneNouns)
	l.Quantifiers, l.Stopwords = foldAll(l.Quantifiers), foldAll(l.Stopwords)
	l.ParticipleEndings = foldAll(l.ParticipleEndings)
	l.NumberWords, l.DayUnits = foldMap(l.NumberWords), foldMap(l.DayUnits)
	l.UnclearUnits, l.WindowTail, l.CountWords = foldAll(l.UnclearUnits), foldAll(l.WindowTail), foldAll(l.CountWords)
	for i := range l.Events {
		l.Events[i].Triggers, l.Events[i].Verbs = foldAll(l.Events[i].Triggers), foldAll(l.Events[i].Verbs)
	}
	l.EventFillers = foldAll(l.EventFillers)
	l.CitySuffixes, l.CityNegation = foldAll(l.CitySuffixes), foldAll(l.CityNegation)
	l.AgeWord = fold(l.AgeWord)
	l.AgeGte, l.AgeLteInclusive = foldAll(l.AgeGte), foldAll(l.AgeLteInclusive)
	l.AgeGreater, l.AgeLess, l.AgeRange = foldAll(l.AgeGreater), foldAll(l.AgeLess), foldAll(l.AgeRange)
	for k, v := range l.Languages {
		l.Languages[k] = foldAll(v)
	}
	l.LanguageMarkers, l.LanguagePrefix = foldAll(l.LanguageMarkers), fold(l.LanguagePrefix)
	l.MemberWord, l.MemberBecome, l.MemberMore = fold(l.MemberWord), fold(l.MemberBecome), foldAll(l.MemberMore)
	return l
}

// asciiFold Turkce harfleri ASCII karsiligina indirir; yazim farklari
// (Turkce harfli ya da harfsiz "satin", noktali ya da noktasiz buyuk I ile
// "Istanbul") ayni sayilir.
var asciiFold = strings.NewReplacer(
	"\u0131", "i", "\u015f", "s", "\u011f", "g", "\u00fc", "u", "\u00f6", "o", "\u00e7", "c",
	"\u00e2", "a", "\u00ee", "i", "\u00fb", "u", "\u2019", "'",
)

// fold Turkce kurallarla kucuk harfe cevirir ve ASCII'ye indirir.
func fold(s string) string {
	return asciiFold.Replace(strings.ToLowerSpecial(unicode.TurkishCase, s))
}

// token brief'in bir kelimesi ya da ayiricisidir. start/end rune konumudur.
type token struct {
	low        string // fold edilmis
	base, suf  string // kesme isaretinden once/sonra (yoksa suf bos)
	start, end int
	punct      rune // 0: kelime; '.', ',' ... ayirici; '-', '%' kelime ici isaret
	sentence   int
	used       bool
}

func (t token) isWord() bool { return t.punct == 0 }

func tokenize(brief string) []token {
	runes := []rune(brief)
	var toks []token
	sentence := 0
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			j := i
			for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j]) ||
				((runes[j] == '\'' || runes[j] == '\u2019') && j+1 < len(runes) && unicode.IsLetter(runes[j+1]))) {
				j++
			}
			low := fold(string(runes[i:j]))
			base, suf, _ := strings.Cut(low, "'")
			toks = append(toks, token{low: low, base: base, suf: suf, start: i, end: j, sentence: sentence})
			i = j
		case unicode.IsSpace(r):
			i++
		default:
			toks = append(toks, token{low: string(r), start: i, end: i + 1, punct: r, sentence: sentence})
			if r == '.' || r == '!' || r == '?' || r == ';' {
				sentence++
			}
			i++
		}
	}
	return toks
}

// briefParse bir brief'in ayristirilmis halidir.
type briefParse struct {
	brief      []rune
	toks       []token
	attrs      map[string]segment.Condition
	events     []segment.Condition
	unmapped   []segment.Unmapped
	windows    []window
	counts     []count
	heads      []int
	discount   int
	eventKinds []string
}

type window struct {
	start, end int // token araligi [start, end)
	days       int
	unclear    bool
	used       bool
}

type count struct {
	start, end int
	n          int
}

// ParseBrief brief'i gercek LLM ciktisiyla ayni JSON'a cevirir:
// {"segment":{"conditions":[...]},"unmapped":[...],"campaign_name":"..."}.
// Katalogdaki kriterlerden hicbiri yoksa llm.ErrMockUnsupportedBrief doner;
// gecerli bir segmentin en az bir kosulu olmalidir ve parser kural uydurmaz.
func ParseBrief(brief string) ([]byte, error) {
	p := parseBrief(brief)
	conds := p.conditions()
	if len(conds) == 0 {
		return nil, llm.ErrMockUnsupportedBrief
	}
	items := make([]segment.Item, len(conds))
	for i := range conds {
		items[i] = segment.Item{Condition: &conds[i]}
	}
	unmapped := p.unmapped
	if unmapped == nil {
		unmapped = []segment.Unmapped{}
	}
	if len(unmapped) > segment.MaxUnmapped {
		unmapped = unmapped[:segment.MaxUnmapped]
	}
	return json.Marshal(struct {
		Segment      segment.Segment    `json:"segment"`
		Unmapped     []segment.Unmapped `json:"unmapped"`
		CampaignName string             `json:"campaign_name"`
	}{segment.Segment{Conditions: items}, unmapped, campaignName(p.theme())})
}

func parseBrief(brief string) *briefParse {
	p := &briefParse{brief: []rune(brief), toks: tokenize(brief), attrs: map[string]segment.Condition{}}
	p.findWindows()
	p.findMembership()
	p.findCounts()
	p.findEvents()
	p.findCities()
	p.findAge()
	p.findLanguage()
	p.findHeads()
	p.findUnmapped()
	p.discount = findDiscount(p.toks)
	return p
}

// conditions kosullari katalog sirasiyla doner: once alanlar, sonra olaylar.
func (p *briefParse) conditions() []segment.Condition {
	var out []segment.Condition
	for _, f := range segment.Fields() {
		if c, ok := p.attrs[f]; ok {
			out = append(out, c)
		}
	}
	for _, e := range segment.Events() {
		for _, c := range p.events {
			if c.Event == e {
				out = append(out, c)
			}
		}
	}
	return out
}

// --- yardimcilar ---

func (p *briefParse) word(i int) (token, bool) {
	if i < 0 || i >= len(p.toks) || !p.toks[i].isWord() {
		return token{}, false
	}
	return p.toks[i], true
}

func (p *briefParse) use(from, to int) {
	for i := max(from, 0); i < to && i < len(p.toks); i++ {
		p.toks[i].used = true
	}
}

func (p *briefParse) text(from, to int) string {
	return strings.TrimSpace(string(p.brief[p.toks[from].start:p.toks[to-1].end]))
}

func (p *briefParse) addUnmapped(from, to int, reason string) {
	phrase := []rune(p.text(from, to))
	if len(phrase) > segment.MaxPhraseRunes {
		phrase = phrase[:segment.MaxPhraseRunes]
	}
	p.unmapped = append(p.unmapped, segment.Unmapped{Phrase: string(phrase), Reason: lex.Reasons[reason]})
	p.use(from, to)
}

func hasPrefixAny(s string, prefixes []string) bool {
	for _, x := range prefixes {
		if strings.HasPrefix(s, x) {
			return true
		}
	}
	return false
}

// number i'den baslayan sayiyi okur: rakam ya da sayi kelimeleri ("otuz bes").
func (p *briefParse) number(i int) (n, width int, ok bool) {
	t, ok := p.word(i)
	if !ok {
		return 0, 0, false
	}
	if v, err := strconv.Atoi(t.base); err == nil {
		return v, 1, true
	}
	v, ok := lex.NumberWords[t.base]
	if !ok {
		return 0, 0, false
	}
	if v >= 10 && v%10 == 0 && v < 100 {
		if u, ok := p.word(i + 1); ok {
			if d, ok := lex.NumberWords[u.base]; ok && d < 10 {
				return v + d, 2, true
			}
		}
	}
	return v, 1, true
}

// unit gun/hafta birimini (gun sayisi carpani) ya da belirsiz birimi tanir.
func unit(t token) (mult int, unclear, ok bool) {
	for u, m := range lex.DayUnits {
		if strings.HasPrefix(t.base, u) {
			return m, false, true
		}
	}
	if slices.Contains(lex.UnclearUnits, t.base) {
		return 0, true, true
	}
	return 0, false, false
}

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

// --- kitle ve anlasilmayan ifadeler ---

// isHead token'in kitleyi adlandirip adlandirmadigini soyler: yonelme halinde bir
// kitle ismi ("musterilere", "herkese") ya da -lara/-lere ile biten bir kelime
// ("almayanlara", "VIP'lere").
func isHead(t token) (head, everyone bool) {
	for _, n := range lex.EveryoneNouns {
		if strings.HasPrefix(t.base, n) {
			return true, true
		}
	}
	whole := t.base + t.suf
	for _, n := range lex.AudienceNouns {
		if strings.HasPrefix(t.base, n) && (strings.HasSuffix(whole, "a") || strings.HasSuffix(whole, "e")) {
			return true, false
		}
	}
	return strings.HasSuffix(whole, "lara") || strings.HasSuffix(whole, "lere"), false
}

func (p *briefParse) findHeads() {
	for i := range p.toks {
		if t, ok := p.word(i); ok {
			if h, _ := isHead(t); h {
				p.heads = append(p.heads, i)
			}
		}
	}
}

func (p *briefParse) skippable(i int) bool {
	t := p.toks[i]
	return slices.Contains(lex.Stopwords, t.base) || slices.Contains(lex.Quantifiers, t.base)
}

func (p *briefParse) isParticiple(i int) bool {
	t, ok := p.word(i)
	if !ok || p.toks[i].used || p.skippable(i) || len(t.base) < 4 {
		return false
	}
	for _, e := range lex.ParticipleEndings {
		if strings.HasSuffix(t.base, e) {
			return true
		}
	}
	return false
}

// inWindow i bir surenin parcasiysa doner; kullanilmamis sure de "anlasildi"
// sayilir, anlasilmayan ifadeye katilmaz.
func (p *briefParse) inWindow(i int) bool {
	for _, w := range p.windows {
		if i >= w.start && i < w.end {
			return true
		}
	}
	return false
}

// runBack i'den geriye, kullanilmis bir kelimeye, sureye ya da ayiriciya kadar
// yurur ve kosusun baslangicini doner; bastaki baglaclar atlanir.
func (p *briefParse) runBack(i int) int {
	j := i
	for j-1 >= 0 && p.toks[j-1].isWord() && !p.toks[j-1].used && !p.inWindow(j-1) &&
		!slices.Contains(lex.Quantifiers, p.toks[j-1].base) {
		j--
	}
	for j < i && p.skippable(j) {
		j++
	}
	return j
}

func (p *briefParse) findUnmapped() {
	if len(p.heads) == 0 {
		if len(p.toks) > 0 && (len(p.attrs) > 0 || len(p.events) > 0) {
			end := 0
			for end < len(p.toks) && p.toks[end].sentence == 0 {
				end++
			}
			p.addUnmapped(0, end, "no_audience")
		}
		return
	}
	for _, h := range p.heads {
		// Kitleden onceki yan cumle: aciklanamayan sifat-fiiller ("harcama yapan").
		for i := h - 1; i >= 0 && p.toks[i].sentence == p.toks[h].sentence; i-- {
			if p.isParticiple(i) {
				from := p.runBack(i)
				p.addUnmapped(from, i+1, "no_catalog")
			}
		}
		_, everyone := isHead(p.toks[h])
		if everyone || p.toks[h].used {
			continue
		}
		// Kitle ismine bitisik niteleyiciler ("VIP musterilere", "yeni uyelere").
		from := p.runBack(h)
		generic := true
		for _, n := range lex.AudienceNouns {
			if strings.HasPrefix(p.toks[h].base, n) {
				generic = false
			}
		}
		if from < h || generic {
			p.addUnmapped(from, h+1, "no_catalog")
		}
	}
}

// --- icerik icin ---

// findDiscount "%30", "% 30" ya da "yuzde otuz" gibi bir indirim oranini bulur; yoksa 0.
func findDiscount(toks []token) int {
	p := &briefParse{toks: toks}
	for i, t := range toks {
		if t.punct == '%' || t.low == "yuzde" {
			if n, _, ok := p.number(i + 1); ok && n > 0 && n <= 100 {
				return n
			}
		}
	}
	return 0
}

// theme icerik sablonunu ve kampanya adini secer.
func (p *briefParse) theme() string {
	has := func(k string) bool { return slices.Contains(p.eventKinds, k) }
	switch {
	case has(segment.EventCartAdd + ":" + segment.ModeDid):
		return "cart"
	case has(segment.EventProductView + ":" + segment.ModeDid):
		return "view"
	case has(segment.EventPurchase + ":" + segment.ModeDid):
		return "loyalty"
	case has(segment.EventPurchase + ":" + segment.ModeDidNot):
		return "winback"
	}
	return "generic"
}
