import { reactive } from 'vue'

// Uygulama ici onay penceresi (D73). Native window.confirm yerine: ayni anda tek
// bir istek vardir; ConfirmDialog onu gosterir ve resolveConfirm ile cevaplar.

export interface SummaryRow {
  label: string
  value: string
}

export interface ConfirmOptions {
  title: string
  body?: string
  confirmLabel: string
  summary?: SummaryRow[]
}

interface Request extends ConfirmOptions {
  resolve: (ok: boolean) => void
}

export const confirmState = reactive<{ request: Request | null }>({ request: null })

// resolveConfirm acik istegi cevaplar ve pencereyi kapatir.
export function resolveConfirm(ok: boolean): void {
  const r = confirmState.request
  if (!r) return
  confirmState.request = null
  r.resolve(ok)
}

export function useConfirm() {
  // confirm pencereyi acar; onaylanirsa true, vazgecilirse false doner. Acik bir
  // istek varken yenisi gelirse eskisi vazgecilmis sayilir.
  function confirm(opts: ConfirmOptions): Promise<boolean> {
    resolveConfirm(false)
    return new Promise((resolve) => {
      confirmState.request = { ...opts, resolve }
    })
  }
  return { confirm }
}
