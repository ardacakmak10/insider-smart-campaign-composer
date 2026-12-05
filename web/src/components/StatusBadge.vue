<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../i18n'

// StatusBadge kampanya durumunu renkli bir etiketle ve yaziyla gosterir.
const props = defineProps<{ status: string }>()

const tones: Record<string, string> = {
  draft: 'bg-slate-100 text-slate-700 ring-slate-200',
  stopped: 'bg-slate-100 text-slate-700 ring-slate-200',
  pending_approval: 'bg-amber-50 text-amber-800 ring-amber-200',
  approved: 'bg-emerald-50 text-emerald-700 ring-emerald-200',
  completed: 'bg-emerald-50 text-emerald-700 ring-emerald-200',
  rejected: 'bg-rose-50 text-rose-700 ring-rose-200',
  scheduled: 'bg-sky-50 text-sky-700 ring-sky-200',
  sending: 'bg-indigo-50 text-indigo-700 ring-indigo-200',
  paused: 'bg-orange-50 text-orange-800 ring-orange-200',
}
const tone = computed(() => tones[props.status] ?? tones.draft)
</script>

<template>
  <span
    data-test="status-badge"
    class="inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium whitespace-nowrap ring-1 ring-inset"
    :class="tone"
  >{{ t(`status.${status}`) }}</span>
</template>
