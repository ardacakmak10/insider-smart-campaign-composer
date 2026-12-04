// Canli karakter sayaci. Go'daki content.WorstCaseLength ile ayni kurali
// uygular: izinli her placeholder yerine en kotu durum uzunlugu sayilir (D20),
// geri kalan metin rune (kod noktasi) olarak sayilir.

export interface PlaceholderMax {
  first_name: number
  city: number
}

const allowed = ['first_name', 'city'] as const

function runes(s: string): number {
  return [...s].length
}

export function worstCaseLength(text: string, max: PlaceholderMax): number {
  let n = 0
  let rest = text
  for (;;) {
    const i = rest.indexOf('{{')
    if (i < 0) break
    const j = rest.indexOf('}}', i + 2)
    if (j < 0) break
    const name = rest.slice(i + 2, j)
    if (!(allowed as readonly string[]).includes(name)) {
      n += runes(rest.slice(0, i + 2))
      rest = rest.slice(i + 2)
      continue
    }
    n += runes(rest.slice(0, i)) + max[name as keyof PlaceholderMax]
    rest = rest.slice(j + 2)
  }
  return n + runes(rest)
}
