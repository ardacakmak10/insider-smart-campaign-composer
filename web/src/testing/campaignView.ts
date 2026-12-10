// Test yardimcisi: CampaignView testlerinin ortak kurulumu (sahte fetch, router,
// pinia, EventSource ve onay penceresi). CampaignView.test.ts ve
// CampaignView.rule.test.ts ayni kurulumu kullanir.
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../router'
import { catalog } from '../segment/catalog.fixture'
import { useConfigStore } from '../stores/config'
import CampaignView from '../views/CampaignView.vue'
import { autoConfirm } from './confirm'
import { FakeEventSource } from './eventsource'
import { json, routeFetch } from './fetch'

// useCampaignViewHooks her test dosyasinin basinda cagrilir.
export function useCampaignViewHooks() {
  beforeEach(() => {
    FakeEventSource.all = []
    vi.stubGlobal('EventSource', FakeEventSource)
  })
  afterEach(() => vi.unstubAllGlobals())
  beforeEach(() => {
    autoConfirm(vi.fn((_m?: string) => true))
  })
}

export const ayse = { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor', 'approver'] }
export const can = { id: 3, email: 'can@demo', name: 'Can', roles: ['editor'] }
export const zeynep = { id: 4, email: 'zeynep@demo', name: 'Zeynep', roles: ['editor', 'approver'] }
export const mehmet = { id: 2, email: 'mehmet@demo', name: 'Mehmet', roles: ['approver'] }

// trRow kampanyanin tr icerik satirlarini kurar; tum alanlar bossa satir yoktur.
export const trRow = (f: { sms_body?: string | null; email_subject?: string | null; email_body?: string | null }) =>
  Object.values(f).every((v) => v == null) ? [] : [{ language: 'tr', variant: 'A', sms_body: null, email_subject: null, email_body: null, ...f }]

export const base = {
  id: 5, name: 'Sepet', created_by: 1, created_by_name: 'Ayse', version: 3, channels: ['sms'], brief: 'b',
  segment: { conditions: [] }, unmapped: [], segment_description: 'Istanbul',
  audience: { as_of: '', channels: { sms: { eligible: 412, excluded_no_consent: 31 } } },
  contents: trRow({ sms_body: 'Merhaba' }), content_errors: null, content_stale: false,
  status: 'draft', placeholder_max: { first_name: 18, city: 10 }, rejection_reason: null,
}

export async function setup(user: object, campaign: object, extra: Record<string, () => Response> = {}) {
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

export function later() {
  let resolve!: (r: Response) => void
  const promise = new Promise<Response>((r) => (resolve = r))
  return { promise, resolve }
}
export const methodCalls = (w: { fn: { mock: { calls: unknown[][] } } }) =>
  w.fn.mock.calls.filter(([, i]) => (i as RequestInit | undefined)?.method).map(([u, i]) => `${(i as RequestInit).method} ${u}`)

// D72: kural editoru katalogu config store'dan alir.
export async function withCatalog(w: Awaited<ReturnType<typeof setup>>) {
  useConfigStore().segmentCatalog = catalog
  await flushPromises()
  return w
}

export const age30 = { conditions: [{ kind: 'attribute', field: 'age', op: 'gte', value: 30 }] }
