<script setup lang="ts">
import { t } from '../../i18n'
import type { Channel } from '../../stores/campaigns'

const props = defineProps<{ modelValue: Channel[]; readonly: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [Channel[]] }>()

const all: Channel[] = ['sms', 'email']

function toggle(ch: Channel, on: boolean) {
  const next = on ? all.filter((c) => c === ch || props.modelValue.includes(c)) : props.modelValue.filter((c) => c !== ch)
  if (next.length > 0) emit('update:modelValue', next)
}
</script>

<template>
  <fieldset class="flex flex-wrap items-center gap-2">
    <legend class="sr-only">{{ t('composer.channels.title') }}</legend>
    <span class="mr-1 text-sm text-slate-500" aria-hidden="true">{{ t('composer.channels.title') }}:</span>
    <label
      v-for="ch in all"
      :key="ch"
      class="inline-flex min-h-8 items-center gap-2 rounded-full border px-3 text-sm transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-indigo-500"
      :class="[
        modelValue.includes(ch) ? 'border-indigo-200 bg-indigo-50 text-indigo-800' : 'border-slate-300 bg-white text-slate-600',
        readonly ? 'cursor-not-allowed opacity-70' : 'cursor-pointer',
      ]"
      :title="!readonly && modelValue.length === 1 && modelValue.includes(ch) ? t('composer.channels.lastOne') : undefined"
    >
      <input
        type="checkbox"
        class="size-4 accent-indigo-600"
        :data-test="`channel-${ch}`"
        :checked="modelValue.includes(ch)"
        :disabled="readonly || (modelValue.length === 1 && modelValue.includes(ch))"
        @change="toggle(ch, ($event.target as HTMLInputElement).checked)"
      />
      {{ t(`channels.${ch}`) }}
    </label>
  </fieldset>
</template>
