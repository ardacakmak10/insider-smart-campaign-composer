import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../router'
import { json, routeFetch } from '../testing/fetch'
import tr from '../i18n/tr.json'
import CampaignListView from './CampaignListView.vue'

afterEach(() => vi.unstubAllGlobals())

const row = { id: 3, name: 'Sepet', created_by: 1, created_by_name: 'Ayse Yilmaz', status: 'pending_approval',
  channels: ['sms'], audience: { as_of: '', channels: { sms: { eligible: 412, excluded_no_consent: 31 } } },
  updated_at: '2026-12-04T10:00:00Z' }

async function setup(roles: string[]) {
  const fn = routeFetch({
    'GET /api/me': () => json(200, { user: { id: 9, email: 'x@demo', name: 'X', roles } }),
    'GET /api/campaigns': () => json(200, { campaigns: [row] }),
    'GET /api/campaigns?status=pending_approval': () => json(200, { campaigns: [row] }),
  })
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = createAppRouter(createMemoryHistory())
  await router.push('/')
  const wrapper = mount(CampaignListView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { wrapper, fn }
}

it('lists campaigns and filters by status', async () => {
  const { wrapper, fn } = await setup(['editor'])
  expect(wrapper.text()).toContain('Sepet')
  expect(wrapper.text()).toContain(tr.status.pending_approval)
  expect(wrapper.text()).toContain('412')

  await wrapper.get('[data-test="filter-pending_approval"]').trigger('click')
  await flushPromises()
  expect(fn.mock.calls.map((c) => c[0])).toContain('/api/campaigns?status=pending_approval')
})

it('shows the new campaign button only to editors', async () => {
  const editor = await setup(['editor'])
  expect(editor.wrapper.find('[data-test="new-campaign"]').exists()).toBe(true)
  const approver = await setup(['approver'])
  expect(approver.wrapper.find('[data-test="new-campaign"]').exists()).toBe(false)
})

it('shows progress as a percentage and stops polling when leaving', async () => {
  vi.useFakeTimers()
  try {
    const sending = { ...row, id: 4, status: 'sending', progress: { total: 3, done: 2 } }
    const fn = routeFetch({
      'GET /api/me': () => json(200, { user: { id: 9, email: 'x@demo', name: 'X', roles: ['editor'] } }),
      'GET /api/campaigns': () => json(200, { campaigns: [sending, row] }),
    })
    const pinia = createPinia()
    setActivePinia(pinia)
    const router = createAppRouter(createMemoryHistory())
    await router.push('/')
    const wrapper = mount(CampaignListView, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(wrapper.get('[data-test="progress-4"]').text()).toBe('%66')
    expect(wrapper.get('[data-test="progress-3"]').text()).toBe('\u2014')

    const lists = () => fn.mock.calls.filter(([url]) => url === '/api/campaigns').length
    await vi.advanceTimersByTimeAsync(5000)
    expect(lists()).toBe(2)
    wrapper.unmount()
    await vi.advanceTimersByTimeAsync(15000)
    expect(lists()).toBe(2)
  } finally {
    vi.useRealTimers()
  }
})
