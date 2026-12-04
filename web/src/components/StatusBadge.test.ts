import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import tr from '../i18n/tr.json'
import StatusBadge from './StatusBadge.vue'

it('shows the status in words for every status', () => {
  for (const [status, text] of Object.entries(tr.status)) {
    const w = mount(StatusBadge, { props: { status } })
    expect(w.get('[data-test="status-badge"]').text()).toBe(text)
  }
})
