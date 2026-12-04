<script setup lang="ts">
import { ref, useTemplateRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { errorText, t } from '../i18n'
import { safeRedirect } from '../router'
import { useAuthStore } from '../stores/auth'
import { DEFAULT_DEMO_PASSWORD, useConfigStore } from '../stores/config'

const auth = useAuthStore()
const config = useConfigStore()
const route = useRoute()
const router = useRouter()

const email = ref('')
const password = ref('')
const error = ref('')
const submitting = ref(false)
// Sablon ref'inin adi "password" ref'inden farkli olmali: ayni ad v-model'in
// tuttugu degeri input elemaniyla ezebilir (Vue derleyicisi ikisini baglar).
const passwordInput = useTemplateRef<HTMLInputElement>('passwordInput')

function pick(address: string) {
  email.value = address
  error.value = ''
  passwordInput.value?.focus()
}

async function submit() {
  if (submitting.value) {
    return
  }
  submitting.value = true
  error.value = ''
  try {
    await auth.login(email.value, password.value)
    await router.replace(safeRedirect(route.query.redirect))
  } catch (e) {
    error.value = errorText(e)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <main class="login">
    <form class="card" @submit.prevent="submit">
      <h1>{{ t('login.title') }}</h1>
      <label>
        {{ t('login.email') }}
        <input v-model="email" type="email" autocomplete="username" required />
      </label>
      <label>
        {{ t('login.password') }}
        <input ref="passwordInput" v-model="password" type="password" autocomplete="current-password" required />
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button type="submit" :disabled="submitting">
        {{ submitting ? t('login.submitting') : t('login.submit') }}
      </button>
    </form>

    <section v-if="config.demoAccounts.length" class="card demo">
      <h2>{{ t('login.demoTitle') }}</h2>
      <p class="hint">
        {{
          config.demoPasswordIsDefault
            ? t('login.demoHintPassword', { password: DEFAULT_DEMO_PASSWORD })
            : t('login.demoHint')
        }}
      </p>
      <ul>
        <li v-for="a in config.demoAccounts" :key="a.email">
          <button type="button" :data-test="`demo-${a.email}`" @click="pick(a.email)">
            <strong>{{ a.name }}</strong>
            <span class="email">{{ a.email }}</span>
            <span class="roles">{{ a.roles.map((r) => t(`roles.${r}`)).join(', ') }}</span>
            <span class="purpose">{{ a.purpose }}</span>
          </button>
        </li>
      </ul>
    </section>
  </main>
</template>

<style scoped>
.login {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
  justify-content: center;
  align-items: flex-start;
  padding: 48px 24px;
}
.card {
  background: #fff;
  border: 1px solid #e5e7eb;
  border-radius: 8px;
  padding: 24px;
  width: 360px;
}
form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
h1,
h2 {
  margin: 0 0 4px;
  font-size: 20px;
}
label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 14px;
}
input {
  padding: 8px;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  font: inherit;
}
button[type='submit'] {
  padding: 10px;
  border: 0;
  border-radius: 6px;
  background: #1d4ed8;
  color: #fff;
  font: inherit;
  cursor: pointer;
}
button[type='submit']:disabled {
  opacity: 0.6;
  cursor: default;
}
.error {
  margin: 0;
  color: #b91c1c;
  font-size: 14px;
}
.hint {
  margin: 0 0 12px;
  font-size: 13px;
  color: #6b7280;
}
.demo ul {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.demo button {
  width: 100%;
  display: grid;
  gap: 2px;
  text-align: left;
  padding: 10px;
  border: 1px solid #e5e7eb;
  border-radius: 6px;
  background: #f9fafb;
  font: inherit;
  cursor: pointer;
}
.demo button:hover {
  border-color: #1d4ed8;
}
.email,
.roles,
.purpose {
  font-size: 13px;
  color: #4b5563;
}
</style>
