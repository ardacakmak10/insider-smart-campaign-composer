import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiFetch } from '../api/client'
import type { PlaceholderMax } from '../content/length'

export type Channel = 'sms' | 'email'
export type Status =
  | 'draft' | 'pending_approval' | 'approved' | 'rejected'
  | 'scheduled' | 'sending' | 'stopped' | 'completed' | 'paused'

export interface Unmapped {
  phrase: string
  reason: string
  suggestion: unknown | null
}

export interface ChannelCount {
  eligible: number
  excluded_no_consent: number
  // Uygun alicilarin dile gore dagilimi; sifir olan dil yazilmaz (D66).
  by_language?: Partial<Record<Language, number>>
}

export interface FieldError {
  field: string
  code: string
  message: string
}

export type Language = 'tr' | 'en'
export type Variant = 'A' | 'B'

export interface Content {
  language: Language
  variant: Variant
  sms_body: string | null
  email_subject: string | null
  email_body: string | null
}

export interface Campaign {
  id: number
  name: string
  created_by: number
  created_by_name: string
  created_at: string
  updated_at: string
  version: number
  channels: Channel[]
  brief: string
  segment: unknown | null
  unmapped: Unmapped[] | null
  segment_description: string
  // languages: icerigin yazilacagi diller, tr en sirasiyla (D66).
  audience: { as_of: string; channels: Partial<Record<Channel, ChannelCount>>; languages?: Language[] } | null
  // Dil (ve varyant) basina icerik satirlari (D66).
  contents: Content[] | null
  // Hata alan yollari dil onekli: tr.sms_body.
  content_errors: FieldError[] | null
  content_stale: boolean
  ab_test?: boolean
  status: Status
  submitted_at: string | null
  approved_by: number | null
  approved_at: string | null
  rejected_by: number | null
  rejection_reason: string | null
  scheduled_at: string | null
  started_at: string | null
  stopped_at: string | null
  completed_at: string | null
  // progress yalnizca listede ve gonderimi baslamis kampanyada gelir.
  progress?: { total: number; done: number }
}

// CampaignView kampanya detayidir: placeholder_max canli sayac icindir.
export interface CampaignView extends Campaign {
  placeholder_max: PlaceholderMax
}

export interface CampaignEvent {
  id: number
  campaign_id: number
  actor_id: number | null
  actor_name: string
  type: string
  payload: unknown
  created_at: string
}

// POLL_MS gonderimdeki kampanya varken listenin yenilenme araligidir (D40).
export const POLL_MS = 5000
const LIVE: string[] = ['sending', 'paused', 'scheduled']

export const useCampaignsStore = defineStore('campaigns', () => {
  const items = ref<Campaign[]>([])
  let polling = false
  let lastStatus: Status | undefined
  let timer: ReturnType<typeof setTimeout> | undefined

  async function list(status?: Status): Promise<void> {
    lastStatus = status
    const q = status ? `?status=${encodeURIComponent(status)}` : ''
    const res = await apiFetch<{ campaigns: Campaign[] }>('/campaigns' + q)
    items.value = res.campaigns
    schedule()
  }

  // schedule her listeden sonra bir sonraki yenilemeyi yalnizca gonderimdeki, duraklatilmis
  // (yoldaki mesajlar sonuclanir) ya da zamanlanmis kampanya varken kurar.
  function schedule() {
    clearTimeout(timer)
    timer = undefined
    if (!polling || !items.value.some((c) => LIVE.includes(c.status))) return
    timer = setTimeout(() => {
      // Hata olursa liste eski haliyle kalir; bir sonraki yenileme denenir.
      list(lastStatus).catch(schedule)
    }, POLL_MS)
  }

  function startPolling() {
    polling = true
    schedule()
  }

  function stopPolling() {
    polling = false
    schedule()
  }

  async function create(channels: Channel[], brief?: string): Promise<CampaignView> {
    const res = await apiFetch<{ campaign: CampaignView }>('/campaigns', {
      method: 'POST',
      body: JSON.stringify(brief === undefined ? { channels } : { channels, brief }),
    })
    return res.campaign
  }

  return { items, list, create, startPolling, stopPolling }
})
