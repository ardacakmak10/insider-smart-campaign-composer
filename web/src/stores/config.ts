import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiFetch } from '../api/client'

import type { Role } from './auth'

export type LLMMode = 'mock' | 'anthropic'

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

  async function load(): Promise<void> {
    const cfg = await apiFetch<{ llm_mode: LLMMode; demo_accounts?: DemoAccount[] }>('/config')
    llmMode.value = cfg.llm_mode
    demoAccounts.value = cfg.demo_accounts ?? []
  }

  return { llmMode, demoAccounts, load }
})
