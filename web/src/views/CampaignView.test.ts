import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, getActivePinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { autoConfirm } from '../testing/confirm'
import { confirmState } from '../composables/useConfirm'
import { createMemoryHistory } from 'vue-router'
import tr from '../i18n/tr.json'
import { createAppRouter } from '../router'
import { useComposerStore } from '../stores/composer'
import { useConfigStore } from '../stores/config'
import { catalog } from '../segment/catalog.fixture'
import { FakeEventSource } from '../testing/eventsource'
import { json, routeFetch } from '../testing/fetch'
import CampaignView from './CampaignView.vue'

beforeEach(() => {
  FakeEventSource.all = []
  vi.stubGlobal('EventSource', FakeEventSource)
})
afterEach(() => vi.unstubAllGlobals())
beforeEach(() => {
  autoConfirm(vi.fn((_m?: string) => true))
})

const ayse = { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor', 'approver'] }
const can = { id: 3, email: 'can@demo', name: 'Can', roles: ['editor'] }
const zeynep = { id: 4, email: 'zeynep@demo', name: 'Zeynep', roles: ['editor', 'approver'] }
const mehmet = { id: 2, email: 'mehmet@demo', name: 'Mehmet', roles: ['approver'] }

// trRow kampanyanin tr icerik satirlarini kurar; tum alanlar bossa satir yoktur.
const trRow = (f: { sms_body?: string | null; email_subject?: string | null; email_body?: string | null }) =>
  Object.values(f).every((v) => v == null) ? [] : [{ language: 'tr', variant: 'A', sms_body: null, email_subject: null, email_body: null, ...f }]

const base = {
  id: 5, name: 'Sepet', created_by: 1, created_by_name: 'Ayse', version: 3, channels: ['sms'], brief: 'b',
  segment: { conditions: [] }, unmapped: [], segment_description: 'Istanbul',
  audience: { as_of: '', channels: { sms: { eligible: 412, excluded_no_consent: 31 } } },
  contents: trRow({ sms_body: 'Merhaba' }), content_errors: null, content_stale: false,
  status: 'draft', placeholder_max: { first_name: 18, city: 10 }, rejection_reason: null,
}

async function setup(user: object, campaign: object, extra: Record<string, () => Response> = {}) {
  const fn = routeFetch({
    'GET /api/me': () => json(200, { user }),
    'GET /api/campaigns/5': () => json(200, { campaign: { ...base, ...campaign } }),
    'GET /api/campaigns/5/events': () => json(200, { events: [
      { id: 1, campaign_id: 5, actor_id: 1, actor_name: 'Ayse', type: 'created', payload: null, created_at: '2026-12-04T10:00:00Z' },
    ] }),
    ...extra,
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createAppRouter(createMemoryHistory())
  await router.push('/campaigns/5')
  const wrapper = mount(CampaignView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return Object.assign(wrapper, { fn })
}

function later() {
  let resolve!: (r: Response) => void
  const promise = new Promise<Response>((r) => (resolve = r))
  return { promise, resolve }
}
const methodCalls = (w: { fn: { mock: { calls: unknown[][] } } }) =>
  w.fn.mock.calls.filter(([, i]) => (i as RequestInit | undefined)?.method).map(([u, i]) => `${(i as RequestInit).method} ${u}`)

// Final review, Important 1: the server refuses approve without the approver role.
it('blocks Onayla for an owner without the approver role and says why', async () => {
  const w = await setup({ ...can, id: 1 }, {})
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.send.notApprover)
})

it('tells that approving locks the content', async () => {
  const w = await setup(ayse, { status: 'pending_approval' })
  expect(w.get('[data-test="submit-hint"]').text()).toBe(tr.composer.send.locks)
  expect(w.find('[data-test="submit-reason"]').exists()).toBe(false)
})

it('hides the hint while Onayla is blocked', async () => {
  const w = await setup({ ...can, id: 1 }, {})
  expect(w.find('[data-test="submit-hint"]').exists()).toBe(false)
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.send.notApprover)
})

// Plan 11 minor: submit went through, approve failed; the retry sends only approve.
it('retries only approve after approve fails', async () => {
  let approves = 0
  const w = await setup(ayse, {}, {
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...base, version: 4, status: 'pending_approval' } }),
    'POST /api/campaigns/5/approve': () => approves++ === 0
      ? json(500, { error: { code: 'internal', message: 'x' } })
      : json(200, { campaign: { ...base, version: 5, status: 'approved' } }),
  })
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(w.find('[role="alert"]').exists()).toBe(true)
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeUndefined()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve'])
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve', 'POST /api/campaigns/5/approve'])
})

it('has no approval panel', async () => {
  const w = await setup(ayse, { status: 'pending_approval' })
  expect(w.find('[data-test="approve"]').exists()).toBe(false)
  expect(w.find('[data-test="reject"]').exists()).toBe(false)
})

