import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { autoConfirm } from '../../testing/confirm'
import tr from '../../i18n/tr.json'
import type { User } from '../../stores/auth'
import SendPanel from './SendPanel.vue'

// Varsayilan: onay penceresi evet der; vazgecen testler kendi cevabini verir.
beforeEach(() => {
  autoConfirm(vi.fn((_m?: string) => true))
})

const mehmet: User = { id: 2, email: 'mehmet@demo', name: 'Mehmet', roles: ['approver'] }
const ayse: User = { id: 1, email: 'ayse@demo', name: 'Ayse', roles: ['editor'] }
const campaign = { id: 5, created_by: 1, status: 'approved', scheduled_at: null } as never

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-12-04T12:00:00'))
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const panel = (user: User = mehmet, c: object = campaign) =>
  mount(SendPanel, { props: { user, campaign: { ...(campaign as object), ...c } as never, busy: false, endedAt: null } })

it('offers start now and schedule to an approver', () => {
  const w = panel()
  expect(w.get('[data-test="start"]').text()).toBe(tr.send.startNow)
  expect(w.get('[data-test="schedule"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="schedule-reason"]').text()).toBe(tr.schedule.empty)
})

it('offers start to the owner who is also an approver', () => {
  const w = panel({ ...ayse, roles: ['editor', 'approver'] })
  expect(w.get('[data-test="start"]').attributes('disabled')).toBeUndefined()
  expect(w.find('[data-test="start-reason"]').exists()).toBe(false)
})

it('says why a past time cannot be scheduled', async () => {
  const w = panel()
  await w.get('[data-test="schedule-at"]').setValue('2026-12-04T11:00')
  expect(w.get('[data-test="schedule"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="schedule-reason"]').text()).toBe(tr.schedule.past)
  await w.get('[data-test="schedule-at"]').setValue('2027-01-10T11:00')
  expect(w.get('[data-test="schedule-reason"]').text()).toBe(tr.schedule.tooFar)
})

// Review Focus 4.
it('sends the local time as UTC after confirming', async () => {
  autoConfirm(vi.fn((_m?: string) => true))
  const w = panel()
  await w.get('[data-test="schedule-at"]').setValue('2026-12-05T10:00')
  expect(w.find('[data-test="schedule-reason"]').exists()).toBe(false)
  await w.get('[data-test="schedule"]').trigger('click')
  expect(w.emitted('start')?.[0]).toEqual([new Date('2026-12-05T10:00').toISOString()])
})

it('shows the scheduled time and lets the owner cancel it', () => {
  const w = panel(ayse, { status: 'scheduled', scheduled_at: '2026-12-05T07:00:00Z' })
  expect(w.get('[data-test="send-state"]').text()).toContain(tr.send.scheduled.split('{')[0]!.trim())
  expect(w.get('[data-test="stop"]').text()).toBe(tr.send.cancelSchedule)
  expect(w.find('[data-test="pause"]').exists()).toBe(false)
  expect(w.find('[data-test="start"]').exists()).toBe(false)
})

it('asks to cancel the schedule without warning about sent messages', async () => {
  const confirm = vi.fn((_m?: string) => true)
  autoConfirm(confirm)
  const w = panel(ayse, { status: 'scheduled', scheduled_at: '2026-12-05T07:00:00Z' })
  await w.get('[data-test="stop"]').trigger('click')
  expect(confirm).toHaveBeenCalledWith(tr.send.cancelScheduleConfirm)
  expect(w.emitted('stop')).toHaveLength(1)
})

// D65
it('offers only pause while sending', () => {
  const w = panel(ayse, { status: 'sending' })
  expect(w.get('[data-test="pause"]').text()).toBe(tr.send.pause)
  expect(w.find('[data-test="stop"]').exists()).toBe(false)
  expect(w.find('[data-test="resume"]').exists()).toBe(false)
  expect(w.find('[data-test="cancel"]').exists()).toBe(false)
})

it('asks before pausing', async () => {
  const confirm = vi.fn((_m?: string) => true)
  autoConfirm(confirm)
  const w = panel(ayse, { status: 'sending' })
  await w.get('[data-test="pause"]').trigger('click')
  expect(confirm).toHaveBeenCalledWith(tr.send.pauseConfirm)
  expect(w.emitted('pause')).toHaveLength(1)
})

it('offers resume and cancel when paused', async () => {
  const w = panel(ayse, { status: 'paused' })
  expect(w.get('[data-test="send-state"]').text()).toBe(tr.send.paused)
  expect(w.get('[data-test="resume"]').text()).toBe(tr.send.resume)
  expect(w.get('[data-test="cancel"]').text()).toBe(tr.send.cancel)
  expect(w.find('[data-test="pause"]').exists()).toBe(false)
  await w.get('[data-test="resume"]').trigger('click')
  expect(w.emitted('resume')).toHaveLength(1)
})

it('asks before cancelling and emits stop', async () => {
  const confirm = vi.fn((_m?: string) => false)
  autoConfirm(confirm)
  const w = panel(ayse, { status: 'paused' })
  await w.get('[data-test="cancel"]').trigger('click')
  expect(confirm).toHaveBeenCalledWith(tr.send.cancelConfirm)
  expect(w.emitted('stop')).toBeUndefined()
  confirm.mockReturnValue(true)
  await w.get('[data-test="cancel"]').trigger('click')
  expect(w.emitted('stop')).toHaveLength(1)
})

it('shows no pause, resume or cancel to an editor who is not the owner', () => {
  const editor: User = { ...ayse, id: 9 }
  expect(panel(editor, { status: 'sending' }).find('[data-test="pause"]').exists()).toBe(false)
  const p = panel(editor, { status: 'paused' })
  expect(p.find('[data-test="resume"]').exists()).toBe(false)
  expect(p.find('[data-test="cancel"]').exists()).toBe(false)
})

it('blocks a chosen time once it passes while the panel stays open', async () => {
  const w = panel()
  await w.get('[data-test="schedule-at"]').setValue('2026-12-04T12:01')
  expect(w.get('[data-test="schedule"]').attributes('disabled')).toBeUndefined()
  await vi.advanceTimersByTimeAsync(2 * 60_000)
  expect(w.get('[data-test="schedule"]').attributes('disabled')).toBeDefined()
  expect(w.get('[data-test="schedule-reason"]').text()).toBe(tr.schedule.past)
})

// Plan 17: pencerenin govdesi basligi tekrarlamaz.
it('asks to start with a body that does not repeat the title', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => true))
  const w = panel()
  await w.get('[data-test="start"]').trigger('click')
  expect(confirm).toHaveBeenCalledWith(tr.summary.startBody)
  expect(tr.summary.startBody).not.toContain(tr.summary.startTitle)
  expect(w.emitted('start')).toHaveLength(1)
})
