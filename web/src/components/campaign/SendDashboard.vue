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
  // Son denemede de zaman asimi: saglayiciya ulasmis olabilir (D76).
  { key: 'unknown', label: t('dashboard.cards.unknown'), value: props.stats.unknown ?? 0 },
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
    case 'unknown':
      // Son denemede de zaman asimi: saglayiciya ulasmis olabilir (D76).
      return t('dashboard.unknown', p)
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
  <section class="card flex flex-col gap-5 p-6" data-test="dashboard">
    <div class="flex items-center justify-between gap-3">
      <h2 class="text-lg font-semibold">{{ t('dashboard.title') }}</h2>
      <span
        class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium ring-1 ring-inset"
        :class="{
          'bg-emerald-50 text-emerald-700 ring-emerald-200': connection === 'live',
          'bg-amber-50 text-amber-800 ring-amber-200': connection === 'reconnecting' || connection === 'connecting',
          'bg-rose-50 text-rose-700 ring-rose-200': connection === 'offline',
        }"
        data-test="connection"
        role="status"
      >
        <span class="size-1.5 rounded-full bg-current" aria-hidden="true" />{{ t(`dashboard.connection.${connection}`) }}
      </span>
    </div>

    <div v-if="ended" class="flex flex-wrap gap-x-5 gap-y-1 rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900" data-test="summary">
      <strong class="w-full font-semibold">{{ t('dashboard.summary.title') }}</strong>
      <span>{{ t('dashboard.summary.sent') }}: <b class="tabular-nums">{{ stats.sent }}</b></span>
      <span>{{ t('dashboard.summary.failed') }}: <b class="tabular-nums">{{ stats.failed }}</b></span>
      <span>{{ t('dashboard.summary.skipped') }}: <b class="tabular-nums">{{ stats.skipped_no_consent }}</b></span>
      <span>{{ t('dashboard.summary.cancelled') }}: <b class="tabular-nums">{{ stats.cancelled }}</b></span>
      <span v-if="stats.unknown">{{ t('dashboard.summary.unknown') }}: <b class="tabular-nums">{{ stats.unknown }}</b></span>
      <span>{{ t('dashboard.summary.duration') }}: <b data-test="duration" class="tabular-nums">{{ duration }}</b></span>
    </div>

    <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
      <div v-for="c in cards" :key="c.key" class="flex flex-col rounded-lg border border-slate-200 bg-slate-50 px-3 py-2.5" :data-test="`card-${c.key}`">
        <span class="text-xs text-slate-500">{{ c.label }}</span>
        <span
          class="text-2xl font-semibold tabular-nums"
          :class="{ 'text-emerald-700': c.key === 'sent', 'text-rose-700': c.key === 'failed', 'text-amber-700': c.key === 'retrying', 'text-slate-900': !['sent', 'failed', 'retrying'].includes(c.key) }"
        >{{ c.value }}</span>
      </div>
    </div>

    <div v-for="ch in stats.channels" :key="ch.channel" class="flex flex-col gap-2">
      <p class="text-sm text-slate-700" :data-test="`rate-${ch.channel}`">{{ rate(ch) }}</p>
      <p
        v-if="paused(ch)"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-900"
        role="status"
        :data-test="`band-${ch.channel}`"
      >
        {{ t('dashboard.paused', { channel: channelName(ch.channel), sec: secondsUntil(ch.paused_until) }) }}
      </p>
      <svg viewBox="0 0 600 80" preserveAspectRatio="none" class="h-20 w-full rounded-lg bg-slate-50" :aria-label="rate(ch)" role="img">
        <line
          x1="0"
          x2="600"
          :y1="80 - (ch.limit_per_sec / scale(ch)) * 80"
          :y2="80 - (ch.limit_per_sec / scale(ch)) * 80"
          class="stroke-amber-500"
          stroke-dasharray="4 3"
        />
        <rect
          v-for="(n, i) in ch.per_second"
          :key="i"
          class="fill-indigo-500"
          :x="i * 10 + 1"
          :y="80 - (n / scale(ch)) * 80"
          width="8"
          :height="(n / scale(ch)) * 80"
          :data-test="`bar-${ch.channel}`"
        />
      </svg>
    </div>

    <div v-if="stats.by_variant?.length" class="flex flex-col gap-2" data-test="variant-table">
      <h3 class="text-sm font-semibold text-slate-700">{{ t('dashboard.variants.title') }}</h3>
      <table class="w-full text-sm tabular-nums">
        <thead class="text-left text-xs text-slate-500">
          <tr>
            <th class="py-1 font-medium">{{ t('dashboard.variants.variant') }}</th>
            <th class="py-1 text-right font-medium">{{ t('dashboard.variants.sent') }}</th>
            <th class="py-1 text-right font-medium">{{ t('dashboard.variants.failed') }}</th>
            <th class="py-1 text-right font-medium">{{ t('dashboard.variants.queued') }}</th>
            <th class="py-1 text-right font-medium">{{ t('dashboard.variants.unknown') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr v-for="v in stats.by_variant" :key="v.variant" data-test="variant-row">
            <td class="py-1.5 font-medium">{{ v.variant }}</td>
            <td class="py-1.5 text-right text-emerald-700">{{ v.sent }}</td>
            <td class="py-1.5 text-right text-rose-700">{{ v.failed }}</td>
            <td class="py-1.5 text-right">{{ v.queued }}</td>
            <td class="py-1.5 text-right text-amber-700">{{ v.unknown ?? 0 }}</td>
          </tr>
        </tbody>
      </table>
      <p class="text-xs text-slate-500">{{ t('dashboard.variants.noWinner') }}</p>
    </div>

    <div class="flex flex-col gap-2">
      <h3 class="text-sm font-semibold text-slate-700">{{ t('dashboard.errorsTitle') }}</h3>
      <p v-if="stats.recent_errors.length === 0" class="text-sm text-slate-500">{{ t('dashboard.noErrors') }}</p>
      <ul v-else class="max-h-52 divide-y divide-slate-100 overflow-y-auto rounded-lg border border-slate-200 text-sm">
        <li v-for="(e, i) in stats.recent_errors" :key="i" class="px-3 py-2" data-test="error-row">
          <span class="text-slate-500 tabular-nums">{{ time(e.at) }}</span>
          {{ channelName(e.channel) }} &middot; {{ e.to }} &middot; {{ errorText(e) }}
        </li>
      </ul>
    </div>
  </section>
</template>