// Review Focus 1: a submit that went through but an approve that did not.
it('shows Onayla and lets a pending campaign be approved', async () => {
  const w = await setup(ayse, { status: 'pending_approval' }, {
    'POST /api/campaigns/5/approve': () => json(200, { campaign: { ...base, version: 4, status: 'approved' } }),
  })
  const btn = w.get('[data-test="submit"]')
  expect(btn.attributes('disabled')).toBeUndefined()
  expect(btn.text()).toBe(tr.composer.send.button)
  await btn.trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/approve'])
})

// Review Focus 3
it('saves edits on a pending campaign before submitting and approving', async () => {
  const w = await setup(ayse, { status: 'pending_approval' }, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }),
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...base, version: 5, status: 'pending_approval' } }),
    'POST /api/campaigns/5/approve': () => json(200, { campaign: { ...base, version: 6, status: 'approved' } }),
  })
  const el = w.get('textarea[data-test="field-sms_body"]')
  ;(el.element as HTMLTextAreaElement).value = 'Yeni'
  await el.trigger('input')
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['PATCH /api/campaigns/5', 'POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve'])
})

it('blocks sending while a phrase is unmapped', async () => {
  const w = await setup(ayse, { unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: { kind: 'event' } }] })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe('1 anla\u015f\u0131lmayan kriter var')
  expect(w.get('[data-test="accept-0"]').text()).toBe(tr.composer.segment.accept)
})

it('shows generate next to the brief and send below, and no step buttons', async () => {
  const w = await setup(ayse, {})
  expect(w.get('[data-test="generate"]').text()).toContain(tr.composer.generate.button)
  expect(w.get('[data-test="generate"]').attributes('disabled')).toBeUndefined()
  expect(w.get('[data-test="submit"]').text()).toBe(tr.composer.send.button)
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeUndefined()
  for (const gone of ['compose', 'generate-segment', 'generate-content', 'regenerate', 'still-valid', 'save']) {
    expect(w.find(`[data-test="${gone}"]`).exists()).toBe(false)
  }
})

it('blocks sending stale content and says to generate', async () => {
  const w = await setup(ayse, { content_stale: true })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.send.stale)
  expect(w.text()).toContain(tr.composer.content.stale)
})

it('names the unmapped phrase, not generate, when the flow stopped there', async () => {
  const w = await setup(ayse, { contents: [], unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: { kind: 'event' } }] })
  expect(w.get('[data-test="submit-reason"]').text()).toBe('1 anla\u015f\u0131lmayan kriter var')
})

it('blocks sending before anything is generated', async () => {
  const w = await setup(ayse, { segment: null, contents: [] })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.send.notGenerated)
})

it('disables generate while the brief is empty', async () => {
  const w = await setup(ayse, { brief: '', segment: null, contents: [] })
  expect(w.get('[data-test="generate"]').attributes('disabled')).toBeDefined()
})

it('generates from the brief without sending', async () => {
  const fresh = { ...base, brief: '', segment: null, unmapped: null, segment_description: '', audience: null, contents: [] }
  const segmented = { ...fresh, brief: 'Yeni brief', version: 5, segment: { conditions: [] }, unmapped: [] }
  let current: object = fresh
  const w = await setup(ayse, {}, {
    'GET /api/campaigns/5': () => json(200, { campaign: current }),
    'PATCH /api/campaigns/5': () => json(200, { campaign: (current = { ...fresh, brief: 'Yeni brief', version: 4 }) }),
    'POST /api/campaigns/5/segment': () => json(200, { campaign: (current = segmented) }),
    'POST /api/campaigns/5/content': () => {
      current = { ...segmented, version: 6, contents: trRow({ sms_body: 'Merhaba' }) }
      return new Response('event: done\ndata: {"valid":true,"version":6}\n\n', { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
    },
    'POST /api/campaigns/5/submit': () => json(200, { campaign: (current = { ...segmented, version: 7, contents: trRow({ sms_body: 'Merhaba' }), status: 'pending_approval' }) }),
  })
  await w.get('[data-test="brief"]').setValue('Yeni brief')
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  const posts = w.fn.mock.calls.filter(([, i]) => i?.method).map(([u, i]) => `${i?.method} ${u}`)
  expect(posts).toEqual(['PATCH /api/campaigns/5', 'POST /api/campaigns/5/segment', 'POST /api/campaigns/5/content'])
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeUndefined()
  expect(w.text()).not.toContain(tr.status.pending_approval)
})

it('approves with one click', async () => {
  const w = await setup(ayse, {}, {
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...base, version: 4, status: 'pending_approval' } }),
    'POST /api/campaigns/5/approve': () => json(200, { campaign: { ...base, version: 5, status: 'approved' } }),
  })
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve'])
  expect(w.text()).toContain(tr.status.approved)
  expect(w.find('[data-test="send-panel"]').exists()).toBe(true)
})

// Review Focus 1
it('blocks sending when the brief changed and says why', async () => {
  const w = await setup(ayse, {})
  await w.get('[data-test="brief"]').setValue('Baska brief')
  const submit = w.get('[data-test="submit"]')
  const reason = w.get('[data-test="submit-reason"]')
  expect(submit.attributes('disabled')).toBeDefined()
  expect(reason.text()).toBe(tr.composer.send.briefChanged)
  expect(reason.attributes('id')).toBeTruthy()
  expect(submit.attributes('aria-describedby')).toBe(reason.attributes('id'))
})

