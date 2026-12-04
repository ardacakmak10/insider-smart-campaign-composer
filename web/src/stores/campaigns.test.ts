import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useCampaignsStore } from './campaigns'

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
