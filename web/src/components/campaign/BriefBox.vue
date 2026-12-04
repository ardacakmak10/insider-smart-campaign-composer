<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import type { DemoBrief } from '../../stores/config'

const MAX = 2000

const props = defineProps<{ brief: string; readonly: boolean; busy: boolean; hasWork: boolean; examples: DemoBrief[] }>()
const emit = defineEmits<{ generate: [brief: string] }>()

const text = ref(props.brief)
watch(() => props.brief, (b) => (text.value = b))
const count = computed(() => [...text.value].length)

function pick(ex: DemoBrief) {
  // Var olan segment ve icerik yeni brief'le yeniden uretilir; once sorulur.
  if (props.hasWork && !window.confirm(t('composer.brief.replaceConfirm'))) return
  text.value = ex.brief
}
</script>

<template>
  <section class="brief">
    <h2>{{ t('composer.brief.title') }}</h2>
    <textarea v-model="text" data-test="brief" rows="5" :readonly="readonly || busy" :maxlength="MAX" />
    <div class="row">
      <small :class="{ over: count > MAX }">{{ t('composer.brief.count', { n: count, max: MAX }) }}</small>
      <button
        v-if="!readonly"
        type="button"
        data-test="generate-segment"
        :disabled="busy || text.trim() === ''"
        :title="text.trim() === '' ? t('composer.brief.empty') : ''"
        @click="emit('generate', text)"
      >
        {{ t('composer.brief.generate') }}
      </button>
    </div>
    <div v-if="!readonly && examples.length" class="examples">
      <span>{{ t('composer.brief.examples') }}</span>
      <button v-for="ex in examples" :key="ex.id" type="button" class="link" :data-test="`example-${ex.id}`" :disabled="busy" @click="pick(ex)">
        {{ ex.title }}
      </button>
    </div>
  </section>
</template>

<style scoped>
textarea { width: 100%; box-sizing: border-box; font: inherit; }
.row { display: flex; justify-content: space-between; align-items: center; margin-top: 4px; }
.over { color: #b91c1c; }
.examples { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; font-size: 13px; }
.link { background: none; border: 0; color: #4f46e5; cursor: pointer; padding: 0; text-decoration: underline; }
</style>