// Review Focus 2
it('asks before regenerating the content and sends nothing when cancelled', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => false))
  const w = await setup(ayse, {})
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.composer.generate.regenerateConfirm)
  expect(methodCalls(w)).toEqual([])
})

it('regenerates only the content when confirmed', async () => {
  autoConfirm(vi.fn((_m?: string) => true))
  const w = await setup(ayse, {}, {
    'POST /api/campaigns/5/content': () =>
      new Response('event: done\ndata: {"valid":true,"version":4}\n\n', { status: 200, headers: { 'Content-Type': 'text/event-stream' } }),
  })
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/content'])
})

// Review Focus 4
it('disables sending while generating', async () => {
  const seg = later()
  const w = await setup(ayse, { segment: null, contents: [] }, {
    'POST /api/campaigns/5/segment': (() => seg.promise) as unknown as () => Response,
  })
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.send.busy)
  expect(w.get('[data-test="compose-step"]').text()).toBe(tr.composer.generate.segment)
  seg.resolve(json(200, { campaign: { ...base, unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: null }] } }))
  await flushPromises()
})

// Review Focus 3
it('continues with content after accepting the suggestion but does not send', async () => {
  const blocked = { ...base, contents: [], unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: { kind: 'event' } }] }
  let current: object = blocked
  const w = await setup(ayse, {}, {
    'GET /api/campaigns/5': () => json(200, { campaign: current }),
    'POST /api/campaigns/5/segment/suggestions/0/accept': () => json(200, { campaign: (current = { ...blocked, version: 4, unmapped: [] }) }),
    'POST /api/campaigns/5/content': () => {
      current = { ...blocked, version: 5, unmapped: [], contents: trRow({ sms_body: 'Merhaba' }) }
      return new Response('event: done\ndata: {"valid":true,"version":5}\n\n', { status: 200, headers: { 'Content-Type': 'text/event-stream' } })
    },
    'POST /api/campaigns/5/submit': () => json(200, { campaign: (current = { ...blocked, version: 6, unmapped: [], contents: trRow({ sms_body: 'Merhaba' }), status: 'pending_approval' }) }),
  })
  await w.get('[data-test="accept-0"]').trigger('click')
  await flushPromises()
  const urls = w.fn.mock.calls.filter(([, i]) => i?.method === 'POST').map(([u]) => u)
  expect(urls).toEqual(['/api/campaigns/5/segment/suggestions/0/accept', '/api/campaigns/5/content'])
})

it('asks before replacing existing work and sends nothing when cancelled', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => false))
  const w = await setup(ayse, {})
  await w.get('[data-test="brief"]').setValue('Baska brief')
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.composer.brief.replaceConfirm)
  expect(w.fn.mock.calls.filter(([, i]) => i?.method)).toEqual([])
})

it('makes the content read-only while streaming', async () => {
  const w = await setup(ayse, {})
  expect(w.get('textarea[data-test="field-sms_body"]').attributes('readonly')).toBeUndefined()
  useComposerStore().stream = 'streaming'
  await flushPromises()
  expect(w.get('textarea[data-test="field-sms_body"]').attributes('readonly')).toBeDefined()
  expect(w.text()).toContain(tr.composer.content.streaming)
})

it('lists the audit log', async () => {
  const w = await setup(ayse, {})
  expect(w.get('[data-test="event-log"]').text()).toContain(tr.events.types.created)
})

it('offers resend on a rejected campaign only after an edit', async () => {
  const rejected = { ...base, status: 'rejected', rejection_reason: 'ton' }
  const w = await setup(ayse, rejected, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...rejected, version: 4, contents: trRow({ sms_body: 'Daha kisa' }) } }),
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...rejected, version: 5, contents: trRow({ sms_body: 'Daha kisa' }), status: 'pending_approval' } }),
    'POST /api/campaigns/5/approve': () => json(200, { campaign: { ...rejected, version: 6, contents: trRow({ sms_body: 'Daha kisa' }), status: 'approved' } }),
  })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.submit.rejected)
  // Ayni degere donen alan duzenleme sayilmaz.
  await w.get('textarea[data-test="field-sms_body"]').setValue('Merhaba')
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  await w.get('textarea[data-test="field-sms_body"]').setValue('Daha kisa')
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeUndefined()
  expect(w.get('[data-test="submit"]').text()).toBe(tr.composer.send.button)
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const posts = w.fn.mock.calls.filter(([, i]) => i?.method).map(([u, i]) => `${i?.method} ${u}`)
  expect(posts).toEqual(['PATCH /api/campaigns/5', 'POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve'])
})

