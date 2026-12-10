<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ApiError } from '../api/client'
import AudienceBox from '../components/campaign/AudienceBox.vue'
import BriefBox from '../components/campaign/BriefBox.vue'
import ChannelPicker from '../components/campaign/ChannelPicker.vue'
import ContentEditor from '../components/campaign/ContentEditor.vue'
import EventLog from '../components/campaign/EventLog.vue'
import SegmentEditor from '../components/campaign/SegmentEditor.vue'
import SegmentPanel from '../components/campaign/SegmentPanel.vue'
import type { SegmentRule } from '../segment/conditions'
import SendDashboard from '../components/campaign/SendDashboard.vue'
import SendPanel from '../components/campaign/SendPanel.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { errorText, t } from '../i18n'
import { canEdit } from '../permissions'
import { useAuthStore } from '../stores/auth'
import type { CampaignEvent, Channel } from '../stores/campaigns'
import { type ContentPath, type EditFields, fieldValue, languages, missingContent, parsePath, useComposerStore } from '../stores/composer'
import { useConfigStore } from '../stores/config'
import { useConfirm } from '../composables/useConfirm'
import { approveSummary, withEdits } from '../content/summary'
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
// Icerik anahtarlari slot onekli yoldur: tr.sms_body (D66), tr.B.sms_body (D67).
// ab_test A/B anahtaridir; diger duzenlemeler gibi kaydedilir.
const edits = reactive<Partial<Record<ContentPath, string>> & { name?: string; ab_test?: boolean }>({})

const c = computed(() => composer.campaign)
const user = computed(() => auth.user)
const streaming = computed(() => composer.stream === 'streaming' || composer.stream === 'retrying')
const editable = computed(
  () => !!c.value && !!user.value && canEdit(user.value, c.value) && ['draft', 'pending_approval', 'rejected'].includes(c.value.status),
)
const unmapped = computed(() => c.value?.unmapped ?? [])
const hasSegment = computed(() => c.value?.segment != null)
const dirty = computed(() => Object.keys(edits).length > 0)
const hasContent = computed(() => !!c.value && !!c.value.contents?.length)
const sendStates = ['approved', 'scheduled', 'sending', 'paused', 'stopped', 'completed']
// Durdurma ya da tamamlanma zamani son ilgili olaydan okunur.
const endedAt = computed(() => {
  const st = c.value?.status
  if (st !== 'stopped' && st !== 'completed') return null
  return [...events.value].reverse().find((e) => e.type === st)?.created_at ?? null
})

const values = computed<Partial<Record<string, string | null>>>(() => {
  const out: Partial<Record<string, string | null>> = { ...composer.live }
  if (!streaming.value) for (const [k, v] of Object.entries(edits)) if (parsePath(k)) out[k] = v as string
  return out
})

// ab ekrandaki A/B durumudur: kaydedilmemis anahtar kayitliyi gecer.
const ab = computed(() => edits.ab_test ?? c.value?.ab_test ?? false)

// setAB A/B anahtarini duzenleme sayar; kapatinca kaydedilmemis B duzenlemeleri atilir.
// Taslakta hemen, onay bekleyende butonla kaydedilir (autosave yalnizca taslakta calisir).
function setAB(on: boolean) {
  if (on === (c.value?.ab_test ?? false)) delete edits.ab_test
  else edits.ab_test = on
  if (!on) for (const k of Object.keys(edits)) if (parsePath(k)?.[2] === 'B') delete edits[k as ContentPath]
  autosave()
}

// Kitleden dusen dilin kaydedilmemis duzenlemesi atilir; kalsa her kayit 422 alirdi.
watch(() => (c.value ? languages(c.value) : []), (langs) => {
  for (const k of Object.keys(edits)) {
    const p = parsePath(k)
    if (p && !langs.includes(p[0])) delete edits[k as ContentPath]
  }
})

// Brief kutusundaki metin; kampanya yuklenince ya da degisince ondan okunur.
const brief = ref('')
watch(() => c.value?.brief, (b) => (brief.value = b ?? ''), { immediate: true })
const briefChanged = computed(() => !!c.value && brief.value !== (c.value.brief ?? ''))

