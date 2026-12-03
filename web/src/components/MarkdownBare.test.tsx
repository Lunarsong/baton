// @vitest-environment jsdom
// R223.2: an attachment id written bare in text, outside an image, a link
// and code, is read as the server reads it (the parity corpus, with
// internal/mdref's Bare); when the read's refs list it, it is drawn as the
// attachment's chip in its place: a picture's small thumbnail and name,
// which opens the viewer, or a file's mark and name. An id the refs do not
// list stays text.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import bareFile from '../../../internal/mdref/testdata/bare.json'
import { api } from '../api/client'
import { bareOf, refMap, renderMarkdown } from '../lib/markdown'
import { Markdown } from './Markdown'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

const A = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const B = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
const C = 'at_01JB7K2FCCCCCCCCCCCCCCCCCC'
const shot = { id: A, ticket: 'PA-9', state: 'ready' as const, width: 1280, height: 800, sha256: '0123456789ab' }
const log = { id: B, ticket: 'PA-9', state: 'no_preview' as const }

function dom(html: string): HTMLElement {
  const d = document.createElement('div')
  d.innerHTML = html
  return d
}

describe('bareOf parity', () => {
  const cases = (bareFile as { cases: { name: string; markdown: string; bare: string[] }[] }).cases
  it('holds at least twenty cases', () => expect(cases.length).toBeGreaterThanOrEqual(20))
  for (const c of cases) {
    it(c.name, () => expect(bareOf(c.markdown)).toEqual(c.bare))
  }
})

describe('renderMarkdown bare ids (ui_md_bare_chip)', () => {
  it('marks each listed bare id in its place and leaves an unlisted one, code and links as they are', () => {
    const src = `After: shot.png (${A}), the log ${B}, and ${C}. \`${A}\` [see](https://example.org/${A})`
    const d = dom(renderMarkdown(src, refMap([shot, log])))
    expect([...d.querySelectorAll<HTMLElement>('span[data-bare]')].map((e) => e.dataset.bare)).toEqual([A, B])
    expect(d.textContent).toContain(`and ${C}.`)
    expect(d.querySelector('code')?.textContent).toBe(A)
    expect(d.querySelector('a')?.textContent).toBe('see')
  })
})

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})
function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('Markdown bare chips', () => {
  it("draws a picture's chip with its thumbnail, a file's with its mark, and leaves an unlisted id as text", () => {
    const host = mount(<Markdown text={`After: ${A} and the log ${B}, not ${C}.`} refs={[shot, log]} />)
    const chips = [...host.querySelectorAll<HTMLElement>('[data-testid="bare-attachment"]')]
    expect(chips.map((c) => c.dataset.bare)).toEqual([A, B])
    const img = chips[0].querySelector('img')
    expect(img?.getAttribute('src')).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=0123456789ab`)
    expect(chips[0].querySelector('button[data-picture]')).not.toBeNull()
    expect(chips[1].querySelector('img')).toBeNull()
    expect(chips[1].querySelector('a[download]')?.getAttribute('href')).toContain(`/attachments/${B}/content`)
    expect(host.textContent).toContain(`not ${C}.`)
  })

  it("names each file from the read's refs, with no attachment.get of its own", () => {
    const get = vi.spyOn(api, 'GET')
    cleanup.push(() => get.mockRestore())
    const refs = Array.from({ length: 12 }, (_, i) => ({
      id: `at_01JB7K2F${String(i).padStart(2, '0')}DDDDDDDDDDDDDDDD`,
      ticket: 'PA-9',
      state: 'ready' as const,
      width: 1280,
      height: 800,
      sha256: '0123456789ab',
      filename: `shot-${i}.png`,
      size: 2048 + i,
      kind: 'image' as const,
    }))
    const host = mount(<Markdown text={refs.map((r) => `See ${r.id}.`).join('\n\n')} refs={[...refs, { ...log, filename: 'build.log', size: 1536, kind: 'text' as const }]} />)
    const chips = [...host.querySelectorAll<HTMLElement>('[data-testid="bare-attachment"]')]
    expect(chips).toHaveLength(12)
    const log2 = mount(<Markdown text={`The log ${B}.`} refs={[{ ...log, filename: 'build.log', size: 1536, kind: 'text' as const }]} />)
    expect((get.mock.calls as unknown as unknown[][]).filter((c) => c[0] === '/v1/tickets/{key}/attachments/{id}')).toEqual([])
    expect(chips.map((c) => c.querySelector('button[data-picture]')?.textContent)).toEqual(refs.map((r) => r.filename))
    expect(chips[0].textContent).toContain('2 KB')
    expect(log2.querySelector('a[download]')?.textContent).toBe('build.log')
  })
})