it('aborts the content stream when leaving the page', async () => {
  const w = await setup(ayse, {}, {
    'POST /api/campaigns/5/content': () => new Response(new ReadableStream(), { status: 200 }),
  })
  useComposerStore().campaign!.contents = []
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  const call = w.fn.mock.calls.find((c) => c[0] === '/api/campaigns/5/content')
  const signal = call?.[1]?.signal as AbortSignal
  expect(signal.aborted).toBe(false)
  w.unmount()
  expect(signal.aborted).toBe(true)
})

it('shows start to an approver and the owner, and not to an editor', async () => {
  const m = await setup(mehmet, { status: 'approved' })
  expect(m.get('[data-test="start"]').attributes('disabled')).toBeUndefined()

  const z = await setup(zeynep, { created_by: 4, status: 'approved' })
  expect(z.get('[data-test="start"]').attributes('disabled')).toBeUndefined()
  expect(z.find('[data-test="start-reason"]').exists()).toBe(false)

  const c = await setup({ ...can, id: 1 }, { status: 'approved' })
  expect(c.find('[data-test="start"]').exists()).toBe(false)
})

it('asks before starting and sends nothing when cancelled', async () => {
  const confirm = vi.fn((_message?: string) => false)
  autoConfirm(confirm)
  const w = await setup(mehmet, { status: 'approved' }, {
    'POST /api/campaigns/5/start': () => json(200, { campaign: { ...base, status: 'sending' } }),
  })
  await w.get('[data-test="start"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.summary.startBody)
  expect(w.fn.mock.calls.some(([url]) => url === '/api/campaigns/5/start')).toBe(false)

  confirm.mockReturnValue(true)
  await w.get('[data-test="start"]').trigger('click')
  await flushPromises()
  expect(w.fn.mock.calls.some(([url]) => url === '/api/campaigns/5/start')).toBe(true)
  expect(w.text()).toContain(tr.send.sending)
})

// D65
it('pauses and resumes from the send panel and keeps the live panel open', async () => {
  autoConfirm(vi.fn((_m?: string) => true))
  const w = await setup(ayse, { status: 'sending' }, {
    'POST /api/campaigns/5/pause': () => json(200, { campaign: { ...base, version: 4, status: 'paused' } }),
    'POST /api/campaigns/5/resume': () => json(200, { campaign: { ...base, version: 5, status: 'sending' } }),
  })
  await w.get('[data-test="pause"]').trigger('click')
  await flushPromises()
  expect(w.get('[data-test="status-badge"]').text()).toBe(tr.status.paused)
  expect(FakeEventSource.all.at(-1)?.closed).toBe(false)
  await w.get('[data-test="resume"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/pause', 'POST /api/campaigns/5/resume'])
  expect(w.get('[data-test="status-badge"]').text()).toBe(tr.status.sending)
})

it('cancels a paused campaign after confirming', async () => {
  autoConfirm(vi.fn((_m?: string) => true))
  const w = await setup(ayse, { status: 'paused' }, {
    'POST /api/campaigns/5/stop': () => json(200, { campaign: { ...base, version: 4, status: 'stopped' } }),
  })
  await w.get('[data-test="cancel"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/stop'])
  expect(w.find('[data-test="cancel"]').exists()).toBe(false)
})

it('does not offer pause to an editor who is not the owner', async () => {
  const w = await setup({ ...can, id: 9 }, { status: 'sending' })
  expect(w.find('[data-test="pause"]').exists()).toBe(false)
})

it('shows when a campaign completed', async () => {
  const w = await setup(ayse, { status: 'completed' }, {})
  expect(w.get('[data-test="send-state"]').text()).toContain(tr.status.completed)
})

it('shows render_too_long with the field and its length', async () => {
  const w = await setup(ayse, { status: 'pending_approval' }, {
    'POST /api/campaigns/5/approve': () => json(422, { error: { code: 'render_too_long', message: 'x', fields: { 'tr.sms_body': '168/160' } } }),
  })
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const alert = w.get('[role="alert"]').text()
  expect(alert).toContain(tr.errors.render_too_long)
  expect(alert).toContain(`${tr.composer.content.sms_body}: 168/160`)
})

// --- dile gore icerik (D66) ---
const twoLangAudience = { as_of: '', channels: { sms: { eligible: 412, excluded_no_consent: 31, by_language: { tr: 379, en: 33 } } }, languages: ['tr', 'en'] }
const twoLangContents = [...trRow({ sms_body: 'Merhaba' }), { language: 'en', variant: 'A', sms_body: 'Hi', email_subject: null, email_body: null }]

it('names the language of a too long field when there are two languages', async () => {
  const w = await setup(ayse, { status: 'pending_approval', audience: twoLangAudience, contents: twoLangContents }, {
    'POST /api/campaigns/5/approve': () => json(422, { error: { code: 'render_too_long', message: 'x', fields: { 'en.sms_body': '170/160' } } }),
  })
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toContain(`${tr.composer.content.sms_body} (${tr.composer.content.languages.en}): 170/160`)
})

