// Tum API cagrilari bu dosyadan gecer: /api oneki, cookie, JSON basligi ve
// tek hata formati ({ error: { code, message, fields } }) burada ele alinir.

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly fields: Record<string, string>

  constructor(status: number, code: string, message: string, fields: Record<string, string> = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.fields = fields
  }
}

let onUnauthorized: () => void = () => {}

// setUnauthorizedHandler, 401 cevabinda cagrilacak kancayi ayarlar
// (plan 02'de router bunu login sayfasina yonlendirmeye baglar).
export function setUnauthorizedHandler(fn: () => void): void {
  onUnauthorized = fn
}

export async function apiFetch<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body != null && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  let res: Response
  try {
    res = await fetch('/api' + path, { ...init, headers, credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, 'network_error', 'Sunucuya ulasilamadi')
  }

  if (res.status === 401) {
    onUnauthorized()
  }
  if (!res.ok) {
    throw await toApiError(res)
  }
  if (res.status === 204) {
    return undefined as T
  }
  try {
    return (await res.json()) as T
  } catch {
    // 2xx geldi ama govde JSON degil (ornegin yanlis yonlenmis bir HTML sayfasi).
    throw new ApiError(res.status, 'network_error', 'Sunucudan beklenmeyen bir cevap geldi')
  }
}

export async function toApiError(res: Response): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => null)
  const err = isRecord(body) && isRecord(body.error) ? body.error : null
  if (err && typeof err.code === 'string') {
    const message = typeof err.message === 'string' ? err.message : ''
    const fields = isRecord(err.fields) ? (err.fields as Record<string, string>) : {}
    return new ApiError(res.status, err.code, message, fields)
  }
  // Govde bizim hata formatimizda degil (ornegin nginx'in HTML hata sayfasi).
  return new ApiError(res.status, 'network_error', 'Sunucudan beklenmeyen bir cevap geldi')
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null
}
