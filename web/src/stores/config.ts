import { defineStore } from 'pinia'
import { ref } from 'vue'
import { apiFetch } from '../api/client'

export type LLMMode = 'mock' | 'anthropic'

// useConfigStore, GET /api/config'ten gelen herkese acik ayarlari tutar.
export const useConfigStore = defineStore('config', () => {
  const llmMode = ref<LLMMode | null>(null)

  async function load(): Promise<void> {
    const cfg = await apiFetch<{ llm_mode: LLMMode }>('/config')
    llmMode.value = cfg.llm_mode
  }

  return { llmMode, load }
})
