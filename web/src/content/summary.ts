import type { SummaryRow } from '../composables/useConfirm'
import { t } from '../i18n'
import type { Campaign, CampaignView, Channel, Content } from '../stores/campaigns'
import { parsePath } from '../stores/composer'
import { worstCaseLength } from './length'
import { smsParts } from './sms'

// Onay ve baslatma penceresinin ozet satirlari (D73). Toplam SMS sunucunun onay
// olayina yazdigi formulle ayni: sum(dildeki SMS alicisi x o dilin varyantlari
// arasinda en yuksek parca sayisi), bir ust sinirdir (D74).

const channelName = (ch: Channel) => t(`channels.${ch}`)
const languageName = (l: string) => t(`rule.language.${l}`)

function variants(c: Campaign): string[] {
  return c.ab_test ? ['A', 'B'] : ['A']
}

function smsTotal(c: CampaignView): { parts: number; total: number; encoding: string } {
  const required = c.audience?.languages?.length ? c.audience.languages : ['tr']
  let worst = 0
  let encoding = 'GSM-7'
  const partsOf = (lang: string) => {
    let n = 0
    for (const v of variants(c)) {
      const row = c.contents?.find((r) => r.language === lang && r.variant === v)
      if (row?.sms_body) {
        const info = smsParts(row.sms_body, c.placeholder_max)
        n = Math.max(n, info.parts)
        if (info.encoding === 'ucs2') encoding = 'UCS-2'
      }
    }
    return n
  }
  const partsFor = (lang: string) => {
    const p = partsOf(lang)
    return p === 0 && required[0] ? partsOf(required[0]) : p
  }
  for (const lang of required) worst = Math.max(worst, partsFor(lang))
  const byLanguage = Object.entries(c.audience?.channels.sms?.by_language ?? {})
  let total = 0
  for (const [lang, n] of byLanguage) {
    const p = partsFor(lang)
    worst = Math.max(worst, p)
    total += (n ?? 0) * p
  }
  // Dil kirilimi olmayan (D66 oncesi) kitlede toplam, uygun alici x en kotu parca.
  if (byLanguage.length === 0) total = (c.audience?.channels.sms?.eligible ?? 0) * worst
  return { parts: worst, total, encoding }
}

// withEdits kampanyanin icerigini ekranda gorunen degerlerle (kayitli metin +
// kaydedilmemis duzenlemeler; Onayla ikisini birlikte gonderir) yeniden kurar.
// Ozet boylece sunucunun onaylayacagi icerikten hesaplanir (final review, Important 2).
export function withEdits(c: CampaignView, values: Partial<Record<string, string | null>>, abTest: boolean): CampaignView {
  const rows = new Map<string, Content>()
  for (const r of c.contents ?? []) rows.set(`${r.language}.${r.variant}`, { ...r })
  for (const [path, v] of Object.entries(values)) {
    const p = parsePath(path)
    if (!p) continue
    const [language, field, variant] = p
    const key = `${language}.${variant}`
    const row = rows.get(key) ?? { language, variant, sms_body: null, email_subject: null, email_body: null }
    row[field] = v ?? null
    rows.set(key, row)
  }
  return { ...c, ab_test: abTest, contents: [...rows.values()] }
}

// approveSummary "Onayla" penceresinin satirlaridir.
export function approveSummary(c: CampaignView): SummaryRow[] {
  const rows: SummaryRow[] = []
  for (const ch of c.channels) {
    for (const [lang, n] of Object.entries(c.audience?.channels[ch]?.by_language ?? {})) {
      rows.push({ label: t('summary.recipients', { channel: channelName(ch), language: languageName(lang) }), value: t('summary.people', { n: n ?? 0 }) })
    }
  }
  const excluded = c.channels
    .map((ch) => t('summary.excludedValue', { channel: channelName(ch), n: c.audience?.channels[ch]?.excluded_no_consent ?? 0 }))
    .join(' \u00b7 ')
  rows.push({ label: t('summary.excluded'), value: excluded })
  if (c.channels.includes('sms')) {
    const s = smsTotal(c)
    rows.push({ label: t('summary.smsEncoding'), value: t('summary.smsEncodingValue', { encoding: s.encoding, parts: s.parts }) })
    rows.push({ label: t('summary.smsTotal'), value: t('summary.smsTotalValue', { n: s.total }) })
  }
  if (c.channels.includes('email')) {
    const longest = Math.max(0, ...(c.contents ?? []).map((r) => worstCaseLength(r.email_subject ?? '', c.placeholder_max)))
    rows.push({ label: t('summary.subject'), value: t('summary.subjectValue', { n: longest }) })
  }
  if (c.ab_test) rows.push({ label: t('summary.ab'), value: t('summary.abValue') })
  return rows
}

// startSummary "Simdi baslat / Zamanla" penceresinin satirlaridir.
export function startSummary(c: Campaign, scheduledAt?: string): SummaryRow[] {
  const channels = c.channels ?? []
  const rows: SummaryRow[] = channels.map((ch: Channel) => ({
    label: channelName(ch),
    value: t('summary.people', { n: c.audience?.channels[ch]?.eligible ?? 0 }),
  }))
  const total = channels.reduce((sum, ch) => sum + (c.audience?.channels[ch]?.eligible ?? 0), 0)
  rows.push({ label: t('summary.messages'), value: t('summary.messagesValue', { n: total }) })
  const when = scheduledAt
    ? new Date(scheduledAt).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })
    : t('summary.now')
  rows.push({ label: t('summary.when'), value: when })
  return rows
}

