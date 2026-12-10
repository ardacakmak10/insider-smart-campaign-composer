import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { missingContent, parsePath, useComposerStore } from './composer'
import { t } from '../i18n'

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

function sse(events: [string, unknown][]): Response {
  const text = events.map(([e, d]) => `event: ${e}\ndata: ${JSON.stringify(d)}\n\n`).join('')
  return new Response(text, { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
}

const base = { id: 5, version: 3, channels: ['sms'], contents: [] }
// trRow kampanyanin tr icerik satirini kurar.
const trRow = (sms: string) => [{ language: 'tr', variant: 'A', sms_body: sms, email_subject: null, email_body: null }]

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.unstubAllGlobals())

async function loaded(fn: ReturnType<typeof vi.fn>) {
  fn.mockResolvedValueOnce(json(200, { campaign: base }))
  vi.stubGlobal('fetch', fn)
  const s = useComposerStore()
  await s.load(5)
  return s
}

it('fills fields while streaming and reloads after done', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  const seen: (string | null)[] = []
  fn.mockResolvedValueOnce(sse([
    ['field', { field: 'tr.sms_body', text: 'Mer' }],
    ['field', { field: 'tr.sms_body', text: 'Merhaba' }],
    ['done', { valid: true, version: 4 }],
  ]))
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 4, contents: trRow('Merhaba') } }))

  const p = s.generateContent()
  seen.push(s.stream)
  await p

  expect(seen).toEqual(['streaming'])
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3 })
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5')
  expect(s.stream).toBe('done')
  expect(s.campaign?.version).toBe(4)
  expect(s.live['tr.sms_body']).toBe('Merhaba')
})

it('clears fields on retrying', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  const states: string[] = []
  s.$subscribe(() => states.push(`${s.stream}:${s.live['tr.sms_body'] ?? ''}`), { flush: 'sync' })
  fn.mockResolvedValueOnce(sse([
    ['field', { field: 'tr.sms_body', text: 'cok uzun' }],
    ['retrying', { reason: 'invalid' }],
    ['error', { code: 'llm_timeout' }],
  ]))
  await s.generateContent()
  expect(states).toContain('retrying:')
  expect(s.live['tr.sms_body']).toBeNull()
})

it('shows the errors.<code> text on an error event', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(sse([['error', { code: 'version_conflict' }]]))
  await s.generateContent()
  expect(s.stream).toBe('error')
  expect(s.streamError).toBe(t('errors.version_conflict'))
})

it('shows the errors.<code> text when the stream request is refused', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(422, { error: { code: 'validation_error', message: 'm', fields: { unmapped: 'x' } } }))
  await s.generateContent()
  expect(s.stream).toBe('error')
  expect(s.streamError).toBe(t('errors.validation_error'))
})

it('sends the loaded version with every change and keeps the answer', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 4, name: 'yeni' } }))
  await s.patch({ name: 'yeni' })
  expect(fn.mock.calls[1]?.[1]?.method).toBe('PATCH')
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3, name: 'yeni' })
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 5 } }))
  await s.acceptSuggestion(0)
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5/segment/suggestions/0/accept')
  expect(JSON.parse(fn.mock.calls[2]?.[1]?.body)).toEqual({ version: 4 })
  expect(s.campaign?.version).toBe(5)
})

it('sends the reviewed version with reject and approve', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'rejected' } }))
  await s.reject('eksik')
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3, reason: 'eksik' })
  s.campaign = { ...base, version: 7, status: 'pending_approval' } as never
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'approved' } }))
  await s.approve()
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5/approve')
  expect(JSON.parse(fn.mock.calls[2]?.[1]?.body)).toEqual({ version: 7 })
})

// A stream whose chunks the test pushes by hand.
function manualStream() {
  let ctrl!: ReadableStreamDefaultController<Uint8Array>
  const body = new ReadableStream<Uint8Array>({ start: (c) => { ctrl = c } })
  const enc = new TextEncoder()
  return {
    response: new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } }),
    push: (e: string, d: unknown) => ctrl.enqueue(enc.encode(`event: ${e}\ndata: ${JSON.stringify(d)}\n\n`)),
    close: () => ctrl.close(),
  }
}

it('ignores a stream once another campaign is loaded', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  const st = manualStream()
  fn.mockResolvedValueOnce(st.response)
  const p = s.generateContent()
  await vi.waitFor(() => expect(fn).toHaveBeenCalledTimes(2))

  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, id: 6, contents: trRow('B metni') } }))
  await s.load(6)
  st.push('field', { field: 'tr.sms_body', text: 'A metni' })
  st.push('done', { valid: true, version: 4 })
  st.close()
  await p

  expect(s.campaign?.id).toBe(6)
  expect(s.live['tr.sms_body']).toBe('B metni')
  expect(s.stream).toBe('idle')
  expect(fn).toHaveBeenCalledTimes(3)
})

