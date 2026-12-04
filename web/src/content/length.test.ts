import { expect, it } from 'vitest'
import { worstCaseLength } from './length'

const max = { first_name: 18, city: 10 }

it('counts each placeholder as its worst-case length', () => {
  expect(worstCaseLength('Merhaba {{first_name}}!', max)).toBe(8 + 18 + 1)
  expect(worstCaseLength('{{city}} {{city}}', max)).toBe(21)
})

it('counts runes, not UTF-16 units or bytes', () => {
  expect(worstCaseLength('\u015eu \u0130stanbul', max)).toBe(11)
  expect(worstCaseLength('\u{1F600}', max)).toBe(1)
})

it('counts unknown and unclosed placeholders as text', () => {
  expect(worstCaseLength('{{name}}', max)).toBe(8)
  expect(worstCaseLength('{{first_name', max)).toBe(12)
  expect(worstCaseLength('{{x{{first_name}}', max)).toBe(3 + 18)
})
