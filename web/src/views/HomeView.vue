<script setup lang="ts">
import { t } from '../i18n'
</script>

<template>
  <main class="home">
    <h1>{{ t('home.title') }}</h1>
    <p>{{ t('home.placeholder') }}</p>
  </main>
</template>

<style scoped>
.home {
  padding: 24px;
}
</style>
