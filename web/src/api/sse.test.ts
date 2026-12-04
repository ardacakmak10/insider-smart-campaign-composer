import { afterEach, expect, it, vi } from 'vitest'
import { ApiError } from './client'
import { postSSE } from './sse'

afterEach(() => vi.unstubAllGlobals())

// stream returns a text/event-stream response whose body arrives in the given chunks.
function stream(chunks: string[]): Response {
  const enc = new TextEncoder()
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      for (const ch of chunks) c.enqueue(enc.encode(ch))
      c.close()
    },
  })
  return new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
}

it('parses events split across chunks and skips pings', async () => {
  const fn = vi.fn().mockResolvedValue(stream([
    ': ping\n\nevent: fi', 'eld\ndata: {"field":"sms_body",', '"text":"Mer"}\n\n',
    ': ping\n\n', 'event: done\ndata: {"valid":true,"version":4}\n\n',
  ]))
  vi.stubGlobal('fetch', fn)
  const got: [string, unknown][] = []

  await postSSE('/campaigns/1/content', { version: 3 }, (e, d) => got.push([e, d]))

  expect(fn.mock.calls[0]?.[0]).toBe('/api/campaigns/1/content')
  expect(fn.mock.calls[0]?.[1]?.method).toBe('POST')
  expect(JSON.parse(fn.mock.calls[0]?.[1]?.body)).toEqual({ version: 3 })
  expect(got).toEqual([
    ['field', { field: 'sms_body', text: 'Mer' }],
    ['done', { valid: true, version: 4 }],
  ])
})

it('handles CRLF line endings and multi-byte characters split across chunks', async () => {
  const bytes = new TextEncoder().encode('event: field\r\ndata: {"field":"sms_body","text":"\u015eehir"}\r\n\r\nevent: done\r\ndata: {}\r\n\r\n')
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes.slice(0, 45))
      c.enqueue(bytes.slice(45))
      c.close()
    },
  })
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body, { status: 200 })))
  const got: unknown[] = []
  await postSSE('/x', {}, (_e, d) => got.push(d))
  expect(got).toEqual([{ field: 'sms_body', text: '\u015eehir' }, {}])
})

it('throws ApiError for a JSON error response', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(
    JSON.stringify({ error: { code: 'version_conflict', message: 'm' } }),
    { status: 409, headers: { 'Content-Type': 'application/json' } })))
  const err = await postSSE('/x', {}, () => {}).catch((e: unknown) => e)
  expect(err).toBeInstanceOf(ApiError)
  expect((err as ApiError).code).toBe('version_conflict')
})

it('throws network_error when the stream ends without done or error', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(stream(['event: field\ndata: {"field":"sms_body","text":"a"}\n\n'])))
  const err = await postSSE('/x', {}, () => {}).catch((e: unknown) => e)
  expect(err).toBeInstanceOf(ApiError)
  expect((err as ApiError).code).toBe('network_error')
})
