import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { useAuthStore } from './auth'

const ayse = { id: 1, email: 'ayse@demo', name: 'Ayse Yilmaz', roles: ['editor'] }

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.unstubAllGlobals())

it('login stores user on success', async () => {
  const fn = vi.fn().mockResolvedValue(json(200, { user: ayse }))
  vi.stubGlobal('fetch', fn)
  const auth = useAuthStore()

  await auth.login('ayse@demo', 'demo1234')

  expect(fn.mock.calls[0]?.[0]).toBe('/api/auth/login')
  expect(fn.mock.calls[0]?.[1]?.method).toBe('POST')
  expect(JSON.parse(fn.mock.calls[0]?.[1]?.body)).toEqual({ email: 'ayse@demo', password: 'demo1234' })
  expect(auth.user?.email).toBe('ayse@demo')
})

it('login keeps user null and rethrows on 401', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    json(401, { error: { code: 'invalid_credentials', message: 'x' } })))
  const auth = useAuthStore()

  await expect(auth.login('ayse@demo', 'yanlis')).rejects.toBeInstanceOf(ApiError)
  expect(auth.user).toBeNull()
})

it('fetchMe treats 401 as logged out without throwing', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    json(401, { error: { code: 'unauthenticated', message: 'x' } })))
  const auth = useAuthStore()

  await auth.fetchMe()

  expect(auth.user).toBeNull()
  expect(auth.loaded).toBe(true)
})

it('fetchMe stores the current user', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(200, { user: ayse })))
  const auth = useAuthStore()
  await auth.fetchMe()
  expect(auth.user?.roles).toEqual(['editor'])
})

it('logout clears user even if the request fails', async () => {
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
  const auth = useAuthStore()
  auth.user = ayse as never

  await auth.logout().catch(() => {})

  expect(auth.user).toBeNull()
})
