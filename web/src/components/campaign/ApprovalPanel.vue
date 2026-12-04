<script setup lang="ts">
import { computed, ref } from 'vue'
import { t } from '../../i18n'
import { decideBlockReason } from '../../permissions'
import type { User } from '../../stores/auth'
import type { Campaign } from '../../stores/campaigns'

const props = defineProps<{ user: User; campaign: Campaign; busy: boolean }>()
const emit = defineEmits<{ approve: []; reject: [reason: string] }>()

const reason = ref('')
const block = computed(() => decideBlockReason(props.user, props.campaign))
</script>

<template>
  <section class="approval">
    <h2>{{ t('approval.title') }}</h2>
    <p class="muted">{{ t('approval.note') }}</p>
    <textarea v-model="reason" data-test="reject-reason" rows="2" :placeholder="t('approval.reason')" :disabled="block !== null || busy" maxlength="500" />
    <div class="actions">
      <button
        type="button"
        data-test="reject"
        :disabled="block !== null || busy || reason.trim() === ''"
        :title="reason.trim() === '' ? t('approval.reasonRequired') : ''"
        @click="emit('reject', reason.trim())"
      >
        {{ t('approval.reject') }}
      </button>
      <button type="button" class="primary" data-test="approve" :disabled="block !== null || busy" @click="emit('approve')">
        {{ t('approval.approve') }}
      </button>
    </div>
    <p v-if="block" class="reason" data-test="decide-reason">{{ t(block) }}</p>
  </section>
</template>

<style scoped>
.approval { border: 1px solid #c7d2fe; background: #eef2ff; border-radius: 8px; padding: 12px; }
textarea { width: 100%; box-sizing: border-box; font: inherit; }
.actions { display: flex; gap: 8px; justify-content: flex-end; margin-top: 8px; }
.primary { background: #4f46e5; color: #fff; border: 0; border-radius: 6px; padding: 6px 14px; }
.primary:disabled { opacity: 0.5; }
.muted { color: #6b7280; font-size: 13px; }
.reason { color: #92400e; font-size: 13px; }
</style>
