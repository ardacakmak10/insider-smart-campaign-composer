import { expect, it } from 'vitest'
import { canCreate, canEdit, canStop, startBlockReason } from './permissions'
import type { Campaign } from './stores/campaigns'
import type { User } from './stores/auth'
import { t } from './i18n'

const owner = 1
const other = 2
const campaign = { created_by: owner, status: 'pending_approval' } as Campaign

function user(id: number, roles: User['roles']): User {
  return { id, email: 'x', name: 'x', roles }
}

// Same matrix as Go's TestPermissions_MatrixD21 (D64: no decide block in the UI).
it('follows the D21 matrix', () => {
  const rows: [string, User, [boolean, boolean, boolean]][] = [
    ['editor, owner', user(owner, ['editor']), [true, true, true]],
    ['editor, not owner', user(other, ['editor']), [true, false, false]],
    ['approver only', user(other, ['approver']), [false, false, true]],
    ['team lead, owner', user(owner, ['editor', 'approver']), [true, true, true]],
    ['team lead, not owner', user(other, ['editor', 'approver']), [true, false, true]],
  ]
  for (const [name, u, want] of rows) {
    expect([canCreate(u), canEdit(u, campaign), canStop(u, campaign)], name).toEqual(want)
  }
})

// Same cells as Go's canStart (= canDecide on an approved campaign) and canStop.
// The owner who is also an approver starts their own campaign (D64).
it('follows the D21 matrix for start and stop', () => {
  const approved = { created_by: owner, status: 'approved' } as Campaign
  const rows: [string, User, string | null, boolean][] = [
    ['editor, owner', user(owner, ['editor']), 'start.notApprover', true],
    ['editor, not owner', user(other, ['editor']), 'start.notApprover', false],
    ['approver only', user(other, ['approver']), null, true],
    ['team lead, owner', user(owner, ['editor', 'approver']), null, true],
    ['team lead, not owner', user(other, ['editor', 'approver']), null, true],
  ]
  for (const [name, u, reason, stop] of rows) {
    expect([startBlockReason(u, approved), canStop(u, approved)], name).toEqual([reason, stop])
  }
  expect(startBlockReason(user(other, ['approver']), { ...approved, status: 'sending' })).toBe('start.notApproved')
})

it('has a text for every start block reason', () => {
  for (const key of ['start.notApprover', 'start.notApproved']) {
    expect(t(key)).not.toBe(key)
  }
  expect(t('start.ownCampaign')).toBe('start.ownCampaign')
  expect(t('decide.ownCampaign')).toBe('decide.ownCampaign')
})