it('goes back to idle when the stream is aborted', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockImplementationOnce((_url: string, init: RequestInit) => new Promise((_res, rej) => {
    init.signal?.addEventListener('abort', () => rej(new DOMException('aborted', 'AbortError')))
  }))
  const ctrl = new AbortController()
  const p = s.generateContent(ctrl.signal)
  ctrl.abort()
  await p
  expect(s.stream).toBe('idle')
  expect(s.streamError).toBeNull()
})

it('starts and stops with a bodyless POST and takes the returned campaign', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'sending', version: 4 } }))
  await s.start()
  expect(fn.mock.calls[1]?.[0]).toBe('/api/campaigns/5/start')
  expect(fn.mock.calls[1]?.[1]?.method).toBe('POST')
  expect(fn.mock.calls[1]?.[1]?.body).toBeUndefined()
  expect(s.campaign?.status).toBe('sending')

  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'stopped', version: 5 } }))
  await s.stop()
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5/stop')
  expect(fn.mock.calls[2]?.[1]?.method).toBe('POST')
  expect(s.campaign?.status).toBe('stopped')
})

it('pauses and resumes with a bodyless POST', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'paused', version: 4 } }))
  await s.pause()
  expect(fn.mock.calls[1]?.[0]).toBe('/api/campaigns/5/pause')
  expect(fn.mock.calls[1]?.[1]?.method).toBe('POST')
  expect(fn.mock.calls[1]?.[1]?.body).toBeUndefined()
  expect(s.campaign?.status).toBe('paused')
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'sending', version: 5 } }))
  await s.resume()
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5/resume')
  expect(s.campaign?.status).toBe('sending')
})

it('sends scheduled_at when scheduling', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'scheduled', version: 4 } }))
  await s.start('2026-12-05T07:00:00.000Z')
  expect(fn.mock.calls[1]?.[0]).toBe('/api/campaigns/5/start')
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ scheduled_at: '2026-12-05T07:00:00.000Z' })
  expect(s.campaign?.status).toBe('scheduled')
})

// --- generate / send (plan 10) ---
const seg = { conditions: [] }
const draft = { ...base, brief: 'eski', segment: null, unmapped: null, content_errors: null, content_stale: false }
const withSegment = { ...draft, brief: 'yeni', version: 5, segment: seg, unmapped: [] }
const withContent = { ...withSegment, version: 6, contents: trRow('Merhaba') }
const contentStream = () => sse([['field', { field: 'tr.sms_body', text: 'Merhaba' }], ['done', { valid: true, version: 6 }]])

async function loadedWith(fn: ReturnType<typeof vi.fn>, c: object) {
  fn.mockResolvedValueOnce(json(200, { campaign: c }))
  vi.stubGlobal('fetch', fn)
  const s = useComposerStore()
  await s.load(5)
  return s
}

const calls = (fn: ReturnType<typeof vi.fn>) =>
  fn.mock.calls.slice(1).map(([url, init]) => `${(init as RequestInit | undefined)?.method ?? 'GET'} ${url}`)

it('generate runs segment and content but does not submit', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, draft)
  const steps: string[] = []
  fn.mockImplementationOnce(async () => { steps.push(s.step); return json(200, { campaign: { ...draft, brief: 'yeni', version: 4 } }) })
  fn.mockImplementationOnce(async () => { steps.push(s.step); return json(200, { campaign: withSegment }) })
  fn.mockImplementationOnce(async () => { steps.push(s.step); return contentStream() })
  fn.mockResolvedValueOnce(json(200, { campaign: withContent }))

  expect(await s.generate({ brief: 'yeni' })).toBe('ready')
  expect(calls(fn)).toEqual([
    'PATCH /api/campaigns/5',
    'POST /api/campaigns/5/segment',
    'POST /api/campaigns/5/content',
    'GET /api/campaigns/5',
  ])
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3, brief: 'yeni' })
  expect(steps).toEqual(['saving', 'segment', 'content'])
  expect(s.step).toBe('idle')
})

it('generate regenerates only the content when the segment exists', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withContent)
  fn.mockResolvedValueOnce(contentStream())
  fn.mockResolvedValueOnce(json(200, { campaign: { ...withContent, version: 7 } }))
  expect(await s.generate({ brief: 'yeni', 'tr.sms_body': 'Merhaba' })).toBe('ready')
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/content', 'GET /api/campaigns/5'])
})

