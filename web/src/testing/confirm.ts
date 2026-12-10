// Test yardimcisi: uygulama ici onay penceresine (useConfirm) otomatik cevap verir.
// answer pencerenin govde mesajiyla cagrilir; testler "su mesajla soruldu mu"yu
// answer uzerinden dogrular. Her cagri bir oncekinin izleyicisini durdurur.
import { watch, type WatchStopHandle } from 'vue'
import { vi } from 'vitest'
import { confirmState, resolveConfirm } from '../composables/useConfirm'

let stop: WatchStopHandle | null = null

export function autoConfirm<T extends (message?: string) => boolean>(
  answer: T = vi.fn((_m?: string) => true) as unknown as T,
): T {
  stop?.()
  stop = watch(
    () => confirmState.request,
    (r) => {
      if (r) resolveConfirm(answer(r.body))
    },
    { flush: 'sync' },
  )
  return answer
}
