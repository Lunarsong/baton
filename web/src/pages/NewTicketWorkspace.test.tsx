// @vitest-environment jsdom
// The workspace a new ticket goes to is a field (R283, BAT-92): New ticket's
// Workspace select, among the workspaces where the person may file, starts at
// the page's; a change goes to that workspace's New ticket page with the
// title and the words written, and what the other config lacks starts again.
// With one workspace to file in, no select shows. Typed for a workspace the
// person only reads, the select shows with nothing chosen and Create waits
// for one (R286).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { call } from '../api/client'
import { ToastProvider } from '../ui/Toast'
import { NewTicketPage } from './NewTicket'

const people = vi.hoisted(() => ({
  memberships: [] as { workspace: string; name?: string; access: string; roles: string[] }[],
}))
const configs: Record<string, unknown> = {
  PA: { workflow: { initial: 'triage', states: [{ name: 'triage' }], transitions: [] }, types: ['task', 'bug'], priorities: ['normal'], labels: ['refunds'], fields: {} },
  PB: { workflow: { initial: 'triage', states: [{ name: 'triage' }], transitions: [] }, types: ['story'], priorities: ['normal'], labels: [], fields: {} },
  PV: { workflow: { initial: 'triage', states: [{ name: 'triage' }], transitions: [] }, types: ['task'], priorities: ['normal'], labels: [], fields: {} },
}
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: vi.fn(), api: { POST: vi.fn(), PATCH: vi.fn(), GET: vi.fn() } }
})
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: (ws: string) => ({ data: { config: configs[ws] }, loading: false }), useMembers: () => ({ data: { members: [] } }) }
})
vi.mock('./Templates', () => ({ useTemplates: () => ({ data: { templates: [] } }), templateName: (k: string) => k }))
vi.mock('../components/Page', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useWorkspaceLabel: (ws: string) => ws }))
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: people.memberships }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

