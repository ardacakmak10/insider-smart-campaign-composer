import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import SegmentPanel from './SegmentPanel.vue'

const unmapped = [{ phrase: 'VIP', reason: 'r', suggestion: null }]

// D72: anlasilmayan ifade kuralda karsilaninca acikca kapatilir; kendiliginden silinmez.
it('emits dismiss for an unmapped phrase', async () => {
  const w = mount(SegmentPanel, { props: { description: 'd', hasSegment: true, unmapped, readonly: false, busy: false } })
  await w.get('[data-test="dismiss-0"]').trigger('click')
  expect(w.emitted('dismiss')?.[0]).toEqual([0])
})

it('hides dismiss when read-only', () => {
  const w = mount(SegmentPanel, { props: { description: 'd', hasSegment: true, unmapped, readonly: true, busy: false } })
  expect(w.find('[data-test="dismiss-0"]').exists()).toBe(false)
})
