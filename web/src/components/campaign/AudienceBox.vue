<script setup lang="ts">
import { t } from '../../i18n'
import type { Channel, ChannelCount } from '../../stores/campaigns'

defineProps<{ channels: Channel[]; counts: Partial<Record<Channel, ChannelCount>> | null }>()
</script>

<template>
  <section v-if="counts" class="audience" data-test="audience">
    <h2>{{ t('composer.audience.title') }}</h2>
    <div v-for="ch in channels" :key="ch" class="box">
      <strong>{{ t('composer.audience.count', { n: counts[ch]?.eligible ?? 0 }) }}</strong>
      <span>{{ t(`channels.${ch}`) }} &middot; {{ t('composer.audience.excluded', { n: counts[ch]?.excluded_no_consent ?? 0 }) }}</span>
    </div>
  </section>
</template>

<style scoped>
.audience { display: flex; gap: 12px; flex-wrap: wrap; align-items: baseline; }
.audience h2 { width: 100%; margin: 0; }
.box { display: flex; flex-direction: column; padding: 8px 12px; border: 1px solid #e5e7eb; border-radius: 6px; background: #fff; }
.box span { font-size: 13px; color: #6b7280; }
</style>