function Where() {
  return <p data-testid="where">{useLocation().pathname}</p>
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(ms: typeof people.memberships, path = '/w/PA/new') {
  people.memberships.splice(0, people.memberships.length, ...ms)
  // The page's own history, so a test can count its entries (R286, N3).
  window.history.replaceState(null, '', path)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <BrowserRouter>
        <ToastProvider>
          <Routes>
            <Route
              path="/w/:ws/new"
              element={
                <>
                  <NewTicketPage />
                  <Where />
                </>
              }
            />
          </Routes>
        </ToastProvider>
      </BrowserRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

/** Sets a field as a person does: React reads the value through its own setter. */
function set(el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, value: string) {
  const proto = Object.getPrototypeOf(el) as object
  act(() => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
  })
}

const FILE_IN = [
  { workspace: 'PA', name: 'Project A', access: 'admin', roles: [] },
  { workspace: 'PB', name: 'Project B', access: 'member', roles: [] },
  { workspace: 'PV', name: 'Project V', access: 'viewer', roles: [] },
]

describe('New ticket’s Workspace select (R283)', () => {
  it('lists the workspaces where the person may file, starting at the page’s', () => {
    const host = mount(FILE_IN)
    const where = host.querySelector<HTMLSelectElement>('select[name="workspace"]')!
    expect(where).not.toBeNull()
    expect([...where.options].map((o) => [o.value, o.textContent])).toEqual([
      ['PA', 'Project A (PA)'],
      ['PB', 'Project B (PB)'],
    ])
    expect(where.value).toBe('PA')
  })

  it('shows none with one workspace to file in', () => {
    const host = mount([FILE_IN[0], FILE_IN[2]])
    expect(host.querySelector('[name="title"]')).not.toBeNull()
    expect(host.querySelector('select[name="workspace"]')).toBeNull()
  })

  it('goes to the other workspace’s New ticket with the title, goal and description; type and labels start again', () => {
    const host = mount(FILE_IN)
    set(host.querySelector<HTMLTextAreaElement>('[name="title"]')!, 'Reconcile the refunds file')
    set(host.querySelector<HTMLTextAreaElement>('textarea[name="goal"]')!, 'The totals match the bank.')
    set(host.querySelector<HTMLTextAreaElement>('textarea[name="notes"]')!, 'Line by line.')
    set(host.querySelector<HTMLSelectElement>('select[name="type"]')!, 'bug')
    act(() => host.querySelector<HTMLInputElement>('input[type="checkbox"][data-value="refunds"]')!.click())
    expect(host.querySelector<HTMLInputElement>('input[type="checkbox"][data-value="refunds"]')!.checked).toBe(true)

    // A switch replaces the page's history entry, so Back leaves New ticket (R286, N3).
    const entries = window.history.length
    set(host.querySelector<HTMLSelectElement>('select[name="workspace"]')!, 'PB')
    expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/w/PB/new')
    expect(window.history.length).toBe(entries)
    expect(host.querySelector<HTMLSelectElement>('select[name="workspace"]')!.value).toBe('PB')
    expect(host.querySelector<HTMLTextAreaElement>('[name="title"]')!.value).toBe('Reconcile the refunds file')
    expect(host.querySelector<HTMLTextAreaElement>('textarea[name="goal"]')!.value).toBe('The totals match the bank.')
    expect(host.querySelector<HTMLTextAreaElement>('textarea[name="notes"]')!.value).toBe('Line by line.')
    expect(host.querySelector<HTMLSelectElement>('select[name="type"]')!.value).toBe('story')

    set(host.querySelector<HTMLSelectElement>('select[name="workspace"]')!, 'PA')
    expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/w/PA/new')
    expect(window.history.length).toBe(entries)
    expect(host.querySelector<HTMLSelectElement>('select[name="type"]')!.value).toBe('task')
    expect(host.querySelector<HTMLInputElement>('input[type="checkbox"][data-value="refunds"]')!.checked).toBe(false)
    expect(host.querySelector<HTMLTextAreaElement>('[name="title"]')!.value).toBe('Reconcile the refunds file')
  })

  it('typed for a workspace the person only reads, shows the select with nothing chosen, and Create waits for one (R286)', async () => {
    const host = mount(FILE_IN, '/w/PV/new')
    const where = () => host.querySelector<HTMLSelectElement>('select[name="workspace"]')!
    const create = () => [...host.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent?.includes('Create ticket'))!
    expect(where().value).toBe('')
    expect([...where().options].map((o) => o.value)).toEqual(['', 'PA', 'PB'])
    expect(host.textContent).toContain('You only read Project V. Choose a workspace to file in.')
    expect(create().disabled).toBe(true)
    // Nor does the form send from the keyboard (Mod+Enter in the description asks the form).
    set(host.querySelector<HTMLTextAreaElement>('[name="title"]')!, 'Reconcile the refunds file')
    vi.mocked(call).mockClear()
    await act(async () => host.querySelector<HTMLFormElement>('form[data-testid="new-ticket"]')!.requestSubmit())
    expect(call).not.toHaveBeenCalled()

    set(where(), 'PB')
    expect(host.querySelector('[data-testid="where"]')!.textContent).toBe('/w/PB/new')
    expect(where().value).toBe('PB')
    expect(host.textContent).not.toContain('You only read')
    expect(create().disabled).toBe(false)
    expect(host.querySelector<HTMLTextAreaElement>('[name="title"]')!.value).toBe('Reconcile the refunds file')
  })

  it('typed for a workspace the person only reads, shows the select with one to file in, and says so with none (R286)', () => {
    const one = mount([FILE_IN[0], FILE_IN[2]], '/w/PV/new')
    expect([...one.querySelector<HTMLSelectElement>('select[name="workspace"]')!.options].map((o) => o.value)).toEqual(['', 'PA'])
    const none = mount([FILE_IN[2]], '/w/PV/new')
    expect(none.querySelector('select[name="workspace"]')).toBeNull()
    expect(none.textContent).toContain('You only read Project V.')
    expect([...none.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent?.includes('Create ticket'))!.disabled).toBe(true)
  })
})
