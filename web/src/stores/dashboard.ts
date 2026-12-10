import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { Channel, Status } from './campaigns'

export interface ChannelStats {
  channel: Channel
  // per_second[0] en eski saniye, son eleman su anki saniye (60 eleman).
  per_second: number[]
  avg_per_sec: number
  limit_per_sec: number
  paused_until: string | null
  last_429_at: string | null
  last_retry_after_ms: number
  rescheduled_count: number
}

export interface RecentError {
  at: string
  channel: Channel
  // to her zaman maskelidir (D23).
  to: string
  code: string
  status: string
  attempts: number
  next_attempt_at: string | null
}

export interface CampaignStats {
  campaign_id: number
  status: Status
  as_of: string
  started_at: string | null
  ended_at: string | null
  total: number
  sent: number
  queued: number
  retrying: number
  in_flight: number
  failed: number
  skipped_no_consent: number
  cancelled: number
  // Teslimi belirsiz satirlar (D76); eski sunucu gondermezse yok sayilir.
  unknown?: number
  channels: ChannelStats[]
  recent_errors: RecentError[]
  // by_variant A/B acikken varyant basina sayimdir; kapaliyken bos (D67).
  by_variant?: VariantStats[]
}

export interface VariantStats {
  variant: 'A' | 'B'
  sent: number
  failed: number
  // queued henuz sonuclanmamis (bekleyen ya da yolda) satirlardir.
  queued: number
  // Teslimi belirsiz satirlar (D76); eski sunucu gondermezse yok sayilir.
  unknown?: number
}

export type Connection = 'connecting' | 'live' | 'reconnecting' | 'offline'

// Dashboard store'u canli ozet akisini (SSE) yonetir. EventSource yeniden
// baglanmayi kendisi yapar; yeni baglantinin ilk ozeti eskisinin yerine gecer (D24).
export const useDashboardStore = defineStore('dashboard', () => {
  const stats = ref<CampaignStats | null>(null)
  const connection = ref<Connection>('offline')
  let es: EventSource | null = null

  function connect(id: number) {
    disconnect()
    const src = new EventSource(`/api/campaigns/${id}/stats/stream`)
    es = src
    connection.value = 'connecting'
    src.onopen = () => {
      connection.value = 'live'
    }
    src.addEventListener('stats', (e) => {
      stats.value = JSON.parse((e as MessageEvent<string>).data) as CampaignStats
      connection.value = 'live'
    })
    src.onerror = () => {
      connection.value = src.readyState === EventSource.CLOSED ? 'offline' : 'reconnecting'
    }
  }

  function disconnect() {
    es?.close()
    es = null
    stats.value = null
    connection.value = 'offline'
  }

  return { stats, connection, connect, disconnect }
})
