import { describe, expect, it } from 'vitest'
import cases from './sms_cases.json'
import { smsParts } from './sms'

// Ayni vektorleri internal/content/sms_test.go da okur (D74).
describe('smsParts', () => {
  for (const c of cases) {
    it(c.name, () => {
      expect(smsParts(c.text, { first_name: c.first_name, city: c.city })).toEqual({
        encoding: c.encoding,
        units: c.units,
        parts: c.parts,
      })
    })
  }
})
