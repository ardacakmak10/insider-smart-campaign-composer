<script setup lang="ts">
import { useConfigStore } from '../stores/config'

const config = useConfigStore()
</script>

<template>
  <header class="app-header">
    <span class="product">Smart Campaign Composer</span>
    <span v-if="config.llmMode === 'mock'" class="tag-mock">Mock LLM modu</span>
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
</style>
