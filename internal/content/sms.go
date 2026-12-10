package content

import "strings"

// SMS kodlamasi ve parca sayisi (D74). Sert sinir 160 karakterdir ve
// WorstCaseLength'le kontrol edilir; bu hesap yalnizca kac SMS'e bolunecegini
// ve hangi kodlamayla gidecegini soyler. Ayni kurallar web/src/content/sms.ts'te;
// ikisi web/src/content/sms_cases.json ile test edilir.

// GSM 03.38 temel tablosu (1 birim) ve genisletme tablosu (ESC + karakter, 2 birim).
const (
	gsm7Basic = "@\u00a3$\u00a5\u00e8\u00e9\u00f9\u00ec\u00f2\u00c7\n\u00d8\u00f8\r\u00c5\u00e5\u0394_\u03a6\u0393\u039b\u03a9\u03a0\u03a8\u03a3\u0398\u039e\u00c6\u00e6\u00df\u00c9 !\"#\u00a4%&'()*+,-./0123456789:;<=>?\u00a1ABCDEFGHIJKLMNOPQRSTUVWXYZ\u00c4\u00d6\u00d1\u00dc\u00a7\u00bfabcdefghijklmnopqrstuvwxyz\u00e4\u00f6\u00f1\u00fc\u00e0"
	gsm7Ext   = "^{}\\[~]|\u20ac\f"
)

// Kodlamalar.
const (
	EncodingGSM7 = "gsm7"
	EncodingUCS2 = "ucs2"
)

// SMSInfo bir SMS metninin en kotu durumdaki kodlamasi, birim sayisi (GSM-7'de
// 7 bitlik karakter, UCS-2'de UTF-16 kod birimi) ve parca sayisidir.
type SMSInfo struct {
	Encoding string `json:"encoding"`
	Units    int    `json:"units"`
	Parts    int    `json:"parts"`
}

// SMSParts metni en kotu durumda olcer: izinli placeholder'larin yerine en uzun
// deger (EffectiveLengths) konur ve placeholder varsa kodlama UCS-2 sayilir,
// cunku ad ve sehirlerde GSM-7 disi harf olabilir.
func SMSParts(text string, l Lengths) SMSInfo {
	eff := EffectiveLengths(l)
	gsm, ucs2, placeholders := 0, 0, 0
	ucs2Only := false
	for _, part := range split(text) {
		switch part.placeholder {
		case PlaceholderFirstName:
			placeholders += eff.FirstName
			continue
		case PlaceholderCity:
			placeholders += eff.City
			continue
		}
		for _, r := range part.text {
			switch {
			case strings.ContainsRune(gsm7Basic, r):
				gsm++
			case strings.ContainsRune(gsm7Ext, r):
				gsm += 2
			default:
				ucs2Only = true
			}
			if r > 0xFFFF {
				ucs2 += 2
			} else {
				ucs2++
			}
		}
	}
	if placeholders > 0 || ucs2Only {
		return SMSInfo{Encoding: EncodingUCS2, Units: ucs2 + placeholders, Parts: parts(ucs2+placeholders, 70, 67)}
	}
	return SMSInfo{Encoding: EncodingGSM7, Units: gsm, Parts: parts(gsm, 160, 153)}
}

// parts tek mesaj sinirina sigan metin icin 1, sigmayan icin birlesik parca
// basina sinirla bolunmus parca sayisidir.
func parts(units, single, multi int) int {
	switch {
	case units == 0:
		return 0
	case units <= single:
		return 1
	}
	return (units + multi - 1) / multi
}
