<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ApiError } from '../api/client'
import ApprovalPanel from '../components/campaign/ApprovalPanel.vue'
import AudienceBox from '../components/campaign/AudienceBox.vue'
import BriefBox from '../components/campaign/BriefBox.vue'
import ChannelPicker from '../components/campaign/ChannelPicker.vue'
import ContentEditor, { type ContentField, type ContentValues } from '../components/campaign/ContentEditor.vue'
import EventLog from '../components/campaign/EventLog.vue'
import SegmentPanel from '../components/campaign/SegmentPanel.vue'
import SendDashboard from '../components/campaign/SendDashboard.vue'
import SendPanel from '../components/campaign/SendPanel.vue'
import { errorText, t } from '../i18n'
import { canEdit } from '../permissions'
import { useAuthStore } from '../stores/auth'
import type { CampaignEvent, Channel } from '../stores/campaigns'
import { useComposerStore } from '../stores/composer'
import { useConfigStore } from '../stores/config'
import { useDashboardStore } from '../stores/dashboard'

const route = useRoute()
const composer = useComposerStore()
const auth = useAuthStore()
const config = useConfigStore()
const dashboard = useDashboardStore()

const events = ref<CampaignEvent[]>([])
const busy = ref(false)
const error = ref<string | null>(null)
const loadFailed = ref(false)
// Kullanicinin kaydetmedigi degisiklikler; kaydedilince bosalir.
const edits = reactive<Partial<ContentValues> & { name?: string }>({})

const c = computed(() => composer.campaign)
const user = computed(() => auth.user)
const streaming = computed(() => composer.stream === 'streaming' || composer.stream === 'retrying')
const editable = computed(
  () => !!c.value && !!user.value && canEdit(user.value, c.value) && ['draft', 'pending_approval', 'rejected'].includes(c.value.status),
)
const isApprover = computed(() => !!user.value?.roles.includes('approver'))
const unmapped = computed(() => c.value?.unmapped ?? [])
const hasSegment = computed(() => c.value?.segment != null)
const dirty = computed(() => Object.keys(edits).length > 0)
const hasContent = computed(() => !!c.value && (c.value.sms_body !== null || c.value.email_subject !== null || c.value.email_body !== null))
const contentReady = computed(() => hasSegment.value && unmapped.value.length === 0)
const sendStates = ['approved', 'scheduled', 'sending', 'stopped', 'completed']
// Durdurma ya da tamamlanma zamani son ilgili olaydan okunur.
const endedAt = computed(() => {
  const st = c.value?.status
  if (st !== 'stopped' && st !== 'completed') return null
  return [...events.value].reverse().find((e) => e.type === st)?.created_at ?? null
})

const values = computed<ContentValues>(() => {
  const out = { ...composer.live }
  if (!streaming.value) for (const [k, v] of Object.entries(edits)) if (k !== 'name') out[k as ContentField] = v as string
  return out
})

const requiredFields = (chs: Channel[]): ContentField[] =>
  chs.flatMap((ch) => (ch === 'sms' ? ['sms_body' as const] : ['email_subject' as const, 'email_body' as const]))

// submitBlock, "Onaya gonder" neden pasif, kullaniciya tek satirla soyler.
const submitBlock = computed<string | null>(() => {
  const cp = c.value
  if (!cp) return null
  if (cp.status === 'pending_approval') return t('composer.submit.notDraft')
  if (cp.status === 'rejected' && !dirty.value) return t('composer.submit.rejected')
  if (streaming.value) return t('composer.submit.streaming')
  if (dirty.value) return t('composer.submit.dirty')
  if (!hasSegment.value) return t('composer.submit.noSegment')
  if (unmapped.value.length > 0) return t('composer.submit.unmapped', { n: unmapped.value.length })
  if (requiredFields(cp.channels).some((f) => !cp[f])) return t('composer.submit.noContent')
  if (cp.content_errors?.length) return t('composer.submit.invalid')
  if (cp.content_stale) return t('composer.submit.stale')
  return null
})

async function refreshEvents() {
  try {
    events.value = await composer.events()
  } catch {
    // Gecmis yuklenemezse ekran yine calisir.
  }
}

async function run(fn: () => Promise<unknown>) {
  busy.value = true
  error.value = null
  try {
    await fn()
  } catch (e) {
    error.value = describe(e)
    // Durum baska biri tarafindan degistiyse (or. diger approver once basladi)
    // ekran eski durumu ve eski butonlari gostermesin.
    if (e instanceof ApiError && e.code === 'invalid_state' && c.value) {
      await composer.load(c.value.id).catch(() => undefined)
    }
  } finally {
    busy.value = false
    void refreshEvents()
  }
}