it('generate stops on unmapped', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, { ...draft, brief: 'yeni' })
  fn.mockResolvedValueOnce(json(200, { campaign: { ...withSegment, unmapped: [{ phrase: 'VIP', reason: 'x', suggestion: null }] } }))
  expect(await s.generate({ brief: 'yeni' })).toBe('unmapped')
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/segment'])
})

it('generate stops on content errors', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withSegment)
  fn.mockResolvedValueOnce(contentStream())
  fn.mockResolvedValueOnce(json(200, { campaign: { ...withContent, content_errors: [{ field: 'tr.sms_body', code: 'too_long', message: 'x' }] } }))
  expect(await s.generate({ brief: 'yeni' })).toBe('content_invalid')
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/content', 'GET /api/campaigns/5'])
})

it('generate stops when aborted during content', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withSegment)
  const ctrl = new AbortController()
  fn.mockImplementationOnce(async () => {
    ctrl.abort()
    throw new DOMException('aborted', 'AbortError')
  })
  expect(await s.generate({ brief: 'yeni' }, ctrl.signal)).toBe('aborted')
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/content'])
})

it('generate reports a stream error', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withSegment)
  fn.mockResolvedValueOnce(sse([['error', { code: 'llm_unavailable' }]]))
  expect(await s.generate({ brief: 'yeni' })).toBe('stream_error')
  expect(s.streamError).toBe(t('errors.llm_unavailable'))
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/content'])
})

it('send saves, submits and approves with the returned versions', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withContent)
  const steps: string[] = []
  fn.mockImplementationOnce(async () => { steps.push(s.step); return json(200, { campaign: { ...withContent, version: 7, contents: trRow('Yeni') } }) })
  fn.mockImplementationOnce(async () => { steps.push(s.step); return json(200, { campaign: { ...withContent, version: 8, status: 'pending_approval' } }) })
  fn.mockImplementationOnce(async () => { steps.push(s.step); return json(200, { campaign: { ...withContent, version: 9, status: 'approved' } }) })
  await s.send({ 'tr.sms_body': 'Yeni' })
  expect(calls(fn)).toEqual(['PATCH /api/campaigns/5', 'POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve'])
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 6, contents: [{ language: 'tr', sms_body: 'Yeni' }] })
  expect(JSON.parse(fn.mock.calls[2]?.[1]?.body)).toEqual({ version: 7 })
  expect(JSON.parse(fn.mock.calls[3]?.[1]?.body)).toEqual({ version: 8 })
  expect(steps).toEqual(['saving', 'sending', 'sending'])
  expect(s.campaign?.status).toBe('approved')
  expect(s.step).toBe('idle')
})

it('send only approves a campaign that is already pending', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, { ...withContent, status: 'pending_approval' })
  fn.mockResolvedValueOnce(json(200, { campaign: { ...withContent, version: 7, status: 'approved' } }))
  await s.send({ 'tr.sms_body': 'Merhaba' })
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/approve'])
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 6 })
})

it('send stops before approve when the page is left after submit', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withContent)
  const ctrl = new AbortController()
  fn.mockImplementationOnce(async () => {
    ctrl.abort()
    return json(200, { campaign: { ...withContent, version: 7, status: 'pending_approval' } })
  })
  await s.send({ 'tr.sms_body': 'Merhaba' }, ctrl.signal)
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/submit'])
})

it('send rethrows api errors and goes back to idle', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withContent)
  fn.mockResolvedValueOnce(json(409, { error: { code: 'submit_blocked', message: 'x', fields: {} } }))
  await expect(s.send({ brief: 'yeni' })).rejects.toMatchObject({ code: 'submit_blocked' })
  expect(s.step).toBe('idle')
})

// --- final review fixes ---
function deferred<T>() {
  let resolve!: (v: T) => void
  const promise = new Promise<T>((r) => (resolve = r))
  return { promise, resolve }
}

it('generate stops when aborted during save', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, withContent)
  const ctrl = new AbortController()
  fn.mockImplementationOnce(async () => {
    ctrl.abort()
    return json(200, { campaign: { ...withContent, version: 7, contents: trRow('Yeni') } })
  })
  expect(await s.generate({ brief: 'yeni', 'tr.sms_body': 'Yeni' }, ctrl.signal)).toBe('aborted')
  expect(calls(fn)).toEqual(['PATCH /api/campaigns/5'])
})

