<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../../i18n'
import type { CampaignStats, ChannelStats, Connection, RecentError } from '../../stores/dashboard'

// SendDashboard canli gonderim ozetini cizer; veriyi dashboard store'u getirir.
const props = defineProps<{ stats: CampaignStats; connection: Connection }>()

const asOf = computed(() => Date.parse(props.stats.as_of))
const ended = computed(() => props.stats.status === 'completed' || props.stats.status === 'stopped')

const cards = computed(() => [
  { key: 'total', label: t('dashboard.cards.total'), value: props.stats.total },
  { key: 'sent', label: t('dashboard.cards.sent'), value: props.stats.sent },
  { key: 'queued', label: t('dashboard.cards.queued'), value: props.stats.queued + props.stats.in_flight },
  { key: 'retrying', label: t('dashboard.cards.retrying'), value: props.stats.retrying },
  { key: 'failed', label: t('dashboard.cards.failed'), value: props.stats.failed },
  { key: 'skipped', label: t('dashboard.cards.skipped'), value: props.stats.skipped_no_consent },
  { key: 'cancelled', label: t('dashboard.cards.cancelled'), value: props.stats.cancelled },
])

const channelName = (ch: string) => t(`channels.${ch}`)

const rate = (ch: ChannelStats) =>
  t('dashboard.rate', { channel: channelName(ch.channel), avg: Math.round(ch.avg_per_sec), limit: ch.limit_per_sec })

const paused = (ch: ChannelStats) => ch.paused_until !== null && Date.parse(ch.paused_until) > asOf.value

// Cubuklar en yuksek saniyeye ya da limite gore olceklenir; limit cizgisi hep gorunur.
const scale = (ch: ChannelStats) => Math.max(ch.limit_per_sec, ...ch.per_second, 1)

const secondsUntil = (iso: string | null) => (iso ? Math.max(0, Math.ceil((Date.parse(iso) - asOf.value) / 1000)) : 0)

// codeText HTTP kodunu sayi olarak, bilinen kodlari metin olarak, bilinmeyeni oldugu gibi yazar.
function codeText(code: string): string {
  if (code.startsWith('http_')) return code.slice(5)
  const key = `dashboard.code.${code}`
  const text = t(key)
  return text === key ? code : text
}

function errorText(e: RecentError): string {
  const p = { code: codeText(e.code), attempt: e.attempts, sec: secondsUntil(e.next_attempt_at) }
  // 429 deneme sayilmaz (D10); "0. deneme" yerine bekleme yazilir.
  if (e.status === 'pending' && e.code === 'http_429') return t('dashboard.rateLimited', p)
  switch (e.status) {
    case 'pending':
      return t('dashboard.retry', p)
    case 'in_flight':
      return t('dashboard.inFlight', p)
    case 'cancelled':
      return t('dashboard.cancelled', p)
    default:
      return t('dashboard.failed', p)
  }
}

const time = (iso: string) => new Date(iso).toLocaleTimeString('tr-TR', { hour: '2-digit', minute: '2-digit', second: '2-digit' })

