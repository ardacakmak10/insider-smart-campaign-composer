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

// DemoBrief, arayuzde tiklanabilir ornek brief'tir. Mock modunda yalnizca
// bunlar cozulur; gercek API modunda hazir metin olarak listelenir (D35).
export interface DemoBrief {
  id: string
  title: string
  brief: string
}

// SegmentCatalog kural editorunun katalogudur (D72); Go'daki segment.CatalogView.
export interface CatalogField {
  name: string
  ops: string[]
  kind: 'string' | 'int'
  values: string[]
  min: number
  max: number
}

export interface SegmentCatalog {
  fields: CatalogField[]
  events: string[]
  modes: string[]
  within_days: [number, number]
  min_count: [number, number]
  max_conditions: number
  max_in_values: number
}

// useConfigStore, GET /api/config'ten gelen herkese acik ayarlari tutar.
export const useConfigStore = defineStore('config', () => {
  const llmMode = ref<LLMMode | null>(null)
  const demoAccounts = ref<DemoAccount[]>([])
  const demoPasswordIsDefault = ref(false)
  const demoBriefs = ref<DemoBrief[]>([])
  const segmentCatalog = ref<SegmentCatalog | null>(null)

  async function load(): Promise<void> {
    const cfg = await apiFetch<{
      llm_mode: LLMMode
      demo_accounts?: DemoAccount[]
      demo_password_is_default?: boolean
      demo_briefs?: DemoBrief[]
      segment_catalog?: SegmentCatalog
    }>('/config')
    llmMode.value = cfg.llm_mode
    demoAccounts.value = cfg.demo_accounts ?? []
    demoPasswordIsDefault.value = cfg.demo_password_is_default === true
    demoBriefs.value = cfg.demo_briefs ?? []
    segmentCatalog.value = cfg.segment_catalog ?? null
  }

  return { llmMode, demoAccounts, demoPasswordIsDefault, demoBriefs, segmentCatalog, load }
})
