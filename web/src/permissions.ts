// Arayuzdeki yetki kurallari (D79: rol yok, yetki sahipliktir). Sunucu her istegi
// ayrica kontrol eder; bunlar yalnizca hangi dugmenin gorunecegini belirler.
import type { User } from './stores/auth'
import type { Campaign } from './stores/campaigns'

type Owned = Pick<Campaign, 'created_by' | 'status'>

// isOwner tek yetki kuralidir: duzenleme, onay ve gonderim yalnizca kampanyayi
// yazana aciktir. Olusturma ve goruntuleme giris yapmis herkese aciktir.
export function isOwner(u: User, c: Owned): boolean {
  return c.created_by === u.id
}

// startBlockReason, sahibin neden gonderimi baslatamayacagini tr.json anahtari
// olarak doner; baslatabiliyorsa null. Sahip olmayana panel hic gorunmez (isOwner, D79).
export function startBlockReason(c: Owned): string | null {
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
