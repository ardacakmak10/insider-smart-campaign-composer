// useComposerStore, acik olan tek kampanyanin durumunu tutar. Her degisiklik
// yuklenen surumle gonderilir (D6); sunucu cevabi yeni durumdur.
import { defineStore } from 'pinia'
import type { SegmentRule } from '../segment/conditions'
import { reactive, ref } from 'vue'
import { ApiError, apiFetch } from '../api/client'
import { postSSE } from '../api/sse'
import { errorText } from '../i18n'
import type { CampaignEvent, CampaignView, Channel, Content, Language, Variant } from './campaigns'

export type StreamState = 'idle' | 'streaming' | 'retrying' | 'done' | 'error'
export type GenerateStep = 'idle' | 'saving' | 'segment' | 'content' | 'sending'
export type GenerateResult = 'ready' | 'unmapped' | 'content_invalid' | 'stream_error' | 'aborted'

type ContentField = 'sms_body' | 'email_subject' | 'email_body'
const contentFields: ContentField[] = ['sms_body', 'email_subject', 'email_body']
// ContentPath slot onekli alan yoludur: A icin tr.sms_body (D66), B icin tr.B.sms_body (D67).
export type ContentPath = `${Language}.${ContentField}` | `${Language}.B.${ContentField}`

export type EditFields = {
  name?: string
  brief?: string
  channels?: Channel[]
  ab_test?: boolean
} & Partial<Record<ContentPath, string>>

const allLanguages: Language[] = ['tr', 'en']

// slot bir dil x varyantin yol onekidir: tr ya da tr.B.
export const slot = (lang: Language, v: Variant): string => (v === 'B' ? `${lang}.B` : lang)

// parsePath alan yolunu dil, alan ve varyanta ayirir; icerik yolu degilse null.
export function parsePath(k: string): [Language, ContentField, Variant] | null {
  const parts = k.split('.')
  const [lang, f, variant]: [string, string, Variant] =
    parts.length === 3 && parts[1] === 'B' ? [parts[0]!, parts[2]!, 'B'] : parts.length === 2 ? [parts[0]!, parts[1]!, 'A'] : ['', '', 'A']
  if (!allLanguages.includes(lang as Language) || !contentFields.includes(f as ContentField)) return null
  return [lang as Language, f as ContentField, variant]
}

// languages kampanyanin icerik yazilacak dilleridir; kitle dil soylemiyorsa tr.
export const languages = (c: CampaignView): Language[] =>
  c.audience?.languages?.length ? c.audience.languages : ['tr']

// variants kampanyanin gonderilen varyantlaridir (D67).
export const variants = (c: CampaignView): Variant[] => (c.ab_test ? ['A', 'B'] : ['A'])

// contentRow kampanyanin bir dil x varyanttaki icerik satirini doner (D66, D67).
export function contentRow(c: CampaignView, lang: Language, v: Variant = 'A'): Content | undefined {
  return c.contents?.find((r) => r.language === lang && r.variant === v)
}

// fieldValue kayitli icerik alaninin degeridir; satir yoksa null.
export const fieldValue = (c: CampaignView, lang: Language, f: ContentField, v: Variant = 'A'): string | null =>
  contentRow(c, lang, v)?.[f] ?? null

// missingContent kitlenin bir dilinde (A/B'de her varyantta) secili kanallarin zorunlu metni bossa true doner.
// edits verilirse kaydedilmemis durum sayilir: ab_test anahtari ve yola gore metinler kayitliyi gecer.
export function missingContent(c: CampaignView, edits: Partial<Record<string, unknown>> = {}): boolean {
  const required: ContentField[] = c.channels.flatMap((ch) =>
    ch === 'sms' ? ['sms_body' as const] : ['email_subject' as const, 'email_body' as const])
  const eff = typeof edits.ab_test === 'boolean' ? { ...c, ab_test: edits.ab_test } : c
  const value = (lang: Language, f: ContentField, v: Variant) => {
    const e = edits[`${slot(lang, v)}.${f}`]
    return typeof e === 'string' ? e : fieldValue(c, lang, f, v)
  }
  return languages(c).some((lang) => variants(eff).some((v) => required.some((f) => !value(lang, f, v))))
}

// storedValue bir duzenleme anahtarinin kayitli degeridir.
function storedValue(c: CampaignView, k: string): unknown {
  const p = parsePath(k)
  return p ? fieldValue(c, p[0], p[1], p[2]) : c[k as keyof CampaignView]
}

