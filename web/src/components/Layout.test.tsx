// @vitest-environment jsdom
// Where Ask asks (R283, R284, BAT-92; R248): opened anywhere but on a
// ticket, Ask gets the person's workspaces, so its Workspace select shows,
// starting at the page's workspace, else the one used last; with neither,
// at the first, the select taking the first focus. On a ticket it asks
// there; with one workspace to file in, no list. With none to file in, + and
// q don't show, nor does the shortcuts help offer c and q (R286).
import { act, useContext } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { AskContext } from '../lib/ask'
import { ArchivedContext } from './Archived'
import type { AskDialogProps } from './AskDialog'
import { Layout } from './Layout'

const seen = vi.hoisted(() => ({ asks: [] as unknown[], memberships: [] as { workspace: string; name?: string; access: string; roles: string[] }[], usedLast: undefined as string | undefined, archived: undefined as string | undefined }))
// The archived workspace the page shows, as an operator reads it (R397).
vi.mock('../api/queries', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useArchived: (ws: string | undefined) => (ws && ws === seen.archived ? { key: ws, name: 'Project B', archived_at: 0 } : undefined),
}))
vi.mock('./AskDialog', () => ({
  AskDialog: (p: unknown) => {
    seen.asks.push(p)
    return <div data-testid="ask-stub" />
  },
}))
vi.mock('./AppBar', () => ({ AppBar: () => null }))
vi.mock('./ChooseWorkspace', () => ({ ChooseWorkspace: () => <div data-testid="choose-workspace" /> }))
vi.mock('./QuickActions', () => ({ QuickActions: () => <div data-testid="quick-stub" /> }))
vi.mock('../lib/current', async (orig) => ({ ...((await orig()) as Record<string, unknown>), lastWs: () => seen.usedLast, rememberWs: () => {}, rememberTicket: () => {} }))
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: seen.memberships }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

