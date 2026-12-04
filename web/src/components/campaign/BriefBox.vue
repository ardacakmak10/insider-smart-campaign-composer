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
  <section class="card flex flex-col gap-4 p-6">
    <div class="flex items-baseline justify-between gap-4">
      <h2 class="text-lg font-semibold">{{ t('composer.brief.title') }}</h2>
      <small class="text-xs tabular-nums" :class="count > MAX ? 'text-rose-700' : 'text-slate-500'">{{ t('composer.brief.count', { n: count, max: MAX }) }}</small>
    </div>
    <textarea
      :value="modelValue"
      data-test="brief"
      rows="5"
      class="input resize-y text-base leading-relaxed"
      :readonly="readonly || busy"
      :maxlength="MAX"
      :aria-label="t('composer.brief.title')"
      @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
    />
    <div v-if="!readonly && examples.length" class="flex flex-wrap items-center gap-2 text-sm">
      <span class="text-slate-500">{{ t('composer.brief.examples') }}</span>
      <button
        v-for="ex in examples"
        :key="ex.id"
        type="button"
        class="min-h-8 cursor-pointer rounded-full border border-slate-200 bg-white px-3 text-slate-700 transition-colors hover:border-indigo-300 hover:text-indigo-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500 disabled:cursor-not-allowed disabled:opacity-50"
        :data-test="`example-${ex.id}`"
        :disabled="busy"
        @click="emit('update:modelValue', ex.brief)"
      >
        {{ ex.title }}
      </button>
    </div>
    <div class="flex flex-wrap items-center gap-3 border-t border-slate-100 pt-4">
      <slot />
      <span class="flex-1" />
      <div data-test="generate-live" aria-live="polite">
        <span v-if="progress" class="inline-flex items-center gap-2 text-sm text-indigo-700" data-test="compose-step">
          <span class="size-3.5 animate-spin rounded-full border-2 border-indigo-200 border-t-indigo-600" aria-hidden="true" />{{ progress }}</span>
      </div>
      <button
        v-if="!readonly"
        type="button"
        class="btn btn-primary"
        data-test="generate"
        :disabled="busy || modelValue.trim() === ''"
        @click="emit('generate')"
      >
        <span aria-hidden="true">&#10022;</span> {{ t('composer.generate.button') }}
      </button>
    </div>
  </section>
</template>
