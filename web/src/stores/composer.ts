// useComposerStore, acik olan tek kampanyanin durumunu tutar. Her degisiklik
// yuklenen surumle gonderilir (D6); sunucu cevabi yeni durumdur.
import { defineStore } from 'pinia'
import { reactive, ref } from 'vue'
import { ApiError, apiFetch } from '../api/client'
import { postSSE } from '../api/sse'
import { errorText } from '../i18n'
import type { CampaignEvent, CampaignView, Channel } from './campaigns'

export type StreamState = 'idle' | 'streaming' | 'retrying' | 'done' | 'error'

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

export const useComposerStore = defineStore('composer', () => {
  const campaign = ref<CampaignView | null>(null)
  const stream = ref<StreamState>('idle')
  const streamError = ref<string | null>(null)
  // live: ekranda gosterilen icerik; akis sirasinda field olaylariyla dolar.
  const live = reactive<Record<ContentField, string | null>>({ sms_body: null, email_subject: null, email_body: null })

  function set(c: CampaignView): CampaignView {
    campaign.value = c
    for (const f of contentFields) live[f] = c[f]
    return c
  }

  function current(): CampaignView {
    if (!campaign.value) throw new Error('kampanya yuklenmedi')
    return campaign.value
  }

  async function call(path: string, init: RequestInit = {}): Promise<CampaignView> {
    const res = await apiFetch<{ campaign: CampaignView }>(`/campaigns/${current().id}${path}`, init)
    return set(res.campaign)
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
    call('', { method: 'PATCH', body: JSON.stringify({ version: current().version, ...fields }) })
  const generateSegment = () => versioned('/segment')
  const acceptSuggestion = (index: number) => versioned(`/segment/suggestions/${index}/accept`)
  const confirmContent = () => versioned('/content/confirm')
  const submit = () => versioned('/submit')
  const approve = () => call('/approve', { method: 'POST' })
  const reject = (reason: string) => call('/reject', { method: 'POST', body: JSON.stringify({ reason }) })

  async function events(): Promise<CampaignEvent[]> {
    const res = await apiFetch<{ events: CampaignEvent[] }>(`/campaigns/${current().id}/events`)
    return res.events
  }

  // generateContent icerigi akisla uretir. Hata firlatmaz: sonuc stream ve
  // streamError'dadir. done sonrasi kampanya sunucudan yeniden yuklenir.
  async function generateContent(signal?: AbortSignal): Promise<void> {
    const c = current()
    stream.value = 'streaming'
    streamError.value = null
    let done = false
    try {
      await postSSE(`/campaigns/${c.id}/content`, { version: c.version }, (event, data) => {
        const d = (data ?? {}) as Record<string, unknown>
        if (event === 'field' && contentFields.includes(d.field as ContentField)) {
          stream.value = 'streaming'
          live[d.field as ContentField] = typeof d.text === 'string' ? d.text : ''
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
      fail(e)
      return
    }
    if (!done) return
    try {
      await load(c.id)
      stream.value = 'done'
    } catch (e) {
      fail(e)
    }
  }

  function fail(e: unknown) {
    stream.value = 'error'
    streamError.value = errorText(e)
    // Kaydedilmeyen yarim icerik ekranda kalmaz.
    if (campaign.value) for (const f of contentFields) live[f] = campaign.value[f]
  }

  return {
    campaign, stream, streamError, live,
    load, patch, generateSegment, acceptSuggestion, generateContent, confirmContent,
    submit, approve, reject, events,
  }
})
