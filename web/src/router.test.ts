import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter, safeRedirect } from './router'
import { confirmState, useConfirm } from './composables/useConfirm'

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.unstubAllGlobals())

it('redirects anonymous user to /login with redirect param', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    json(401, { error: { code: 'unauthenticated', message: 'x' } })))
  const router = createAppRouter(createMemoryHistory())

  await router.push('/?sekme=taslak')

  expect(router.currentRoute.value.path).toBe('/login')
  expect(router.currentRoute.value.query.redirect).toBe('/?sekme=taslak')
})

it('lets a logged-in user through and sends them away from /login', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    json(200, { user: { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor'] } })))
  const router = createAppRouter(createMemoryHistory())

  await router.push('/')
  expect(router.currentRoute.value.path).toBe('/')

  await router.push('/login')
  expect(router.currentRoute.value.path).toBe('/')
})

it('treats an unreachable server as logged out', async () => {
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
  const router = createAppRouter(createMemoryHistory())
  await router.push('/')
  expect(router.currentRoute.value.path).toBe('/login')
})

it('ignores external redirect targets after login', () => {
  expect(safeRedirect('/campaigns/5?x=1')).toBe('/campaigns/5?x=1')
  for (const bad of ['//evil.example', '/\\evil.example', 'https://evil.example', 'evil', '', undefined, null, ['/a']]) {
    expect(safeRedirect(bad), String(bad)).toBe('/')
  }
})

// Final review Important 3: onay penceresi sayfa degisince vazgecilmis sayilir;
// X'in penceresi Y kampanyasina uygulanamaz (D73).
it('cancels an open confirm dialog when the route changes', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(200, { user: { id: 1, email: 'ayse@demo', name: 'A', roles: ['editor'] } })))
  const router = createAppRouter(createMemoryHistory())
  await router.push('/campaigns/5')
  const p = useConfirm().confirm({ title: 'T', confirmLabel: 'OK' })
  await router.push('/campaigns/6')
  await expect(p).resolves.toBe(false)
  expect(confirmState.request).toBeNull()
})
