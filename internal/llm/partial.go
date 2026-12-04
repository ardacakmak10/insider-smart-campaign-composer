package llm

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// PartialStrings, stream sirasinda gelen ust duzey bir JSON nesnesinin
// onekinden string degerli alanlarin o ana kadar cozulmus metnini doner (D15).
// Yarim kalmis bir kacis dizisi ya da UTF-8 karakteri metne eklenmez; boylece
// her cagrinin sonucu nihai metnin onekidir. String olmayan ve ic ice degerler
// atlanir. Bozuk girdide o ana kadar cozulebilen doner; panik yoktur.
func PartialStrings(prefix string) map[string]string {
	out := map[string]string{}
	p := &partial{s: prefix}
	p.ws()
	if !p.eat('{') {
		return out
	}
	for {
		p.ws()
		if p.done() || p.peek() == '}' {
			return out
		}
		key, complete := p.str()
		if !complete {
			return out
		}
		p.ws()
		if !p.eat(':') {
			return out
		}
		p.ws()
		if p.done() {
			return out
		}
		if p.peek() == '"' {
			val, complete := p.str()
			out[key] = val
			if !complete {
				return out
			}
		} else if !p.skip() {
			return out
		}
		p.ws()
		if !p.eat(',') {
			return out
		}
	}
}

type partial struct {
	s string
	i int
}

func (p *partial) done() bool { return p.i >= len(p.s) }
func (p *partial) peek() byte { return p.s[p.i] }

func (p *partial) ws() {
	for !p.done() && strings.IndexByte(" \t\r\n", p.peek()) >= 0 {
		p.i++
	}
}

func (p *partial) eat(c byte) bool {
	if !p.done() && p.peek() == c {
		p.i++
		return true
	}
	return false
}

// str bir JSON string'ini cozer. complete, kapanis tirnagina ulasildi mi;
// ulasilmadiysa donen metin yalnizca tam cozulebilen kisimdir.
func (p *partial) str() (string, bool) {
	if !p.eat('"') {
		return "", false
	}
	var b strings.Builder
	for !p.done() {
		c := p.peek()
		switch {
		case c == '"':
			p.i++
			return b.String(), true
		case c == '\\':
			r, n, ok := p.escape(p.s[p.i:])
			if !ok {
				return b.String(), false
			}
			b.WriteRune(r)
			p.i += n
		case c < utf8.RuneSelf:
			b.WriteByte(c)
			p.i++
		default:
			if !utf8.FullRuneInString(p.s[p.i:]) {
				return b.String(), false
			}
			r, n := utf8.DecodeRuneInString(p.s[p.i:])
			b.WriteRune(r)
			p.i += n
		}
	}
	return b.String(), false
}

// escape s'nin basindaki kacis dizisini cozer. ok false ise dizi eksik ya da
// gecersizdir ve hicbir sey tuketilmez.
func (p *partial) escape(s string) (rune, int, bool) {
	if len(s) < 2 {
		return 0, 0, false
	}
	switch s[1] {
	case '"', '\\', '/':
		return rune(s[1]), 2, true
	case 'b':
		return '\b', 2, true
	case 'f':
		return '\f', 2, true
	case 'n':
		return '\n', 2, true
	case 'r':
		return '\r', 2, true
	case 't':
		return '\t', 2, true
	case 'u':
		r, ok := hex4(s[2:])
		if !ok {
			return 0, 0, false
		}
		if !utf16.IsSurrogate(r) {
			return r, 6, true
		}
		// Vekil cift: ikinci yari gelmeden hicbir sey yazilmaz.
		switch {
		case len(s) < 7:
			return 0, 0, false
		case s[6] != '\\':
			return utf8.RuneError, 6, true // tek basina vekil
		case len(s) < 8:
			return 0, 0, false
		case s[7] != 'u':
			return utf8.RuneError, 6, true
		}
		lo, ok := hex4(s[8:])
		if !ok {
			return 0, 0, false
		}
		if pair := utf16.DecodeRune(r, lo); pair != utf8.RuneError {
			return pair, 12, true
		}
		return utf8.RuneError, 6, true
	}
	return 0, 0, false
}

func hex4(s string) (rune, bool) {
	if len(s) < 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(s[:4], 16, 16)
	if err != nil {
		return 0, false
	}
	return rune(v), true
}

// skip string olmayan bir degeri (sayi, true/false/null, nesne, dizi) atlar.
// Deger onekin sonuna kadar bitmediyse false doner.
func (p *partial) skip() bool {
	depth := 0
	for !p.done() {
		c := p.peek()
		switch {
		case c == '"':
			if _, complete := p.str(); !complete {
				return false
			}
			if depth == 0 {
				return true
			}
			continue
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			if depth == 0 {
				return true // ust nesnenin kapanisi: skaler deger bitti
			}
			depth--
			if depth == 0 {
				p.i++
				return true
			}
		case c == ',' && depth == 0:
			return true
		}
		p.i++
	}
	return false
}
