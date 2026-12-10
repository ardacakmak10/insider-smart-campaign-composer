<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { t } from '../../i18n'
import {
  conditionLabel,
  isGroup,
  type Condition,
  type RuleItem,
  type SegmentRule,
} from '../../segment/conditions'
import type { CatalogField, SegmentCatalog } from '../../stores/config'

// SegmentEditor kurali chip'lerle duzenler (D72). Her kosul bir chip'tir; chip'e
// tiklayinca form acilir. Kaydet butunu kurali sunucuya gonderir; dogrulama
// sunucudadir (segment.Parse). Son kosul silinemez: gecerli bir segmentin en az
// bir kosulu olmalidir. VEYA gruplari gosterilir ve icleri duzenlenir; yeni grup yok.
const props = defineProps<{
  rule: SegmentRule | null
  catalog: SegmentCatalog
  readonly: boolean
  busy: boolean
  errors: Record<string, string> | null
}>()
const emit = defineEmits<{ save: [rule: SegmentRule]; change: [] }>()

const clone = <T,>(v: T): T => JSON.parse(JSON.stringify(v)) as T

const draft = ref<RuleItem[]>(clone(props.rule?.conditions ?? []))
type Target = { item: number; inner: number | null } | 'new'
const editing = ref<Target | null>(null)
const form = ref<Condition | null>(null)

// Taslak yalnizca kayitli kural gercekten degisince sifirlanir: baska bir alanin
// autosave'i kampanyayi ayni kuralla (yeni nesne) yeniler ve kaydedilmemis chip
// duzenlemeleri kaybolmamalidir (final review, Important 1).
watch(
  () => JSON.stringify(props.rule?.conditions ?? []),
  () => {
    draft.value = clone(props.rule?.conditions ?? [])
    editing.value = null
    form.value = null
  },
)

const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.rule?.conditions ?? []))
const fieldOf = (name: string): CatalogField | undefined => props.catalog.fields.find((f) => f.name === name)
const multi = (op: string) => op === 'in' || op === 'not_in'

function defaultValue(f: CatalogField, op: string): unknown {
  if (f.kind === 'int') return op === 'between' ? [f.min, f.max] : f.min
  const first = f.values[0] ?? ''
  return multi(op) ? [first] : first
}

function defaultCondition(kind: 'attribute' | 'event'): Condition {
  if (kind === 'event') {
    return { kind: 'event', event: props.catalog.events[0] ?? '', mode: 'did', within_days: 30, min_count: 1 }
  }
  const f = props.catalog.fields[0]
  if (!f) return { kind: 'attribute', field: '', op: '', value: '' }
  const op = f.ops[0] ?? ''
  return { kind: 'attribute', field: f.name, op, value: defaultValue(f, op) }
}

function open(target: Target, c: Condition) {
  if (props.readonly) return
  editing.value = target
  form.value = clone(c)
}

const add = () => open('new', defaultCondition('attribute'))

function setKind(kind: string) {
  form.value = defaultCondition(kind === 'event' ? 'event' : 'attribute')
}

function setField(name: string) {
  const f = fieldOf(name)
  if (!f || !form.value || form.value.kind !== 'attribute') return
  const op = f.ops[0] ?? ''
  form.value = { kind: 'attribute', field: name, op, value: defaultValue(f, op) }
}

// setOp operatoru degistirir ve secilen degeri korur: eq -> in sarar, in -> eq
// ilkini alir; sayida gte -> between [deger, ust sinir], between -> gte ilkini alir.
function setOp(op: string) {
  if (!form.value || form.value.kind !== 'attribute') return
  const f = fieldOf(form.value.field)
  const v = form.value.value
  form.value.op = op
  if (!f) return
  if (f.kind === 'int') {
    if (op === 'between') form.value.value = Array.isArray(v) ? v : [v, f.max]
    else form.value.value = Array.isArray(v) ? v[0] : v
    return
  }
  if (multi(op)) form.value.value = Array.isArray(v) ? v : [v]
  else form.value.value = Array.isArray(v) ? (v[0] ?? defaultValue(f, op)) : v
}

