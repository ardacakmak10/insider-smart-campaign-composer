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
  <header class="app-header">
    <span class="product">{{ t('app.product') }}</span>
    <span v-if="config.llmMode === 'mock'" class="tag-mock">{{ t('header.mockTag') }}</span>
    <span class="spacer" />
    <template v-if="auth.user">
      <span class="user">{{ t('header.user', { name: auth.user.name, roles }) }}</span>
      <button type="button" class="logout" @click="logout">{{ t('header.logout') }}</button>
    </template>
  </header>
</template>

<style scoped>
.app-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 24px;
  border-bottom: 1px solid #e5e7eb;
  background: #fff;
}
.product {
  font-weight: 600;
}
.tag-mock {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 999px;
  background: #fef3c7;
  color: #92400e;
}
.spacer {
  flex: 1;
}
.user {
  font-size: 14px;
  color: #374151;
}
.logout {
  padding: 4px 10px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  background: #fff;
  font: inherit;
  font-size: 14px;
  cursor: pointer;
}
</style>
