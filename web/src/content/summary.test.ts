import { expect, it } from 'vitest'
import { t } from '../i18n'
import type { CampaignView } from '../stores/campaigns'
import { approveSummary, startSummary } from './summary'

const sh = '\u015f'
const c = {
  channels: ['sms', 'email'],
  ab_test: true,
  audience: {
    as_of: '',
    channels: {
      sms: { eligible: 10, excluded_no_consent: 2, by_language: { tr: 6, en: 4 } },
      email: { eligible: 8, excluded_no_consent: 1, by_language: { tr: 8 } },
    },
    languages: ['tr', 'en'],
  },
  contents: [
    { language: 'tr', variant: 'A', sms_body: sh.repeat(80), email_subject: 'Konu {{first_name}}', email_body: 'b' },
    { language: 'tr', variant: 'B', sms_body: 'kisa', email_subject: 'K', email_body: 'b' },
    { language: 'en', variant: 'A', sms_body: 'Hi', email_subject: 'S', email_body: 'b' },
    { language: 'en', variant: 'B', sms_body: 'Hey', email_subject: 'S', email_body: 'b' },
  ],
  placeholder_max: { first_name: 20, city: 10 },
  scheduled_at: null,
} as unknown as CampaignView

const value = (rows: { label: string; value: string }[], label: string) => rows.find((r) => r.label === label)?.value

it('summarizes recipients, SMS parts and the max total like the approval event', () => {
  const rows = approveSummary(c)
  expect(value(rows, t('summary.recipients', { channel: t('channels.sms'), language: t('rule.language.tr') }))).toBe(t('summary.people', { n: 6 }))
  expect(value(rows, t('summary.recipients', { channel: t('channels.email'), language: t('rule.language.tr') }))).toBe(t('summary.people', { n: 8 }))
  expect(value(rows, t('summary.excluded'))).toContain('2')
  // tr: A 80 Turkce karakter -> 2 parca (B 1); en: 1 parca. Toplam = 6x2 + 4x1 = 16.
  expect(value(rows, t('summary.smsEncoding'))).toBe(t('summary.smsEncodingValue', { encoding: 'UCS-2', parts: 2 }))
  expect(value(rows, t('summary.smsTotal'))).toBe(t('summary.smsTotalValue', { n: 16 }))
  // En kotu konu: "Konu " (5) + first_name 20 = 25.
  expect(value(rows, t('summary.subject'))).toBe(t('summary.subjectValue', { n: 25 }))
  expect(value(rows, t('summary.ab'))).toBe(t('summary.abValue'))
})

it('leaves SMS rows out of an email-only campaign', () => {
  const rows = approveSummary({ ...c, channels: ['email'], ab_test: false } as CampaignView)
  expect(value(rows, t('summary.smsTotal'))).toBeUndefined()
  expect(value(rows, t('summary.ab'))).toBeUndefined()
})

it('summarizes the start with recipients, total messages and the time', () => {
  expect(value(startSummary(c), t('summary.messages'))).toBe(t('summary.messagesValue', { n: 18 }))
  expect(value(startSummary(c), t('summary.when'))).toBe(t('summary.now'))
  const at = '2026-12-12T07:30:00Z'
  const expected = new Date(at).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })
  expect(value(startSummary(c, at), t('summary.when'))).toBe(expected)
})
