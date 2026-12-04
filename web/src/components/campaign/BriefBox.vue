<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../../i18n'
import type { DemoBrief } from '../../stores/config'

const MAX = 2000

// BriefBox brief metnini ve ornek brief'leri gosterir. Akisi baslatan buton
// ekranin alt cubugundadir; kanal secimi varsayilan slot'a gelir.
const props = defineProps<{ modelValue: string; readonly: boolean; busy: boolean; examples: DemoBrief[] }>()
const emit = defineEmits<{ 'update:modelValue': [brief: string] }>()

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
      @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
    />
    <div class="row">
      <slot />
      <small :class="{ over: count > MAX }">{{ t('composer.brief.count', { n: count, max: MAX }) }}</small>
    </div>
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
    </div>
  </section>
</template>

<style scoped>
textarea { width: 100%; box-sizing: border-box; font: inherit; }
.row { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-top: 4px; }
.over { color: #b91c1c; }
.examples { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; font-size: 13px; }
.link { background: none; border: 0; color: #4f46e5; cursor: pointer; padding: 0; text-decoration: underline; }
</style>
