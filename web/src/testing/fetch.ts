// Test yardimcisi: fetch'i "METHOD /path" -> cevap tablosuyla taklit eder.
import { vi } from 'vitest'

export function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

export type Routes = Record<string, () => Response>

// routeFetch, bilinmeyen istekte testi dusurmek icin 599 doner ve cagrilari kaydeder.
export function routeFetch(routes: Routes) {
  const fn = vi.fn(async (url: string, init?: RequestInit) => {
    const key = `${init?.method ?? 'GET'} ${url}`
    const r = routes[key]
    return r ? r() : json(599, { error: { code: 'unexpected', message: key } })
  })
  vi.stubGlobal('fetch', fn)
  return fn
}
