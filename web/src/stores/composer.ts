// useComposerStore, acik olan tek kampanyanin durumunu tutar. Her degisiklik
// yuklenen surumle gonderilir (D6); sunucu cevabi yeni durumdur.
import { defineStore } from 'pinia'
import { reactive, ref } from 'vue'
import { ApiError, apiFetch } from '../api/client'
import { postSSE } from '../api/sse'
import { errorText } from '../i18n'
import type { CampaignEvent, CampaignView, Channel, Content } from './campaigns'

export type StreamState = 'idle' | 'streaming' | 'retrying' | 'done' | 'error'
export type GenerateStep = 'idle' | 'saving' | 'segment' | 'content' | 'sending'
export type GenerateResult = 'ready' | 'unmapped' | 'content_invalid' | 'stream_error' | 'aborted'

export interface EditFields {
  name?: string
  brief?: string
  channels?: Channel[]
  sms_body?: string
  email_subject?: string
  email_body?: string
}

type ContentField = 'sms_body' | 'email_subject' | 'email_body'
const contentFields: ContentField[] = ['sms_body', 'email_subject', 'email_body']
const isContentField = (k: string): k is ContentField => (contentFields as string[]).includes(k)

// contentRow kampanyanin tr icerik satirini doner (D66).
export function contentRow(c: CampaignView): Content | undefined {
  return c.contents?.find((r) => r.language === 'tr' && r.variant === 'A')
}

// fieldValue kayitli icerik alaninin degeridir; satir yoksa null.
export const fieldValue = (c: CampaignView, f: ContentField): string | null => contentRow(c)?.[f] ?? null

// missingContent secili kanallarin zorunlu metinlerinden biri bossa true doner.
export function missingContent(c: CampaignView): boolean {
  const required: ContentField[] = c.channels.flatMap((ch) =>
    ch === 'sms' ? ['sms_body' as const] : ['email_subject' as const, 'email_body' as const])
  return required.some((f) => !fieldValue(c, f))
}

// patchBody icerik alanlarini sunucunun bekledigi contents dizisine cevirir.
function patchBody(version: number, fields: EditFields): object {
  const out: Record<string, unknown> = { version }
  const content: Record<string, string> = {}
  for (const [k, v] of Object.entries(fields)) {
    if (isContentField(k)) content[k] = v as string
    else out[k] = v
  }
  if (Object.keys(content).length) out.contents = [{ language: 'tr', ...content }]
  return out
}

export const useComposerStore = defineStore('composer', () => {
  const campaign = ref<CampaignView | null>(null)
  const stream = ref<StreamState>('idle')
  const streamError = ref<string | null>(null)
  const step = ref<GenerateStep>('idle')
  // live: ekranda gosterilen icerik; akis sirasinda field olaylariyla dolar.
  const live = reactive<Record<ContentField, string | null>>({ sms_body: null, email_subject: null, email_body: null })

  function set(c: CampaignView): CampaignView {
    campaign.value = c
    for (const f of contentFields) live[f] = fieldValue(c, f)
    return c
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
        // Alan yolu dil onekli gelir: tr.sms_body.
        const field = typeof d.field === 'string' && d.field.startsWith('tr.') ? d.field.slice(3) : ''
        if (event === 'field' && isContentField(field)) {
          stream.value = 'streaming'
          live[field] = typeof d.text === 'string' ? d.text : ''
        } else if (event === 'retrying') {
          stream.value = 'retrying'
          for (const f of contentFields) live[f] = null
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
      v !== undefined && JSON.stringify(v) !== JSON.stringify((isContentField(k) ? fieldValue(c, k) : c[k as keyof CampaignView]) ?? ''))) as EditFields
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
    if (campaign.value) for (const f of contentFields) live[f] = fieldValue(campaign.value, f)
  }

  return {
    campaign, stream, streamError, live, step,
    load, patch, generate, send, generateSegment, acceptSuggestion, generateContent, confirmContent,
    submit, approve, reject, start, stop, pause, resume, events,
  }
})