const duration = computed(() => {
  const { started_at: from, ended_at: to } = props.stats
  if (!from || !to) return '-'
  const total = Math.max(0, Math.round((Date.parse(to) - Date.parse(from)) / 1000))
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(Math.floor(total / 3600))}:${pad(Math.floor((total % 3600) / 60))}:${pad(total % 60)}`
})
</script>

<template>
  <section class="dashboard" data-test="dashboard">
    <div class="head">
      <h2>{{ t('dashboard.title') }}</h2>
      <span class="conn" :class="connection" data-test="connection">{{ t(`dashboard.connection.${connection}`) }}</span>
    </div>

    <div v-if="ended" class="summary" data-test="summary">
      <strong>{{ t('dashboard.summary.title') }}</strong>
      <span>{{ t('dashboard.summary.sent') }}: {{ stats.sent }}</span>
      <span>{{ t('dashboard.summary.failed') }}: {{ stats.failed }}</span>
      <span>{{ t('dashboard.summary.skipped') }}: {{ stats.skipped_no_consent }}</span>
      <span>{{ t('dashboard.summary.cancelled') }}: {{ stats.cancelled }}</span>
      <span>{{ t('dashboard.summary.duration') }}: <b data-test="duration">{{ duration }}</b></span>
    </div>

    <div class="cards">
      <div v-for="c in cards" :key="c.key" class="card" :class="c.key" :data-test="`card-${c.key}`">
        <span class="label">{{ c.label }}</span>
        <span class="value">{{ c.value }}</span>
      </div>
    </div>

    <div v-for="ch in stats.channels" :key="ch.channel" class="channel">
      <p class="rate" :data-test="`rate-${ch.channel}`">{{ rate(ch) }}</p>
      <p v-if="paused(ch)" class="band" role="status" :data-test="`band-${ch.channel}`">
        {{ t('dashboard.paused', { channel: channelName(ch.channel), sec: secondsUntil(ch.paused_until) }) }}
      </p>
      <svg viewBox="0 0 600 80" preserveAspectRatio="none" class="chart" :aria-label="rate(ch)" role="img">
        <line x1="0" x2="600" :y1="80 - (ch.limit_per_sec / scale(ch)) * 80" :y2="80 - (ch.limit_per_sec / scale(ch)) * 80" class="limit" />
        <rect
          v-for="(n, i) in ch.per_second"
          :key="i"
          :x="i * 10 + 1"
          :y="80 - (n / scale(ch)) * 80"
          width="8"
          :height="(n / scale(ch)) * 80"
          :data-test="`bar-${ch.channel}`"
        />
      </svg>
    </div>

    <h3>{{ t('dashboard.errorsTitle') }}</h3>
    <p v-if="stats.recent_errors.length === 0" class="muted">{{ t('dashboard.noErrors') }}</p>
    <ul v-else class="errors">
      <li v-for="(e, i) in stats.recent_errors" :key="i" data-test="error-row">
        <span class="muted">{{ time(e.at) }}</span>
        {{ channelName(e.channel) }} &middot; {{ e.to }} &middot; {{ errorText(e) }}
      </li>
    </ul>
  </section>
</template>

<style scoped>
.dashboard { border: 1px solid #c7d2fe; background: #fff; border-radius: 8px; padding: 12px 16px; margin: 12px 0; }
.head { display: flex; justify-content: space-between; align-items: center; }
.head h2 { font-size: 15px; margin: 0; }
.conn { font-size: 12px; padding: 2px 8px; border-radius: 999px; }
.conn.live { background: #dcfce7; color: #166534; }
.conn.reconnecting, .conn.connecting { background: #fef3c7; color: #92400e; }
.conn.offline { background: #fee2e2; color: #991b1b; }
.summary { display: flex; flex-wrap: wrap; gap: 12px; margin: 10px 0; padding: 8px 12px; background: #f0fdf4; border-radius: 6px; font-size: 14px; }
.cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); gap: 8px; margin: 10px 0; }
.card { border: 1px solid #e5e7eb; border-radius: 6px; padding: 8px; display: flex; flex-direction: column; }
.card .label { font-size: 12px; color: #6b7280; }
.card .value { font-size: 20px; font-weight: 600; }
.card.sent .value { color: #15803d; }
.card.failed .value { color: #b91c1c; }
.card.retrying .value { color: #b45309; }
.channel { margin: 8px 0; }
.rate { font-size: 13px; margin: 0 0 4px; color: #374151; }
.band { background: #fffbeb; border: 1px solid #fcd34d; color: #92400e; border-radius: 6px; padding: 4px 8px; font-size: 13px; margin: 0 0 4px; }
.chart { width: 100%; height: 80px; background: #f9fafb; }
.chart rect { fill: #6366f1; }
.chart .limit { stroke: #f59e0b; stroke-dasharray: 4 3; }
h3 { font-size: 14px; margin: 12px 0 4px; }
.errors { list-style: none; padding: 0; margin: 0; font-size: 13px; max-height: 200px; overflow-y: auto; }
.errors li + li { margin-top: 3px; }
.muted { color: #6b7280; font-size: 13px; }
</style>
