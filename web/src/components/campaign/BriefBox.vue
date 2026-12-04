<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../../i18n'
import type { DemoBrief } from '../../stores/config'

const MAX = 2000

// BriefBox brief metnini, ornek brief'leri ve Generate butonunu gosterir.
// progress doluysa uretim surer ve adim yazisi gorunur; kanal secimi varsayilan slot'a gelir.
const props = defineProps<{ modelValue: string; readonly: boolean; busy: boolean; examples: DemoBrief[]; progress: string | null }>()
const emit = defineEmits<{ 'update:modelValue': [brief: string]; generate: [] }>()

const count = computed(() => [...props.modelValue].length)
</script>

<template>
  <section class="brief">
    <h2>{{ t('composer.brief.title') }}</h2>
    <textarea
      :value="modelValue"
      data-test="brief"
      rows="5"
      :readonly="readonly || busy"
      :maxlength="MAX"
      :aria-label="t('composer.brief.title')"
      @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
    />
    <div v-if="!readonly && examples.length" class="examples">
      <span>{{ t('composer.brief.examples') }}</span>
      <button
        v-for="ex in examples"
        :key="ex.id"
        type="button"
        class="link"
        :data-test="`example-${ex.id}`"
        :disabled="busy"
        @click="emit('update:modelValue', ex.brief)"
      >
        {{ ex.title }}
      </button>
      <small :class="{ over: count > MAX }">{{ t('composer.brief.count', { n: count, max: MAX }) }}</small>
    </div>
    <div class="row">
      <slot />
      <span class="spacer" />
      <span v-if="progress" class="info" data-test="compose-step" aria-live="polite">{{ progress }}</span>
      <button
        v-if="!readonly"
        type="button"
        class="primary"
        data-test="generate"
        :disabled="busy || modelValue.trim() === ''"
        @click="emit('generate')"
      >
        <span aria-hidden="true">&#10022;</span> {{ t('composer.generate.button') }}
      </button>
    </div>
  </section>
</template>

<style scoped>
textarea { width: 100%; box-sizing: border-box; font: inherit; }
.row { display: flex; align-items: center; gap: 12px; margin-top: 8px; }
.spacer { flex: 1; }
.over { color: #b91c1c; }
.info { color: #4f46e5; }
.examples { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; font-size: 13px; }
.link { background: none; border: 0; color: #4f46e5; cursor: pointer; padding: 0; text-decoration: underline; }
.primary { background: #4f46e5; color: #fff; border: 0; border-radius: 6px; padding: 8px 14px; }
.primary:disabled { opacity: 0.5; }
</style>
