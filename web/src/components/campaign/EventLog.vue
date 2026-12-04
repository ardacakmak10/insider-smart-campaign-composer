<script setup lang="ts">
import { t } from '../../i18n'
import type { CampaignEvent } from '../../stores/campaigns'

defineProps<{ events: CampaignEvent[] }>()

const time = (iso: string) =>
  new Date(iso).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })
</script>

<template>
  <section class="events" data-test="event-log">
    <h2>{{ t('events.title') }}</h2>
    <p v-if="events.length === 0" class="muted">{{ t('events.empty') }}</p>
    <ol v-else>
      <li v-for="e in events" :key="e.id">
        <span class="muted">{{ time(e.created_at) }}</span>
        &middot; {{ e.actor_name || t('events.system') }} {{ t(`events.types.${e.type}`) }}
      </li>
    </ol>
  </section>
</template>

<style scoped>
ol { list-style: none; padding: 0; margin: 0; font-size: 13px; }
li + li { margin-top: 4px; }
.muted { color: #6b7280; }
</style>
