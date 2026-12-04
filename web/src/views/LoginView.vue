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
  <main class="mx-auto flex max-w-md flex-col gap-6 px-6 py-16">
    <form class="card flex flex-col gap-4 p-8" @submit.prevent="submit">
      <h1 class="text-xl font-semibold">{{ t('login.title') }}</h1>
      <label class="flex flex-col gap-1.5">
        <span class="label">{{ t('login.email') }}</span>
        <input v-model="email" class="input" type="email" autocomplete="username" required />
      </label>
      <label class="flex flex-col gap-1.5">
        <span class="label">{{ t('login.password') }}</span>
        <input ref="passwordInput" v-model="password" class="input" type="password" autocomplete="current-password" required />
      </label>
      <p v-if="error" class="text-sm text-rose-700" role="alert">{{ error }}</p>
      <button type="submit" class="btn btn-primary w-full" :disabled="submitting">
        {{ submitting ? t('login.submitting') : t('login.submit') }}
      </button>
    </form>

    <section v-if="config.demoAccounts.length" class="flex flex-col gap-3">
      <h2 class="text-sm font-semibold text-slate-700">{{ t('login.demoTitle') }}</h2>
      <p class="hint text-sm text-slate-500">
        {{
          config.demoPasswordIsDefault
            ? t('login.demoHintPassword', { password: DEFAULT_DEMO_PASSWORD })
            : t('login.demoHint')
        }}
      </p>
      <ul class="flex flex-col gap-2">
        <li v-for="a in config.demoAccounts" :key="a.email">
          <button
            type="button"
            class="grid w-full cursor-pointer gap-0.5 rounded-lg border border-slate-200 bg-white px-4 py-3 text-left text-sm transition-colors hover:border-indigo-300 hover:bg-indigo-50/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500"
            :data-test="`demo-${a.email}`"
            @click="pick(a.email)"
          >
            <span class="flex items-baseline justify-between gap-2">
              <strong class="font-medium text-slate-900">{{ a.name }}</strong>
              <span class="text-xs text-slate-500">{{ a.roles.map((r) => t(`roles.${r}`)).join(', ') }}</span>
            </span>
            <span class="text-slate-600">{{ a.email }}</span>
            <span class="text-slate-500">{{ a.purpose }}</span>
          </button>
        </li>
      </ul>
    </section>
  </main>
</template>
