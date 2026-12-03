import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, apiFetch, setUnauthorizedHandler } from './client'

function mockFetch(status: number, body: unknown, contentType = 'application/json') {
  const text = typeof body === 'string' ? body : JSON.stringify(body)
  const fn = vi.fn().mockResolvedValue(new Response(text, { status, headers: { 'Content-Type': contentType } }))
  vi.stubGlobal('fetch', fn)
  return fn
}

afterEach(() => {
  vi.unstubAllGlobals()
  setUnauthorizedHandler(() => {})
})

describe('apiFetch', () => {
  it('maps error body to ApiError', async () => {
    mockFetch(422, { error: { code: 'invalid', message: 'Gecersiz', fields: { brief: 'bos' } } })
    const p = apiFetch('/x', { method: 'POST', body: '{}' })
    await expect(p).rejects.toBeInstanceOf(ApiError)
    await expect(p).rejects.toMatchObject({ status: 422, code: 'invalid', fields: { brief: 'bos' } })
  })

  it('calls unauthorized handler on 401', async () => {
    mockFetch(401, { error: { code: 'unauthorized', message: 'Giris gerekli' } })
    const handler = vi.fn()
    setUnauthorizedHandler(handler)
    await expect(apiFetch('/x')).rejects.toMatchObject({ status: 401, code: 'unauthorized' })
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('maps non-JSON 502 to network_error', async () => {
    // nginx, api ayakta degilken JSON yerine HTML hata sayfasi doner.
    mockFetch(502, '<html><body>Bad Gateway</body></html>', 'text/html')
    await expect(apiFetch('/x')).rejects.toMatchObject({ status: 502, code: 'network_error' })
  })

  it('sends JSON content type when body present', async () => {
    const fn = mockFetch(200, { ok: true })
    await apiFetch('/x', { method: 'POST', body: '{}' })
    const [url, init] = fn.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/api/x')
    expect(init.credentials).toBe('same-origin')
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
  })

  it('returns parsed JSON on success', async () => {
    mockFetch(200, { llm_mode: 'mock' })
    await expect(apiFetch('/config')).resolves.toEqual({ llm_mode: 'mock' })
  })

  it('maps non-JSON 2xx to network_error', async () => {
    // /api yanlis yonlenirse 200 ile HTML gelebilir; bu da ApiError olmali.
    mockFetch(200, '<html></html>', 'text/html')
    const p = apiFetch('/x')
    await expect(p).rejects.toBeInstanceOf(ApiError)
    await expect(p).rejects.toMatchObject({ status: 200, code: 'network_error' })
  })
})
