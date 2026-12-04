import { expect, it } from 'vitest'
import { previewText } from './preview'

const sample = { first_name: 'Ayşe', city: 'İstanbul' }

it('fills the two known placeholders', () => {
  expect(previewText('Merhaba {{first_name}}, {{city}} seni bekliyor', sample)).toBe('Merhaba Ayşe, İstanbul seni bekliyor')
})

it('keeps unknown placeholders as they are', () => {
  expect(previewText('{{foo}} {{first_name}}', sample)).toBe('{{foo}} Ayşe')
})

it('accepts spaces inside braces', () => {
  expect(previewText('{{ first_name }} / {{city }}', sample)).toBe('Ayşe / İstanbul')
})
