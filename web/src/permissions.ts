// Arayuzdeki yetki kurallari (D21). Sunucu her istegi ayrica kontrol eder;
// bunlar yalnizca hangi dugmenin gorunecegini belirler.
import type { User } from './stores/auth'
import type { Campaign } from './stores/campaigns'

type Owned = Pick<Campaign, 'created_by' | 'status'>

const has = (u: User, role: User['roles'][number]) => u.roles.includes(role)

export function canCreate(u: User): boolean {
  return has(u, 'editor')
}

export function canEdit(u: User, c: Owned): boolean {
  return has(u, 'editor') && c.created_by === u.id
}

export function canDecide(u: User, c: Owned): boolean {
  return decideBlockReason(u, c) === null
}

export function canStop(u: User, c: Owned): boolean {
  return c.created_by === u.id || has(u, 'approver')
}

// decideBlockReason, kullanicinin neden onay/ret veremeyecegini tr.json
// anahtari olarak doner; verebiliyorsa null.
export function decideBlockReason(u: User, c: Owned): string | null {
  if (!has(u, 'approver')) return 'decide.notApprover'
  if (c.created_by === u.id) return 'decide.ownCampaign'
  if (c.status !== 'pending_approval') return 'decide.notPending'
  return null
}

// startBlockReason, kullanicinin neden gonderimi baslatamayacagini tr.json
// anahtari olarak doner; baslatabiliyorsa null. Kural onayla aynidir (D21).
export function startBlockReason(u: User, c: Owned): string | null {
  if (!has(u, 'approver')) return 'start.notApprover'
  if (c.created_by === u.id) return 'start.ownCampaign'
  if (c.status !== 'approved') return 'start.notApproved'
  return null
}

// MAX_SCHEDULE_MS zamanlamanin en uzak noktasidir: 30 gun (bolum 7, D44).
const MAX_SCHEDULE_MS = 30 * 24 * 60 * 60 * 1000

// scheduleBlockReason, datetime-local degerinin neden zamanlanamayacagini tr.json
// anahtari olarak doner; zamanlanabiliyorsa null. Sunucu ayrica kontrol eder.
export function scheduleBlockReason(value: string, now: Date): string | null {
  const at = new Date(value).getTime()
  if (!value || Number.isNaN(at)) return 'schedule.empty'
  if (at <= now.getTime()) return 'schedule.past'
  if (at - now.getTime() > MAX_SCHEDULE_MS) return 'schedule.tooFar'
  return null
}
