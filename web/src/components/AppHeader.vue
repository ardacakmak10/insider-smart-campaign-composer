<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { t } from '../i18n'
import { useAuthStore } from '../stores/auth'
import { useConfigStore } from '../stores/config'

const config = useConfigStore()
const auth = useAuthStore()
const router = useRouter()

const roles = computed(() => auth.user?.roles.map((r) => t(`roles.${r}`)).join(', ') ?? '')

async function logout() {
  // Istek basarisiz olsa da kullanici cikmis sayilir (store user'i bosaltir).
  await auth.logout().catch(() => {})
  await router.push('/login')
}
</script>

<template>
  <header class="sticky top-0 z-20 border-b border-slate-200 bg-white/90 backdrop-blur">
    <div class="mx-auto flex h-14 max-w-5xl items-center gap-3 px-6">
      <RouterLink to="/" class="rounded text-sm font-semibold text-slate-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500">
        {{ t('app.product') }}
      </RouterLink>
      <span
        v-if="config.llmMode === 'mock'"
        class="tag-mock rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-medium text-amber-800 ring-1 ring-inset ring-amber-200"
      >{{ t('header.mockTag') }}</span>
      <span class="flex-1" />
      <template v-if="auth.user">
        <span class="hidden text-sm text-slate-600 sm:inline">{{ t('header.user', { name: auth.user.name, roles }) }}</span>
        <button type="button" class="logout btn btn-secondary" @click="logout">{{ t('header.logout') }}</button>
      </template>
    </div>
  </header>
</template>