// sendBlock, Onayla butonunun neden pasif oldugunu tek satirla soyler. Onay
// bekleyen kampanya engel degildir: yarim kalan onay buradan tamamlanir (D64).
const sendBlock = computed<string | null>(() => {
  const cp = c.value
  if (!cp) return null
  const changed = dirty.value || briefChanged.value
  // Sunucu onayi approver rolu olmadan reddeder; buton yarim onayda takilmasin.
  if (!user.value?.roles.includes('approver')) return t('composer.send.notApprover')
  if (cp.status === 'rejected' && !changed) return t('composer.submit.rejected')
  // Brief yalnizca Generate'le kaydedilir; eski brief'in icerigi gonderilmez.
  if (briefChanged.value) return t('composer.send.briefChanged')
  if (busy.value || streaming.value) return composer.step === 'sending' ? t('composer.send.sending') : t('composer.send.busy')
  if (unmapped.value.length > 0) return t('composer.submit.unmapped', { n: unmapped.value.length })
  // Kaydedilmemis A/B anahtari ve metinler de sayilir: bos B'yle Onayla kaydetmeye gitmesin.
  if (!hasSegment.value || missingContent(cp, edits)) return t('composer.send.notGenerated')
  if (!dirty.value && cp.content_errors?.length) return t('composer.submit.invalid')
  if (cp.content_stale) return t('composer.send.stale')
  return null
})

// Generate'in adim yazisi; gonderim adimi alt cubukta yazar.
const progress = computed(() =>
  composer.step === 'idle' || composer.step === 'sending' ? null : t(`composer.generate.${composer.step}`))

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
    // Durum baska bir sekmede ya da istekte degistiyse (or. kampanya zaten baslatildi)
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
    // Alan yolu slot onekli gelir (tr.sms_body, tr.B.sms_body); iki dilde etikete dil,
    // B'de varyant eklenir: "SMS metni (English, B)".
    const many = !!c.value && languages(c.value).length > 1
    const parts = Object.entries(e.fields).map(([f, v]) => {
      const p = parsePath(f)
      const label = t(`composer.content.${p ? p[1] : f}`)
      const notes = [many && p ? t(`composer.content.languages.${p[0]}`) : '', p?.[2] === 'B' ? 'B' : ''].filter(Boolean)
      return `${notes.length ? `${label} (${notes.join(', ')})` : label}: ${v}`
    })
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

const setChannels = (chs: Channel[]) => run(async () => {
  await pendingSave
  await composer.patch({ channels: chs })
})

// Sayfadan cikilinca suren akis iptal edilir (bir sonraki kampanyaya yazmasin).
// left sayfadan cikildigini tutar: sonradan donen bir cevap yeni bir akis baslatmasin.
let streamCtrl: AbortController | null = null
let left = false
onBeforeUnmount(() => {
  left = true
  streamCtrl?.abort()
})

// flow Generate'in akisidir: kaydet, kitle, icerik; onaya gondermez (D63).
function flow() {
  return guarded((sent, signal) => composer.generate({ ...sent, brief: brief.value } as EditFields, signal))
}

// guarded bekleyen kaydi bekler, kalan duzenlemeyle fn'i calistirir ve gonderilen
// duzenlemeyi birakir. Kontrolcu beklemeden once kurulur: bekleme sirasinda sayfadan
// cikilirsa istek gitmez.
async function guarded(fn: (sent: EditFields, signal: AbortSignal) => Promise<unknown>) {
  if (left) return
  const ctrl = (streamCtrl = new AbortController())
  await pendingSave
  if (ctrl.signal.aborted) return
  const sent = { ...edits }
  try {
    await fn(sent as EditFields, ctrl.signal)
  } finally {
    // Gonderilen duzenleme kaydedildi ya da yerine yenisi uretildi; ekranda eskisi kalmasin.
    dropSent(sent)
  }
}

// dropSent yalnizca degeri gonderildigi gibi kalan duzenlemeleri siler.
function dropSent(sent: Record<string, unknown>) {
  for (const [k, v] of Object.entries(sent)) if (edits[k as keyof typeof edits] === v) delete edits[k as keyof typeof edits]
}

const { confirm } = useConfirm()
const ask = (body: string, confirmLabel: string) => confirm({ title: t('confirm.title'), body, confirmLabel })

async function generate() {
  // Var olan kitle ve icerik yeni brief'le yeniden uretilir; ayni brief'te yalnizca
  // icerik yenilenir ve elle yapilan duzeltme kaybolur. Ikisinde de once sorulur (D73).
  if (briefChanged.value) {
    if ((hasSegment.value || hasContent.value) && !(await ask(t('composer.brief.replaceConfirm'), t('confirm.regenerate')))) return
  } else if (hasContent.value && !(await ask(t('composer.generate.regenerateConfirm'), t('confirm.regenerate')))) return
  void run(flow)
}

// Onayla once ozet gosteren pencereyle sorar (D73); ozet ekranda gorunen (gonderilecek)
// icerikten kurulur.
async function send() {
  const cur = c.value
  if (!cur) return
  const ok = await confirm({ title: t('summary.approveTitle'), body: t('summary.approveBody'), confirmLabel: t('confirm.approve'), summary: approveSummary(withEdits(cur, values.value, ab.value)) })
  if (ok) await run(() => guarded((sent, signal) => composer.send(sent, signal)))
}

