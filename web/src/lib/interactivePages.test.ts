// R400: what the Pages line, its list, a page's card and the viewer say of
// a page, and the frame's address.
import { describe, expect, it } from 'vitest'
import type { AttachmentRow } from './attachments'
import { frameSrc, livePages, pageGone, pageLine, pageRefs, pageSize, pageTitle } from './interactivePages'

const row = (id: string, kind: AttachmentRow['kind'], state: AttachmentRow['state'], more: Partial<AttachmentRow> = {}): AttachmentRow =>
  ({ id, kind, state, at: 1, by: 'plan-1', filename: `${id}.zip`, linted: true, media_type: 'application/zip', size: 18_400, used: 0, ...more }) as AttachmentRow

describe('interactive pages', () => {
  it('lists the live pages only, in order, and makes refs of every page for text', () => {
    const rows = [row('a', 'page', 'ready'), row('b', 'image', 'ready'), row('c', 'page', 'withdrawn'), row('d', 'page', 'no_preview'), row('e', 'page', 'redacted')]
    expect(livePages(rows).map((r) => r.id)).toEqual(['a', 'd'])
    expect(livePages(undefined)).toEqual([])
    const refs = pageRefs('PA-26', [row('a', 'page', 'ready', { title: 'Checkout steps', files: 3, sha256: '9f86d081884c' }), row('b', 'image', 'ready'), row('c', 'page', 'withdrawn')])
    expect(refs).toEqual([
      { id: 'a', ticket: 'PA-26', kind: 'page', state: 'ready', filename: 'a.zip', title: 'Checkout steps', files: 3, size: 18_400, sha256: '9f86d081884c', media_type: 'application/zip' },
      expect.objectContaining({ id: 'c', state: 'withdrawn', kind: 'page' }),
    ])
  })

  it('names a page by its title, else its file name, and says its files and size', () => {
    expect(pageTitle({ title: ' Checkout steps ', filename: 'checkout.zip' })).toBe('Checkout steps')
    expect(pageTitle({ filename: 'checkout-steps.zip' })).toBe('checkout-steps')
    expect(pageTitle({})).toBe('An interactive page')
    expect(pageSize(3, 18_400)).toBe('3 files, 18 KB')
    expect(pageSize(1, 900)).toBe('1 file, 900 bytes')
    expect(pageSize(undefined, 9_000)).toBe('9 KB')
    expect(pageLine({ by: 'plan-1', files: 3, size: 18_400 })).toBe('Interactive page · attached by plan-1 · 3 files, 18 KB')
    expect(pageLine({ size: 9_000 })).toBe('Interactive page · 9 KB')
  })

  it('frames the link with the theme as a fragment, and knows a page that is gone', () => {
    expect(frameSrc('/pages/tok/', 'dark')).toBe('/pages/tok/#theme=dark')
    expect(frameSrc('/pages/tok/#x', 'light')).toBe('/pages/tok/#theme=light')
    expect(frameSrc('/pages/tok/', undefined)).toBe('/pages/tok/#theme=dark')
    expect([404, 410, 403, 500, undefined].map(pageGone)).toEqual([true, true, false, false, false])
  })
})
