import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import AudienceBox from './AudienceBox.vue'
import tr from '../../i18n/tr.json'

const lang = tr.composer.audience.languages

it('shows the language breakdown when the audience has two languages', () => {
  const w = mount(AudienceBox, {
    props: { channels: ['sms'], counts: { sms: { eligible: 412, excluded_no_consent: 31, by_language: { tr: 379, en: 33 } } } },
  })
  expect(w.get('[data-test="by-language-sms"]').text()).toBe(`${lang.tr} 379 \u00b7 ${lang.en} 33`)
})

it('shows no breakdown for a single language', () => {
  const w = mount(AudienceBox, {
    props: { channels: ['sms'], counts: { sms: { eligible: 12, excluded_no_consent: 1, by_language: { tr: 12 } } } },
  })
  expect(w.find('[data-test="by-language-sms"]').exists()).toBe(false)
})
