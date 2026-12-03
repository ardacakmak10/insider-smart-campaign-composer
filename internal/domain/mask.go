package domain

import "strings"

// MaskPhone, E.164 telefonu API ve loglarda gösterilecek biçimde maskeler:
// "+905321234512" → "+90 5** *** ** 12" (DECISIONS D23).
// Beklenen biçimde olmayan girdi asla ham dönmez; "***" döner.
func MaskPhone(e164 string) string {
	if e164 == "" {
		return ""
	}
	digits := strings.TrimPrefix(e164, "+")
	if digits == e164 || len(digits) < 12 || !allDigits(digits) {
		return "***"
	}
	return "+" + digits[:2] + " " + digits[2:3] + "** *** ** " + digits[len(digits)-2:]
}

// MaskEmail, e-postayı "a***@d***.com" biçiminde maskeler: yerel kısmın ve
// alan adının ilk harfi ile üst düzey alan adı görünür.
func MaskEmail(addr string) string {
	if addr == "" {
		return ""
	}
	local, domain, ok := strings.Cut(addr, "@")
	if !ok || local == "" || domain == "" {
		return "***"
	}
	name, tld, hasTLD := strings.Cut(domain, ".")
	masked := first(local) + "***@" + first(name) + "***"
	if hasTLD {
		masked += "." + tld
	}
	return masked
}

func first(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
