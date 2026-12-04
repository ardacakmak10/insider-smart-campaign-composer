import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { FakeEventSource } from '../testing/eventsource'
import { useDashboardStore } from './dashboard'

beforeEach(() => {
  setActivePinia(createPinia())
  FakeEventSource.all = []
  vi.stubGlobal('EventSource', FakeEventSource)
})
afterEach(() => vi.unstubAllGlobals())

it('opens the stream of the campaign and goes live on the first summary', () => {
  const s = useDashboardStore()
  s.connect(5)
  const es = FakeEventSource.last()
  expect(es.url).toBe('/api/campaigns/5/stats/stream')
  expect(s.stats).toBeNull()
  expect(s.connection).toBe('connecting')
  es.emit('stats', { campaign_id: 5, sent: 3 })
  expect(s.stats?.sent).toBe(3)
  expect(s.connection).toBe('live')
})

// Review Focus 5.
it('shows reconnecting on a drop and takes the new summary after reconnect', () => {
  const s = useDashboardStore()
  s.connect(5)
  const es = FakeEventSource.last()
  es.open()
  es.emit('stats', { campaign_id: 5, sent: 3 })
  es.fail()
  expect(s.connection).toBe('reconnecting')
  expect(s.stats?.sent).toBe(3)
  es.open()
  es.emit('stats', { campaign_id: 5, sent: 40 })
  expect(s.connection).toBe('live')
  expect(s.stats?.sent).toBe(40)
})

it('is offline when the browser gives up', () => {
  const s = useDashboardStore()
  s.connect(5)
  FakeEventSource.last().fail(true)
  expect(s.connection).toBe('offline')
})

it('closes the stream on disconnect and on a new connect', () => {
  const s = useDashboardStore()
  s.connect(5)
  const first = FakeEventSource.last()
  s.connect(6)
  expect(first.closed).toBe(true)
  s.disconnect()
  expect(FakeEventSource.last().closed).toBe(true)
  expect(s.stats).toBeNull()
})
