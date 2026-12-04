<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { t } from '../../i18n'
import { canStop, scheduleBlockReason, startBlockReason } from '../../permissions'
import type { User } from '../../stores/auth'
import type { Campaign } from '../../stores/campaigns'

// SendPanel onaylanmis kampanyanin gonderim kontrolleridir: hemen baslat,
// zamanla (D44) ve durdur. Ilerleme dashboard'dadir.
const props = defineProps<{ user: User; campaign: Campaign; busy: boolean; endedAt: string | null }>()
const emit = defineEmits<{ start: [scheduledAt?: string]; stop: [] }>()

const isApprover = computed(() => props.user.roles.includes('approver'))
const startBlock = computed(() => startBlockReason(props.user, props.campaign))
const stoppable = computed(
  () => ['sending', 'scheduled'].includes(props.campaign.status) && canStop(props.user, props.campaign),
)
// Tarayicinin yerel saati (datetime-local); gonderirken UTC'ye cevrilir.
const scheduleAt = ref('')
// now 30 sn'de bir ilerler: secilen saat panel acikken gecerse buton pasiflesir.
const now = ref(new Date())
let tick: ReturnType<typeof setInterval> | undefined
onMounted(() => (tick = setInterval(() => (now.value = new Date()), 30_000)))
onUnmounted(() => clearInterval(tick))
const scheduleBlock = computed(() => scheduleBlockReason(scheduleAt.value, now.value))

const fmt = (iso: string) =>
  new Date(iso).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })

function start() {
  if (window.confirm(t('send.startConfirm'))) emit('start')
}

function schedule() {
  if (window.confirm(t('send.scheduleConfirm'))) emit('start', new Date(scheduleAt.value).toISOString())
}

function stop() {
  // Zamanlanmis kampanyada henuz mesaj gitmedi; uyari ona gore.
  const key = props.campaign.status === 'scheduled' ? 'send.cancelScheduleConfirm' : 'send.stopConfirm'
  if (window.confirm(t(key))) emit('stop')
}
</script>

<template>
  <section class="send" data-test="send-panel">
    <h2>{{ t('send.title') }}</h2>
    <template v-if="campaign.status === 'approved'">
      <p class="muted">{{ t('send.ready') }}</p>
      <template v-if="isApprover">
        <div class="actions">
          <button type="button" class="primary" data-test="start" :disabled="startBlock !== null || busy" @click="start">
            {{ t('send.startNow') }}
          </button>
        </div>
        <div v-if="startBlock === null" class="schedule">
          <label>
            {{ t('send.scheduleAt') }}
            <input v-model="scheduleAt" type="datetime-local" data-test="schedule-at" />
          </label>
          <button type="button" data-test="schedule" :disabled="scheduleBlock !== null || busy" @click="schedule">
            {{ t('send.schedule') }}
          </button>
        </div>
        <p v-if="startBlock" class="reason" data-test="start-reason">{{ t(startBlock) }}</p>
        <p v-else-if="scheduleBlock" class="reason" data-test="schedule-reason">{{ t(scheduleBlock) }}</p>
      </template>
    </template>
    <template v-else-if="campaign.status === 'sending' || campaign.status === 'scheduled'">
      <p class="info" data-test="send-state">
        {{ campaign.status === 'scheduled' && campaign.scheduled_at ? t('send.scheduled', { at: fmt(campaign.scheduled_at) }) : t('send.sending') }}
      </p>
      <div v-if="stoppable" class="actions">
        <button type="button" class="danger" data-test="stop" :disabled="busy" @click="stop">{{ t('send.stop') }}</button>
      </div>
    </template>
    <p v-else class="muted" data-test="send-state">
      {{ endedAt ? t('send.at', { status: t(`status.${campaign.status}`), at: fmt(endedAt) }) : t(`status.${campaign.status}`) }}
    </p>
  </section>
</template>

<style scoped>
.send { border: 1px solid #bbf7d0; background: #f0fdf4; border-radius: 8px; padding: 12px; }
.actions { display: flex; justify-content: flex-end; margin-top: 8px; }
.schedule { display: flex; justify-content: flex-end; align-items: center; gap: 8px; margin-top: 8px; font-size: 14px; }
.schedule label { display: flex; align-items: center; gap: 6px; }
.primary { background: #4f46e5; color: #fff; border: 0; border-radius: 6px; padding: 6px 14px; }
.primary:disabled { opacity: 0.5; }
.danger { background: #b91c1c; color: #fff; border: 0; border-radius: 6px; padding: 6px 14px; }
.danger:disabled { opacity: 0.5; }
.muted { color: #6b7280; font-size: 14px; margin: 0; }
.info { color: #15803d; margin: 0; }
.reason { color: #92400e; font-size: 13px; }
</style>
