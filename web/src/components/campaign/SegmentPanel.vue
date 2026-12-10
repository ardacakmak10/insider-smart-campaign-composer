<script setup lang="ts">
import { t } from '../../i18n'
import type { Unmapped } from '../../stores/campaigns'

defineProps<{ description: string; hasSegment: boolean; unmapped: Unmapped[]; readonly: boolean; busy: boolean }>()
const emit = defineEmits<{ accept: [index: number]; dismiss: [index: number] }>()
</script>

<template>
  <div class="flex flex-col gap-3">
    <h3 class="text-xs font-medium tracking-wide text-slate-500 uppercase">{{ t('composer.segment.title') }}</h3>
    <p v-if="!hasSegment" class="text-sm text-slate-500">{{ t('composer.segment.none') }}</p>
    <p v-else data-test="segment-description" class="text-sm leading-relaxed text-slate-800">{{ description }}</p>
    <ul v-if="unmapped.length" class="flex flex-col gap-3 rounded-lg border border-amber-200 bg-amber-50 p-4" aria-live="polite">
      <li v-for="(u, i) in unmapped" :key="i" class="flex flex-col gap-2 text-sm">
        <p class="text-amber-900">
          <strong class="font-semibold">{{ t('composer.segment.unmapped', { phrase: u.phrase }) }}</strong>
          <span> &mdash; {{ u.reason }}</span>
        </p>
        <div v-if="!readonly">
          <button v-if="u.suggestion" type="button" class="btn btn-secondary" :data-test="`accept-${i}`" :disabled="busy" @click="emit('accept', i)">
            {{ t('composer.segment.accept') }}
          </button>
          <small v-else class="text-amber-800">{{ t('composer.segment.noSuggestion') }}</small>
          <button type="button" class="btn btn-secondary ml-2" :data-test="`dismiss-${i}`" :disabled="busy" @click="emit('dismiss', i)">
            {{ t('composer.segment.dismiss') }}
          </button>
        </div>
      </li>
    </ul>
  </div>
</template>
