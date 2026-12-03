import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { expect, it } from 'vitest'
import { useConfigStore } from '../stores/config'
import AppHeader from './AppHeader.vue'

function mountWithMode(mode: 'mock' | 'anthropic') {
  const pinia = createPinia()
  setActivePinia(pinia)
  useConfigStore().llmMode = mode
  return mount(AppHeader, { global: { plugins: [pinia] } })
}

it('shows mock tag in mock mode', () => {
  expect(mountWithMode('mock').text()).toContain('Mock LLM modu')
})

it('hides mock tag in anthropic mode', () => {
  expect(mountWithMode('anthropic').text()).not.toContain('Mock LLM modu')
})
