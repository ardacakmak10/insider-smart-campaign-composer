import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { POLL_MS, useCampaignsStore } from './campaigns'

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.unstubAllGlobals())

it('lists campaigns filtered by status', async () => {
  const fn = vi.fn().mockResolvedValue(json(200, { campaigns: [{ id: 1 }] }))
  vi.stubGlobal('fetch', fn)
  const s = useCampaignsStore()
  await s.list('pending_approval')
  expect(fn.mock.calls[0]?.[0]).toBe('/api/campaigns?status=pending_approval')
  expect(s.items).toEqual([{ id: 1 }])
})

it('creates a campaign and returns it', async () => {
  const fn = vi.fn().mockResolvedValue(json(201, { campaign: { id: 7 } }))
  vi.stubGlobal('fetch', fn)
  const c = await useCampaignsStore().create(['sms'], 'b')
  expect(JSON.parse(fn.mock.calls[0]?.[1]?.body)).toEqual({ channels: ['sms'], brief: 'b' })
  expect(c.id).toBe(7)
})

describe('polling while sending (D40)', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  function listing(...statuses: string[][]) {
    let i = 0
    return vi.fn(async (_url?: string) => {
      const s = statuses[Math.min(i++, statuses.length - 1)] ?? []
      return json(200, { campaigns: s.map((status, id) => ({ id, status })) })
    })
  }

  it('lists again every 5 s while a campaign is sending', async () => {
    const fn = listing(['sending', 'draft'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list()
    expect(fn).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fn).toHaveBeenCalledTimes(2)
    s.stopPolling()
  })

  it('keeps polling while a campaign is paused', async () => {
    const fn = listing(['paused', 'draft'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list()
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fn).toHaveBeenCalledTimes(2)
    s.stopPolling()
  })

  it('does not poll when nothing is sending', async () => {
    const fn = listing(['draft', 'completed'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list()
    await vi.advanceTimersByTimeAsync(15000)
    expect(fn).toHaveBeenCalledTimes(1)
  })

  it('stops after stopPolling', async () => {
    const fn = listing(['sending'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list()
    s.stopPolling()
    await vi.advanceTimersByTimeAsync(15000)
    expect(fn).toHaveBeenCalledTimes(1)
  })

  it('stops once the sending campaign completes', async () => {
    const fn = listing(['sending'], ['completed'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list()
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fn).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(15000)
    expect(fn).toHaveBeenCalledTimes(2)
  })

  it('also polls while a campaign is scheduled', async () => {
    const fn = listing(['scheduled'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list()
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fn).toHaveBeenCalledTimes(2)
    s.stopPolling()
  })

  it('keeps the status filter of the last list', async () => {
    const fn = listing(['sending'])
    vi.stubGlobal('fetch', fn)
    const s = useCampaignsStore()
    s.startPolling()
    await s.list('sending')
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fn.mock.calls[1]?.[0]).toBe('/api/campaigns?status=sending')
    s.stopPolling()
  })
})