// patchBody icerik yollarini sunucunun bekledigi, dil x varyant basina bir satirlik
// contents dizisine cevirir; B satiri variant tasir.
function patchBody(version: number, fields: EditFields): object {
  const out: Record<string, unknown> = { version }
  const rows = new Map<string, Record<string, string>>()
  for (const [k, v] of Object.entries(fields)) {
    const p = parsePath(k)
    if (!p) {
      out[k] = v
      continue
    }
    const key = slot(p[0], p[2])
    const row = rows.get(key) ?? (p[2] === 'B' ? { language: p[0], variant: 'B' } : { language: p[0] })
    row[p[1]] = v as string
    rows.set(key, row)
  }
  if (rows.size) out.contents = [...rows.values()]
  return out
}

export const useComposerStore = defineStore('composer', () => {
  const campaign = ref<CampaignView | null>(null)
  const stream = ref<StreamState>('idle')
  const streamError = ref<string | null>(null)
  const step = ref<GenerateStep>('idle')
  // live: ekranda gosterilen icerik, dil onekli yolla; akis sirasinda field olaylariyla dolar.
  const live = reactive<Partial<Record<ContentPath, string | null>>>({})

  function set(c: CampaignView): CampaignView {
    campaign.value = c
    fillLive(c)
    return c
  }

  // fillLive live'i kampanyanin kayitli icerigiyle yeniden kurar.
  function fillLive(c: CampaignView) {
    for (const k of Object.keys(live)) delete live[k as ContentPath]
    for (const lang of languages(c)) {
      for (const v of variants(c)) for (const f of contentFields) live[`${slot(lang, v)}.${f}` as ContentPath] = fieldValue(c, lang, f, v)
    }
  }

  function current(): CampaignView {
    if (!campaign.value) throw new Error('kampanya yuklenmedi')
    return campaign.value
  }

  // call cevabi yalnizca istek giderkenki kampanya hala yukluyse store'a yazar:
  // gec gelen cevap baska bir kampanyanin ekranini ezmesin.
  async function call(path: string, init: RequestInit = {}): Promise<CampaignView> {
    const id = current().id
    const res = await apiFetch<{ campaign: CampaignView }>(`/campaigns/${id}${path}`, init)
    return campaign.value?.id === id ? set(res.campaign) : res.campaign
  }

  const versioned = (path: string, extra: object = {}) =>
    call(path, { method: 'POST', body: JSON.stringify({ version: current().version, ...extra }) })

  async function load(id: number): Promise<CampaignView> {
    const res = await apiFetch<{ campaign: CampaignView }>(`/campaigns/${id}`)
    stream.value = 'idle'
    streamError.value = null
    return set(res.campaign)
  }

  const patch = (fields: EditFields) =>
    call('', { method: 'PATCH', body: JSON.stringify(patchBody(current().version, fields)) })
  const generateSegment = () => versioned('/segment')
  const acceptSuggestion = (index: number) => versioned(`/segment/suggestions/${index}/accept`)
  // Kural elle yazilir (D72); dogrulama sunucuda segment.Parse ile yapilir.
  const saveSegment = (segment: SegmentRule) =>
    call('/segment', { method: 'PUT', body: JSON.stringify({ version: current().version, segment }) })
  // Anlasilmayan ifade acikca kapatilir; kural kaydetmek onu silmez (D5).
  const dismissUnmapped = (index: number) => versioned(`/unmapped/${index}/dismiss`)
  const confirmContent = () => versioned('/content/confirm')
  const submit = () => versioned('/submit')
  // Karar onaylayicinin inceledigi surumle gider (D53).
  const approve = () => versioned('/approve')
  const reject = (reason: string) => versioned('/reject', { reason })
  // Baslat ve durdur surume bagli degildir (D55); govde gonderilmez.
  // start gonderimi hemen baslatir; scheduledAt (UTC ISO) verilirse zamanlar (D44).
  const start = (scheduledAt?: string) =>
    call('/start', scheduledAt ? { method: 'POST', body: JSON.stringify({ scheduled_at: scheduledAt }) } : { method: 'POST' })
  const stop = () => call('/stop', { method: 'POST' })
  // Duraklat ve devam et satirlara dokunmaz; ayni mesajlar kaldigi yerden gider (D65).
  const pause = () => call('/pause', { method: 'POST' })
  const resume = () => call('/resume', { method: 'POST' })

  async function events(): Promise<CampaignEvent[]> {
    const res = await apiFetch<{ events: CampaignEvent[] }>(`/campaigns/${current().id}/events`)
    return res.events
  }

  // generateContent icerigi akisla uretir. Hata firlatmaz: sonuc stream ve
  // streamError'dadir. done sonrasi kampanya sunucudan yeniden yuklenir.
  // Akis iptal edildiyse ya da arada baska bir kampanya yuklendiyse gelen
  // olaylar yok sayilir: ekrandaki kampanyaya baskasinin metni yazilmaz.
  async function generateContent(signal?: AbortSignal): Promise<void> {
    const c = current()
    const mine = () => campaign.value?.id === c.id
    const stillHere = () => mine() && !signal?.aborted
    stream.value = 'streaming'
    streamError.value = null
    let done = false
    try {
      await postSSE(`/campaigns/${c.id}/content`, { version: c.version }, (event, data) => {
        if (!stillHere()) return
        const d = (data ?? {}) as Record<string, unknown>
        // Alan yolu slot onekli gelir: tr.sms_body, tr.B.sms_body. Kitlede olmayan dil
        // ve kapali varyant yok sayilir.
        const path = typeof d.field === 'string' ? parsePath(d.field) : null
        if (event === 'field' && path && languages(c).includes(path[0]) && variants(c).includes(path[2])) {
          stream.value = 'streaming'
          live[`${slot(path[0], path[2])}.${path[1]}` as ContentPath] = typeof d.text === 'string' ? d.text : ''
        } else if (event === 'retrying') {
          stream.value = 'retrying'
          for (const k of Object.keys(live)) live[k as ContentPath] = null
        } else if (event === 'done') {
          done = true
        } else if (event === 'error') {
          fail(new ApiError(0, typeof d.code === 'string' ? d.code : 'unknown', ''))
        }
      }, signal)
    } catch (e) {
      if (stillHere()) {
        fail(e)
      } else if (mine()) {
        stream.value = 'idle'
        resetLive()
      }
      return
    }
    // done yoksa error olayi geldi ve fail() durumu yazdi.
    if (!done || !stillHere()) return
    try {
      await load(c.id)
      stream.value = 'done'
    } catch (e) {
      fail(e)
    }
  }

  // saveChanged yuklu kampanyadan farkli olan alanlari kaydeder.
  async function saveChanged(fields: EditFields): Promise<void> {
    const c = current()
    const changed = Object.fromEntries(Object.entries(fields).filter(([k, v]) =>
      v !== undefined && JSON.stringify(v) !== JSON.stringify(storedValue(c, k) ?? ''))) as EditFields
    if (Object.keys(changed).length === 0) return
    step.value = 'saving'
    await patch(changed)
  }

  // generate brief'ten ad, kitle ve icerigi uretir; onaya gondermez. Segment
  // varsa yeniden uretilmez, icerik her cagrida yeniden uretilir. unmapped'da
  // (D5) ve icerik hatasinda durur. API hatalari firlatilir.
  async function generate(fields: EditFields, signal?: AbortSignal): Promise<GenerateResult> {
    try {
      const id = current().id
      // Sayfadan cikildiysa ya da baska kampanya yuklendiyse siradaki adim yapilmaz.
      const gone = () => !!signal?.aborted || campaign.value?.id !== id
      await saveChanged(fields)
      if (gone()) return 'aborted'
      if (current().segment == null) {
        step.value = 'segment'
        await generateSegment()
        if (gone()) return 'aborted'
      }
      if (current().unmapped?.length) return 'unmapped'
      step.value = 'content'
      await generateContent(signal)
      if (gone()) return 'aborted'
      if (stream.value === 'error') return 'stream_error'
      if (current().content_errors?.length) return 'content_invalid'
      return 'ready'
    } finally {
      step.value = 'idle'
    }
  }

  // send kaydedilmemis duzenlemeyi kaydeder, kampanyayi onaya gonderir ve onaylar
  // (tek hesap, D64). Onay bekleyen kampanyada yalnizca onaylar: submit gecip
  // approve dustuyse tekrar basmak kaldigi yerden surer. Sayfadan cikildiysa ya da
  // baska kampanya yuklendiyse sonraki adima gecmez.
  async function send(fields: EditFields, signal?: AbortSignal): Promise<void> {
    try {
      const id = current().id
      const gone = () => !!signal?.aborted || campaign.value?.id !== id
      await saveChanged(fields)
      if (gone()) return
      step.value = 'sending'
      if (current().status !== 'pending_approval') {
        await submit()
        if (gone()) return
      }
      await approve()
    } finally {
      step.value = 'idle'
    }
  }

  function fail(e: unknown) {
    stream.value = 'error'
    streamError.value = errorText(e)
    // Kaydedilmeyen yarim icerik ekranda kalmaz.
    resetLive()
  }

  function resetLive() {
    if (campaign.value) fillLive(campaign.value)
  }

  return {
    campaign, stream, streamError, live, step,
    load, patch, generate, send, generateSegment, acceptSuggestion, saveSegment, dismissUnmapped, generateContent, confirmContent,
    submit, approve, reject, start, stop, pause, resume, events,
  }
})
