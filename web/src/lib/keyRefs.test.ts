// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { keysOutsideAddresses } from '../components/KeyText'
import { keyHref, keysIn } from './keyRefs'
import { plainText, renderMarkdown } from './markdown'

const ws = new Set(['PA', 'BASIC'])
const found = (text: string) => keysIn(text, ws).map((k) => k.key)

describe('keysIn: the keys a text writes that its reader may follow', () => {
  it('finds a ticket, a decision and a proposal, each where it stands (ui_key_links)', () => {
    const text = 'PA-12, then (PA-D7) and BASIC-P3: see PA-12.'
    const got = keysIn(text, ws)
    expect(got.map((k) => k.key)).toEqual(['PA-12', 'PA-D7', 'BASIC-P3', 'PA-12'])
    for (const k of got) expect(text.slice(k.start, k.end)).toBe(k.key)
    expect(found('PA-1/PA-2 and PA-3’s, "PA-4"—PA-5')).toEqual(['PA-1', 'PA-2', 'PA-3', 'PA-4', 'PA-5'])
  })

  it('leaves a word of that shape that names no workspace of the reader (ui_key_links_member)', () => {
    expect(found('UTF-8, SHA-256, ISO-8601 and OTHER-3')).toEqual([])
    expect(keysIn('PA-12', undefined)).toEqual([])
    expect(keysIn('PA-12', new Set())).toEqual([])
  })

  it('leaves a key inside a path, a file’s name or a longer name (ui_key_links_whole)', () => {
    for (const t of ['example.com/PA-12', 'example.com/PA-12/PA-13', 'file:///x/PA-12', 'PA-12.png', 'X-PA-12', 'PA-12-3', 'PA-12-draft', 'wt/PA-12', 'PA-12/src', 'C:\\PA-12', 'q=PA-12', 'a@PA-12']) expect(found(t), t).toEqual([])
  })

  it('leaves what is no key', () => {
    // A digit or a letter of another script, or a mark not drawn, that makes it a longer one to the eye.
    for (const t of ['PA-12\uFF13', 'PA-12\u0663', 'PA-1\u200B2', 'PA-1\u202D2', '\u0420PA-12', '\u00C9PA-12', '\u0660PA-12']) expect(found(t), JSON.stringify(t)).toEqual([])
    expect(found('PA-12\u306F, \u200FPA-13\u200F')).toEqual(['PA-12', 'PA-13'])
    expect(found('PA-0 PA-012 pa-12 PA-X1 PA12 PA-12a XPA-12 PA-D0')).toEqual([])
  })

  it('names each key’s page', () => {
    expect([keyHref('PA-12'), keyHref('PA-D7'), keyHref('PA-P3')]).toEqual(['/t/PA-12', '/d/PA-D7', '/p/PA-P3'])
  })

  it('finds none in an address plain text writes out', () => {
    const text = 'https://ci.example.org/a,PA-1 then PA-2'
    expect(keysOutsideAddresses(text, ws).map((k) => k.key)).toEqual(['PA-2'])
  })
})

describe('markdown’s keys', () => {
  const html = (src: string, not?: string[]) => renderMarkdown(src, undefined, { workspaces: ws, not: not && new Set(not) })

  it('marks a key in the text, also in bold, and writes no address for it', () => {
    expect(html('As **PA-12** and PA-P3 say, UTF-8.')).toBe('<p>As <strong><span data-ref-key="PA-12">PA-12</span></strong> and <span data-ref-key="PA-P3">PA-P3</span> say, UTF-8.</p>\n')
  })

  it('marks none in code, a link, an address, a picture’s words or a marked path', () => {
    for (const src of ['`PA-12`', '```\nPA-12\n```', '[PA-12](https://ci.example.org/x)', 'https://ci.example.org/PA-12', '![PA-12](https://ci.example.org/x.png)', '[PA-12](host:box-a)']) expect(html(src), src).not.toContain('data-ref-key')
  })

  it('leaves a decision’s key to the button that opens its answer, and a document’s own names to their chips', () => {
    expect(html('PA-D7')).toBe('<p>PA-D7</p>\n')
    expect(html('PA-12 and PA-13', ['PA-12'])).toBe('<p>PA-12 and <span data-ref-key="PA-13">PA-13</span></p>\n')
  })

  it('changes nothing where the reader’s workspaces are not known, nor the words read as plain text', () => {
    expect(renderMarkdown('See PA-12.')).toBe('<p>See PA-12.</p>\n')
    expect(plainText('See **PA-12**.')).toBe('See PA-12.')
  })

  it('lets no raw HTML make a key of its own that holds more than a key', () => {
    expect(html('<span data-ref-key="PA-12">x</span>')).toBe('<p>&lt;span data-ref-key="<span data-ref-key="PA-12">PA-12</span>"&gt;x&lt;/span&gt;</p>\n')
  })
})
