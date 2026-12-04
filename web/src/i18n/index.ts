// Kullaniciya gorunen tum metinler tr.json'dadir; kod dosyalari ASCII kalir.
import { ApiError } from '../api/client'
import tr from './tr.json'

type Tree = { [key: string]: string | Tree }

// t, "login.title" gibi bir anahtarin metnini doner. {ad} yer tutuculari
// params ile doldurulur. Anahtar yoksa (ya da metin degilse) anahtarin kendisi
// doner: eksik metin ekranda fark edilir ama sayfa bozulmaz.
export function t(key: string, params: Record<string, string | number> = {}): string {
  let node: string | Tree | undefined = tr as Tree
  for (const part of key.split('.')) {
    node = typeof node === 'object' ? node[part] : undefined
  }
  if (typeof node !== 'string') {
    return key
  }
  return node.replace(/\{(\w+)\}/g, (m, name: string) => (name in params ? String(params[name]) : m))
}

// errorText, yakalanan hatayi kullaniciya gosterilecek metne cevirir. Bilinen
// API hata kodlari tr.json'dan gelir; bilinmeyen kodda backend mesaji gosterilir.
export function errorText(e: unknown): string {
  if (e instanceof ApiError) {
    const key = `errors.${e.code}`
    const text = t(key)
    if (text !== key) {
      return text
    }
    return e.message || t('errors.unknown')
  }
  return t('errors.unknown')
}
