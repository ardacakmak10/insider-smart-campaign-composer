import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useConfigStore } from '../stores/config'
import AppHeader from './AppHeader.vue'

afterEach(() => vi.unstubAllGlobals())

function mountHeader(mode: 'mock' | 'anthropic', loggedIn = false) {
  const pinia = createPinia()
  setActivePinia(pinia)
  useConfigStore().llmMode = mode
  if (loggedIn) {
    useAuthStore().user = { id: 4, email: 'zeynep@demo', name: 'Zeynep Arslan', roles: ['editor', 'approver'] }
  }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div />' } },
      { path: '/login', component: { template: '<div />' } },
    ],
  })
  return { wrapper: mount(AppHeader, { global: { plugins: [pinia, router] } }), router }
}

it('shows mock tag in mock mode', () => {
  expect(mountHeader('mock').wrapper.text()).toContain('Mock LLM modu')
})

it('hides mock tag in anthropic mode', () => {
  expect(mountHeader('anthropic').wrapper.text()).not.toContain('Mock LLM modu')
})

it('shows the user and roles, and logs out to /login', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 204 })))
  const { wrapper, router } = mountHeader('mock', true)
  expect(wrapper.text()).toContain('Zeynep Arslan')
  expect(wrapper.find('.logout').exists()).toBe(true)

  await wrapper.get('.logout').trigger('click')
  await flushPromises()

  expect(useAuthStore().user).toBeNull()
  expect(router.currentRoute.value.path).toBe('/login')
  expect(wrapper.find('.logout').exists()).toBe(false)
})
