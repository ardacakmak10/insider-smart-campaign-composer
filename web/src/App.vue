<script setup lang="ts">
import { onMounted } from 'vue'
import AppHeader from './components/AppHeader.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import { useConfigStore } from './stores/config'

const config = useConfigStore()

onMounted(() => {
  // Config gelmezse etiket gorunmez; sayfa yine de calisir.
  config.load().catch(() => {})
})
</script>

<template>
  <AppHeader />
  <RouterView />
  <ConfirmDialog />
</template>
