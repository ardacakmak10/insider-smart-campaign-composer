// POST ile SSE okuyucu. EventSource yalnizca GET yapabildigi icin fetch ve
// ReadableStream kullanilir; cookie ve hata formati apiFetch ile aynidir.
import { ApiError, toApiError } from './client'

// postSSE, path'e body'yi POST eder ve her olayi onEvent'e verir. Sunucu
// akisi "done" ya da "error" olayiyla bitirir; bunlardan biri gelmeden biten
// akis ag hatasidir. Akis baslamadan donen hata cevabi ApiError olarak atilir.
export async function postSSE(
  path: string,
  body: unknown,
  onEvent: (event: string, data: unknown) => void,
  signal?: AbortSignal,
): Promise<void> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
      body: JSON.stringify(body),
      credentials: 'same-origin',
      signal,
    })
  } catch (e) {
    if (signal?.aborted) throw e
    throw new ApiError(0, 'network_error', 'Sunucuya ulasilamadi')
  }
  if (!res.ok) {
    throw await toApiError(res)
  }
  if (!res.body) {
    throw new ApiError(res.status, 'network_error', 'Sunucudan beklenmeyen bir cevap geldi')
  }

  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let buf = ''
  let event = ''
  let data = ''
  let finished = false

  const line = (raw: string) => {
    const l = raw.endsWith('\r') ? raw.slice(0, -1) : raw
    if (l === '') {
      if (event !== '') {
        let parsed: unknown = null
        try {
          parsed = data === '' ? null : JSON.parse(data)
        } catch {
          throw new ApiError(res.status, 'network_error', 'Sunucudan beklenmeyen bir cevap geldi')
        }
        if (event === 'done' || event === 'error') finished = true
        onEvent(event, parsed)
      }
      event = ''
      data = ''
      return
    }
    if (l.startsWith(':')) return // ping
    if (l.startsWith('event:')) event = l.slice(6).trim()
    else if (l.startsWith('data:')) data += (data === '' ? '' : '\n') + l.slice(5).trimStart()
  }

  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    buf += value
    let i: number
    while ((i = buf.indexOf('\n')) >= 0) {
      line(buf.slice(0, i))
      buf = buf.slice(i + 1)
    }
  }
  if (buf !== '') line(buf)
  line('')
  if (!finished) {
    throw new ApiError(0, 'network_error', 'Baglanti yarida kesildi')
  }
}
