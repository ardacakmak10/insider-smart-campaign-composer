<script setup lang="ts">
import { t } from '../../i18n'
import type { Channel, ChannelCount } from '../../stores/campaigns'

defineProps<{ channels: Channel[]; counts: Partial<Record<Channel, ChannelCount>> | null }>()
</script>

<template>
  <div v-if="counts" class="grid gap-3 sm:grid-cols-2" data-test="audience">
    <div v-for="ch in channels" :key="ch" class="rounded-lg border border-slate-200 bg-slate-50 px-4 py-3">
      <p class="text-xs font-medium text-slate-500">{{ t(`channels.${ch}`) }}</p>
      <p class="mt-1 text-3xl font-semibold text-slate-900 tabular-nums">{{ t('composer.audience.count', { n: counts[ch]?.eligible ?? 0 }) }}</p>
      <p class="mt-0.5 text-xs text-slate-500 tabular-nums">{{ t('composer.audience.excluded', { n: counts[ch]?.excluded_no_consent ?? 0 }) }}</p>
    </div>
  </div>
</template>
