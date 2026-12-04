import { expect, it } from 'vitest'
import { previewText } from './preview'

const sample = { first_name: 'Ay\u015fe', city: '\u0130stanbul' }

it('fills the two known placeholders', () => {
  expect(previewText('Merhaba {{first_name}}, {{city}} seni bekliyor', sample)).toBe('Merhaba Ay\u015fe, \u0130stanbul seni bekliyor')
})

it('keeps unknown placeholders as they are', () => {
  expect(previewText('{{foo}} {{first_name}}', sample)).toBe('{{foo}} Ay\u015fe')
})

it('keeps placeholders with spaces, the server does not accept them', () => {
  expect(previewText('{{ first_name }}', sample)).toBe('{{ first_name }}')
})
