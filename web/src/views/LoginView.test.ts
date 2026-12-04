import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import tr from '../i18n/tr.json'
import { createAppRouter } from '../router'
import { useConfigStore } from '../stores/config'
import LoginView from './LoginView.vue'

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

afterEach(() => vi.unstubAllGlobals())

async function setup(path: string, responses: Response[]) {
  const fn = vi.fn()
  // Ilk cagri: guard'in /api/me istegi (girissiz).
  fn.mockResolvedValueOnce(json(401, { error: { code: 'unauthenticated', message: 'x' } }))
  for (const r of responses) fn.mockResolvedValueOnce(r)
  vi.stubGlobal('fetch', fn)

  const pinia = createPinia()
  setActivePinia(pinia)
  useConfigStore().demoAccounts = [
    { email: 'ayse@demo', name: 'Ayse Yilmaz', roles: ['editor'], purpose: 'Editor hesabi' },
    { email: 'mehmet@demo', name: 'Mehmet Kaya', roles: ['approver'], purpose: 'Approver hesabi' },
  ]
  const router = createAppRouter(createMemoryHistory())
  await router.push(path)
  const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })
  return { wrapper, router, fn }
}

it('fills email when a demo account is clicked', async () => {
  const { wrapper } = await setup('/login', [])
  expect(wrapper.text()).toContain('Mehmet Kaya')
  expect(wrapper.text()).toContain('Approver hesabi')

  await wrapper.get('[data-test="demo-mehmet@demo"]').trigger('click')

  expect((wrapper.get('input[type="email"]').element as HTMLInputElement).value).toBe('mehmet@demo')
})

it('shows the Turkish message for invalid_credentials', async () => {
  const { wrapper } = await setup('/login', [
    json(401, { error: { code: 'invalid_credentials', message: 'E-posta veya sifre hatali' } }),
  ])
  await wrapper.get('input[type="email"]').setValue('ayse@demo')
  await wrapper.get('input[type="password"]').setValue('yanlis')
  await wrapper.get('form').trigger('submit')
  await flushPromises()

  expect(wrapper.get('[role="alert"]').text()).toBe(tr.errors.invalid_credentials)
})

it('goes to the redirect target after login', async () => {
  const ok = json(200, { user: { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor'] } })
  const { wrapper, router } = await setup('/login?redirect=%2F%3Fsekme%3Dtaslak', [ok])
  await wrapper.get('input[type="email"]').setValue('ayse@demo')
  await wrapper.get('input[type="password"]').setValue('demo1234')
  await wrapper.get('form').trigger('submit')
  await flushPromises()

  expect(router.currentRoute.value.fullPath).toBe('/?sekme=taslak')
})

it('ignores an external redirect target after login', async () => {
  const ok = json(200, { user: { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor'] } })
  const { wrapper, router } = await setup('/login?redirect=%2F%2Fevil.example', [ok])
  await wrapper.get('input[type="email"]').setValue('ayse@demo')
  await wrapper.get('input[type="password"]').setValue('demo1234')
  await wrapper.get('form').trigger('submit')
  await flushPromises()

  expect(router.currentRoute.value.fullPath).toBe('/')
})

it('shows the demo password only when the default is in use', async () => {
  const { wrapper } = await setup('/login', [])
  const config = useConfigStore()

  config.demoPasswordIsDefault = true
  await wrapper.vm.$nextTick()
  expect(wrapper.get('.hint').text()).toBe(tr.login.demoHintPassword.replace('{password}', 'demo1234'))

  config.demoPasswordIsDefault = false
  await wrapper.vm.$nextTick()
  expect(wrapper.get('.hint').text()).toBe(tr.login.demoHint)
  expect(wrapper.text()).not.toContain('demo1234')
})