// leafCount kuraldaki toplam kosul sayisidir (VEYA gruplarinin ici dahil).
const leafCount = computed(() => draft.value.reduce((n, it) => n + (isGroup(it) ? it.any_of.length : 1), 0))

const inRange = (v: unknown, lo: number, hi: number) =>
  v !== '' && v !== null && Number.isInteger(Number(v)) && Number(v) >= lo && Number(v) <= hi

// formError formdaki kosulun katalog sinirlarina uymadigi durumun metnidir; varken
// Uygula pasiftir. Sunucu yine segment.Parse ile dogrular.
const formError = computed<string | null>(() => {
  const c = form.value
  if (!c) return null
  if (c.kind === 'event') {
    const [dlo, dhi] = props.catalog.within_days
    if (!inRange(c.within_days, dlo, dhi)) return t('rule.errors.range', { min: dlo, max: dhi })
    const [clo, chi] = props.catalog.min_count
    if (c.mode === 'did' && !inRange(c.min_count, clo, chi)) return t('rule.errors.range', { min: clo, max: chi })
    return null
  }
  const f = fieldOf(c.field)
  if (!f) return null
  if (f.kind === 'int') {
    const vals = Array.isArray(c.value) ? c.value : [c.value]
    if (!vals.every((v) => inRange(v, f.min, f.max))) return t('rule.errors.range', { min: f.min, max: f.max })
    if (Array.isArray(c.value) && Number(c.value[0]) > Number(c.value[1])) return t('rule.errors.order')
    return null
  }
  if (Array.isArray(c.value) && (c.value.length === 0 || c.value.length > props.catalog.max_in_values)) {
    return t('rule.errors.values', { max: props.catalog.max_in_values })
  }
  return null
})

const num = (v: unknown) => Number(v)

// built formdaki kosulu sunucunun bekledigi sekle getirir: sayilar sayi,
// did_not'ta min_count yok, did'de en az 1.
function built(c: Condition): Condition {
  if (c.kind === 'event') {
    const e = { kind: 'event' as const, event: c.event, mode: c.mode, within_days: num(c.within_days) }
    return c.mode === 'did_not' ? e : { ...e, min_count: Math.max(1, num(c.min_count ?? 1)) }
  }
  const f = fieldOf(c.field)
  let value = c.value
  if (f?.kind === 'int') value = Array.isArray(value) ? value.map(num) : num(value)
  return { kind: 'attribute', field: c.field, op: c.op, value }
}

function apply() {
  const target = editing.value
  if (!form.value || !target) return
  const c = built(form.value)
  if (target === 'new') {
    draft.value.push(c)
  } else {
    const it = draft.value[target.item]
    if (it && isGroup(it) && target.inner !== null) it.any_of[target.inner] = c
    else draft.value[target.item] = c
  }
  editing.value = null
  form.value = null
  emit('change')
}

function cancel() {
  editing.value = null
  form.value = null
}

function remove(item: number, inner: number | null = null) {
  const it = draft.value[item]
  if (it && isGroup(it) && inner !== null) {
    it.any_of.splice(inner, 1)
    // Tek kosul kalan grup artik bir VEYA degildir.
    const only = it.any_of[0]
    if (it.any_of.length === 1 && only) draft.value[item] = only
    emit('change')
    return
  }
  draft.value.splice(item, 1)
  emit('change')
}

const save = () => emit('save', { conditions: clone(draft.value) })

// errorFor sunucunun "conditions[i]..." yollu hatalarini chip'e baglar.
function errorFor(i: number): string {
  if (!props.errors) return ''
  const prefix = `conditions[${i}]`
  return Object.entries(props.errors)
    .filter(([k]) => k === prefix || k.startsWith(prefix + '.') || k.startsWith(prefix + '['))
    .map(([, v]) => v)
    .join(' ')
}

