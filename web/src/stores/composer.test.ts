import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useComposerStore } from './composer'
import { t } from '../i18n'

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

function sse(events: [string, unknown][]): Response {
  const text = events.map(([e, d]) => `event: ${e}\ndata: ${JSON.stringify(d)}\n\n`).join('')
  return new Response(text, { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
}

const base = { id: 5, version: 3, channels: ['sms'], sms_body: null, email_subject: null, email_body: null }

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
    ['field', { field: 'sms_body', text: 'Mer' }],
    ['field', { field: 'sms_body', text: 'Merhaba' }],
    ['done', { valid: true, version: 4 }],
  ]))
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, version: 4, sms_body: 'Merhaba' } }))

  const p = s.generateContent()
  seen.push(s.stream)
  await p

  expect(seen).toEqual(['streaming'])
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ version: 3 })
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5')
  expect(s.stream).toBe('done')
  expect(s.campaign?.version).toBe(4)
  expect(s.live.sms_body).toBe('Merhaba')
})

it('clears fields on retrying', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  const states: string[] = []
  s.$subscribe(() => states.push(`${s.stream}:${s.live.sms_body ?? ''}`), { flush: 'sync' })
  fn.mockResolvedValueOnce(sse([
    ['field', { field: 'sms_body', text: 'cok uzun' }],
    ['retrying', { reason: 'invalid' }],
    ['error', { code: 'llm_timeout' }],
  ]))
  await s.generateContent()
  expect(states).toContain('retrying:')
  expect(s.live.sms_body).toBeNull()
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

it('rejects with a reason and approves without a body', async () => {
  const fn = vi.fn()
  const s = await loaded(fn)
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'rejected' } }))
  await s.reject('eksik')
  expect(JSON.parse(fn.mock.calls[1]?.[1]?.body)).toEqual({ reason: 'eksik' })
  fn.mockResolvedValueOnce(json(200, { campaign: { ...base, status: 'approved' } }))
  await s.approve()
  expect(fn.mock.calls[2]?.[0]).toBe('/api/campaigns/5/approve')
  expect(fn.mock.calls[2]?.[1]?.body).toBeUndefined()
})
