<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import ContentPreview from './ContentPreview.vue'
import { worstCaseLength, type PlaceholderMax } from '../../content/length'
import { smsParts } from '../../content/sms'
import type { Channel, ChannelCount, FieldError, Language, Variant } from '../../stores/campaigns'

export type ContentField = 'sms_body' | 'email_subject' | 'email_body'
// ContentValues tek dilin alanlaridir (onizleme icin).
export type ContentValues = Record<ContentField, string | null>

const LIMITS: Record<ContentField, number> = { sms_body: 160, email_subject: 80, email_body: 5000 }

const props = defineProps<{
  channels: Channel[]
  // languages kitlenin dilleri; birden fazlaysa dil sekmeleri cikar (D66).
  languages: Language[]
  counts: Partial<Record<Channel, ChannelCount>> | null
  // values slot onekli yolla: tr.sms_body, tr.B.sms_body.
  values: Partial<Record<string, string | null>>
  // ab A/B testi acik mi; aciksa varyant sekmeleri cikar (D67).
  ab?: boolean
  max: PlaceholderMax
  readonly: boolean
  errors: FieldError[] | null
}>()
const emit = defineEmits<{ 'update:field': [path: string, value: string]; 'update:ab': [on: boolean]; commit: [] }>()

const tab = ref<Channel>(props.channels[0] ?? 'sms')
watch(() => props.channels, (chs) => {
  if (!chs.includes(tab.value)) tab.value = chs[0] ?? 'sms'
})

const lang = ref<Language>(props.languages[0] ?? 'tr')
watch(() => props.languages, (ls) => {
  if (!ls.includes(lang.value)) lang.value = ls[0] ?? 'tr'
})

const variant = ref<Variant>('A')
watch(() => props.ab, (on) => {
  if (!on) variant.value = 'A'
})
const prefix = (l: Language, v: Variant) => (v === 'B' ? `${l}.B` : l)
// path aktif dil ve varyanttaki alanin yoludur.
const path = (f: ContentField) => `${prefix(lang.value, variant.value)}.${f}`

const fields = computed<ContentField[]>(() => (tab.value === 'sms' ? ['sms_body'] : ['email_subject', 'email_body']))
const value = (f: ContentField) => props.values[path(f)] ?? null
const current = computed<ContentValues>(() => ({ sms_body: value('sms_body'), email_subject: value('email_subject'), email_body: value('email_body') }))
const length = (f: ContentField) => worstCaseLength(value(f) ?? '', props.max)
// SMS'in en kotu durumdaki kodlamasi ve parca sayisi (D74); sinir yine 160 karakterdir.
const sms = computed(() => smsParts(value('sms_body') ?? '', props.max))
const errorOf = (f: ContentField) => props.errors?.find((e) => e.field === path(f))?.message
const langHasError = (l: Language) => !!props.errors?.some((e) => e.field.startsWith(`${l}.`))
// A'nin hatasi "tr.<alan>", B'ninki "tr.B.<alan>"dir.
const variantHasError = (v: Variant) =>
  !!props.errors?.some((e) => e.field.startsWith(`${lang.value}.`) && (e.field.split('.').length === 3) === (v === 'B'))
const langCount = (l: Language) => props.counts?.[tab.value]?.by_language?.[l] ?? 0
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
    <div v-if="languages.length > 1" class="inline-flex w-fit gap-1 rounded-lg bg-slate-100 p-1" role="tablist">
      <button
        v-for="l in languages"
        :key="l"
        type="button"
        role="tab"
        class="min-h-8 cursor-pointer rounded-md px-3 text-sm font-medium tabular-nums transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500"
        :class="[lang === l ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900', langHasError(l) ? 'text-rose-700' : '']"
        :aria-selected="lang === l"
        :data-test="`lang-${l}`"
        :data-error="langHasError(l) ? 'true' : undefined"
        @click="lang = l"
      >
        {{ `${t(`composer.content.languages.${l}`)} \u00b7 ${langCount(l)}` }}
      </button>
    </div>
    <div class="flex flex-wrap items-center gap-3">
      <label class="inline-flex cursor-pointer items-center gap-2 text-sm text-slate-700">
        <input
          type="checkbox"
          class="size-4 accent-indigo-600"
          data-test="ab-toggle"
          :checked="ab"
          :disabled="readonly"
          @change="emit('update:ab', ($event.target as HTMLInputElement).checked)"
        />
        {{ t('composer.content.abToggle') }}
      </label>
      <div v-if="ab" class="inline-flex w-fit gap-1 rounded-lg bg-slate-100 p-1" role="tablist">
        <button
          v-for="v in (['A', 'B'] as const)"
          :key="v"
          type="button"
          role="tab"
          class="min-h-8 cursor-pointer rounded-md px-3 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500"
          :class="[variant === v ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900', variantHasError(v) ? 'text-rose-700' : '']"
          :aria-selected="variant === v"
          :data-test="`variant-${v}`"
          :data-error="variantHasError(v) ? 'true' : undefined"
          @click="variant = v"
        >
          {{ t('composer.content.variant', { v }) }}
        </button>
      </div>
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
            :value="value(f) ?? ''"
            :readonly="readonly"
            @input="emit('update:field', path(f), ($event.target as HTMLTextAreaElement).value)"
            @change="emit('commit')"
          />
          <small
            :data-test="`counter-${f}`"
            class="text-xs tabular-nums"
            :class="length(f) > LIMITS[f] ? 'text-rose-700' : 'text-slate-500'"
          >
            {{ t('composer.content.counter', { n: length(f), max: LIMITS[f] }) }}
          </small>
          <small v-if="f === 'sms_body'" class="text-xs text-slate-500" data-test="sms-parts">
            {{ t('composer.content.smsParts', { encoding: t(`composer.content.encoding.${sms.encoding}`), parts: sms.parts }) }}
          </small>
          <small v-if="length(f) > LIMITS[f]" class="text-xs text-rose-700" :data-test="`over-${f}`">{{ t('composer.content.overLimit') }}</small>
          <small v-if="errorOf(f)" class="text-xs text-rose-700">{{ errorOf(f) }}</small>
        </label>
      </div>
      <ContentPreview :channel="tab" :values="current" />
    </div>
  </div>
</template>
