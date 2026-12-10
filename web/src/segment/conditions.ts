import { t } from '../i18n'

// Segment kuralinin istemci tarafindaki sekli (D72). Go'daki segment.Condition /
// segment.Item ile ayni JSON; kural yine yalnizca sunucudaki segment.Parse'tan
// gecerek yazilir.

export interface AttributeCondition {
  kind: 'attribute'
  field: string
  op: string
  value: unknown
}

export interface EventCondition {
  kind: 'event'
  event: string
  mode: string
  within_days: number
  min_count?: number | null
}

export type Condition = AttributeCondition | EventCondition

export interface AnyOf {
  any_of: Condition[]
}

export type RuleItem = Condition | AnyOf

export interface SegmentRule {
  conditions: RuleItem[]
}

export const isGroup = (it: RuleItem): it is AnyOf => 'any_of' in it

// valueLabel bir degeri gosterir; dil kodlari tr.json'dan adlandirilir.
function valueLabel(field: string, v: unknown): string {
  if (field === 'language' && typeof v === 'string') return t(`rule.language.${v}`)
  return String(v)
}

// conditionLabel bir kosulun chip metnidir.
export function conditionLabel(c: Condition): string {
  if (c.kind === 'event') {
    const event = t(`rule.event.${c.event}`)
    return c.mode === 'did_not'
      ? t('rule.eventChip.did_not', { days: c.within_days, event })
      : t('rule.eventChip.did', { days: c.within_days, count: c.min_count ?? 1, event })
  }
  const field = t(`rule.field.${c.field}`)
  if (c.op === 'between' && Array.isArray(c.value)) {
    return t('rule.between', { field, from: String(c.value[0]), to: String(c.value[1]) })
  }
  const value = Array.isArray(c.value) ? c.value.map((v) => valueLabel(c.field, v)).join(', ') : valueLabel(c.field, c.value)
  return `${field} ${t(`rule.op.${c.op}`)} ${value}`
}
