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

it('load reads whether the demo password is the default', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ llm_mode: 'mock', demo_accounts: [], demo_password_is_default: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  ))
  const store = useConfigStore()
  expect(store.demoPasswordIsDefault).toBe(false)
  await store.load()
  expect(store.demoPasswordIsDefault).toBe(true)
})

it('load reads the demo briefs and defaults to an empty list', async () => {
  const brief = { id: 'normal', title: 'Normal', brief: 'Son 30 gun...' }
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ llm_mode: 'mock', demo_briefs: [brief] }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  ))
  const store = useConfigStore()
  expect(store.demoBriefs).toEqual([])
  await store.load()
  expect(store.demoBriefs).toEqual([brief])

  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ llm_mode: 'anthropic' }), { status: 200, headers: { 'Content-Type': 'application/json' } }),
  ))
  await store.load()
  expect(store.demoBriefs).toEqual([])
})

it('load reads the segment catalog and defaults to null', async () => {
  const catalog = {
    fields: [{ name: 'city', ops: ['eq'], kind: 'string', values: ['Ankara'], min: 0, max: 0 }],
    events: ['purchase'],
    modes: ['did', 'did_not'],
    within_days: [1, 365],
    min_count: [1, 1000],
    max_conditions: 10,
    max_in_values: 10,
  }
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ llm_mode: 'mock', segment_catalog: catalog }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }),
  ))
  const store = useConfigStore()
  expect(store.segmentCatalog).toBeNull()
  await store.load()
  expect(store.segmentCatalog).toEqual(catalog)
})
