<script setup lang="ts">
import { onMounted } from 'vue'
import AppHeader from './components/AppHeader.vue'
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
</template>

<style>
body {
  margin: 0;
  font-family: system-ui, -apple-system, 'Segoe UI', sans-serif;
  color: #111827;
  background: #f9fafb;
}
</style>
