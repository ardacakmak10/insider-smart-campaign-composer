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
  <section class="card flex flex-col gap-4 border-indigo-200 p-6 ring-1 ring-indigo-100">
    <div>
      <h2 class="text-lg font-semibold">{{ t('approval.title') }}</h2>
      <p class="mt-1 text-sm text-slate-500">{{ t('approval.note') }}</p>
    </div>
    <textarea
      v-model="reason"
      class="input disabled:cursor-not-allowed disabled:bg-slate-50"
      data-test="reject-reason"
      rows="2"
      :aria-label="t('approval.reason')"
      :placeholder="t('approval.reason')"
      :disabled="block !== null || busy"
      maxlength="500"
    />
    <div class="flex flex-wrap items-center justify-end gap-2">
      <p v-if="block" id="decide-reason" class="mr-auto text-sm text-amber-800" data-test="decide-reason">{{ t(block) }}</p>
      <button
        type="button"
        class="btn btn-danger"
        data-test="reject"
        :disabled="block !== null || busy || reason.trim() === ''"
        :title="reason.trim() === '' ? t('approval.reasonRequired') : ''"
        :aria-describedby="block ? 'decide-reason' : undefined"
        @click="emit('reject', reason.trim())"
      >
        {{ t('approval.reject') }}
      </button>
      <button
        type="button"
        class="btn btn-primary"
        data-test="approve"
        :disabled="block !== null || busy"
        :aria-describedby="block ? 'decide-reason' : undefined"
        @click="emit('approve')"
      >
        {{ t('approval.approve') }}
      </button>
    </div>
  </section>
</template>