const isEditing = (item: number, inner: number | null) => {
  const e = editing.value
  return e !== null && e !== 'new' && e.item === item && e.inner === inner
}
</script>

<template>
  <div class="flex flex-col gap-3" data-test="segment-editor">
    <p v-if="draft.length === 0" class="text-sm text-slate-500" data-test="segment-empty">{{ t('rule.empty') }}</p>

    <ul v-else class="flex flex-wrap gap-2">
      <li v-for="(it, i) in draft" :key="i" class="flex flex-col gap-1">
        <div v-if="isGroup(it)" class="flex flex-wrap items-center gap-1 rounded-lg border border-dashed border-slate-300 p-1.5">
          <template v-for="(c, j) in it.any_of" :key="j">
            <span v-if="j > 0" class="text-xs font-semibold text-slate-500">{{ t('rule.or') }}</span>
            <button
              type="button"
              class="rounded-full border px-3 py-1 text-sm"
              :class="isEditing(i, j) ? 'border-indigo-400 bg-indigo-50' : 'border-slate-200 bg-white'"
              :data-test="`chip-${i}-${j}`"
              :disabled="readonly || busy"
              @click="open({ item: i, inner: j }, c)"
            >
              {{ conditionLabel(c) }}
            </button>
            <button
              v-if="!readonly"
              type="button"
              class="text-xs text-slate-400 hover:text-rose-600"
              :aria-label="t('rule.remove')"
              :data-test="`remove-${i}-${j}`"
              :disabled="busy"
              @click="remove(i, j)"
            >
              &times;
            </button>
          </template>
        </div>
        <div v-else class="flex items-center gap-1">
          <button
            type="button"
            class="rounded-full border px-3 py-1 text-sm"
            :class="isEditing(i, null) ? 'border-indigo-400 bg-indigo-50' : 'border-slate-200 bg-white'"
            :data-test="`chip-${i}`"
            :disabled="readonly || busy"
            @click="open({ item: i, inner: null }, it)"
          >
            {{ conditionLabel(it) }}
          </button>
          <button
            v-if="!readonly && draft.length > 1"
            type="button"
            class="text-xs text-slate-400 hover:text-rose-600"
            :aria-label="t('rule.remove')"
            :data-test="`remove-${i}`"
            :disabled="busy"
            @click="remove(i)"
          >
            &times;
          </button>
        </div>
        <small v-if="errorFor(i)" class="text-xs text-rose-700" :data-test="`chip-error-${i}`">{{ errorFor(i) }}</small>
      </li>
    </ul>

    <form
      v-if="form"
      class="flex flex-wrap items-end gap-3 rounded-lg border border-slate-200 bg-slate-50 p-3"
      data-test="chip-form"
      @submit.prevent="apply"
    >
      <label v-if="editing === 'new'" class="flex flex-col gap-1 text-xs">
        <span class="label">{{ t('rule.labels.kind') }}</span>
        <select class="input" data-test="form-kind" :value="form.kind" @change="setKind(($event.target as HTMLSelectElement).value)">
          <option value="attribute">{{ t('rule.kind.attribute') }}</option>
          <option value="event">{{ t('rule.kind.event') }}</option>
        </select>
      </label>

      <template v-if="form.kind === 'attribute'">
        <label class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.field') }}</span>
          <select class="input" data-test="form-field" :value="form.field" @change="setField(($event.target as HTMLSelectElement).value)">
            <option v-for="f in catalog.fields" :key="f.name" :value="f.name">{{ t(`rule.field.${f.name}`) }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.op') }}</span>
          <select class="input" data-test="form-op" :value="form.op" @change="setOp(($event.target as HTMLSelectElement).value)">
            <option v-for="op in fieldOf(form.field)?.ops ?? []" :key="op" :value="op">{{ t(`rule.op.${op}`) }}</option>
          </select>
        </label>
        <template v-if="fieldOf(form.field)?.kind === 'int'">
          <template v-if="form.op === 'between' && Array.isArray(form.value)">
            <label class="flex flex-col gap-1 text-xs">
              <span class="label">{{ t('rule.labels.from') }}</span>
              <input v-model.number="form.value[0]" class="input w-24" type="number" :min="fieldOf(form.field)?.min" :max="fieldOf(form.field)?.max" data-test="form-from" />
            </label>
            <label class="flex flex-col gap-1 text-xs">
              <span class="label">{{ t('rule.labels.to') }}</span>
              <input v-model.number="form.value[1]" class="input w-24" type="number" :min="fieldOf(form.field)?.min" :max="fieldOf(form.field)?.max" data-test="form-to" />
            </label>
          </template>
          <label v-else class="flex flex-col gap-1 text-xs">
            <span class="label">{{ t('rule.labels.value') }}</span>
            <input v-model.number="form.value" class="input w-24" type="number" :min="fieldOf(form.field)?.min" :max="fieldOf(form.field)?.max" data-test="form-number" />
          </label>
        </template>
        <label v-else class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.value') }}</span>
          <select v-if="multi(form.op)" v-model="form.value" class="input" multiple data-test="form-values">
            <option v-for="v in fieldOf(form.field)?.values ?? []" :key="v" :value="v">{{ form.field === 'language' ? t(`rule.language.${v}`) : v }}</option>
          </select>
          <select v-else v-model="form.value" class="input" data-test="form-value">
            <option v-for="v in fieldOf(form.field)?.values ?? []" :key="v" :value="v">{{ form.field === 'language' ? t(`rule.language.${v}`) : v }}</option>
          </select>
        </label>
      </template>

      <template v-else>
        <label class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.event') }}</span>
          <select v-model="form.event" class="input" data-test="form-event">
            <option v-for="ev in catalog.events" :key="ev" :value="ev">{{ t(`rule.event.${ev}`) }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.mode') }}</span>
          <select v-model="form.mode" class="input" data-test="form-mode">
            <option v-for="m in catalog.modes" :key="m" :value="m">{{ t(`rule.mode.${m}`) }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.days') }}</span>
          <input v-model.number="form.within_days" class="input w-24" type="number" :min="catalog.within_days[0]" :max="catalog.within_days[1]" data-test="form-days" />
        </label>
        <label v-if="form.mode === 'did'" class="flex flex-col gap-1 text-xs">
          <span class="label">{{ t('rule.labels.count') }}</span>
          <input v-model.number="form.min_count" class="input w-24" type="number" :min="catalog.min_count[0]" :max="catalog.min_count[1]" data-test="form-count" />
        </label>
      </template>

      <small v-if="formError" class="basis-full text-xs text-rose-700" data-test="form-error">{{ formError }}</small>
      <div class="flex gap-2">
        <button type="button" class="btn btn-secondary" data-test="apply-condition" :disabled="formError !== null" @click="apply">{{ t('rule.apply') }}</button>
        <button type="button" class="btn btn-ghost" data-test="cancel-condition" @click="cancel">{{ t('rule.cancel') }}</button>
      </div>
    </form>

    <div v-if="!readonly" class="flex flex-wrap items-center gap-3">
      <button type="button" class="btn btn-secondary" data-test="add-condition" :disabled="busy || form !== null || leafCount >= catalog.max_conditions" @click="add">{{ t('rule.add') }}</button>
      <template v-if="draft.length > 0">
        <button type="button" class="btn btn-primary" data-test="save-segment" :disabled="busy || !dirty || form !== null" @click="save">{{ t('rule.save') }}</button>
        <small v-if="dirty" class="text-xs text-amber-700" data-test="segment-dirty">{{ t('rule.dirty') }}</small>
      </template>
    </div>
  </div>
</template>
