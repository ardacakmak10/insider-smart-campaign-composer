import type { SegmentCatalog } from '../stores/config'

// Testlerde kullanilan katalog; Go'daki segment.Catalog() ciktisinin kisaltilmis hali.
export const catalog: SegmentCatalog = {
  fields: [
    { name: 'city', ops: ['eq', 'neq', 'in', 'not_in'], kind: 'string', values: ['Ankara', 'Izmir'], min: 0, max: 0 },
    { name: 'language', ops: ['eq'], kind: 'string', values: ['tr', 'en'], min: 0, max: 0 },
    { name: 'age', ops: ['gte', 'lte', 'between'], kind: 'int', values: [], min: 13, max: 120 },
    { name: 'membership_days', ops: ['gte', 'lte', 'between'], kind: 'int', values: [], min: 1, max: 3650 },
  ],
  events: ['product_view', 'cart_add', 'purchase'],
  modes: ['did', 'did_not'],
  within_days: [1, 365],
  min_count: [1, 1000],
  max_conditions: 10,
  max_in_values: 10,
}
