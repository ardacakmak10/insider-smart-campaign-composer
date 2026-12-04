import { expect, it } from 'vitest'
import { canCreate, canDecide, canEdit, canStop, decideBlockReason } from './permissions'
import type { Campaign } from './stores/campaigns'
import type { User } from './stores/auth'
import { t } from './i18n'

const owner = 1
const other = 2
const campaign = { created_by: owner, status: 'pending_approval' } as Campaign

function user(id: number, roles: User['roles']): User {
  return { id, email: 'x', name: 'x', roles }
}

// Same matrix as Go's TestPermissions_MatrixD21, plus the block reason column.
it('follows the D21 matrix', () => {
  const rows: [string, User, [boolean, boolean, boolean, boolean, string | null]][] = [
    ['editor, owner', user(owner, ['editor']), [true, true, false, true, 'decide.notApprover']],
    ['editor, not owner', user(other, ['editor']), [true, false, false, false, 'decide.notApprover']],
    ['approver only', user(other, ['approver']), [false, false, true, true, null]],
    ['team lead, owner', user(owner, ['editor', 'approver']), [true, true, false, true, 'decide.ownCampaign']],
    ['team lead, not owner', user(other, ['editor', 'approver']), [true, false, true, true, null]],
  ]
  for (const [name, u, want] of rows) {
    const got = [canCreate(u), canEdit(u, campaign), canDecide(u, campaign), canStop(u, campaign), decideBlockReason(u, campaign)]
    expect(got, name).toEqual(want)
  }
})

it('cannot decide a campaign that is not pending', () => {
  const draft = { ...campaign, status: 'draft' as const }
  expect(canDecide(user(other, ['approver']), draft)).toBe(false)
  expect(decideBlockReason(user(other, ['approver']), draft)).toBe('decide.notPending')
})

it('has a text for every block reason', () => {
  for (const key of ['decide.notApprover', 'decide.ownCampaign', 'decide.notPending']) {
    expect(t(key)).not.toBe(key)
  }
})
