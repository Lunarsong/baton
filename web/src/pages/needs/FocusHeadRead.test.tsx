// @vitest-environment jsdom
// A focus proposal's head (the Dashboard and the Arcs banner) places an arc only
// once its arcs' categories are read (fold check 41d, self-attack 1): until
// then a dropped exception the proposal removes would read "… to Later", so
// the head waits, and its callers say "a change to the focus".
import { act, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import { useFocusHead } from './rows'

const focus = { version: 4, now_max: 3, loose_at: 1, now: [{ arc: 'PA-20', at_least: 0 }], next: [], paused: [{ arc: 'PA-14', except: ['PA-17'] }] }
const body = { expected_version: 4, now_max: 3, loose_at: 1, now: [{ arc: 'PA-20', at_least: 0 }], next: [], paused: [{ arc: 'PA-14', except: [] }] }
const tickets: Record<string, { title: string; category: string }> = {
  'PA-17': { title: 'Typo hints in the search box', category: 'closed' },
  'PA-14': { title: 'Search that forgives typos', category: 'active' },
  'PA-20': { title: 'Gift cards at checkout', category: 'active' },
}
// PB's focus names no arc, and its proposal PB-P1 only raises Arcs in Now from 3 to 4.
const bare = { version: 2, now_max: 3, loose_at: 0, now: [], next: [], paused: [] }
// Each proposal's body: PA-P2 drops the exception as PA-P1 does.
const bodies: Record<string, unknown> = { 'PA-P1': body, 'PA-P2': body, 'PB-P1': { ...bare, version: undefined, expected_version: 2, now_max: 4 } }
// The ticket reads wait until the test lets them land; a key in failing is refused.
let land: () => void = () => {}
const landed = new Promise<void>((r) => (land = r))
const failing = new Set<string>()
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: async (f: () => Promise<unknown>) => f(),
    api: {
      GET: async (path: string, o: { params: { path: { key: string } } }) => {
        if (path === '/v1/proposals/{key}') return { proposal: { key: o.params.path.key, body: bodies[o.params.path.key], reason: 'PA-17 is dropped' } }
        if (path === '/v1/tickets/{key}') {
          await landed
          if (failing.has(o.params.path.key)) throw new Error(`no ${o.params.path.key}`)
          return { ticket: tickets[o.params.path.key] }
        }
        throw new Error(`unexpected ${path}`)
      },
    },
  }
})
vi.mock('../arcs/data', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useFocus: (ws: string | undefined) => ({ data: ws === 'PB' ? bare : ws ? focus : undefined }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let host: HTMLDivElement | undefined
let root: Root | undefined
// Each test reads afresh: the reads are cached by key across tests.
afterEach(() => {
  act(() => root?.unmount())
  host?.remove()
  root = host = undefined
  clearCache()
})

function mount(node: ReactNode): HTMLDivElement {
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
  act(() => root!.render(node))
  return host
}

const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 10; i++) await Promise.resolve()
  })
}

function Head({ p = 'PA-P1', ws = 'PA' }: { p?: string; ws?: string }) {
  const head = useFocusHead(p, ws, Date.parse('2026-11-14T10:30:00'))
  return <p>{head ? head.text : 'none'}</p>
}

it('a proposal’s head waits for its arcs’ categories, then places a dropped exception out of the focus, never to Later', async () => {
  const host = mount(<Head />)
  await flush()
  // The proposal and the focus are read; the arcs are not.
  expect(host.textContent).toBe('none')
  land()
  await flush()
  expect(host.textContent).toBe('PA-17 Typo hints in the search box out of the focus')
})

// Review 42b N2: an arc whose read fails has no category, so the head would place a dropped one "to Later".
it('a proposal’s head stays unsaid while an arc’s read fails, so a dropped exception never reads to Later', async () => {
  land()
  failing.add('PA-17')
  try {
    const host = mount(<Head p="PA-P2" />)
    await flush()
    expect(host.textContent).toBe('none')
  } finally {
    failing.delete('PA-17')
  }
})

// Review 42b N3: with no arc named there is nothing to read, so the head never waits on a read.
it('a proposal that names no arc is headed once it and the focus are read', async () => {
  const host = mount(<Head p="PB-P1" ws="PB" />)
  await flush()
  expect(host.textContent).toBe('Projects in Now: at most 4')
})
