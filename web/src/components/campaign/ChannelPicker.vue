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
  <fieldset class="channels">
    <legend>{{ t('composer.channels.title') }}</legend>
    <label v-for="ch in all" :key="ch">
      <input
        type="checkbox"
        :data-test="`channel-${ch}`"
        :checked="modelValue.includes(ch)"
        :disabled="readonly || (modelValue.length === 1 && modelValue.includes(ch))"
        @change="toggle(ch, ($event.target as HTMLInputElement).checked)"
      />
      {{ t(`channels.${ch}`) }}
    </label>
    <small v-if="!readonly" class="hint">{{ t('composer.channels.lastOne') }}</small>
  </fieldset>
</template>

<style scoped>
.channels { border: 0; padding: 0; margin: 0; display: flex; gap: 16px; align-items: center; flex-wrap: wrap; }
legend { font-weight: 600; margin-bottom: 4px; }
.hint { color: #6b7280; }
</style>