it('a late answer for another campaign does not replace the loaded one', async () => {
  const fn = vi.fn()
  const s = await loadedWith(fn, { ...draft, brief: 'yeni' })
  const seg = deferred<Response>()
  fn.mockImplementationOnce(() => seg.promise)
  const running = s.generate({ brief: 'yeni' })
  await Promise.resolve()
  fn.mockResolvedValueOnce(json(200, { campaign: { ...draft, id: 6 } }))
  await s.load(6)
  seg.resolve(json(200, { campaign: withSegment }))
  expect(await running).toBe('aborted')
  expect(s.campaign?.id).toBe(6)
  expect(calls(fn)).toEqual(['POST /api/campaigns/5/segment', 'GET /api/campaigns/6'])
})

// --- dile gore icerik (D66) ---
const twoLang = { ...base, audience: { as_of: '', channels: {}, languages: ['tr', 'en'] } }

it('writes streamed fields of every language', async () => {
  const fn = vi.fn()
  fn.mockResolvedValueOnce(json(200, { campaign: twoLang }))
  vi.stubGlobal('fetch', fn)
  const s = useComposerStore()
  await s.load(5)
  const seen: (string | null)[] = []
  fn.mockImplementationOnce(async () => sse([
    ['field', { field: 'tr.sms_body', text: 'Merhaba' }],
    ['field', { field: 'en.sms_body', text: 'Hello' }],
    ['error', { code: 'llm_timeout' }],
  ]))
  s.$subscribe(() => seen.push(s.live['en.sms_body'] ?? null), { flush: 'sync' })
  await s.generateContent()
  expect(seen).toContain('Hello')
})

it('patches one language as a contents row', async () => {
  const fn = vi.fn()
  fn.mockResolvedValueOnce(json(200, { campaign: twoLang }))
  vi.stubGlobal('fetch', fn)
  const s = useComposerStore()
  await s.load(5)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...twoLang, version: 4 } }))
  await s.patch({ 'en.sms_body': 'Hello', name: 'x' })
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3, name: 'x', contents: [{ language: 'en', sms_body: 'Hello' }] })
})

// --- A/B (D67) ---
const abRows = [
  { language: 'tr', variant: 'A', sms_body: 'A metni', email_subject: null, email_body: null },
  { language: 'tr', variant: 'B', sms_body: 'B metni', email_subject: null, email_body: null },
]

it('patches a B edit as a variant row and sends ab_test', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 4 } }))
  await s.patch({ ab_test: true, 'tr.B.sms_body': 'Son', 'tr.sms_body': 'Ilk' })
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3, ab_test: true, contents: [
    { language: 'tr', variant: 'B', sms_body: 'Son' },
    { language: 'tr', sms_body: 'Ilk' },
  ] })
})

it('fills live with the B row and takes streamed B fields', async () => {
  const fn = vi.fn()
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, ab_test: true, contents: abRows } }))
  vi.stubGlobal('fetch', fn)
  const s = useComposerStore()
  await s.load(5)
  expect(s.live['tr.B.sms_body']).toBe('B metni')
  const seen: (string | null)[] = []
  fn.mockImplementationOnce(async () => sse([['field', { field: 'tr.B.sms_body', text: 'Yeni B' }], ['error', { code: 'llm_timeout' }]]))
  s.$subscribe(() => seen.push(s.live['tr.B.sms_body'] ?? null), { flush: 'sync' })
  await s.generateContent()
  expect(seen).toContain('Yeni B')
})

it('counts a missing B as missing content only when A/B is on', () => {
  const c = { ...base, audience: null, contents: [abRows[0]] } as never
  expect(missingContent(c)).toBe(false)
  expect(missingContent({ ...(c as object), ab_test: true } as never)).toBe(true)
  expect(missingContent({ ...base, ab_test: true, contents: abRows } as never)).toBe(false)
})

it('parses B paths', () => {
  expect(parsePath('tr.B.sms_body')).toEqual(['tr', 'sms_body', 'B'])
  expect(parsePath('en.sms_body')).toEqual(['en', 'sms_body', 'A'])
  expect(parsePath('tr.A.sms_body')).toBeNull()
  expect(parsePath('ab_test')).toBeNull()
})

// D72: kural PUT ile yazilir; anlasilmayan ifade surumle kapatilir.
it('saves the segment rule and dismisses unmapped phrases with the loaded version', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  const rule = { conditions: [{ kind: 'attribute' as const, field: 'age', op: 'gte', value: 60 }] }
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 4 } }))
  await s.saveSegment(rule)
  expect(fn.mock.calls[1]?.[0]).toBe('/api/campaigns/5/segment')
  expect(fn.mock.calls[1]?.[1]?.method).toBe('PUT')
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3, segment: rule })
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 5 } }))
  await s.dismissUnmapped(0)
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5/unmapped/0/dismiss')
  expect(JSON.parse(fn.mock.calls[2]?.[1]?.body)).toEqual({ version: 4 })
})
