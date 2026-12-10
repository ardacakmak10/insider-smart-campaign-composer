import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it } from 'vitest'
import { confirmState, resolveConfirm, useConfirm } from '../composables/useConfirm'
import ConfirmDialog from './ConfirmDialog.vue'

afterEach(() => {
  if (confirmState.request) resolveConfirm(false)
  document.body.innerHTML = ''
})

function open() {
  const w = mount(ConfirmDialog, { attachTo: document.body })
  const p = useConfirm().confirm({
    title: 'Ba\u015flat?',
    body: 'G\u00f6nderim ba\u015flayacak.',
    confirmLabel: 'Ba\u015flat',
    summary: [{ label: 'SMS', value: '387 ki\u015fi' }],
  })
  return { w, p }
}

it('shows the title, body, summary and resolves true on confirm', async () => {
  const { w, p } = open()
  await flushPromises()
  const d = w.get('[data-test="confirm-dialog"]')
  expect(d.attributes('role')).toBe('dialog')
  expect(d.text()).toContain('G\u00f6nderim ba\u015flayacak.')
  expect(w.get('[data-test="confirm-summary"]').text()).toContain('387 ki\u015fi')
  await w.get('[data-test="confirm-ok"]').trigger('click')
  await expect(p).resolves.toBe(true)
  await flushPromises()
  expect(w.find('[data-test="confirm-dialog"]').exists()).toBe(false)
})

// Review Focus 4: vazgec, Esc ve arka plan eylemi calistirmaz; odak vazgectedir.
it('focuses cancel and resolves false on cancel, Esc and backdrop', async () => {
  for (const how of ['cancel', 'esc', 'backdrop'] as const) {
    const { w, p } = open()
    await flushPromises()
    expect(document.activeElement?.getAttribute('data-test')).toBe('confirm-cancel')
    if (how === 'cancel') await w.get('[data-test="confirm-cancel"]').trigger('click')
    if (how === 'esc') await w.get('[data-test="confirm-dialog"]').trigger('keydown', { key: 'Escape' })
    if (how === 'backdrop') await w.get('[data-test="confirm-backdrop"]').trigger('click')
    await expect(p).resolves.toBe(false)
    w.unmount()
  }
})

// Plan 17: odak pencerede kalir (Tab doner) ve Esc odak nerede olursa olsun vazgecer.
it('traps Tab inside the dialog and handles Esc from the document', async () => {
  const { w, p } = open()
  await flushPromises()
  const ok = w.get('[data-test="confirm-ok"]').element as HTMLElement
  ok.focus()
  await w.get('[data-test="confirm-ok"]').trigger('keydown', { key: 'Tab' })
  expect(document.activeElement?.getAttribute('data-test')).toBe('confirm-cancel')
  await w.get('[data-test="confirm-cancel"]').trigger('keydown', { key: 'Tab', shiftKey: true })
  expect(document.activeElement?.getAttribute('data-test')).toBe('confirm-ok')
  ;(document.activeElement as HTMLElement).blur()
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  await expect(p).resolves.toBe(false)
})

// Plan 17 final review: odak pencere disina ciksa bile (metne tiklama) Tab pencereye doner.
it('brings Tab back into the dialog when focus is outside', async () => {
  const { w, p } = open()
  await flushPromises()
  ;(document.activeElement as HTMLElement).blur()
  expect(document.activeElement).toBe(document.body)
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab' }))
  expect(document.activeElement?.getAttribute('data-test')).toBe('confirm-cancel')
  await w.get('[data-test="confirm-cancel"]').trigger('click')
  await expect(p).resolves.toBe(false)
})
