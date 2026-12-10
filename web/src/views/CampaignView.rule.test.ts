import { flushPromises } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import { confirmState } from '../composables/useConfirm'
import tr from '../i18n/tr.json'
import { autoConfirm } from '../testing/confirm'
import { json } from '../testing/fetch'
import { age30, ayse, base, methodCalls, setup, useCampaignViewHooks, withCatalog } from '../testing/campaignView'

// Kural editoru ve onay penceresi (D72, D73) ekran testleri.
useCampaignViewHooks()

it('saves an edited rule with PUT', async () => {
  const w = await withCatalog(await setup(ayse, { segment: age30 }, {
    'PUT /api/campaigns/5/segment': () => json(200, { campaign: { ...base, version: 4, segment: { conditions: [{ kind: 'attribute', field: 'age', op: 'gte', value: 40 }] } } }),
  }))
  await w.get('[data-test="chip-0"]').trigger('click')
  await w.get('[data-test="form-number"]').setValue('40')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  await flushPromises()
  expect(methodCalls(w)).toContain('PUT /api/campaigns/5/segment')
})

it('shows a rule_invalid field error next to its chip', async () => {
  const w = await withCatalog(await setup(ayse, { segment: age30 }, {
    'PUT /api/campaigns/5/segment': () => json(422, { error: { code: 'rule_invalid', message: 'm', fields: { 'conditions[0].value': 'out of range' } } }),
  }))
  await w.get('[data-test="chip-0"]').trigger('click')
  // Yerelde gecerli bir deger; sunucu yine de reddederse hata chip'in altinda gorunur.
  await w.get('[data-test="form-number"]').setValue('40')
  await w.get('[data-test="apply-condition"]').trigger('click')
  await w.get('[data-test="save-segment"]').trigger('click')
  await flushPromises()
  expect(w.get('[data-test="chip-error-0"]').text()).toContain('out of range')
  expect(w.text()).toContain(tr.errors.rule_invalid)
})

it('dismisses an unmapped phrase after confirming', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => true))
  const w = await withCatalog(await setup(ayse, { unmapped: [{ phrase: 'VIP', reason: 'r', suggestion: null }] }, {
    'POST /api/campaigns/5/unmapped/0/dismiss': () => json(200, { campaign: { ...base, version: 4, unmapped: [] } }),
  }))
  await w.get('[data-test="dismiss-0"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.composer.segment.dismissConfirm.replace('{phrase}', 'VIP'))
  expect(methodCalls(w)).toContain('POST /api/campaigns/5/unmapped/0/dismiss')
})

it('offers to build a rule when a draft has none', async () => {
  const w = await withCatalog(await setup(ayse, { segment: null, contents: [] }))
  expect(w.find('[data-test="segment-empty"]').exists()).toBe(true)
  expect(w.find('[data-test="add-condition"]').exists()).toBe(true)
})

// D73: Onayla ozet gosteren pencereyle sorar; vazgecilince hicbir istek gitmez.
it('asks with a summary before approving and sends nothing when cancelled', async () => {
  const confirm = autoConfirm(vi.fn((_m?: string) => false))
  const w = await setup(ayse, {})
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  expect(confirm).toHaveBeenCalledWith(tr.summary.approveBody)
  expect(methodCalls(w)).toEqual([])
})

// Final review Important 2: onay ozeti gonderilecek icerikten kurulur; alan odaktan
// cikmadan (kaydedilmeden) uzatilan SMS de sayilir.
it('builds the approve summary from unsaved edits', async () => {
  let summary: { label: string; value: string }[] | undefined
  autoConfirm(vi.fn(() => {
    summary = confirmState.request?.summary
    return false
  }))
  const w = await setup(ayse, {})
  const el = w.get('textarea[data-test="field-sms_body"]')
  ;(el.element as HTMLTextAreaElement).value = '\u015f'.repeat(150)
  await el.trigger('input')
  await w.get('[data-test="submit"]').trigger('click')
  await flushPromises()
  const parts = summary?.find((r) => r.label === tr.summary.smsEncoding)?.value
  expect(parts).toBe(tr.summary.smsEncodingValue.replace('{encoding}', 'UCS-2').replace('{parts}', '3'))
})
