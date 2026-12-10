import { afterEach, expect, it } from 'vitest'
import { confirmState, resolveConfirm, useConfirm } from './useConfirm'

afterEach(() => {
  if (confirmState.request) resolveConfirm(false)
})

it('opens a request and resolves with the answer', async () => {
  const { confirm } = useConfirm()
  const p = confirm({ title: 'T', body: 'B', confirmLabel: 'Tamam' })
  expect(confirmState.request?.body).toBe('B')
  resolveConfirm(true)
  await expect(p).resolves.toBe(true)
  expect(confirmState.request).toBeNull()
})

it('resolves false when cancelled', async () => {
  const p = useConfirm().confirm({ title: 'T', confirmLabel: 'Tamam' })
  resolveConfirm(false)
  await expect(p).resolves.toBe(false)
})

// Plan 16 Task 7: native confirm hicbir component'te kalmaz.
it('leaves no window.confirm in the components', () => {
  const sources = import.meta.glob('../**/*.vue', { query: '?raw', import: 'default', eager: true }) as Record<string, string>
  expect(Object.keys(sources).length).toBeGreaterThan(10)
  const offenders = Object.entries(sources).filter(([, src]) => src.includes('window.confirm')).map(([p]) => p)
  expect(offenders).toEqual([])
})
