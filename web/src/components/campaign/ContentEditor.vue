<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import ContentPreview from './ContentPreview.vue'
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
const errorOf = (f: ContentField) => props.errors?.find((e) => e.field === `tr.${f}`)?.message
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="inline-flex w-fit gap-1 rounded-lg bg-slate-100 p-1" role="tablist">
      <button
        v-for="ch in channels"
        :key="ch"
        type="button"
        role="tab"
        class="min-h-8 cursor-pointer rounded-md px-3 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500"
        :class="tab === ch ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'"
        :aria-selected="tab === ch"
        :data-test="`tab-${ch}`"
        @click="tab = ch"
      >
        {{ t(`channels.${ch}`) }}
      </button>
    </div>
    <div class="grid gap-6 md:grid-cols-2">
      <div class="flex flex-col gap-4">
        <label v-for="f in fields" :key="f" class="flex flex-col gap-1.5">
          <span class="label">{{ t(`composer.content.${f}`) }}</span>
          <textarea
            class="input resize-y"
            :class="{ 'border-rose-400 focus:border-rose-500 focus:ring-rose-500/30': length(f) > LIMITS[f] || errorOf(f) }"
            :data-test="`field-${f}`"
            :rows="f === 'email_subject' ? 1 : f === 'sms_body' ? 5 : 9"
            :value="values[f] ?? ''"
            :readonly="readonly"
            @input="emit('update:field', f, ($event.target as HTMLTextAreaElement).value)"
            @change="emit('commit')"
          />
          <small
            :data-test="`counter-${f}`"
            class="text-xs tabular-nums"
            :class="length(f) > LIMITS[f] ? 'text-rose-700' : 'text-slate-500'"
          >
            {{ t('composer.content.counter', { n: length(f), max: LIMITS[f] }) }}
          </small>
          <small v-if="length(f) > LIMITS[f]" class="text-xs text-rose-700" :data-test="`over-${f}`">{{ t('composer.content.overLimit') }}</small>
          <small v-if="errorOf(f)" class="text-xs text-rose-700">{{ errorOf(f) }}</small>
        </label>
      </div>
      <ContentPreview :channel="tab" :values="values" />
    </div>
  </div>
</template>