it('drops an unsaved edit of a language the audience no longer has', async () => {
  const w = await setup(ayse, { audience: twoLangAudience, contents: twoLangContents }, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, channels: ['sms', 'email'], contents: twoLangContents } }),
  })
  await w.get('[data-test="lang-en"]').trigger('click')
  // Yazildi ama alandan cikilmadi: yalnizca input olayi, kayit yok.
  const en = w.get('textarea[data-test="field-sms_body"]')
  ;(en.element as HTMLTextAreaElement).value = 'Hello'
  await en.trigger('input')
  expect(w.fn.mock.calls.some(([, i]) => i?.method === 'PATCH')).toBe(false)
  await w.get('[data-test="channel-email"]').setValue(true) // yeni kitle yalnizca tr
  await flushPromises()
  const field = w.get('textarea[data-test="field-sms_body"]')
  await field.setValue('Selam')
  await field.trigger('change')
  await flushPromises()
  const patches = w.fn.mock.calls.filter(([, i]) => i?.method === 'PATCH')
  expect(JSON.parse(patches.at(-1)?.[1]?.body as string)).toEqual({ version: 4, contents: [{ language: 'tr', sms_body: 'Selam' }] })
})

it('shows audience_empty with the channel', async () => {
  const w = await setup(ayse, { status: 'pending_approval', channels: ['sms', 'email'], contents: trRow({ sms_body: 'Merhaba', email_subject: 'Konu', email_body: 'Metin' }) }, {
    'POST /api/campaigns/5/approve': () => json(422, { error: { code: 'audience_empty', message: 'x', fields: { 'audience.email': 'empty' } } }),
  })
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const alert = w.get('[role="alert"]').text()
  expect(alert).toContain(tr.errors.audience_empty)
  expect(alert).toContain(tr.channels.email)
})

// Final review, Minor 3: when another approver started it first, the screen
// shows the error and the campaign's real state instead of a stale Start button.
it('reloads the campaign after a 409 on start', async () => {
  autoConfirm(vi.fn(() => true))
  let gets = 0
  const w = await setup(mehmet, {}, {
    'GET /api/campaigns/5': () => json(200, { campaign: { ...base, status: gets++ === 0 ? 'approved' : 'sending' } }),
    'POST /api/campaigns/5/start': () => json(409, { error: { code: 'invalid_state', message: 'x' } }),
  })
  expect(w.find('[data-test="start"]').exists()).toBe(true)
  await w.get('[data-test="start"]').trigger('click')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toBe(tr.errors.invalid_state)
  expect(w.find('[data-test="start"]').exists()).toBe(false)
  expect(w.get('[data-test="send-state"]').text()).toBe(tr.send.sending)
})

it('opens the live dashboard for a sending campaign and closes it when leaving', async () => {
  const w = await setup(ayse, { status: 'sending' })
  const es = FakeEventSource.last()
  expect(es.url).toBe('/api/campaigns/5/stats/stream')
  es.emit('stats', {
    campaign_id: 5, status: 'sending', as_of: '2026-12-04T10:00:10Z', started_at: '2026-12-04T10:00:00Z', ended_at: null,
    total: 10, sent: 7, queued: 3, retrying: 0, in_flight: 0, failed: 0, skipped_no_consent: 0, cancelled: 0,
    channels: [], recent_errors: [],
  })
  await flushPromises()
  expect(w.get('[data-test="card-sent"]').text()).toContain('7')
  w.unmount()
  expect(es.closed).toBe(true)
})

it('reloads the campaign when the summary says the sending is over', async () => {
  const w = await setup(ayse, { status: 'sending' })
  const loads = () => w.fn.mock.calls.filter(([url]) => url === '/api/campaigns/5').length
  expect(loads()).toBe(1)
  FakeEventSource.last().emit('stats', {
    campaign_id: 5, status: 'completed', as_of: '2026-12-04T10:00:10Z', started_at: '2026-12-04T10:00:00Z',
    ended_at: '2026-12-04T10:00:09Z', total: 10, sent: 10, queued: 0, retrying: 0, in_flight: 0, failed: 0,
    skipped_no_consent: 0, cancelled: 0, channels: [], recent_errors: [],
  })
  await flushPromises()
  expect(loads()).toBe(2)
})

it('has no live dashboard before the campaign is started', async () => {
  const w = await setup(ayse, { status: 'draft' })
  expect(FakeEventSource.all).toHaveLength(0)
  expect(w.find('[data-test="dashboard"]').exists()).toBe(false)
})

it('connects the dashboard again when coming back to the same campaign', async () => {
  const w = await setup(ayse, { status: 'sending' })
  expect(FakeEventSource.all).toHaveLength(1)
  w.unmount()
  const router = createAppRouter(createMemoryHistory())
  await router.push('/campaigns/5')
  // Same pinia: composer.campaign still holds campaign 5 from the first visit.
  mount(CampaignView, { global: { plugins: [getActivePinia()!, router] } })
  await flushPromises()
  expect(FakeEventSource.all).toHaveLength(2)
  expect(FakeEventSource.last().closed).toBe(false)
})

