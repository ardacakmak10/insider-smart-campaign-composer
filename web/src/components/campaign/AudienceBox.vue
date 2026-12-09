<script setup lang="ts">
import { t } from '../../i18n'
import type { Channel, ChannelCount } from '../../stores/campaigns'

defineProps<{ channels: Channel[]; counts: Partial<Record<Channel, ChannelCount>> | null }>()

// byLanguage dagilimi tr en sirasiyla yazar; tek dilde gosterilmez (D66).
const byLanguage = (cc: ChannelCount | undefined) => {
  const entries = (['tr', 'en'] as const).filter((l) => cc?.by_language?.[l] !== undefined)
  if (entries.length < 2) return null
  return entries.map((l) => t('composer.audience.byLanguage', { lang: t(`composer.audience.languages.${l}`), n: cc?.by_language?.[l] ?? 0 })).join(' \u00b7 ')
}
</script>

<template>
  <div v-if="counts" class="grid gap-3 sm:grid-cols-2" data-test="audience">
    <div v-for="ch in channels" :key="ch" class="rounded-lg border border-slate-200 bg-slate-50 px-4 py-3">
      <p class="text-xs font-medium text-slate-500">{{ t(`channels.${ch}`) }}</p>
      <p class="mt-1 text-3xl font-semibold text-slate-900 tabular-nums">{{ t('composer.audience.count', { n: counts[ch]?.eligible ?? 0 }) }}</p>
      <p class="mt-0.5 text-xs text-slate-500 tabular-nums">{{ t('composer.audience.excluded', { n: counts[ch]?.excluded_no_consent ?? 0 }) }}</p>
      <p v-if="byLanguage(counts[ch])" class="mt-0.5 text-xs text-slate-500 tabular-nums" :data-test="`by-language-${ch}`">{{ byLanguage(counts[ch]) }}</p>
    </div>
  </div>
</template>
