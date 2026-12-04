<script setup lang="ts">
import { t } from '../../i18n'
import type { CampaignEvent } from '../../stores/campaigns'

defineProps<{ events: CampaignEvent[] }>()

const time = (iso: string) =>
  new Date(iso).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })
</script>

<template>
  <section class="flex flex-col gap-3 px-1" data-test="event-log">
    <h2 class="text-sm font-semibold text-slate-700">{{ t('events.title') }}</h2>
    <p v-if="events.length === 0" class="text-sm text-slate-500">{{ t('events.empty') }}</p>
    <ol v-else class="relative ml-1.5 border-l border-slate-200">
      <li v-for="e in events" :key="e.id" class="relative pb-3 pl-5 text-sm last:pb-0">
        <span class="absolute top-1.5 -left-[5px] size-2.5 rounded-full border-2 border-white bg-slate-300" aria-hidden="true" />
        <span class="text-slate-800">{{ e.actor_name || t('events.system') }} {{ t(`events.types.${e.type}`) }}</span>
        <span class="ml-2 text-xs text-slate-500 tabular-nums">{{ time(e.created_at) }}</span>
      </li>
    </ol>
  </section>
</template>
