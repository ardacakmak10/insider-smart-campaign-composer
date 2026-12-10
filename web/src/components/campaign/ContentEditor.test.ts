import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import tr from '../../i18n/tr.json'
import ContentEditor from './ContentEditor.vue'

function editor(sms: string) {
  return mount(ContentEditor, {
    props: {
      channels: ['sms'],
      languages: ['tr'],
      counts: null,
      values: { 'tr.sms_body': sms },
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
      languages: ['tr'],
      counts: null,
      values: { 'tr.email_subject': 'Konu {{city}}', 'tr.email_body': 'Govde' },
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
      languages: ['tr'],
      counts: null,
      values: { 'tr.sms_body': 'x' },
      max: { first_name: 18, city: 10 },
      readonly: false,
      errors: [{ field: 'tr.sms_body', code: 'too_long', message: 'cok uzun' }],
    },
  })
  expect(w.text()).toContain('cok uzun')
})

function twoLanguages(errors: { field: string; code: string; message: string }[] | null = null) {
  return mount(ContentEditor, {
    props: {
      channels: ['sms'],
      languages: ['tr', 'en'],
      counts: { sms: { eligible: 412, excluded_no_consent: 31, by_language: { tr: 379, en: 33 } } },
      values: { 'tr.sms_body': 'Merhaba', 'en.sms_body': 'Hello' },
      max: { first_name: 18, city: 10 },
      readonly: false,
      errors,
    },
  })
}

it('shows language tabs with counts when there are two languages', async () => {
  const w = twoLanguages()
  expect(w.get('[data-test="lang-tr"]').text()).toBe(`${tr.composer.content.languages.tr} \u00b7 379`)
  expect(w.get('[data-test="lang-en"]').text()).toBe(`${tr.composer.content.languages.en} \u00b7 33`)
  expect((w.get('[data-test="field-sms_body"]').element as HTMLTextAreaElement).value).toBe('Merhaba')
  await w.get('[data-test="lang-en"]').trigger('click')
  expect((w.get('[data-test="field-sms_body"]').element as HTMLTextAreaElement).value).toBe('Hello')
  await w.get('[data-test="field-sms_body"]').setValue('Hi')
  expect(w.emitted('update:field')?.[0]).toEqual(['en.sms_body', 'Hi'])
})

it('marks the tab of the language with an error', async () => {
  const w = twoLanguages([{ field: 'en.sms_body', code: 'too_long', message: 'too long' }])
  expect(w.get('[data-test="lang-en"]').attributes('data-error')).toBe('true')
  expect(w.get('[data-test="lang-tr"]').attributes('data-error')).toBeUndefined()
  expect(w.text()).not.toContain('too long')
  await w.get('[data-test="lang-en"]').trigger('click')
  expect(w.text()).toContain('too long')
})

it('shows no language tabs for a single language', () => {
  const w = editor('a')
  expect(w.find('[data-test="lang-tr"]').exists()).toBe(false)
})

// --- A/B (D67) ---
function abEditor(ab: boolean, errors: { field: string; code: string; message: string }[] | null = null) {
  return mount(ContentEditor, {
    props: {
      channels: ['sms'], languages: ['tr'], counts: null, ab,
      values: { 'tr.sms_body': 'A metni', 'tr.B.sms_body': 'B metni' },
      max: { first_name: 18, city: 10 }, readonly: false, errors,
    },
  })
}

it('shows variant tabs only when A/B is on', () => {
  expect(abEditor(false).find('[data-test="variant-B"]').exists()).toBe(false)
  expect(abEditor(true).get('[data-test="variant-B"]').text()).toBe(tr.composer.content.variant.replace('{v}', 'B'))
})

it('edits the B text under the B path', async () => {
  const w = abEditor(true)
  await w.get('[data-test="variant-B"]').trigger('click')
  const f = w.get('textarea[data-test="field-sms_body"]')
  expect((f.element as HTMLTextAreaElement).value).toBe('B metni')
  await f.setValue('Yeni B')
  expect(w.emitted('update:field')?.[0]).toEqual(['tr.B.sms_body', 'Yeni B'])
})

it('emits the toggle and marks the variant that has an error', async () => {
  const w = abEditor(true, [{ field: 'tr.B.sms_body', code: 'too_long', message: 'm' }])
  expect(w.get('[data-test="variant-B"]').attributes('data-error')).toBe('true')
  expect(w.get('[data-test="variant-A"]').attributes('data-error')).toBeUndefined()
  await w.get('input[data-test="ab-toggle"]').setValue(false)
  expect(w.emitted('update:ab')?.[0]).toEqual([false])
})

// SMS kodlamasi ve parca sayisi (D74): Turkce harf UCS-2, placeholder en kotu durumda UCS-2.
it('shows the SMS encoding and parts next to the counter', () => {
  expect(editor('Merhaba').get('[data-test="sms-parts"]').text()).toBe('GSM-7 \u00b7 1 SMS')
  expect(editor('\u015f\u015f\u015f').get('[data-test="sms-parts"]').text()).toBe('UCS-2 \u00b7 1 SMS')
  expect(editor('\u015f'.repeat(71)).get('[data-test="sms-parts"]').text()).toBe('UCS-2 \u00b7 2 SMS')
  expect(editor('Hi {{first_name}}').get('[data-test="sms-parts"]').text()).toBe('UCS-2 \u00b7 1 SMS')
})

it('shows no SMS parts on the email tab', () => {
  const w = mount(ContentEditor, {
    props: {
      channels: ['email'],
      languages: ['tr'],
      counts: null,
      values: { 'tr.email_subject': 'a', 'tr.email_body': 'b' },
      max: { first_name: 18, city: 10 },
      readonly: false,
      errors: null,
    },
  })
  expect(w.find('[data-test="sms-parts"]').exists()).toBe(false)
})