// Review Focus 5.
it('follows a scheduled campaign live and reloads when it starts', async () => {
  let status = 'scheduled'
  const w = await setup(ayse, {}, {
    'GET /api/campaigns/5': () => json(200, { campaign: { ...base, status, scheduled_at: '2026-12-05T07:00:00Z' } }),
  })
  const es = FakeEventSource.last()
  expect(es.url).toBe('/api/campaigns/5/stats/stream')
  const summary = {
    campaign_id: 5, as_of: '2026-12-04T10:00:10Z', started_at: null, ended_at: null,
    total: 10, sent: 0, queued: 10, retrying: 0, in_flight: 0, failed: 0, skipped_no_consent: 0, cancelled: 0,
    channels: [], recent_errors: [],
  }
  es.emit('stats', { ...summary, status: 'scheduled' })
  await flushPromises()
  expect(w.find('[data-test="dashboard"]').exists()).toBe(false)
  const loads = () => w.fn.mock.calls.filter(([url]) => url === '/api/campaigns/5').length
  expect(loads()).toBe(1)
  status = 'sending'
  es.emit('stats', { ...summary, status: 'sending' })
  await flushPromises()
  expect(loads()).toBe(2)
  expect(w.get('[data-test="send-state"]').text()).toContain(tr.send.sending)
  expect(w.find('[data-test="dashboard"]').exists()).toBe(true)
})

// --- otomatik kayit (plan 09) ---
it('saves an edited field when it loses focus', async () => {
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }),
  })
  const field = w.get('textarea[data-test="field-sms_body"]')
  await field.setValue('Yeni')
  await field.trigger('change')
  await flushPromises()
  const patch = w.fn.mock.calls.find(([, i]) => i?.method === 'PATCH')
  expect(JSON.parse(patch?.[1]?.body as string)).toEqual({ version: 3, contents: [{ language: 'tr', sms_body: 'Yeni' }] })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeUndefined()
})

it('saves the name when it loses focus', async () => {
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, name: 'Yeni ad' } }),
  })
  const name = w.get('[data-test="name"]')
  await name.setValue('Yeni ad')
  await name.trigger('change')
  await flushPromises()
  const patch = w.fn.mock.calls.find(([, i]) => i?.method === 'PATCH')
  expect(JSON.parse(patch?.[1]?.body as string)).toEqual({ version: 3, name: 'Yeni ad' })
})

// Review Focus 1: the blur save and the button click race.
it('waits for the pending save before sending', async () => {
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }),
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...base, version: 5, contents: trRow({ sms_body: 'Yeni' }), status: 'pending_approval' } }),
    'POST /api/campaigns/5/approve': () => json(200, { campaign: { ...base, version: 6, contents: trRow({ sms_body: 'Yeni' }), status: 'approved' } }),
  })
  const field = w.get('textarea[data-test="field-sms_body"]')
  await field.setValue('Yeni')
  void field.trigger('change')
  void w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const calls = w.fn.mock.calls.filter(([, i]) => i?.method).map(([u, i]) => `${i?.method} ${u}`)
  expect(calls).toEqual(['PATCH /api/campaigns/5', 'POST /api/campaigns/5/submit', 'POST /api/campaigns/5/approve'])
  const submit = w.fn.mock.calls.find(([u]) => u === '/api/campaigns/5/submit')
  expect(JSON.parse(submit?.[1]?.body as string)).toEqual({ version: 4 })
})

// --- final review fixes ---
it('stops the flow when leaving while a save is pending', async () => {
  const patch = later()
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': (() => patch.promise) as unknown as () => Response,
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...base, version: 5, status: 'pending_approval' } }),
  })
  const field = w.get('textarea[data-test="field-sms_body"]')
  await field.setValue('Yeni')
  await field.trigger('change')
  await w.get('[data-test="submit"]').trigger('click')
  w.unmount()
  patch.resolve(json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }))
  await flushPromises()
  expect(methodCalls(w)).toEqual(['PATCH /api/campaigns/5'])
})

it('keeps the fields read-only while the flow runs', async () => {
  const seg = later()
  const w = await setup(ayse, { segment: null }, {
    'POST /api/campaigns/5/segment': (() => seg.promise) as unknown as () => Response,
  })
  autoConfirm(vi.fn(() => true))
  await w.get('[data-test="generate"]').trigger('click')
  await flushPromises()
  expect(w.get('[data-test="name"]').attributes('readonly')).toBeDefined()
  expect(w.get('textarea[data-test="field-sms_body"]').attributes('readonly')).toBeDefined()
  seg.resolve(json(200, { campaign: { ...base, unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: null }] } }))
  await flushPromises()
})

it('drops the sent edits when submit fails', async () => {
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }),
    'POST /api/campaigns/5/submit': () => json(409, { error: { code: 'submit_blocked', message: 'x', fields: {} } }),
  })
  // Yalnizca input: alandan cikilmadan dogrudan butona basilmis gibi.
  const el = w.get('textarea[data-test="field-sms_body"]')
  ;(el.element as HTMLTextAreaElement).value = 'Yeni'
  await el.trigger('input')
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  await w.get('textarea[data-test="field-sms_body"]').trigger('change')
  await flushPromises()
  expect(methodCalls(w)).toEqual(['PATCH /api/campaigns/5', 'POST /api/campaigns/5/submit'])
})

