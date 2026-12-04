<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import { worstCaseLength, type PlaceholderMax } from '../../content/length'
import type { Channel, FieldError } from '../../stores/campaigns'

export type ContentField = 'sms_body' | 'email_subject' | 'email_body'
export type ContentValues = Record<ContentField, string | null>

const LIMITS: Record<ContentField, number> = { sms_body: 160, email_subject: 80, email_body: 5000 }

const props = defineProps<{
  channels: Channel[]
  values: ContentValues
  max: PlaceholderMax
  readonly: boolean
  errors: FieldError[] | null
}>()
const emit = defineEmits<{ 'update:field': [field: ContentField, value: string]; commit: [] }>()

const tab = ref<Channel>(props.channels[0] ?? 'sms')
watch(() => props.channels, (chs) => {
  if (!chs.includes(tab.value)) tab.value = chs[0] ?? 'sms'
})

const fields = computed<ContentField[]>(() => (tab.value === 'sms' ? ['sms_body'] : ['email_subject', 'email_body']))
const length = (f: ContentField) => worstCaseLength(props.values[f] ?? '', props.max)
const errorOf = (f: ContentField) => props.errors?.find((e) => e.field === f)?.message
</script>

<template>
  <div class="editor">
    <div class="tabs" role="tablist">
      <button
        v-for="ch in channels"
        :key="ch"
        type="button"
        role="tab"
        :aria-selected="tab === ch"
        :class="{ active: tab === ch }"
        :data-test="`tab-${ch}`"
        @click="tab = ch"
      >
        {{ t(`channels.${ch}`) }}
      </button>
    </div>
    <label v-for="f in fields" :key="f" class="field">
      <span>{{ t(`composer.content.${f}`) }}</span>
      <textarea
        :data-test="`field-${f}`"
        :rows="f === 'email_subject' ? 1 : f === 'sms_body' ? 4 : 8"
        :value="values[f] ?? ''"
        :readonly="readonly"
        @input="emit('update:field', f, ($event.target as HTMLTextAreaElement).value)"
        @change="emit('commit')"
      />
      <small :data-test="`counter-${f}`" :class="{ over: length(f) > LIMITS[f] }">
        {{ t('composer.content.counter', { n: length(f), max: LIMITS[f] }) }}
      </small>
      <small v-if="length(f) > LIMITS[f]" class="over" :data-test="`over-${f}`">{{ t('composer.content.overLimit') }}</small>
      <small v-if="errorOf(f)" class="over">{{ errorOf(f) }}</small>
    </label>
  </div>
</template>

<style scoped>
.tabs { display: flex; gap: 4px; margin-bottom: 8px; }
.tabs button { padding: 4px 12px; border: 1px solid #d1d5db; background: #fff; border-radius: 6px; cursor: pointer; }
.tabs .active { background: #eef2ff; border-color: #6366f1; }
.field { display: flex; flex-direction: column; gap: 4px; margin-bottom: 12px; }
textarea { font: inherit; width: 100%; box-sizing: border-box; }
textarea[readonly] { background: #f3f4f6; }
small { color: #6b7280; }
.over { color: #b91c1c; }
</style>
