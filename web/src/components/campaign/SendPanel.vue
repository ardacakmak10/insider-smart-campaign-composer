<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useConfirm, type SummaryRow } from '../../composables/useConfirm'
import { startSummary } from '../../content/summary'
import { t } from '../../i18n'
import { canStop, scheduleBlockReason, startBlockReason } from '../../permissions'
import type { User } from '../../stores/auth'
import type { Campaign } from '../../stores/campaigns'

// SendPanel onaylanmis kampanyanin gonderim kontrolleridir: hemen baslat,
// zamanla (D44), duraklat, devam et ve iptal et (D65). Ilerleme dashboard'dadir.
const props = defineProps<{ user: User; campaign: Campaign; busy: boolean; endedAt: string | null }>()
const emit = defineEmits<{ start: [scheduledAt?: string]; stop: []; pause: []; resume: [] }>()

// Gonderimi kampanyayi yazan baslatir ve zamanlar (D64, D79).
const isOwner = computed(() => props.campaign.created_by === props.user.id)
const startBlock = computed(() => startBlockReason(props.user, props.campaign))
// Duraklat, devam et ve iptal durdurma yetkisiyle ayni kisilere gorunur (D65).
const controls = computed(() => canStop(props.user, props.campaign))
// Tarayicinin yerel saati (datetime-local); gonderirken UTC'ye cevrilir.
const scheduleAt = ref('')
// now 30 sn'de bir ilerler: secilen saat panel acikken gecerse buton pasiflesir.
const now = ref(new Date())
let tick: ReturnType<typeof setInterval> | undefined
onMounted(() => (tick = setInterval(() => (now.value = new Date()), 30_000)))
onUnmounted(() => clearInterval(tick))
const scheduleBlock = computed(() => scheduleBlockReason(scheduleAt.value, now.value))
const { confirm } = useConfirm()
const ask = (body: string, confirmLabel: string, summary?: SummaryRow[], title = t('confirm.title')) =>
  confirm({ title, body, confirmLabel, summary })

const fmt = (iso: string) =>
  new Date(iso).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })

async function start() {
  if (await ask(t('summary.startBody'), t('confirm.start'), startSummary(props.campaign), t('summary.startTitle'))) emit('start')
}

async function schedule() {
  const at = new Date(scheduleAt.value).toISOString()
  if (await ask(t('summary.scheduleBody'), t('confirm.schedule'), startSummary(props.campaign, at), t('summary.scheduleTitle'))) emit('start', at)
}

async function cancelSchedule() {
  if (await ask(t('send.cancelScheduleConfirm'), t('confirm.cancelSchedule'))) emit('stop')
}

async function pause() {
  if (await ask(t('send.pauseConfirm'), t('confirm.pause'))) emit('pause')
}

async function cancel() {
  if (await ask(t('send.cancelConfirm'), t('confirm.stop'))) emit('stop')
}
</script>

<template>
  <section class="card flex flex-col gap-4 p-6" data-test="send-panel">
    <h2 class="text-lg font-semibold">{{ t('send.title') }}</h2>
    <template v-if="campaign.status === 'approved'">
      <p class="text-sm text-slate-500">{{ t('send.ready') }}</p>
      <template v-if="isOwner">
        <div class="flex flex-wrap items-end justify-between gap-3">
          <div v-if="startBlock === null" class="flex flex-wrap items-end gap-2">
            <label class="flex flex-col gap-1.5">
              <span class="label">{{ t('send.scheduleAt') }}</span>
              <input v-model="scheduleAt" class="input w-auto" type="datetime-local" data-test="schedule-at" />
            </label>
            <button type="button" class="btn btn-secondary" data-test="schedule" :disabled="scheduleBlock !== null || busy" @click="schedule">
              {{ t('send.schedule') }}
            </button>
          </div>
          <button type="button" class="btn btn-primary ml-auto" data-test="start" :disabled="startBlock !== null || busy" @click="start">
            {{ t('send.startNow') }}
          </button>
        </div>
        <p v-if="startBlock" class="text-sm text-amber-800" data-test="start-reason">{{ t(startBlock) }}</p>
        <p v-else-if="scheduleBlock" class="text-sm text-amber-800" data-test="schedule-reason">{{ t(scheduleBlock) }}</p>
      </template>
    </template>
    <div v-else-if="campaign.status === 'sending' || campaign.status === 'scheduled'" class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-sm text-indigo-700" data-test="send-state">
        {{ campaign.status === 'scheduled' && campaign.scheduled_at ? t('send.scheduled', { at: fmt(campaign.scheduled_at) }) : t('send.sending') }}
      </p>
      <button v-if="controls && campaign.status === 'scheduled'" type="button" class="btn btn-danger" data-test="stop" :disabled="busy" @click="cancelSchedule">
        {{ t('send.cancelSchedule') }}
      </button>
      <button v-if="controls && campaign.status === 'sending'" type="button" class="btn btn-secondary" data-test="pause" :disabled="busy" @click="pause">
        {{ t('send.pause') }}
      </button>
    </div>
    <div v-else-if="campaign.status === 'paused'" class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-sm text-orange-800" data-test="send-state">{{ t('send.paused') }}</p>
      <div v-if="controls" class="flex gap-2">
        <button type="button" class="btn btn-danger" data-test="cancel" :disabled="busy" @click="cancel">{{ t('send.cancel') }}</button>
        <button type="button" class="btn btn-primary" data-test="resume" :disabled="busy" @click="emit('resume')">{{ t('send.resume') }}</button>
      </div>
    </div>
    <p v-else class="text-sm text-slate-600" data-test="send-state">
      {{ endedAt ? t('send.at', { status: t(`status.${campaign.status}`), at: fmt(endedAt) }) : t(`status.${campaign.status}`) }}
    </p>
  </section>
</template>