it('waits for the pending save before changing channels', async () => {
  const patches: (() => Response)[] = []
  const first = later()
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': (() => patches.length === 0
      ? (patches.push(() => json(0, {})), first.promise)
      : json(200, { campaign: { ...base, version: 5, channels: ['sms', 'email'] } })) as unknown as () => Response,
  })
  const field = w.get('textarea[data-test="field-sms_body"]')
  await field.setValue('Yeni')
  await field.trigger('change')
  await w.get('[data-test="channel-email"]').setValue(true)
  await flushPromises()
  expect(methodCalls(w)).toEqual(['PATCH /api/campaigns/5'])
  first.resolve(json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }))
  await flushPromises()
  const bodies = w.fn.mock.calls.filter(([, i]) => i?.method === 'PATCH').map(([, i]) => JSON.parse(i?.body as string))
  expect(bodies[1]).toMatchObject({ version: 4, channels: ['sms', 'email'] })
})

it('does not autosave a rejected campaign and keeps the reason', async () => {
  const w = await setup(ayse, { status: 'rejected', rejection_reason: 'ton' })
  const field = w.get('textarea[data-test="field-sms_body"]')
  await field.setValue('Yeni')
  await field.trigger('change')
  await flushPromises()
  expect(methodCalls(w)).toEqual([])
  expect(w.text()).toContain('ton')
})

// Plan 17: bos kural tek bir metinle anlatilir (kural editorunun bos durumu); eski
// "Henuz segment yok" paragrafi ikinci kez gorunmez.
it('points an empty segment to the generate button once', async () => {
  const w = await withCatalog(await setup(ayse, { segment: null }))
  expect(tr.rule.empty).toContain(tr.composer.generate.button)
  expect(w.text()).toContain(tr.rule.empty)
  expect(w.text()).not.toContain(tr.composer.segment.none)
})

// --- plan 10 final review ---
it('does not generate after an accept answer that comes back once the page is left', async () => {
  const acc = later()
  const blocked = { ...base, contents: [], unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: { kind: 'event' } }] }
  const w = await setup(ayse, blocked, {
    'POST /api/campaigns/5/segment/suggestions/0/accept': (() => acc.promise) as unknown as () => Response,
  })
  await w.get('[data-test="accept-0"]').trigger('click')
  w.unmount()
  acc.resolve(json(200, { campaign: { ...blocked, version: 4, unmapped: [] } }))
  await flushPromises()
  expect(methodCalls(w)).toEqual(['POST /api/campaigns/5/segment/suggestions/0/accept'])
})

it('does not submit when the page is left while send saves', async () => {
  const patch = later()
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': (() => patch.promise) as unknown as () => Response,
  })
  const el = w.get('textarea[data-test="field-sms_body"]')
  ;(el.element as HTMLTextAreaElement).value = 'Yeni'
  await el.trigger('input')
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  w.unmount()
  patch.resolve(json(200, { campaign: { ...base, version: 4, contents: trRow({ sms_body: 'Yeni' }) } }))
  await flushPromises()
  expect(methodCalls(w)).toEqual(['PATCH /api/campaigns/5'])
})

it('keeps the live regions on the page before they have text', async () => {
  const w = await setup(ayse, {})
  expect(w.find('[data-test="generate-live"]').attributes('aria-live')).toBe('polite')
  expect(w.find('[data-test="submit-live"]').attributes('aria-live')).toBe('polite')
})

// --- A/B (D67) ---
const abContents = [...trRow({ sms_body: 'Merhaba' }), { language: 'tr', variant: 'B', sms_body: 'Son', email_subject: null, email_body: null }]

it('autosaves the A/B toggle on a draft', async () => {
  const w = await setup(ayse, {}, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4, ab_test: true } }),
  })
  await w.get('input[data-test="ab-toggle"]').setValue(true)
  await flushPromises()
  const patch = w.fn.mock.calls.find(([, i]) => i?.method === 'PATCH')
  expect(JSON.parse(patch?.[1]?.body as string)).toEqual({ version: 3, ab_test: true })
})

// Review Focus 5: on a pending campaign the toggle waits for the button.
it('does not save the A/B toggle of a pending campaign until Onayla', async () => {
  const w = await setup(ayse, { status: 'pending_approval', ab_test: true, contents: abContents }, {
    'PATCH /api/campaigns/5': () => json(200, { campaign: { ...base, version: 4 } }),
    'POST /api/campaigns/5/submit': () => json(200, { campaign: { ...base, version: 5, status: 'pending_approval' } }),
    'POST /api/campaigns/5/approve': () => json(200, { campaign: { ...base, version: 6, status: 'approved' } }),
  })
  await w.get('[data-test="variant-B"]').trigger('click')
  const b = w.get('textarea[data-test="field-sms_body"]')
  ;(b.element as HTMLTextAreaElement).value = 'Yeni B'
  await b.trigger('input')
  await w.get('input[data-test="ab-toggle"]').setValue(false)
  await flushPromises()
  expect(methodCalls(w)).toEqual([])
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const patch = w.fn.mock.calls.find(([, i]) => i?.method === 'PATCH')
  expect(JSON.parse(patch?.[1]?.body as string)).toEqual({ version: 3, ab_test: false })
})

