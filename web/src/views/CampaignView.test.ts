import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import tr from '../i18n/tr.json'
import { createAppRouter } from '../router'
import { useComposerStore } from '../stores/composer'
import { json, routeFetch } from '../testing/fetch'
import CampaignView from './CampaignView.vue'

afterEach(() => vi.unstubAllGlobals())

const ayse = { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor'] }
const zeynep = { id: 4, email: 'zeynep@demo', name: 'Zeynep', roles: ['editor', 'approver'] }

const base = {
  id: 5, name: 'Sepet', created_by: 1, created_by_name: 'Ayse', version: 3, channels: ['sms'], brief: 'b',
  segment: { conditions: [] }, unmapped: [], segment_description: 'Istanbul',
  audience: { as_of: '', channels: { sms: { eligible: 412, excluded_no_consent: 31 } } },
  sms_body: 'Merhaba', email_subject: null, email_body: null, content_errors: null, content_stale: false,
  status: 'draft', placeholder_max: { first_name: 18, city: 10 }, rejection_reason: null,
}

async function setup(user: object, campaign: object, extra: Record<string, () => Response> = {}) {
  const fn = routeFetch({
    ...extra,
    'GET /api/me': () => json(200, { user }),
    'GET /api/campaigns/5': () => json(200, { campaign: { ...base, ...campaign } }),
    'GET /api/campaigns/5/events': () => json(200, { events: [
      { id: 1, campaign_id: 5, actor_id: 1, actor_name: 'Ayse', type: 'created', payload: null, created_at: '2026-12-04T10:00:00Z' },
    ] }),
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createAppRouter(createMemoryHistory())
  await router.push('/campaigns/5')
  const wrapper = mount(CampaignView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return Object.assign(wrapper, { fn })
}

it('disables approval on your own campaign and says why', async () => {
  const w = await setup(zeynep, { created_by: 4, status: 'pending_approval' })
  const approve = w.get('[data-test="approve"]')
  expect(approve.attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="decide-reason"]').text()).toBe(tr.decide.ownCampaign)
})

it('lets another approver approve', async () => {
  const w = await setup(zeynep, { status: 'pending_approval' })
  expect(w.get('[data-test="approve"]').attributes('disabled')).toBeUndefined()
  expect(w.find('textarea[data-test="field-sms_body"]').attributes('readonly')).toBeDefined()
})

it('blocks submit while a phrase is unmapped', async () => {
  const w = await setup(ayse, { unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: { kind: 'event' } }] })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe('1 anla\u015f\u0131lmayan kriter var')
  expect(w.get('[data-test="accept-0"]').text()).toBe(tr.composer.segment.accept)
})

it('shows the stale warning with both actions', async () => {
  const w = await setup(ayse, { content_stale: true })
  expect(w.text()).toContain(tr.composer.content.stale)
  expect(w.find('[data-test="regenerate"]').exists()).toBe(true)
  expect(w.find('[data-test="still-valid"]').exists()).toBe(true)
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.submit.stale)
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

it('says a rejected campaign must be edited before it is sent again', async () => {
  const w = await setup(ayse, { status: 'rejected', rejection_reason: 'ton' })
  expect(w.get('[data-test="submit"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="submit-reason"]').text()).toBe(tr.composer.submit.rejected)
})

it('does not count an unchanged value as an edit', async () => {
  const w = await setup(ayse, {})
  await w.get('[data-test="name"]').setValue('Sepet')
  await w.get('textarea[data-test="field-sms_body"]').setValue('Merhaba')
  expect(w.get('[data-test="save"]').attributes('disabled')).toBeDefined()
  await w.get('[data-test="name"]').setValue('Yeni ad')
  expect(w.get('[data-test="save"]').attributes('disabled')).toBeUndefined()
})

it('aborts the content stream when leaving the page', async () => {
  const w = await setup(ayse, {}, {
    'POST /api/campaigns/5/content': () => new Response(new ReadableStream(), { status: 200 }),
  })
  await w.get('[data-test="generate-content"]').trigger('click')
  await flushPromises()
  const call = w.fn.mock.calls.find((c) => c[0] === '/api/campaigns/5/content')
  const signal = call?.[1]?.signal as AbortSignal
  expect(signal.aborted).toBe(false)
  w.unmount()
  expect(signal.aborted).toBe(true)
})
