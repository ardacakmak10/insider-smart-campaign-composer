<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { confirmState, resolveConfirm } from '../composables/useConfirm'
import { t } from '../i18n'

// ConfirmDialog useConfirm isteklerini gosterir (D73). Acilinca odak vazgec'tedir:
// yanlislikla Enter onaylamasin. Esc ve arka plan vazgecer.
const cancelBtn = ref<HTMLButtonElement | null>(null)
const okBtn = ref<HTMLButtonElement | null>(null)

const dialog = ref<HTMLElement | null>(null)

// Esc odak nerede olursa olsun vazgecer. Odak pencere disindayken (metne tiklama)
// gelen Tab pencereye geri doner; arkadaki sayfaya gecilmez.
function onKey(e: KeyboardEvent) {
  if (!confirmState.request) return
  if (e.key === 'Escape') {
    resolveConfirm(false)
    return
  }
  if (e.key === 'Tab' && !dialog.value?.contains(document.activeElement)) {
    e.preventDefault()
    cancelBtn.value?.focus()
  }
}
onMounted(() => document.addEventListener('keydown', onKey))
onUnmounted(() => document.removeEventListener('keydown', onKey))

// trap Tab'i iki buton arasinda dondurur; odak arkadaki sayfaya gecmez.
function trap(e: KeyboardEvent) {
  if (e.key !== 'Tab') return
  e.preventDefault()
  const next = document.activeElement === cancelBtn.value ? okBtn.value : cancelBtn.value
  next?.focus()
}

watch(
  () => confirmState.request,
  async (r) => {
    if (r) {
      await nextTick()
      cancelBtn.value?.focus()
    }
  },
  { immediate: true },
)
</script>

<template>
  <div v-if="confirmState.request" class="fixed inset-0 z-50 flex items-center justify-center p-4">
    <div class="absolute inset-0 bg-slate-900/40" data-test="confirm-backdrop" @click="resolveConfirm(false)" />
    <div
      ref="dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="confirm-title"
      class="card relative flex w-full max-w-md flex-col gap-4 p-6"
      data-test="confirm-dialog"
      @keydown="trap"
    >
      <h2 id="confirm-title" class="text-lg font-semibold">{{ confirmState.request.title }}</h2>
      <p v-if="confirmState.request.body" class="text-sm text-slate-700">{{ confirmState.request.body }}</p>
      <dl v-if="confirmState.request.summary?.length" class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm" data-test="confirm-summary">
        <template v-for="row in confirmState.request.summary" :key="row.label">
          <dt class="text-slate-500">{{ row.label }}</dt>
          <dd class="font-medium text-slate-900">{{ row.value }}</dd>
        </template>
      </dl>
      <div class="flex justify-end gap-2">
        <button ref="cancelBtn" type="button" class="btn btn-secondary" data-test="confirm-cancel" @click="resolveConfirm(false)">
          {{ t('confirm.cancel') }}
        </button>
        <button ref="okBtn" type="button" class="btn btn-primary" data-test="confirm-ok" @click="resolveConfirm(true)">
          {{ confirmState.request.confirmLabel }}
        </button>
      </div>
    </div>
  </div>
</template>
