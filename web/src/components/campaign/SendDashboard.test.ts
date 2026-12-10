import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import tr from '../../i18n/tr.json'
import { t } from '../../i18n'
import type { CampaignStats, Connection } from '../../stores/dashboard'
import SendDashboard from './SendDashboard.vue'

const asOf = '2026-12-04T10:00:10Z'

function stats(over: Partial<CampaignStats> = {}): CampaignStats {
  const perSecond = Array.from({ length: 60 }, () => 0)
  perSecond[59] = 90
  return {
    campaign_id: 5, status: 'sending', as_of: asOf, started_at: '2026-12-04T10:00:00Z', ended_at: null,
    total: 100, sent: 40, queued: 50, retrying: 3, in_flight: 2, failed: 4, skipped_no_consent: 1, cancelled: 0,
    channels: [{
      channel: 'sms', per_second: perSecond, avg_per_sec: 87, limit_per_sec: 100,
      paused_until: null, last_429_at: null, last_retry_after_ms: 0, rescheduled_count: 0,
    }],
    recent_errors: [],
    ...over,
  }
}

const mountWith = (s: CampaignStats, connection: Connection = 'live') =>
  mount(SendDashboard, { props: { stats: s, connection } })

it('shows the counts, the connection and one bar per second', () => {
  const w = mountWith(stats())
  expect(w.get('[data-test="card-total"]').text()).toContain('100')
  expect(w.get('[data-test="card-sent"]').text()).toContain('40')
  // queued + in_flight, so the cards add up to the total.
  expect(w.get('[data-test="card-queued"]').text()).toContain('52')
  expect(w.get('[data-test="card-retrying"]').text()).toContain('3')
  expect(w.get('[data-test="card-failed"]').text()).toContain('4')
  expect(w.get('[data-test="card-skipped"]').text()).toContain('1')
  expect(w.get('[data-test="connection"]').text()).toBe(tr.dashboard.connection.live)
  expect(w.findAll('[data-test="bar-sms"]')).toHaveLength(60)
  expect(w.get('[data-test="rate-sms"]').text()).toBe(t('dashboard.rate', { channel: tr.channels.sms, avg: 87, limit: 100 }))
  expect(w.find('[data-test="band-sms"]').exists()).toBe(false)
  expect(w.find('[data-test="summary"]').exists()).toBe(false)
})

it('shows the reconnecting state', () => {
  expect(mountWith(stats(), 'reconnecting').get('[data-test="connection"]').text()).toBe(tr.dashboard.connection.reconnecting)
})

it('shows the 429 band only while the channel is paused', () => {
  const ch = stats().channels[0]!
  const paused = mountWith(stats({ channels: [{ ...ch, paused_until: '2026-12-04T10:00:13Z', last_retry_after_ms: 3000 }] }))
  expect(paused.get('[data-test="band-sms"]').text()).toBe(t('dashboard.paused', { channel: tr.channels.sms, sec: 3 }))
  const over = mountWith(stats({ channels: [{ ...ch, paused_until: '2026-12-04T10:00:01Z', last_retry_after_ms: 3000 }] }))
  expect(over.find('[data-test="band-sms"]').exists()).toBe(false)
})

it('lists recent errors with the masked recipient and the next attempt', () => {
  const w = mountWith(stats({ recent_errors: [
    { at: asOf, channel: 'sms', to: '+90 5** *** ** 12', code: 'http_503', status: 'pending', attempts: 2, next_attempt_at: '2026-12-04T10:00:14Z' },
    { at: asOf, channel: 'email', to: 'a***@e***.com', code: 'http_400', status: 'failed', attempts: 1, next_attempt_at: null },
  ] }))
  const rows = w.findAll('[data-test="error-row"]')
  expect(rows).toHaveLength(2)
  expect(rows[0]!.text()).toContain('+90 5** *** ** 12')
  expect(rows[0]!.text()).toContain(t('dashboard.retry', { code: '503', attempt: 2, sec: 4 }))
  expect(rows[1]!.text()).toContain(t('dashboard.failed', { code: '400', attempt: 1 }))
})

it('shows the end summary with the total duration', () => {
  const w = mountWith(stats({
    status: 'completed', started_at: '2026-12-04T10:00:00Z', ended_at: '2026-12-04T10:14:52Z',
    sent: 95, failed: 4, skipped_no_consent: 1, cancelled: 0, queued: 0, retrying: 0, in_flight: 0,
  }))
  const s = w.get('[data-test="summary"]')
  expect(s.text()).toContain('95')
  expect(w.get('[data-test="duration"]').text()).toBe('00:14:52')
})

