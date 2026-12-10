package fake

// Brief ayristiricisinin kitle ve anlasilmayan ifade tespiti (D71): kitle
// isimlerine bitisik niteleyiciler ve aciklanamayan sifat-fiiller unmapped olur (D5).

import (
	"slices"
	"strings"
)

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
