<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../../i18n'
import { canStop, startBlockReason } from '../../permissions'
import type { User } from '../../stores/auth'
import type { Campaign } from '../../stores/campaigns'

// SendPanel onaylanmis kampanyanin gonderim kontrolleridir. Ilerleme
// (dashboard) plan 07'dedir; burada yalnizca durum, baslat ve durdur var.
const props = defineProps<{ user: User; campaign: Campaign; busy: boolean; endedAt: string | null }>()
const emit = defineEmits<{ start: []; stop: [] }>()

const isApprover = computed(() => props.user.roles.includes('approver'))
const startBlock = computed(() => startBlockReason(props.user, props.campaign))
const stoppable = computed(() => props.campaign.status === 'sending' && canStop(props.user, props.campaign))

const fmt = (iso: string) =>
  new Date(iso).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' })

function start() {
  if (window.confirm(t('send.startConfirm'))) emit('start')
}

function stop() {
  if (window.confirm(t('send.stopConfirm'))) emit('stop')
}
</script>

<template>
  <section class="send" data-test="send-panel">
    <h2>{{ t('send.title') }}</h2>
    <template v-if="campaign.status === 'approved'">
      <p class="muted">{{ t('send.ready') }}</p>
      <div v-if="isApprover" class="actions">
        <button type="button" class="primary" data-test="start" :disabled="startBlock !== null || busy" @click="start">
          {{ t('send.start') }}
        </button>
      </div>
      <p v-if="isApprover && startBlock" class="reason" data-test="start-reason">{{ t(startBlock) }}</p>
    </template>
    <template v-else-if="campaign.status === 'sending'">
      <p class="info" data-test="send-state">{{ t('send.sending') }}</p>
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
.primary { background: #4f46e5; color: #fff; border: 0; border-radius: 6px; padding: 6px 14px; }
.primary:disabled { opacity: 0.5; }
.danger { background: #b91c1c; color: #fff; border: 0; border-radius: 6px; padding: 6px 14px; }
.danger:disabled { opacity: 0.5; }
.muted { color: #6b7280; font-size: 14px; margin: 0; }
.info { color: #15803d; margin: 0; }
.reason { color: #92400e; font-size: 13px; }
</style>
