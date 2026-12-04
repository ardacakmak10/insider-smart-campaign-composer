// previewText izinli iki placeholder'i (D20) ornek degerle doldurur. Sunucu yalnizca
// bosluksuz yazimi kabul eder; digerleri oldugu gibi kalir (icerik hatasi olarak isaretlenir).
export function previewText(text: string, sample: { first_name: string; city: string }): string {
  return text.replace(/\{\{(first_name|city)\}\}/g, (_m, name: 'first_name' | 'city') => sample[name])
}
