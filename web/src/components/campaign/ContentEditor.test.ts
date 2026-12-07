import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import tr from '../../i18n/tr.json'
import ContentEditor from './ContentEditor.vue'

function editor(sms: string) {
  return mount(ContentEditor, {
    props: {
      channels: ['sms'],
      values: { sms_body: sms, email_subject: null, email_body: null },
      max: { first_name: 18, city: 10 },
      readonly: false,
      errors: null,
    },
  })
}

it('counts the worst-case SMS length', () => {
  const w = editor('Merhaba {{first_name}}')
  expect(w.get('[data-test="counter-sms_body"]').text()).toBe('En k\u00f6t\u00fc durumda 26 / 160')
  expect(w.find('[data-test="over-sms_body"]').exists()).toBe(false)
})

it('warns above 160', () => {
  const w = editor('{{first_name}}'.repeat(9))
  expect(w.get('[data-test="counter-sms_body"]').text()).toContain('162 / 160')
  expect(w.get('[data-test="over-sms_body"]').text()).toBe(tr.composer.content.overLimit)
})

it('shows tabs only for the selected channels', () => {
  const w = editor('a')
  expect(w.find('[data-test="field-sms_body"]').exists()).toBe(true)
  expect(w.find('[data-test="field-email_subject"]').exists()).toBe(false)
})

it('emits commit when a field changes', async () => {
  const w = editor('Merhaba')
  await w.get('[data-test="field-sms_body"]').trigger('change')
  expect(w.emitted('commit')).toHaveLength(1)
})

it('shows an SMS preview with sample values', () => {
  const w = editor('Merhaba {{first_name}} {{foo}}')
  expect(w.get('[data-test="preview-sms"]').text()).toBe(`Merhaba ${tr.composer.preview.firstName} {{foo}}`)
})

it('shows an email preview with the subject and the body', () => {
  const w = mount(ContentEditor, {
    props: {
      channels: ['email'],
      values: { sms_body: null, email_subject: 'Konu {{city}}', email_body: 'Govde' },
      max: { first_name: 18, city: 10 },
      readonly: false,
      errors: null,
    },
  })
  const p = w.get('[data-test="preview-email"]')
  expect(p.text()).toContain(`Konu ${tr.composer.preview.city}`)
  expect(p.text()).toContain('Govde')
})

it('uses readable colors for an empty SMS preview', () => {
  const cls = editor('').get('[data-test="preview-sms"]').classes()
  expect(cls).toContain('text-slate-600')
  expect(cls).not.toContain('text-white')
})

it('shows the server error of a language-prefixed field path', () => {
  const w = mount(ContentEditor, {
    props: {
      channels: ['sms'],
      values: { sms_body: 'x', email_subject: null, email_body: null },
      max: { first_name: 18, city: 10 },
      readonly: false,
      errors: [{ field: 'tr.sms_body', code: 'too_long', message: 'cok uzun' }],
    },
  })
  expect(w.text()).toContain('cok uzun')
})
