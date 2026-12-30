// @vitest-environment jsdom
// A field's text (BAT-33): each http or https address a link that opens in
// a new tab with LINK_REL, the address as its text; trailing punctuation and
// an unbalanced ")" outside it; every other scheme left as text; line
// breaks kept. The text reads as written whatever it links.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { MemoryRouter } from 'react-router'
import { ReaderWorkspaces } from '../lib/keyRefs'
import { LINK_REL } from '../lib/markdown'
import { FieldText } from './FieldText'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(text: string): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ReaderWorkspaces.Provider value={new Set(['PA'])}>
          <FieldText text={text} />
        </ReaderWorkspaces.Provider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const links = (host: HTMLElement) => [...host.querySelectorAll('a')].map((a) => ({ href: a.getAttribute('href'), text: a.textContent, target: a.getAttribute('target'), rel: a.getAttribute('rel') }))

describe('FieldText (ui_field_links)', () => {
  it('links each http or https address in a new tab, the address as its text, two in one value', () => {
    const text = 'Run at https://example.org/ci/runs/41 and HTTP://EXAMPLE.ORG/files here'
    const host = mount(text)
    expect(links(host)).toEqual([
      { href: 'https://example.org/ci/runs/41', text: 'https://example.org/ci/runs/41', target: '_blank', rel: LINK_REL },
      { href: 'HTTP://EXAMPLE.ORG/files', text: 'HTTP://EXAMPLE.ORG/files', target: '_blank', rel: LINK_REL },
    ])
    expect(host.textContent).toBe(text)
  })

  it('keeps trailing . , ; : ! ? and an unbalanced ")" outside the link, a balanced one inside', () => {
    for (const end of ['.', ',', ';', ':', '!', '?', ')', '),', '...', ':)', '?).']) {
      const text = `(see https://example.org/x${end}`
      const host = mount(text)
      expect(links(host).map((l) => l.href), end).toEqual(['https://example.org/x'])
      expect(host.textContent).toBe(text)
    }
    const wiki = mount('https://example.org/wiki/A_(b).')
    expect(links(wiki).map((l) => l.text)).toEqual(['https://example.org/wiki/A_(b)'])
  })

  it('keeps a value’s line breaks, linking an address on any line', () => {
    const text = 'First line\nSecond line: https://example.org/a\n\nhttps://example.org/b'
    const host = mount(text)
    expect(host.textContent).toBe(text)
    expect(links(host).map((l) => l.href)).toEqual(['https://example.org/a', 'https://example.org/b'])
  })
})

describe('FieldText (ui_md_link_schemes)', () => {
  it('leaves every other scheme as text', () => {
    for (const text of ['javascript:alert(1)', 'data:text/html,hi', 'file:///etc/passwd', 'mailto:someone@example.org', 'ftp://example.org/x', '//example.org/x', 'see example.org']) {
      const host = mount(text)
      expect(host.querySelectorAll('a'), text).toHaveLength(0)
      expect(host.textContent).toBe(text)
    }
  })
})

describe('FieldText’s keys (BAT-309)', () => {
  it('links a key of the reader’s workspace to its page, not one in an address nor of another workspace', () => {
    const text = 'After PA-12: https://example.org/PA-13, not UTF-8'
    const host = mount(text)
    expect(Array.from(host.querySelectorAll('a')).map((a) => a.getAttribute('href'))).toEqual(['/t/PA-12', 'https://example.org/PA-13'])
    expect(host.textContent).toBe(text)
  })
})