function Asker({ ticket }: { ticket?: string }) {
  const { ask, create } = useContext(AskContext)
  return (
    <>
      <button type="button" data-testid="ask" onClick={() => ask(ticket)}>
        Ask
      </button>
      <button type="button" data-testid="new" onClick={() => create()}>
        New ticket
      </button>
      <p data-testid="where">{useLocation().pathname}</p>
    </>
  )
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

/** Opens Ask at path, for a person in these workspaces who used usedLast last; the dialog's props. */
function askAt(path: string, ms: typeof seen.memberships, usedLast?: string, ticket?: string): AskDialogProps {
  const host = mount(path, ms, usedLast, ticket)
  act(() => host.querySelector<HTMLButtonElement>('[data-testid="ask"]')!.click())
  expect(host.querySelector('[data-testid="ask-stub"]')).not.toBeNull()
  return seen.asks[seen.asks.length - 1] as AskDialogProps
}

/** New ticket at path: the page it went to, or "choose" when it chose a workspace first. */
function newAt(path: string, ms: typeof seen.memberships, usedLast?: string): string {
  const host = mount(path, ms, usedLast)
  act(() => host.querySelector<HTMLButtonElement>('[data-testid="new"]')!.click())
  return host.querySelector('[data-testid="choose-workspace"]') ? 'choose' : host.querySelector('[data-testid="where"]')!.textContent!
}

function mount(path: string, ms: typeof seen.memberships, usedLast?: string, ticket?: string): HTMLElement {
  seen.memberships.splice(0, seen.memberships.length, ...ms)
  seen.usedLast = usedLast
  seen.asks = []
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route element={<Layout />}>
            <Route path="*" element={<Asker ticket={ticket} />} />
          </Route>
        </Routes>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const TWO = [
  { workspace: 'PA', name: 'Project A', access: 'admin', roles: [] },
  { workspace: 'PB', name: 'Project B', access: 'member', roles: [] },
]

describe('Layout’s Ask (R283, R284)', () => {
  it('at All workspaces with a workspace used last, passes the list and starts at the one used last, To first', () => {
    const p = askAt('/', TWO, 'PB')
    expect(p.ws).toBeUndefined()
    expect(p.workspaces?.map((o) => o.value)).toEqual(['PA', 'PB'])
    expect(p.start).toBe('PB')
    expect(p.chooseFirst).toBe(false)
  })

  it('at All workspaces with none used, passes the list and starts at the first, the select first (R248)', () => {
    const p = askAt('/', TWO)
    expect(p.workspaces?.map((o) => o.value)).toEqual(['PA', 'PB'])
    expect(p.start).toBe('PA')
    expect(p.chooseFirst).toBe(true)
  })

  it('on a workspace’s own pages, passes the list and starts at the page’s workspace, To first (R284)', () => {
    const p = askAt('/w/PB/board', TWO, 'PA')
    expect(p.ws).toBeUndefined()
    expect(p.workspaces?.map((o) => o.value)).toEqual(['PA', 'PB'])
    expect(p).toMatchObject({ start: 'PB', chooseFirst: false })
    expect(askAt('/?ws=PB', TWO, 'PA')).toMatchObject({ start: 'PB', chooseFirst: false })
    // A page the person only reads: the one used last, else the first with the select first.
    const three = [...TWO, { workspace: 'PV', name: 'Project V', access: 'viewer', roles: [] }]
    expect(askAt('/w/PV/board', three, 'PB')).toMatchObject({ start: 'PB', chooseFirst: false })
    expect(askAt('/w/PV/board', three)).toMatchObject({ start: 'PA', chooseFirst: true })
  })

  it('on a ticket, asks there with no list', () => {
    expect(askAt('/t/PA-7', TWO, 'PB', 'PA-7')).toMatchObject({ ws: 'PA', ticket: 'PA-7', workspaces: undefined })
  })

  it('q on a ticket the person only reads asks in a workspace to file in, not on that ticket (R286)', () => {
    mount('/t/PV-3', [TWO[0], { workspace: 'PV', name: 'Project V', access: 'viewer', roles: [] }])
    press('q')
    expect(seen.asks[seen.asks.length - 1]).toMatchObject({ ws: 'PA', ticket: undefined })
  })

  it('with one workspace to file in, passes no list', () => {
    const p = askAt('/', [TWO[0], { workspace: 'PV', name: 'Project V', access: 'viewer', roles: [] }])
    expect(p).toMatchObject({ ws: 'PA', workspaces: undefined })
    // A workspace the person only reads, the page's or the one used last, is not asked in (R283).
    expect(askAt('/w/PV/board', [TWO[0], { workspace: 'PV', access: 'viewer', roles: [] }])).toMatchObject({ ws: 'PA' })
    expect(askAt('/', [TWO[0], { workspace: 'PV', access: 'viewer', roles: [] }], 'PV')).toMatchObject({ ws: 'PA' })
  })
})

describe('Layout’s New ticket (R283, R248)', () => {
  it('goes to the one used last, where its page names it in a select; with none used, chooses first; with one to file in, goes there', () => {
    expect(newAt('/', TWO, 'PB')).toBe('/w/PB/new')
    expect(newAt('/', TWO)).toBe('choose')
    expect(newAt('/', [TWO[0], { workspace: 'PV', name: 'Project V', access: 'viewer', roles: [] }])).toBe('/w/PA/new')
    // A workspace the person only reads is not filed in: the one used last, else choose first (R283).
    const three = [...TWO, { workspace: 'PV', access: 'viewer', roles: [] }]
    expect([newAt('/w/PV/board', three, 'PB'), newAt('/w/PV/board', three), newAt('/', three, 'PV')]).toEqual(['/w/PB/new', 'choose', 'choose'])
  })
})

/** Presses a key on the page, as a person does; the shortcuts layer reads it. */
function press(key: string) {
  act(() => {
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
  })
}

describe('Layout’s + and q (R286)', () => {
  const READS = [
    { workspace: 'PV', name: 'Project V', access: 'viewer', roles: [] },
    { workspace: 'PW', name: 'Project W', access: 'viewer', roles: [] },
  ]

  it('don’t show to a person who only reads every workspace they’re in, and the help offers neither c nor q', () => {
    const host = mount('/w/PV/board', READS, 'PV')
    expect(host.querySelector('[data-testid="quick-stub"]')).toBeNull()
    press('q')
    press('c')
    expect(host.querySelector('[data-testid="ask-stub"]')).toBeNull()
    expect(host.querySelector('[data-testid="choose-workspace"]')).toBeNull()
    expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/w/PV/board')
    press('?')
    const help = document.querySelector('dialog')!.textContent
    expect(help).toContain('Go to the Dashboard')
    expect(help).not.toContain('Create a ticket')
    expect(help).not.toContain('Ask a question')
  })

  it('show with a workspace to file in, and the help offers c and q', () => {
    const host = mount('/w/PV/board', [...READS, TWO[1]], 'PV')
    expect(host.querySelector('[data-testid="quick-stub"]')).not.toBeNull()
    press('?')
    const help = document.querySelector('dialog')!.textContent
    expect(help).toContain('Create a ticket')
    expect(help).toContain('Ask a question')
  })

  it('don’t show in an archived workspace, nor do c and q, since nothing can be added there (R397)', () => {
    seen.archived = 'PB'
    try {
      const host = mount('/w/PB/board', TWO, 'PA')
      expect(host.querySelector('[data-testid="quick-stub"]')).toBeNull()
      press('c')
      press('q')
      expect(host.querySelector('[data-testid="choose-workspace"]')).toBeNull()
      expect(host.querySelector('[data-testid="ask-stub"]')).toBeNull()
      expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/w/PB/board')
    } finally {
      seen.archived = undefined
    }
  })
})

// Restore makes the workspace live, and the banner's Restore, or Config's,
// goes with the focus on it: the focus goes to the page's main region, as
// a dialog's close sends it, not to the page's body (R397).
// A restore heard from elsewhere leaves a focus that is on the page, as on
// a field, where it is.
function Restorer() {
  const archived = useContext(ArchivedContext)
  return (
    <>
      <input aria-label="A field" data-testid="field" />
      {archived && (
        <button type="button" data-testid="restore">
          Restore
        </button>
      )}
    </>
  )
}

/** The focus after PB, archived with the focus on `on`, turns live. */
function focusAfterRestore(on: 'restore' | 'field'): Element | null {
  seen.archived = 'PB'
  try {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const tree = () => (
      <MemoryRouter initialEntries={['/w/PB/board']}>
        <Routes>
          <Route element={<Layout />}>
            <Route path="*" element={<Restorer />} />
          </Route>
        </Routes>
      </MemoryRouter>
    )
    act(() => root.render(tree()))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    host.querySelector<HTMLElement>(`[data-testid="${on}"]`)!.focus()
    expect(document.activeElement?.getAttribute('data-testid')).toBe(on)
    seen.archived = undefined
    act(() => root.render(tree()))
    expect(host.querySelector('[data-testid="restore"]')).toBeNull()
    return document.activeElement
  } finally {
    seen.archived = undefined
  }
}

describe('restored', () => {
  it('sends the focus to the page’s main region when Restore goes with it', () => {
    expect(focusAfterRestore('restore')?.id).toBe('main')
  })

  it('leaves the focus on a field where it is', () => {
    expect(focusAfterRestore('field')?.getAttribute('data-testid')).toBe('field')
  })
})
