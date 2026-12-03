import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useConfigStore } from './config'

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.unstubAllGlobals())

it('load reads llm_mode from /api/config', async () => {
  const fn = vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ llm_mode: 'mock' }), { status: 200, headers: { 'Content-Type': 'application/json' } }),
  )
  vi.stubGlobal('fetch', fn)
  const store = useConfigStore()
  expect(store.llmMode).toBeNull()

  await store.load()

  expect(fn.mock.calls[0]?.[0]).toBe('/api/config')
  expect(store.llmMode).toBe('mock')
})
