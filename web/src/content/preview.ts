// previewText izinli iki placeholder'i (D20) ornek degerle doldurur; digerleri
// oldugu gibi kalir (zaten icerik hatasi olarak isaretlenir).
export function previewText(text: string, sample: { first_name: string; city: string }): string {
  return text.replace(/\{\{\s*(first_name|city)\s*\}\}/g, (_m, name: 'first_name' | 'city') => sample[name])
}
