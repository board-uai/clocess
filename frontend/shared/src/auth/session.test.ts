import { beforeEach, describe, expect, it } from 'vitest'
import { forgetSession, markSession, signInUrl } from './session'

beforeEach(() => sessionStorage.clear())

describe('signInUrl', () => {
  it('sends a fresh tab to sign in', () => {
    expect(signInUrl('http://site')).toBe('http://site/login')
  })

  it('sends a tab whose session died to the signed-out screen', () => {
    markSession()
    expect(signInUrl('http://site')).toBe('http://site/signed-out')
  })

  it('sends a tab that logged out on purpose to sign in', () => {
    markSession()
    forgetSession()
    expect(signInUrl('http://site')).toBe('http://site/login')
  })
})
