<script setup lang="ts">
import { t } from '../../i18n'
import type { Unmapped } from '../../stores/campaigns'

defineProps<{ description: string; hasSegment: boolean; unmapped: Unmapped[]; readonly: boolean; busy: boolean }>()
const emit = defineEmits<{ accept: [index: number] }>()
</script>

<template>
  <section class="segment">
    <h2>{{ t('composer.segment.title') }}</h2>
    <p v-if="!hasSegment" class="muted">{{ t('composer.segment.none') }}</p>
    <p v-else data-test="segment-description">{{ description }}</p>
    <ul v-if="unmapped.length" class="unmapped">
      <li v-for="(u, i) in unmapped" :key="i">
        <strong>{{ t('composer.segment.unmapped', { phrase: u.phrase }) }}</strong>
        <span class="muted"> &mdash; {{ u.reason }}</span>
        <div v-if="!readonly">
          <button v-if="u.suggestion" type="button" :data-test="`accept-${i}`" :disabled="busy" @click="emit('accept', i)">
            {{ t('composer.segment.accept') }}
          </button>
          <small v-else class="muted">{{ t('composer.segment.noSuggestion') }}</small>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.muted { color: #6b7280; }
.unmapped { list-style: none; padding: 8px 12px; margin: 8px 0 0; background: #fffbeb; border: 1px solid #fcd34d; border-radius: 6px; }
.unmapped li + li { margin-top: 8px; }
</style>
