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
