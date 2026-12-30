// @vitest-environment jsdom
// A key in a text is a link to its page for a reader of its workspace (BAT-309).
import { act, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ReaderWorkspaces } from '../lib/keyRefs'
import { KeyText } from './KeyText'
import { Markdown } from './Markdown'

vi.mock('../api/queries', () => ({ useMembers: () => ({}), getDecision: () => new Promise(() => {}) }))

let host: HTMLDivElement
let root: Root
const ws = new Set(['PA'])
function draw(node: ReactNode, of: ReadonlySet<string> | null = ws) {
  act(() =>
    root.render(
      <MemoryRouter>
        <ReaderWorkspaces.Provider value={of ?? undefined}>{node}</ReaderWorkspaces.Provider>
      </MemoryRouter>,
    ),
  )
}
const links = () => [...host.querySelectorAll('a')].map((a) => `${a.textContent} ${a.getAttribute('href')} ${a.target}`)

beforeEach(() => {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
})

describe('a key in Markdown', () => {
  it('is a link to its page in the same tab, the words as typed; a decision’s opens its answer (ui_key_links)', () => {
    draw(<Markdown text={'PA-12 follows PA-P3, as PA-D7 says; not UTF-8 nor OTHER-3 or OTHER-D4.'} />)
    expect(links()).toEqual(['PA-12 /t/PA-12 ', 'PA-P3 /p/PA-P3 '])
    expect([...host.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['PA-D7'])
    expect(host.textContent).toBe('PA-12 follows PA-P3, as PA-D7 says; not UTF-8 nor OTHER-3 or OTHER-D4.\n')
  })

  it('stays its words in a text inside a link or a control', () => {
    for (const wrap of [(x: ReactNode) => <button type="button">{x}</button>, (x: ReactNode) => <label>{x}</label>]) {
      draw(wrap(<Markdown inline text="See PA-12" />))
      expect(links()).toEqual([])
      expect(host.textContent).toBe('See PA-12')
    }
  })

  it('follows the text as it changes, and links nothing where no session says', () => {
    draw(<Markdown text="PA-1 and PA-2" />)
    draw(<Markdown text="PA-3 now" />)
    expect(links()).toEqual(['PA-3 /t/PA-3 '])
    expect(host.textContent).toBe('PA-3 now\n')
    draw(<Markdown text="PA-3 then" />, null)
    expect(links()).toEqual([])
  })

  it('keeps a document’s own names as its chips', () => {
    const names = { names: ['PA-12'], chip: (n: string) => <i>{n} open</i> }
    draw(<Markdown text="PA-12 and PA-13" names={names} />)
    expect(host.querySelector('i')?.textContent).toBe('PA-12 open')
    expect(links()).toEqual(['PA-13 /t/PA-13 '])
  })
})

describe('a key in plain text', () => {
  it('is a link too, the text as written', () => {
    draw(<KeyText text={'Does PA-12 replace\n*PA-D7* (UTF-8)?'} />)
    expect(links()).toEqual(['PA-12 /t/PA-12 ', 'PA-D7 /d/PA-D7 '])
    expect(host.textContent).toBe('Does PA-12 replace\n*PA-D7* (UTF-8)?')
  })
})
