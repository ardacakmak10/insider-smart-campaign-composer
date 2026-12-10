import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import { catalog } from '../../segment/catalog.fixture'
import type { SegmentRule } from '../../segment/conditions'
import SegmentEditor from './SegmentEditor.vue'

const rule: SegmentRule = {
  conditions: [
    { kind: 'attribute', field: 'city', op: 'eq', value: 'Ankara' },
    { kind: 'event', event: 'cart_add', mode: 'did', within_days: 30, min_count: 1 },
  ],
}

function editor(props: Partial<{ rule: SegmentRule | null; readonly: boolean; errors: Record<string, string> | null }> = {}) {
  return mount(SegmentEditor, { props: { rule, catalog, readonly: false, busy: false, errors: null, ...props } })
}

it('shows one chip per condition', () => {
  const w = editor()
  expect(w.findAll('[data-test^="chip-"]').filter((c) => /^chip-\d+$/.test(c.attributes('data-test') ?? ''))).toHaveLength(2)
})

it('edits the days of an event chip and saves the whole rule', async () => {
  const w = editor()
  await w.get('[data-test="chip-1"]').trigger('click')
  expect(w.find('[data-test="chip-form"]').exists()).toBe(true)
  await w.get('[data-test="form-days"]').setValue('7')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  const saved = w.emitted('save')?.[0]?.[0] as SegmentRule
  expect(saved.conditions[1]).toEqual({ kind: 'event', event: 'cart_add', mode: 'did', within_days: 7, min_count: 1 })
  expect(saved.conditions[0]).toEqual(rule.conditions[0])
})

it('adds a condition from the form', async () => {
  const w = editor()
  await w.get('[data-test="add-condition"]').trigger('click')
  expect(w.find('[data-test="chip-form"]').exists()).toBe(true)
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  const saved = w.emitted('save')?.[0]?.[0] as SegmentRule
  expect(saved.conditions).toHaveLength(3)
  expect(saved.conditions[2]).toEqual({ kind: 'attribute', field: 'city', op: 'eq', value: 'Ankara' })
})

it('removes a condition but never the last one', async () => {
  const w = editor()
  await w.get('[data-test="remove-0"]').trigger('click')
  expect(w.find('[data-test="remove-0"]').exists()).toBe(false)
  await w.get('[data-test="save-segment"]').trigger('click')
  expect((w.emitted('save')?.[0]?.[0] as SegmentRule).conditions).toEqual([rule.conditions[1]])
})

it('builds a rule from scratch when there is none', async () => {
  const w = editor({ rule: null })
  expect(w.find('[data-test="segment-empty"]').exists()).toBe(true)
  expect(w.find('[data-test="save-segment"]').exists()).toBe(false)
  await w.get('[data-test="add-condition"]').trigger('click')
  await w.get('[data-test="form-kind"]').setValue('event')
  await w.get('[data-test="form-days"]').setValue('14')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  expect((w.emitted('save')?.[0]?.[0] as SegmentRule).conditions).toEqual([
    { kind: 'event', event: 'product_view', mode: 'did', within_days: 14, min_count: 1 },
  ])
})

it('drops min_count when the mode is did_not', async () => {
  const w = editor()
  await w.get('[data-test="chip-1"]').trigger('click')
  await w.get('[data-test="form-mode"]').setValue('did_not')
  expect(w.find('[data-test="form-count"]').exists()).toBe(false)
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  expect((w.emitted('save')?.[0]?.[0] as SegmentRule).conditions[1]).toEqual({
    kind: 'event', event: 'cart_add', mode: 'did_not', within_days: 30,
  })
})

it('shows the server error next to its chip', () => {
  const w = editor({ errors: { 'conditions[1].within_days': 'out of range' } })
  expect(w.get('[data-test="chip-error-1"]').text()).toContain('out of range')
  expect(w.find('[data-test="chip-error-0"]').exists()).toBe(false)
})

it('is read-only when readonly', () => {
  const w = editor({ readonly: true })
  expect(w.find('[data-test="add-condition"]').exists()).toBe(false)
  expect(w.find('[data-test="save-segment"]').exists()).toBe(false)
  expect(w.find('[data-test="remove-1"]').exists()).toBe(false)
})

// Final review Important 1: baska bir alanin autosave'i kampanyayi yenileyince
// (ayni kural, yeni nesne) kaydedilmemis chip duzenlemeleri kaybolmaz.
it('keeps unsaved chip edits when the same rule arrives as a new object', async () => {
  const w = editor()
  await w.get('[data-test="chip-1"]').trigger('click')
  await w.get('[data-test="form-days"]').setValue('7')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.setProps({ rule: JSON.parse(JSON.stringify(rule)) })
  expect(w.find('[data-test="segment-dirty"]').exists()).toBe(true)
  await w.get('[data-test="save-segment"]').trigger('click')
  expect((w.emitted('save')?.[0]?.[0] as SegmentRule).conditions[1]).toMatchObject({ within_days: 7 })
})

it('resets the draft when the saved rule really changes', async () => {
  const w = editor()
  await w.get('[data-test="remove-0"]').trigger('click')
  const changed: SegmentRule = { conditions: [{ kind: 'attribute', field: 'age', op: 'gte', value: 30 }] }
  await w.setProps({ rule: changed })
  expect(w.findAll('[data-test="chip-0"]')).toHaveLength(1)
  expect(w.find('[data-test="segment-dirty"]').exists()).toBe(false)
})

// Plan 17: katalog sinirlari yerelde uygulanir; sunucuya 422 icin gidilmez.
it('stops adding conditions at max_conditions', () => {
  const many: SegmentRule = { conditions: Array.from({ length: 10 }, () => ({ kind: 'attribute' as const, field: 'age', op: 'gte', value: 20 })) }
  const w = editor({ rule: many })
  expect(w.get('[data-test="add-condition"]').attributes('disabled')).toBeDefined()
})

it('blocks applying an empty number or too many values', async () => {
  const w = editor({ rule: { conditions: [{ kind: 'attribute', field: 'age', op: 'gte', value: 30 }] } })
  await w.get('[data-test="chip-0"]').trigger('click')
  await w.get('[data-test="form-number"]').setValue('')
  expect(w.get('[data-test="apply-condition"]').attributes('disabled')).toBeDefined()
  expect(w.find('[data-test="form-error"]').exists()).toBe(true)
  await w.get('[data-test="form-number"]').setValue('200')
  expect(w.get('[data-test="apply-condition"]').attributes('disabled')).toBeDefined()
  await w.get('[data-test="form-number"]').setValue('40')
  expect(w.get('[data-test="apply-condition"]').attributes('disabled')).toBeUndefined()
})

// Plan 17: operator degisince secilen deger korunur.
it('keeps the chosen value when switching between eq and in', async () => {
  const w = editor()
  await w.get('[data-test="chip-0"]').trigger('click')
  await w.get('[data-test="form-value"]').setValue('Izmir')
  await w.get('[data-test="form-op"]').setValue('in')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  expect((w.emitted('save')?.[0]?.[0] as SegmentRule).conditions[0]).toEqual({ kind: 'attribute', field: 'city', op: 'in', value: ['Izmir'] })
})

// Plan 17: taslak degisince eski sunucu hatalari temizlenir (yanlis chip'e kaymasin).
it('emits change when the draft changes', async () => {
  const w = editor()
  await w.get('[data-test="remove-0"]').trigger('click')
  expect(w.emitted('change')).toHaveLength(1)
})
