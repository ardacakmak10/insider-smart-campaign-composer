import type { PlaceholderMax } from './length'

// SMS kodlamasi ve parca sayisi (D74). Sert sinir 160 karakterdir ve
// worstCaseLength ile kontrol edilir; bu hesap yalnizca kac SMS'e bolunecegini
// ve hangi kodlamayla gidecegini soyler. Go'daki content.SMSParts ile ayni
// kurallar; ikisi sms_cases.json ile test edilir.

// GSM 03.38 temel tablosu (1 birim) ve genisletme tablosu (2 birim).
const gsm7Basic = "@\u00a3$\u00a5\u00e8\u00e9\u00f9\u00ec\u00f2\u00c7\n\u00d8\u00f8\r\u00c5\u00e5\u0394_\u03a6\u0393\u039b\u03a9\u03a0\u03a8\u03a3\u0398\u039e\u00c6\u00e6\u00df\u00c9 !\"#\u00a4%&'()*+,-./0123456789:;<=>?\u00a1ABCDEFGHIJKLMNOPQRSTUVWXYZ\u00c4\u00d6\u00d1\u00dc\u00a7\u00bfabcdefghijklmnopqrstuvwxyz\u00e4\u00f6\u00f1\u00fc\u00e0"
const gsm7Ext = "^{}\\[~]|\u20ac\f"

export interface SmsInfo {
  encoding: 'gsm7' | 'ucs2'
  units: number
  parts: number
}

const allowed = ['first_name', 'city'] as const

function parts(units: number, single: number, multi: number): number {
  if (units === 0) return 0
  if (units <= single) return 1
  return Math.ceil(units / multi)
}

// smsParts metni en kotu durumda olcer: izinli placeholder'larin yerine max'taki
// uzunluk konur (sunucu yedek metinleri zaten katmistir) ve placeholder varsa
// kodlama UCS-2 sayilir.
export function smsParts(text: string, max: PlaceholderMax): SmsInfo {
  let gsm = 0
  let ucs2 = 0
  let placeholders = 0
  let ucs2Only = false
  const count = (s: string) => {
    for (const ch of s) {
      if (gsm7Basic.includes(ch)) gsm += 1
      else if (gsm7Ext.includes(ch)) gsm += 2
      else ucs2Only = true
      ucs2 += ch.length
    }
  }
  let rest = text
  for (;;) {
    const i = rest.indexOf('{{')
    if (i < 0) break
    const j = rest.indexOf('}}', i + 2)
    if (j < 0) break
    const name = rest.slice(i + 2, j)
    if (!(allowed as readonly string[]).includes(name)) {
      count(rest.slice(0, i + 2))
      rest = rest.slice(i + 2)
      continue
    }
    count(rest.slice(0, i))
    placeholders += max[name as keyof PlaceholderMax]
    rest = rest.slice(j + 2)
  }
  count(rest)
  if (placeholders > 0 || ucs2Only) {
    const units = ucs2 + placeholders
    return { encoding: 'ucs2', units, parts: parts(units, 70, 67) }
  }
  return { encoding: 'gsm7', units: gsm, parts: parts(gsm, 160, 153) }
}
