import { expect, it } from 'vitest'
import { t } from '../i18n'
import { conditionLabel } from './conditions'

it('labels attribute conditions from tr.json', () => {
  expect(conditionLabel({ kind: 'attribute', field: 'city', op: 'eq', value: 'Ankara' })).toBe(
    `${t('rule.field.city')} ${t('rule.op.eq')} Ankara`,
  )
  expect(conditionLabel({ kind: 'attribute', field: 'city', op: 'in', value: ['Ankara', 'Izmir'] })).toBe(
    `${t('rule.field.city')} ${t('rule.op.in')} Ankara, Izmir`,
  )
  expect(conditionLabel({ kind: 'attribute', field: 'age', op: 'between', value: [18, 25] })).toBe(
    t('rule.between', { field: t('rule.field.age'), from: 18, to: 25 }),
  )
  expect(conditionLabel({ kind: 'attribute', field: 'language', op: 'eq', value: 'en' })).toBe(
    `${t('rule.field.language')} ${t('rule.op.eq')} ${t('rule.language.en')}`,
  )
})

it('labels event conditions with days and count', () => {
  expect(conditionLabel({ kind: 'event', event: 'purchase', mode: 'did', within_days: 30, min_count: 3 })).toBe(
    t('rule.eventChip.did', { days: 30, count: 3, event: t('rule.event.purchase') }),
  )
  expect(conditionLabel({ kind: 'event', event: 'cart_add', mode: 'did_not', within_days: 7 })).toBe(
    t('rule.eventChip.did_not', { days: 7, event: t('rule.event.cart_add') }),
  )
})
