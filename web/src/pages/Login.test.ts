// Critique C-22: a link opened while signed out says, on the sign-in page,
// what waits there, so it does not read like a session that timed out.
import { describe, expect, it } from 'vitest'
import { nextText, safeNext } from './Login'

describe('nextText', () => {
  it('names an approval link’s code, written as the device shows it', () => {
    expect(nextText('/approve?code=bcdfghjk')).toBe('Sign in to approve the connection waiting with code BCDF-GHJK. A request lasts 10 minutes.')
    expect(nextText('/approve')).toBe('Sign in to approve a connection.')
    expect(nextText('/approve?code=not-a-code')).toBe('Sign in to approve a connection.')
  })

  it('names a proposal or a decision by its key', () => {
    expect(nextText('/p/PA-P2')).toBe("Sign in to see proposal PA-P2: it waits for an admin's approval.")
    expect(nextText('/d/PA-D16')).toBe('Sign in to see decision PA-D16.')
  })

  it('says nothing for any other page', () => {
    expect(nextText('/')).toBe('')
    expect(nextText('/w/PA/board')).toBe('')
    expect(nextText('/p/not-a-key')).toBe('')
  })
})

describe('safeNext', () => {
  it('keeps a path of this site, with its search and its place on the page', () => {
    for (const p of ['/', '/w/PA/board?view=all', '/t/PA-1#e_1', '/d/PA-D16', '/docs?q=a%5Cb']) expect(safeNext(p)).toBe(p)
  })

  it('goes to the Dashboard for a path a browser reads as another site, or cannot read', () => {
    for (const p of [null, '', 'w/PA', 'https://evil.invalid/x', 'javascript:alert(1)', '//evil.invalid/x', '/\\evil.invalid/x', '/\t/evil.invalid/x', '/\n/evil.invalid/x', '/.//evil.invalid/x', '/\\['])
      expect(safeNext(p), JSON.stringify(p)).toBe('/')
  })
})