// Kural elle kaydedilir (D72). rule_invalid'in alan hatalari ilgili chip'in altinda
// gosterilir; genel mesaj her hatada oldugu gibi ust kisimdadir.
const ruleErrors = ref<Record<string, string> | null>(null)
const saveRule = (rule: SegmentRule) => run(async () => {
  await pendingSave
  ruleErrors.value = null
  try {
    await composer.saveSegment(rule)
  } catch (e) {
    if (e instanceof ApiError && e.code === 'rule_invalid') ruleErrors.value = e.fields
    throw e
  }
})

// Anlasilmayan ifade kuralda karsilaninca acikca kapatilir (D72, D5).
async function dismiss(i: number) {
  const phrase = unmapped.value[i]?.phrase ?? ''
  if (!(await ask(t('composer.segment.dismissConfirm', { phrase }), t('confirm.dismiss')))) return
  await run(async () => {
    await pendingSave
    await composer.dismissUnmapped(i)
  })
}

// Oneri kabul edilince anlasilmayan kalmadiysa icerik kendiliginden uretilir; onaya gitmez.
const accept = (i: number) => run(async () => {
  await pendingSave
  await composer.acceptSuggestion(i)
  if (unmapped.value.length === 0) await flow()
})

// autosave alandan cikinca duzenlemeyi kaydeder; butonu pasiflestirmez. Kayitlar
// sirayla gider ve akis bekleyen kaydi bekler: ayni version'la iki istek gitmez.
// Kayit surerken yazilan karakter kaybolmasin diye yalnizca degeri ayni kalan alan duzenlemeden cikar.
let pendingSave: Promise<void> = Promise.resolve()
// Reddedilen ya da onay bekleyen kampanyada kaydetmek onu taslaga ceker ve ret gerekcesini
// siler; orada duzenleme butona basilinca gonderilir.
function autosave() {
  if (!editable.value || busy.value || streaming.value || !dirty.value || c.value?.status !== 'draft') return
  const id = c.value.id
  pendingSave = pendingSave.then(async () => {
    // Siradaki kayit, sirasi geldiginde kalan duzenlemeyi alir; kalmadiysa ya da
    // ekranda baska bir kampanya varsa istek gitmez.
    if (!dirty.value || composer.campaign?.id !== id) return
    const snap = { ...edits }
    try {
      await composer.patch(snap as EditFields)
      dropSent(snap)
    } catch (e) {
      error.value = describe(e)
    }
  })
}

// edit, kayitli degerden farkli olani duzenleme sayar; ayni degere donen alan
// duzenlemeden cikar (degismeyen kayit onay bekleyen kampanyayi taslaga cekmesin).
function edit(field: string, value: string) {
  const p = parsePath(field)
  if (field !== 'name' && !p) return
  const key = field as ContentPath | 'name'
  const stored = (c.value && (p ? fieldValue(c.value, p[0], p[1], p[2]) : c.value.name)) ?? ''
  if (value === stored) delete edits[key]
  else edits[key] = value
}

const start = (scheduledAt?: string) => run(() => composer.start(scheduledAt))
const stop = () => run(() => composer.stop())
const pause = () => run(() => composer.pause())
const resume = () => run(() => composer.resume())

