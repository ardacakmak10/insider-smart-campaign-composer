import { expect, it } from 'vitest'
import { isOwner, startBlockReason } from './permissions'
import type { Campaign } from './stores/campaigns'
import type { User } from './stores/auth'
import { t } from './i18n'

const owner = 1
const other = 2
const campaign = { created_by: owner, status: 'pending_approval' } as Campaign

function user(id: number): User {
  return { id, email: 'x', name: 'x' }
}

// Go'daki TestIsOwner ile ayni (D79): rol yok, yetki sahipliktir.
it('gives edit, decide and send only to the owner', () => {
  expect(isOwner(user(owner), campaign)).toBe(true)
  expect(isOwner(user(other), campaign)).toBe(false)
})

// Sahip olmayana gonderim paneli hic gorunmez (canStop); engel yalnizca durumdur.
it('blocks start until the campaign is approved', () => {
  const approved = { created_by: owner, status: 'approved' } as Campaign
  expect(startBlockReason(approved)).toBeNull()
  expect(startBlockReason(campaign)).toBe('start.notApproved')
})

it('has a text for every start block reason', () => {
  for (const key of ['start.notApproved']) {
    expect(t(key)).not.toBe(key)
  }
  expect(t('start.notApprover')).toBe('start.notApprover')
  expect(t('start.notOwner')).toBe('start.notOwner')
  expect(t('decide.ownCampaign')).toBe('decide.ownCampaign')
})
