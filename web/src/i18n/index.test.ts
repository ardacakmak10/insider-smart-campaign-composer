import { expect, it } from 'vitest'
import { ApiError } from '../api/client'
import { errorText, t } from './index'
import tr from './tr.json'

it('t returns key for missing entries and fills params', () => {
  expect(t('yok.boyle.bir.anahtar')).toBe('yok.boyle.bir.anahtar')
  expect(t('header')).toBe('header') // ara dugum metin degil
  expect(t('header.user', { name: 'Ayse', roles: 'Editor' })).toBe(
    tr.header.user.replace('{name}', 'Ayse').replace('{roles}', 'Editor'),
  )
})

it('errorText maps api error codes to Turkish text', () => {
  expect(errorText(new ApiError(401, 'invalid_credentials', 'x'))).toBe(tr.errors.invalid_credentials)
  expect(errorText(new ApiError(429, 'too_many_attempts', 'x'))).toBe(tr.errors.too_many_attempts)
  expect(errorText(new ApiError(418, 'bilinmeyen_kod', 'Sunucu mesaji'))).toBe('Sunucu mesaji')
  expect(errorText(new Error('boom'))).toBe(tr.errors.unknown)
})

it('has a Turkish message for every backend error code', () => {
  const codes = [
    'invalid_json', 'validation_error', 'invalid_credentials', 'unauthenticated', 'too_many_attempts',
    'internal', 'not_found', 'method_not_allowed', 'unsupported_media_type', 'payload_too_large',
    'upstream_unavailable', 'network_error',
  ]
  for (const code of codes) {
    expect(t(`errors.${code}`), code).not.toBe(`errors.${code}`)
  }
})