// Gonderim baslayinca canli ozet acilir; sayfadan cikinca kapanir.
// scheduled da izlenir: saat gelince ozetin durumu degisir ve kampanya yeniden yuklenir.
const liveStates = ['scheduled', 'sending', 'paused', 'stopped', 'completed']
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
  <main class="mx-auto max-w-3xl px-6 pt-6 pb-32">
    <RouterLink to="/" class="link text-sm">{{ t('composer.back') }}</RouterLink>
    <p v-if="loadFailed" role="alert" class="mt-4 text-sm text-rose-700">{{ error }}</p>
    <template v-else-if="c && user">
      <div class="mt-3 flex flex-wrap items-center gap-3">
        <h1 class="sr-only">{{ c.name || t('list.untitled') }}</h1>
        <StatusBadge :status="c.status" />
        <span class="text-sm text-slate-500">{{ c.created_by_name }}</span>
      </div>
      <p v-if="!editable" class="mt-2 text-sm text-slate-500">{{ t('composer.readonly') }}</p>
      <p v-if="c.status === 'rejected' && c.rejection_reason" class="mt-3 rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
        {{ t('approval.rejected', { reason: c.rejection_reason }) }}
      </p>

      <div class="mt-4 flex flex-col gap-5">
        <template v-if="c.status !== 'scheduled'">
          <SendDashboard v-if="dashboard.stats" :stats="dashboard.stats" :connection="dashboard.connection" />
          <p v-else-if="liveStates.includes(c.status)" class="text-sm text-slate-500">{{ t('dashboard.waiting') }}</p>
        </template>

        <BriefBox
          v-model="brief"
          :readonly="!editable"
          :busy="busy || streaming"
          :examples="config.demoBriefs"
          :progress="progress"
          @generate="generate"
        >
          <ChannelPicker :model-value="c.channels" :readonly="!editable || busy || streaming" @update:model-value="setChannels" />
        </BriefBox>

        <p v-if="!hasSegment" class="px-1 text-sm text-slate-500">{{ t('composer.segment.none') }}</p>

        <section v-if="hasSegment || c.name" class="card flex flex-col gap-2 p-6">
          <label for="campaign-name" class="text-lg font-semibold">{{ t('composer.name') }}</label>
          <input
            v-if="editable"
            id="campaign-name"
            class="input"
            :value="edits.name ?? c.name"
            data-test="name"
            :readonly="busy || streaming"
            @input="edit('name', ($event.target as HTMLInputElement).value)"
            @change="autosave"
          />
          <p v-else id="campaign-name" class="text-sm text-slate-800">{{ c.name || t('list.untitled') }}</p>
        </section>

        <section v-if="hasSegment || editable" class="card flex flex-col gap-5 p-6">
          <h2 class="text-lg font-semibold">{{ t('composer.audience.title') }}</h2>
          <SegmentPanel
            v-if="hasSegment || unmapped.length"
            :description="c.segment_description"
            :has-segment="hasSegment"
            :unmapped="unmapped"
            :readonly="!editable"
            :busy="busy || streaming"
            @accept="accept"
            @dismiss="dismiss"
          />
          <SegmentEditor
            v-if="config.segmentCatalog"
            :rule="(c.segment as SegmentRule | null)"
            :catalog="config.segmentCatalog"
            :readonly="!editable"
            :busy="busy || streaming"
            :errors="ruleErrors"
            @save="saveRule"
          />
          <AudienceBox v-if="hasSegment" :channels="c.channels" :counts="c.audience?.channels ?? null" />
        </section>

        <section v-if="hasSegment || hasContent || streaming" class="card flex flex-col gap-4 p-6">
          <h2 class="text-lg font-semibold">{{ t('composer.content.title') }}</h2>
          <div aria-live="polite" class="empty:hidden">
            <p v-if="composer.stream === 'streaming'" class="text-sm text-indigo-700">{{ t('composer.content.streaming') }}</p>
            <p v-else-if="composer.stream === 'retrying'" class="text-sm text-indigo-700">{{ t('composer.content.retrying') }}</p>
          </div>
          <p v-if="composer.stream === 'error'" role="alert" class="text-sm text-rose-700">{{ composer.streamError }}</p>
          <p v-if="c.content_stale && !streaming" class="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
            {{ t('composer.content.stale') }}
          </p>
          <ContentEditor
            :channels="c.channels"
            :languages="languages(c)"
            :counts="c.audience?.channels ?? null"
            :values="values"
            :ab="ab"
            :max="c.placeholder_max"
            :readonly="!editable || streaming || busy"
            :errors="streaming ? null : c.content_errors"
            @update:field="edit"
            @update:ab="setAB"
            @commit="autosave"
          />
        </section>

        <SendPanel
          v-if="sendStates.includes(c.status)"
          :user="user"
          :campaign="c"
          :busy="busy"
          :ended-at="endedAt"
          @start="start"
          @stop="stop"
          @pause="pause"
          @resume="resume"
        />
        <EventLog :events="events" />
      </div>

      <footer v-if="editable" class="fixed inset-x-0 bottom-0 z-10 border-t border-slate-200 bg-white/95 backdrop-blur">
        <div class="mx-auto flex max-w-3xl items-center gap-4 px-6 py-3">
          <p v-if="error" role="alert" class="text-sm text-rose-700">{{ error }}</p>
          <div v-else data-test="submit-live" aria-live="polite">
            <span v-if="sendBlock" id="send-reason" class="text-sm text-slate-600" data-test="submit-reason">{{ sendBlock }}</span>
            <span v-else class="text-sm text-slate-500" data-test="submit-hint">{{ t('composer.send.locks') }}</span>
          </div>
          <span class="flex-1" />
          <button
            type="button"
            class="btn btn-primary"
            data-test="submit"
            :disabled="sendBlock !== null"
            :aria-describedby="sendBlock && !error ? 'send-reason' : undefined"
            @click="send"
          >
            {{ t('composer.send.button') }}
          </button>
        </div>
      </footer>
      <p v-else-if="error" role="alert" class="mt-4 text-sm text-rose-700">{{ error }}</p>
    </template>
  </main>
</template>