it('names the variant of a too long field', async () => {
  const w = await setup(ayse, { status: 'pending_approval', ab_test: true, contents: abContents }, {
    'POST /api/campaigns/5/approve': () => json(422, { error: { code: 'render_too_long', message: 'x', fields: { 'tr.B.sms_body': '170/160' } } }),
  })
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(w.get('[role="alert"]').text()).toContain(`${tr.composer.content.sms_body} (B): 170/160`)
})

// Final review, Important 1: an unsaved A/B toggle with an empty B blocks Onayla before any request.
it('blocks Onayla on a pending campaign when A/B is switched on and B is empty', async () => {
  const w = await setup(ayse, { status: 'pending_approval' })
  await w.get('input[data-test="ab-toggle"]').setValue(true)
  await flushPromises()
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.send.notGenerated)
  await w.get('[data-test="variant-B"]').trigger('click')
  const b = w.get('textarea[data-test="field-sms_body"]')
  ;(b.element as HTMLTextAreaElement).value = 'Son {{first_name}}'
  await b.trigger('input')
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeUndefined()
  expect(methodCalls(w)).toEqual([])
})

// D72: kural editoru katalogu config store'dan alir.
async function withCatalog(w: Awaited<ReturnType<typeof setup>>) {
  useConfigStore().segmentCatalog = catalog
  await flushPromises()
  return w
}

const age30 = { conditions: [{ kind: 'attribute', field: 'age', op: 'gte', value: 30 }] }

it('saves an edited rule with PUT', async () => {
  const w = await withCatalog(await setup(ayse, { segment: age30 }, {
    'PUT /api/campaigns/5/segment': () => json(200, { campaign: { ...base, version: 4, segment: { conditions: [{ kind: 'attribute', field: 'age', op: 'gte', value: 40 }] } } }),
  }))
  await w.get('[data-test="chip-0"]').trigger('click')
  await w.get('[data-test="form-number"]').setValue('40')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toContain('PUT /api/campaigns/5/segment')
})

it('shows a rule_invalid field error next to its chip', async () => {
  const w = await withCatalog(await setup(ayse, { segment: age30 }, {
    'PUT /api/campaigns/5/segment': () => json(422, { error: { code: 'rule_invalid', message: 'm', fields: { 'conditions[0].value': 'out of range' } } }),
  }))
  await w.get('[data-test="chip-0"]').trigger('click')
  // Yerelde gecerli bir deger; sunucu yine de reddederse hata chip'in altinda gorunur.
  await w.get('[data-test="form-number"]').setValue('40')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  await flushPromises()
  expect(w.get('[data-test="chip-error-0"]').text()).toContain('out of range')
  expect(w.text()).toContain(tr.errors.rule_invalid)
})

it('dismisses an unmapped phrase after confirming', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => true))
  const w = await withCatalog(await setup(ayse, { unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: null }] }, {
    'POST /api/campaigns/5/unmapped/0/dismiss': () => json(200, { campaign: { ...base, version: 4, unmapped: [] } }),
  }))
  await w.get('[data-test="dismiss-0"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.composer.segment.dismissConfirm.replace('{phrase}', 'VIP'))
  expect(methodCalls(w)).toContain('POST /api/campaigns/5/unmapped/0/dismiss')
})

it('offers to build a rule when a draft has none', async () => {
  const w = await withCatalog(await setup(ayse, { segment: null, contents: [] }))
  expect(w.find('[data-test="segment-empty"]').exists()).toBe(true)
  expect(w.find('[data-test="add-condition"]').exists()).toBe(true)
})

// D73: Onayla ozet gosteren pencereyle sorar; vazgecilince hicbir istek gitmez.
it('asks with a summary before approving and sends nothing when cancelled', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => false))
  const w = await setup(ayse, {})
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.summary.approveBody)
  expect(methodCalls(w)).toEqual([])
})

// Final review Important 2: onay ozeti gonderilecek icerikten kurulur; alan odaktan
// cikmadan (kaydedilmeden) uzatilan SMS de sayilir.
it('builds the approve summary from unsaved edits', async () => {
  let summary: { label: string; value: string }[] | undefined
  autoConfirm(vi.fn(() => {
    summary = confirmState.request?.summary
    return false
  }))
  const w = await setup(ayse, {})
  const el = w.get('textarea[data-test="field-sms_body"]')
  ;(el.element as HTMLTextAreaElement).value = '\u015f'.repeat(150)
  await el.trigger('input')
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const parts = summary?.find((r) => r.label === tr.summary.smsEncoding)?.value
  expect(parts).toBe(tr.summary.smsEncodingValue.replace('{encoding}', 'UCS-2').replace('{parts}', '3'))
})
