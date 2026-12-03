// @vitest-environment jsdom
// BAT-90: a time on a decision card, a review step's findings and the
// board's peek gives its day when it is not today ("Wed 14:24",
// "10 Nov"), and its words join with no-break spaces so a line never
// breaks inside it.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CurrentView, DecisionView, EntryRow } from '../api/types'
import { Findings } from '../components/ReviewStep'
import { PeekText } from './board/TicketPeek'
import { Facts } from './decide/DecisionCard'

vi.mock('../api/queries', async (orig) => ({ ...((await orig()) as Record<string, unknown>), getEntry: async () => ({}) }))
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

// Friday 20 Nov 2026, 15:00, local time.
const now = new Date(2026, 10, 20, 15, 0).getTime()
const wed = new Date(2026, 10, 18, 14, 24).getTime()
const tenth = new Date(2026, 10, 10, 9, 5).getTime()

// jsdom draws no layout: the peek's overflow check observes nothing.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver

let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(now)
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.useRealTimers()
})

// A code block is named by its place only when it scrolls sideways.
const wide = () => {
  Object.defineProperty(HTMLPreElement.prototype, 'scrollWidth', { configurable: true, get: () => 500 })
  cleanup.push(() => delete (HTMLPreElement.prototype as { scrollWidth?: number }).scrollWidth)
}

function mount(el: React.ReactNode): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<MemoryRouter>{el}</MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('the decision card’s Escalated row', () => {
  const escalated = (at: number) => ({ key: 'PA-D4', state: 'decided', options: [], blocks: [], about: [], escalated_at: at }) as unknown as DecisionView
  it('says the weekday within the week, else the day, with no-break spaces', () => {
    const row = (at: number) => [...mount(<Facts d={escalated(at)} now={now} />).querySelectorAll('dd')].map((d) => d.textContent)
    expect(row(wed)).toEqual(['Wed\u00a014:24: the role’s humans and the admins may answer it'])
    expect(row(tenth)).toEqual(['10\u00a0Nov: the role’s humans and the admins may answer it'])
  })
})

describe('a review step’s open findings', () => {
  it('says each finding’s author and day', () => {
    const cur = { open_findings: [{ id: 'e_f', number: 'F1', severity: 'major', author: 'rev-1', created_at: wed, excerpt: 'The rim is short.', truncated: false }] } as unknown as CurrentView
    expect(mount(<Findings cur={cur} />).querySelector('[data-testid="review-finding"]')?.textContent).toContain('rev-1 · Wed\u00a014:24')
  })
})

describe('the board’s peek', () => {
  it('places an entry’s code block by the entry’s day', () => {
    wide()
    const row = { id: 'e_c', seq: 4, author: 'impl-2', type: 'note', state: 'current', excerpt: '```\nmake check\n```', truncated: false, created_at: tenth, version: 1 } as unknown as EntryRow
    expect(mount(<PeekText ticket="PA-7" row={row} refs={[]} />).querySelector('pre')?.getAttribute('aria-label')).toMatch(/ of 10\u00a0Nov, code block 1: make check$/)
  })
})
