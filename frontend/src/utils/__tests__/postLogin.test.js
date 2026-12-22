import { beforeEach, describe, expect, it } from 'vitest'
import { rememberRedirect, takeRedirect } from '../postLogin'

describe('postLogin', () => {
  beforeEach(() => sessionStorage.clear())

  it('rend la page mémorisée une seule fois', () => {
    rememberRedirect('/auth/mcp?client_id=a&state=b')
    expect(takeRedirect()).toBe('/auth/mcp?client_id=a&state=b')
    expect(takeRedirect()).toBe('/home')
  })

  it.each(['https://evil.example', '//evil.example', '/\\evil.example', undefined])('ignore %s', (path) => {
    rememberRedirect('/news')
    rememberRedirect(path)
    expect(takeRedirect()).toBe('/home')
  })
})