// describe, submit_blocked'da ilk nedeni, digerlerinde errors.<code> metnini verir.
// render_too_long ve audience_empty'de hangi alan ya da kanal oldugu eklenir.
function describe(e: unknown): string {
  if (e instanceof ApiError && e.code === 'render_too_long') {
    const parts = Object.entries(e.fields).map(([f, v]) => `${t(`composer.content.${f}`)}: ${v}`)
    return parts.length ? `${errorText(e)} (${parts.join(', ')})` : errorText(e)
  }
  if (e instanceof ApiError && e.code === 'audience_empty') {
    const chs = Object.keys(e.fields).map((f) => t(`channels.${f.split('.')[1] ?? ''}`))
    return chs.length ? `${errorText(e)} (${chs.join(', ')})` : errorText(e)
  }
  if (e instanceof ApiError && e.code === 'submit_blocked') {
    const [field, code] = Object.entries(e.fields)[0] ?? []
    if (field && code) {
      const key = `submitBlocked.${field.split('.')[0]}.${code}`
      const text = t(key, { channel: t(`channels.${field.split('.')[1] ?? ''}`) })
      if (text !== key) return text
    }
  }
  return errorText(e)
}

function clearEdits() {
  for (const k of Object.keys(edits)) delete edits[k as keyof typeof edits]
}

const save = () => run(async () => {
  await composer.patch({ ...edits } as Record<string, string>)
  clearEdits()
})

const setChannels = (chs: Channel[]) => run(() => composer.patch({ channels: chs }))

const generateSegment = (brief: string) => run(async () => {
  if (brief !== c.value?.brief) await composer.patch({ brief })
  await composer.generateSegment()
})

const accept = (i: number) => run(() => composer.acceptSuggestion(i))

// Sayfadan cikilinca suren akis iptal edilir (bir sonraki kampanyaya yazmasin).
let streamCtrl: AbortController | null = null
onBeforeUnmount(() => streamCtrl?.abort())

async function generateContent() {
  error.value = null
  clearEdits()
  streamCtrl = new AbortController()
  await composer.generateContent(streamCtrl.signal)
  if (!streamCtrl.signal.aborted) void refreshEvents()
}

// edit, kayitli degerden farkli olani duzenleme sayar; ayni degere donen alan
// duzenlemeden cikar (degismeyen kayit onay bekleyen kampanyayi taslaga cekmesin).
function edit(field: ContentField | 'name', value: string) {
  const stored = c.value?.[field] ?? ''
  if (value === stored) delete edits[field]
  else edits[field] = value
}

const confirmContent = () => run(() => composer.confirmContent())
const submit = () => run(() => composer.submit())
const approve = () => run(() => composer.approve())
const reject = (reason: string) => run(() => composer.reject(reason))
const start = (scheduledAt?: string) => run(() => composer.start(scheduledAt))
const stop = () => run(() => composer.stop())

// Gonderim baslayinca canli ozet acilir; sayfadan cikinca kapanir.
// scheduled da izlenir: saat gelince ozetin durumu degisir ve kampanya yeniden yuklenir.
const liveStates = ['scheduled', 'sending', 'stopped', 'completed']
let liveFor: number | null = null
// Kaynak yalnizca bu sayfanin kampanyasidir: store'da onceki ziyaretten kalan kampanya
// ayniysa immediate ile hemen baglanilir, baskasiysa yuklenmesi beklenir.
watch(
  () => (c.value && c.value.id === Number(route.params.id) && liveStates.includes(c.value.status) ? c.value.id : null),
  (id) => {
    if (id !== null && id !== liveFor) dashboard.connect(id)
    if (id === null && liveFor !== null) dashboard.disconnect()
    liveFor = id
  },
  { immediate: true },
)
onBeforeUnmount(() => dashboard.disconnect())

// Ozetteki durum ekrandakinden farkliysa (gonderim bitti, biri durdurdu)
// kampanya yeniden yuklenir: durum etiketi ve baslat/durdur paneli guncellenir.
watch(
  () => dashboard.stats?.status,
  async (st) => {
    if (!st || !c.value || st === c.value.status) return
    await composer.load(c.value.id).catch(() => undefined)
    void refreshEvents()
  },
)

onMounted(async () => {
  try {
    await composer.load(Number(route.params.id))
    await refreshEvents()
  } catch (e) {
    loadFailed.value = true
    error.value = errorText(e)
  }
})
</script>

