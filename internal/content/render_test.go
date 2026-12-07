package content_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
)

func TestFallback_Texts(t *testing.T) {
	// "Degerli Musterimiz" and "sehrinizde" with Turkish letters (D20).
	ue := string(rune(0xfc))
	gh := string(rune(0x11f))
	assert.Equal(t, "De"+gh+"erli M"+ue+sh+"terimiz", content.Fallback("tr", "first_name"))
	assert.Equal(t, sh+"ehrinizde", content.Fallback("tr", "city"))
	assert.Equal(t, "", content.Fallback("tr", "vip_level"))
	assert.Equal(t, "Valued Customer", content.Fallback("en", "first_name"))
	assert.Equal(t, "your city", content.Fallback("en", "city"))
	assert.Equal(t, content.Fallback("tr", "city"), content.Fallback("", "city"), "no language means tr")
}

func TestRender_EnglishFallback(t *testing.T) {
	got := content.Render("Hi {{first_name}}, deals in {{city}}", content.Values{Language: "en"})
	assert.Equal(t, "Hi Valued Customer, deals in your city", got)
}

func TestRender_ReplacesPlaceholders(t *testing.T) {
	got := content.Render("Merhaba {{first_name}}, {{city}} indirim", content.Values{FirstName: "Ayse", City: "Izmir"})
	assert.Equal(t, "Merhaba Ayse, Izmir indirim", got)
}

func TestRender_UsesFallbackForEmptyValue(t *testing.T) {
	got := content.Render("Merhaba {{first_name}}", content.Values{FirstName: "  "})
	assert.Equal(t, "Merhaba "+content.Fallback("tr", "first_name"), got)
}

func TestBodyHTML_EscapesAndKeepsLineBreaks(t *testing.T) {
	got := content.BodyHTML("<script>x</script> & \"q\"\r\nikinci\nucuncu")
	assert.Equal(t, "&lt;script&gt;x&lt;/script&gt; &amp; &#34;q&#34;<br>ikinci<br>ucuncu", got)
}

func TestEffectiveLengths(t *testing.T) {
	got := content.EffectiveLengths(content.Lengths{})
	assert.Equal(t, content.Lengths{FirstName: 18, City: 10}, got, "fallback texts")
	got = content.EffectiveLengths(content.Lengths{FirstName: 30, City: 4})
	assert.Equal(t, content.Lengths{FirstName: 30, City: 10}, got)
	assert.Equal(t, content.WorstCaseLength("{{first_name}} {{city}}", content.Lengths{FirstName: 30}), 30+1+10)
}