it('names a 429 wait and falls back to the raw code for an unknown one', () => {
  const w = mountWith(stats({ recent_errors: [
    { at: asOf, channel: 'sms', to: '+90 5** *** ** 12', code: 'http_429', status: 'pending', attempts: 0, next_attempt_at: '2026-12-04T10:00:13Z' },
    { at: asOf, channel: 'sms', to: '+90 5** *** ** 34', code: 'rate_limited_timeout', status: 'failed', attempts: 1, next_attempt_at: null },
    { at: asOf, channel: 'sms', to: '+90 5** *** ** 56', code: 'brand_new', status: 'failed', attempts: 1, next_attempt_at: null },
  ] }))
  const rows = w.findAll('[data-test="error-row"]')
  expect(rows[0]!.text()).toContain(t('dashboard.rateLimited', { sec: 3 }))
  expect(rows[0]!.text()).not.toContain('0.')
  expect(rows[1]!.text()).toContain(tr.dashboard.code.rate_limited_timeout)
  expect(rows[2]!.text()).toContain('brand_new')
  expect(rows[2]!.text()).not.toContain('dashboard.code')
})

it('counts the 429 pause down from the summary time, not the full Retry-After', () => {
  const ch = stats().channels[0]!
  const w = mountWith(stats({ channels: [{ ...ch, paused_until: '2026-12-04T10:00:15Z', last_retry_after_ms: 30000 }] }))
  expect(w.get('[data-test="band-sms"]').text()).toBe(t('dashboard.paused', { channel: tr.channels.sms, sec: 5 }))
})

it('says connecting before the first summary of a stream', () => {
  const w = mountWith(stats(), 'connecting')
  expect(w.get('[data-test="connection"]').text()).toBe(tr.dashboard.connection.connecting)
})

// --- A/B (D67) ---
it('shows the variant table only when by_variant has rows', () => {
  expect(mountWith(stats()).find('[data-test="variant-table"]').exists()).toBe(false)
  expect(mountWith(stats({ by_variant: [] })).find('[data-test="variant-table"]').exists()).toBe(false)
  const w = mountWith(stats({ by_variant: [
    { variant: 'A', sent: 41, failed: 2, queued: 7 },
    { variant: 'B', sent: 39, failed: 3, queued: 8 },
  ] }))
  const rows = w.findAll('[data-test="variant-row"]')
  expect(rows).toHaveLength(2)
  expect(rows[1]?.text()).toContain('39')
  expect(w.get('[data-test="variant-table"]').text()).toContain(tr.dashboard.variants.noWinner)
})

// D76: teslimi belirsiz satirlar ayri bir kartta gorunur.
it('shows deliveries with an unknown outcome in their own card', () => {
  const w = mountWith(stats({ unknown: 2 }))
  const card = w.get('[data-test="card-unknown"]')
  expect(card.text()).toContain(tr.dashboard.cards.unknown)
  expect(card.text()).toContain('2')
})

// Plan 17 final review: teslimi belirsiz satirlar bitis ozetinde ve son hatalarda
// kendi adiyla gorunur; "kalici hata" denmez (D76).
it('lists unknown deliveries in the end summary', () => {
  const w = mountWith(stats({ status: 'completed', ended_at: '2026-12-04T10:01:00Z', unknown: 3 }))
  expect(w.get('[data-test="summary"]').text()).toContain(`${tr.dashboard.summary.unknown}: 3`)
})

it('does not call an unknown delivery a permanent error', () => {
  const w = mountWith(stats({ recent_errors: [{ at: asOf, channel: 'sms', to: '+90***67', code: 'timeout', status: 'unknown', attempts: 3, next_attempt_at: null }] }))
  const row = w.get('[data-test="error-row"]').text()
  expect(row).toContain(t('dashboard.unknown', { code: t('dashboard.code.timeout'), attempt: 3 }))
  expect(row).not.toContain('kal\u0131c\u0131')
})

it('shows unknown deliveries per variant', () => {
  const w = mountWith(stats({ by_variant: [{ variant: 'A', sent: 5, failed: 1, queued: 0, unknown: 2 }] }))
  expect(w.get('[data-test="variant-table"]').text()).toContain(tr.dashboard.variants.unknown)
  expect(w.get('[data-test="variant-row"]').text()).toContain('2')
})