<template>
  <main class="campaign">
    <RouterLink to="/" class="back">{{ t('composer.back') }}</RouterLink>
    <p v-if="loadFailed" role="alert" class="error">{{ error }}</p>
    <template v-else-if="c && user">
      <div class="title">
        <input
          v-if="editable"
          :value="edits.name ?? c.name"
          data-test="name"
          :placeholder="t('composer.name')"
          :aria-label="t('composer.name')"
          @input="edit('name', ($event.target as HTMLInputElement).value)"
        />
        <h1 v-else>{{ c.name || t('list.untitled') }}</h1>
        <span class="status">{{ t(`status.${c.status}`) }}</span>
        <span class="owner">{{ c.created_by_name }}</span>
      </div>
      <p v-if="!editable" class="muted">{{ t('composer.readonly') }}</p>
      <p v-if="c.status === 'rejected' && c.rejection_reason" class="rejected">
        {{ t('approval.rejected', { reason: c.rejection_reason }) }}
      </p>

      <template v-if="c.status !== 'scheduled'">
        <SendDashboard v-if="dashboard.stats" :stats="dashboard.stats" :connection="dashboard.connection" />
        <p v-else-if="liveStates.includes(c.status)" class="muted">{{ t('dashboard.waiting') }}</p>
      </template>

      <div class="columns">
        <div class="col">
          <ChannelPicker :model-value="c.channels" :readonly="!editable || busy || streaming" @update:model-value="setChannels" />
          <BriefBox
            :brief="c.brief"
            :readonly="!editable"
            :busy="busy || streaming"
            :has-work="hasSegment || hasContent"
            :examples="config.demoBriefs"
            @generate="generateSegment"
          />
          <SegmentPanel
            :description="c.segment_description"
            :has-segment="hasSegment"
            :unmapped="unmapped"
            :readonly="!editable"
            :busy="busy || streaming"
            @accept="accept"
          />
          <AudienceBox :channels="c.channels" :counts="c.audience?.channels ?? null" />
          <EventLog :events="events" />
        </div>

        <div class="col">
          <section class="content">
            <div class="content-head">
              <h2>{{ t('composer.content.title') }}</h2>
              <button
                v-if="editable"
                type="button"
                data-test="generate-content"
                :disabled="busy || streaming || !contentReady"
                :title="contentReady ? '' : t('composer.content.needsSegment')"
                @click="generateContent"
              >
                {{ hasContent ? t('composer.content.regenerate') : t('composer.content.generate') }}
              </button>
            </div>
            <p v-if="composer.stream === 'streaming'" class="info">{{ t('composer.content.streaming') }}</p>
            <p v-if="composer.stream === 'retrying'" class="info">{{ t('composer.content.retrying') }}</p>
            <p v-if="composer.stream === 'error'" role="alert" class="error">{{ composer.streamError }}</p>
            <div v-if="c.content_stale && !streaming" class="stale">
              <span>{{ t('composer.content.stale') }}</span>
              <template v-if="editable">
                <button type="button" data-test="regenerate" :disabled="busy" @click="generateContent">
                  {{ t('composer.content.regenerate') }}
                </button>
                <button type="button" data-test="still-valid" :disabled="busy" @click="confirmContent">
                  {{ t('composer.content.stillValid') }}
                </button>
              </template>
            </div>
            <ContentEditor
              :channels="c.channels"
              :values="values"
              :max="c.placeholder_max"
              :readonly="!editable || streaming"
              :errors="streaming ? null : c.content_errors"
              @update:field="edit"
            />
          </section>

          <ApprovalPanel
            v-if="isApprover && c.status === 'pending_approval'"
            :user="user"
            :campaign="c"
            :busy="busy"
            @approve="approve"
            @reject="reject"
          />
          <SendPanel
            v-if="sendStates.includes(c.status)"
            :user="user"
            :campaign="c"
            :busy="busy"
            :ended-at="endedAt"
            @start="start"
            @stop="stop"
          />
        </div>
      </div>

      <footer v-if="editable" class="bar">
        <p v-if="error" role="alert" class="error">{{ error }}</p>
        <span v-else-if="submitBlock" class="reason" data-test="submit-reason">{{ submitBlock }}</span>
        <span class="spacer" />
        <button type="button" data-test="save" :disabled="!dirty || busy || streaming" @click="save">
          {{ t('composer.content.save') }}
        </button>
        <button type="button" class="primary" data-test="submit" :disabled="submitBlock !== null || busy" @click="submit">
          {{ t('composer.submit.button') }}
        </button>
      </footer>
      <p v-else-if="error" role="alert" class="error">{{ error }}</p>
    </template>
  </main>
</template>

<style scoped>
.campaign { padding: 16px 24px 96px; max-width: 1200px; margin: 0 auto; }
.back { font-size: 14px; color: #4f46e5; }
.title { display: flex; align-items: center; gap: 12px; margin: 8px 0; }
.title input { font-size: 20px; font-weight: 600; flex: 1; padding: 4px 8px; }
.status { font-size: 12px; padding: 2px 8px; border-radius: 999px; background: #f3f4f6; }
.owner { color: #6b7280; font-size: 14px; }
.columns { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; }
@media (max-width: 900px) { .columns { grid-template-columns: 1fr; } }
.col { display: flex; flex-direction: column; gap: 16px; }
.col :deep(h2) { font-size: 15px; margin: 0 0 6px; }
.content-head { display: flex; justify-content: space-between; align-items: center; }
.stale { display: flex; gap: 8px; align-items: center; padding: 8px 12px; background: #fffbeb; border: 1px solid #fcd34d; border-radius: 6px; margin-bottom: 8px; }
.info { color: #4f46e5; }
.error { color: #b91c1c; margin: 0; }
.rejected { color: #991b1b; }
.muted { color: #6b7280; }
.bar { position: fixed; left: 0; right: 0; bottom: 0; display: flex; gap: 8px; align-items: center; padding: 12px 24px; background: #fff; border-top: 1px solid #e5e7eb; }
.spacer { flex: 1; }
.reason { color: #92400e; font-size: 14px; }
.primary { background: #4f46e5; color: #fff; border: 0; border-radius: 6px; padding: 8px 14px; }
.primary:disabled { opacity: 0.5; }
</style>
