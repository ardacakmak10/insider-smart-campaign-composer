import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiFetch } from '../api/client'

import type { Role } from './auth'

export type LLMMode = 'mock' | 'anthropic'

// DEFAULT_DEMO_PASSWORD, backend'deki config.DefaultDemoPassword ile aynidir
// (Go testi TestDefaultDemoPassword_MatchesFrontendConstant bunu kontrol eder).
// API sifreyi hic gondermez; yalnizca varsayilanin kullanilip kullanilmadigini soyler.
export const DEFAULT_DEMO_PASSWORD = 'demo1234'

// DemoAccount, giris ekraninda listelenen demo hesabidir (sifre yok).
export interface DemoAccount {
  email: string
  name: string
  roles: Role[]
  purpose: string
}

// useConfigStore, GET /api/config'ten gelen herkese acik ayarlari tutar.
export const useConfigStore = defineStore('config', () => {
  const llmMode = ref<LLMMode | null>(null)
  const demoAccounts = ref<DemoAccount[]>([])
  const demoPasswordIsDefault = ref(false)

  async function load(): Promise<void> {
    const cfg = await apiFetch<{
      llm_mode: LLMMode
      demo_accounts?: DemoAccount[]
      demo_password_is_default?: boolean
    }>('/config')
    llmMode.value = cfg.llm_mode
    demoAccounts.value = cfg.demo_accounts ?? []
    demoPasswordIsDefault.value = cfg.demo_password_is_default === true
  }

  return { llmMode, demoAccounts, demoPasswordIsDefault, load }
})
