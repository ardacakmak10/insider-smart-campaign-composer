<script setup lang="ts">
import { computed } from 'vue'
import { previewText } from '../../content/preview'
import { t } from '../../i18n'
import type { Channel } from '../../stores/campaigns'
import type { ContentValues } from './ContentEditor.vue'

// ContentPreview metni alicinin gorecegi gibi, ornek ad ve sehirle gosterir.
const props = defineProps<{ channel: Channel; values: ContentValues }>()

const sample = computed(() => ({ first_name: t('composer.preview.firstName'), city: t('composer.preview.city') }))
const show = (v: string | null) => (v ? previewText(v, sample.value) : '')
</script>

<template>
  <div class="flex flex-col gap-2">
    <span class="text-xs font-medium tracking-wide text-slate-500 uppercase">{{ t('composer.preview.title') }}</span>
    <div v-if="channel === 'sms'" class="flex min-h-40 flex-col justify-end rounded-2xl bg-slate-100 p-4">
      <p
        data-test="preview-sms"
        class="ml-auto max-w-[85%] rounded-2xl rounded-br-md px-3.5 py-2 text-sm whitespace-pre-wrap shadow-sm"
        :class="values.sms_body ? 'bg-indigo-600 text-white' : 'bg-slate-200 text-slate-600'"
      >{{ show(values.sms_body) || '\u2014' }}</p>
    </div>
    <div v-else data-test="preview-email" class="min-h-40 overflow-hidden rounded-xl border border-slate-200 bg-white">
      <p class="border-b border-slate-200 bg-slate-50 px-4 py-2.5 text-sm font-semibold text-slate-900">
        {{ show(values.email_subject) || '\u2014' }}
      </p>
      <p class="px-4 py-3 text-sm whitespace-pre-wrap text-slate-700">{{ show(values.email_body) || '\u2014' }}</p>
    </div>
  </div>
</template>
