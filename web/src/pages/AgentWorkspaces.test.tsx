// @vitest-environment jsdom
// Server admin's agents that make workspaces (BAT-4): the form names all the
// agent can do, sends that and nothing newer, and a refusal keeps what was
// filled in and says what changed; ending asks once; Check offers the end
// only while there is something to end.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import type { CheckRow, WorkspaceGrantConnection, WorkspaceGrantRow } from '../api/types'
import { clearCache } from '../api/useApi'
import { MadeActions } from '../components/EndAllowed'
import { ToastProvider } from '../ui/Toast'
import { AgentWorkspaces } from './AgentWorkspaces'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
vi.mock('../session', () => ({ useMe: () => ({ person: { handle: 'lead' } }), useSession: () => ({ me: { person: { handle: 'lead' } } }) }))

const DAY = 86_400_000
const grant = (p: Partial<WorkspaceGrantRow> = {}): WorkspaceGrantRow =>
  ({ id: 'wg_1', agent: 'coord-1', host_label: 'box-k', connection: 'c_1', giver: 'lead', state: 'live', used_count: 1, max_count: 3, made: [{ workspace: 'XA', at: Date.now() - DAY }], created_at: Date.now() - DAY, expires_at: Date.now() + 6 * DAY, version: 1, ...p }) as WorkspaceGrantRow
const conn = (p: Partial<WorkspaceGrantConnection> = {}): WorkspaceGrantConnection => ({ id: 'c_1', agent: 'coord-1', host_label: 'box-k', scopes: ['read', 'write', 'decide', 'provision'], ...p })

let host: HTMLElement
let root: ReturnType<typeof createRoot>
const post = vi.fn()
const get = vi.fn<(path: string, o: { params: { query: { connections?: boolean; agent?: string } } }) => Promise<unknown>>()
let total: number
let grants: WorkspaceGrantRow[]
let conns: WorkspaceGrantConnection[]
const reply = (data: unknown) => ({ data, response: new Response(null, { status: 200 }) })
const refused = (code: string, field?: string) => ({ error: { type: 'about:blank', title: 'No', status: 422, code, detail: 'The connection holds a live grant.', fix: 'workspace_grant.end', retryable: false, field }, response: new Response(null, { status: 422 }) })

beforeEach(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) { this.open = true }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) { this.open = false }
  Element.prototype.scrollIntoView ??= () => {}
  clearCache()
  grants = []
  conns = [conn()]
  post.mockReset()
  post.mockResolvedValue(reply({ agent: 'coord-1', expires_at: Date.now() + 7 * DAY, grant: { id: 'wg_1', version: 1 }, used_count: 0, event_seq: 1 }))
  vi.spyOn(api, 'POST').mockImplementation(post as never)
  total = 0
  get.mockReset()
  get.mockImplementation(async (_, o) => reply({ grants, total: grants.length, ...(o.params.query.connections && { connections: conns, connections_total: total || conns.length }) }))
  vi.spyOn(api, 'GET').mockImplementation(get as never)
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  vi.restoreAllMocks()
})
const draw = (el: React.ReactNode) =>
  act(async () =>
    root.render(
      <MemoryRouter>
        <ToastProvider>{el}</ToastProvider>
      </MemoryRouter>,
    ),
  )
const button = (name: string) => [...document.querySelectorAll('button')].filter((b) => b.textContent?.startsWith(name)).at(-1)!
const press = (name: string) => act(async () => button(name).click())
const field = (label: string) => document.getElementById([...document.querySelectorAll('label')].find((l) => l.textContent === label)!.htmlFor) as HTMLInputElement & HTMLSelectElement
const fill = (el: HTMLInputElement | HTMLSelectElement, v: string) =>
  act(async () => {
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')!.set!.call(el, v)
    el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
  })
const tick = () => act(async () => document.querySelector<HTMLInputElement>('input[type=checkbox]')!.click())
const formText = () => document.querySelector('[data-testid="let-agent-form"]')!.textContent!

/** The form, filled in: three workspaces, joined as implementer. */
async function filled() {
  await draw(<AgentWorkspaces />)
  await press('Allow an agent')
  await fill(field('How many'), '3')
  await tick()
}

describe('letting an agent make workspaces', () => {
  it('names all it can do in what it joins, the far-reaching first (ui_let_agent_powers)', async () => {
    await filled()
    expect(document.querySelector('[data-testid="let-agent-can"]')!.textContent).toBe(
      'It can add connections and agents where an admin allows it and answer the decisions its roles cover there. It can also read and write there, and is not an admin.',
    )
  })

  it('says on which day it ends, its year too, and when its connection cuts it short, before it is allowed', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: new Date(2026, 11, 30, 14, 5) })
    try {
      const until = () => document.getElementById(field('Until').getAttribute('aria-describedby')!)!.textContent!.replaceAll('\u00a0', ' ')
      conns = [conn({ expires_at: Date.now() + 10 * DAY })]
      await filled()
      // Seven days fit the width two selects share on a phone; the date has its own line.
      expect(field('Until').selectedOptions[0]!.textContent).toBe('7 days')
      expect(until()).toBe('6 Jan 2027 14:05')
      await fill(field('Until'), '30')
      expect(until()).toBe('9 Jan 2027 14:05, when its connection expires')
      // Allowed, the server's own date is said, whatever this computer's clock says.
      post.mockResolvedValueOnce(reply({ agent: 'coord-1', expires_at: Date.now() + 9 * DAY, grant: { id: 'wg_1', version: 1 }, used_count: 0, event_seq: 1 }))
      await press('Allow')
      expect(document.body.textContent!.replaceAll('\u00a0', ' ')).toContain('may make 3 workspaces until 8 Jan 2027 14:05.')
    } finally {
      vi.useRealTimers()
    }
  })

  it('sends what the person read (ui_let_agent_as_read)', async () => {
    await filled()
    await press('Allow')
    expect(post.mock.calls[0]![1].body).toMatchObject({ connection: 'c_1', max_count: 3, expires_in_days: 7, join: { roles: ['implementer'], scopes: ['read', 'write', 'decide', 'provision'] } })
    expect(document.querySelector('[data-testid="let-agent-form"]')).toBeNull()
  })

  it('refused, keeps what was filled in, says what changed in its own words, and sends the new only on another press (ui_let_agent_says_what_changed)', async () => {
    await filled()
    post.mockResolvedValueOnce(refused('validation_failed', 'join.scopes'))
    conns = [conn({ scopes: ['read', 'write', 'provision', 'arcs_propose'] })]
    const seen: (string | null)[] = []
    vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function (this: Element) { seen.push(this.getAttribute('role')) })
    await press('Allow')
    expect(seen).toEqual(['alert'])
    expect(formText()).toContain('Nothing was allowed.What coord-1 on box-k can do has changed since you opened this: it can now propose changes to the focus, and it can no longer answer the decisions its roles cover.')
    expect(formText()).not.toMatch(/grant|scope|provision/)
    expect([field('How many').value, field('Its roles there').value]).toEqual(['3', 'implementer'])
    expect(post).toHaveBeenCalledTimes(1)
    await press('Allow')
    expect(post.mock.calls[1]![1].body.join.scopes).toEqual(['read', 'write', 'provision', 'arcs_propose'])
  })

  it('says at the role field that a role is one it can’t have', async () => {
    await filled()
    post.mockResolvedValueOnce(refused('validation_failed', 'join.roles'))
    await press('Allow')
    expect(formText()).toContain('It can’t be an admin, owner, coordinator or operator there.')
  })

  it('shows an agent that may make some already, and lets no one choose it (ui_let_agent_one_each)', async () => {
    conns = [conn({ grant: 'wg_1' }), conn({ id: 'c_2', agent: 'coord-2' }), conn({ id: 'c_3', agent: 'coord-3' })]
    await draw(<AgentWorkspaces />)
    await press('Allow an agent')
    const taken = field('Agent and its computer').querySelector<HTMLOptionElement>('[value="c_1"]')!
    expect(taken.disabled).toBe(true)
    expect(taken.textContent).toBe('coord-1 on box-k: may make some already; stop that first')
    // Of several, none is chosen for the person, and Allow says so.
    await press('Allow')
    expect(formText()).toContain('Choose an agent.')
    expect(post).not.toHaveBeenCalled()
  })

  it('of more than one answer lists, finds an agent by its handle; an answer that comes late changes nothing', async () => {
    conns = [conn(), conn({ id: 'c_2', agent: 'coord-2' })]
    total = 73
    await draw(<AgentWorkspaces />)
    await press('Allow an agent')
    expect(formText()).toContain('The first 2 of 73 are listed.')
    // "coord-9" is answered before "coord-", whose answer holds none.
    let late = () => {}
    get.mockImplementationOnce(() => new Promise((done) => (late = () => done(reply({ grants: [], total: 0, connections: [], connections_total: 0 })))))
    await fill(field('Find an agent'), 'coord-')
    conns = [conn({ id: 'c_9', agent: 'coord-9' })]
    total = 1
    await fill(field('Find an agent'), 'coord-9')
    await act(async () => late())
    expect(get.mock.calls.at(-1)![1].params.query.agent).toBe('coord-9')
    expect([...field('Agent and its computer').querySelectorAll('option')].map((o) => o.textContent)).toEqual(['Choose one', 'coord-9 on box-k'])
  })

  it('with no agent to choose, says what one needs', async () => {
    conns = []
    await draw(<AgentWorkspaces />)
    await press('Allow an agent')
    expect(document.querySelector('dialog')!.textContent).toContain('An agent needs the permission “Add agents” on its connection, and none has it.')
    expect(document.querySelector('dialog button[type=submit]')).toBeNull()
  })
})

describe('the agents that make workspaces', () => {
  it('ends one after asking, and says what stays; one that is over already is no error', async () => {
    grants = [grant()]
    await draw(<AgentWorkspaces />)
    // It makes another after the page was read: the question says so.
    grants = [grant({ used_count: 2, made: [{ workspace: 'XA', at: 1 }, { workspace: 'XB', at: 2 }] })]
    await press('Stop…')
    expect(post).not.toHaveBeenCalled()
    const ask = document.querySelector('[data-testid="end-allowed"]')!.textContent
    expect(ask).toContain('1 of 3 is left now')
    expect(ask).toContain('XA and XB stay, and you are their admin.')
    post.mockResolvedValueOnce(refused('request_closed'))
    await press('Stop now')
    expect(post).toHaveBeenCalledTimes(1)
    expect(document.querySelector('[data-testid="end-allowed"]')).toBeNull()
    expect(document.body.textContent).toContain('That was over already')
  })

  it('asked about one that is over by now, says so and counts nothing as left', async () => {
    grants = [grant()]
    await draw(<AgentWorkspaces />)
    grants = [grant({ state: 'ended', end_reason: 'ended', ended_by: 'pat' })]
    await press('Stop…')
    const ask = document.querySelector('[data-testid="end-allowed"]')!.textContent
    expect(ask).toContain('coord-1 on box-k can make no more already.')
    expect(ask).not.toContain('left now')
  })

  it('from a server that has no such list, says that the server may be older', async () => {
    get.mockResolvedValue({ error: { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'No such address.', fix: '', retryable: false }, response: new Response(null, { status: 404 }) })
    await draw(<AgentWorkspaces />)
    expect(host.textContent).toContain('This server may be older than this page')
    await press('Allow an agent')
    expect(document.querySelector('dialog')!.textContent).toContain('This server may be older than this page')
  })

  it('says who allowed another person’s, and why one can make none for now', async () => {
    grants = [grant({ giver: 'pat', join_changed: true, join_roles: ['implementer'], join_scopes: ['read'] })]
    await draw(<AgentWorkspaces />)
    const row = document.querySelector('[data-testid="agent-allowed"]')!.textContent!
    expect(row).toContain('allowed by pat, the admin of each')
    expect(row).toContain('Joins each one as implementer. It can read there, and is not an admin.')
    expect(row).toContain('has changed since pat allowed this')
  })
})

describe('Check’s row of a workspace an agent made', () => {
  const row = { id: 'e0.1', source: 'workspace_made', object: 'wg_1', actor: 'coord-1', workspace: 'XA', what: 'x', at: 1 } as CheckRow
  const text = async () => (await draw(<ul><li><MadeActions r={row} href="/w/XA" rest="rest" /></li></ul>), host.querySelector('li')!.textContent)

  it('offers Open and the end while the agent can make more', async () => {
    grants = [grant()]
    expect(await text()).toBe('Open XAStop it making more… coord-1')
  })

  it('once stopped, leaves the keyboard on the row, or on the page where the row opens nothing', async () => {
    const frame = () => act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))))
    const main = document.body.appendChild(Object.assign(document.createElement('main'), { id: 'main', tabIndex: -1 }))
    for (const href of ['/w/XA', undefined]) {
      clearCache()
      grants = [grant()]
      await draw(<ul key={String(href)}><li>{href && <a href={href}>XA</a>}<MadeActions r={row} rest="rest" /></li></ul>)
      button('Stop it making more…').focus()
      await press('Stop it making more…')
      grants = [grant({ state: 'ended', end_reason: 'ended', ended_by: 'lead' })]
      await press('Stop now')
      await frame()
      expect(host.textContent).not.toContain('Stop it')
      expect(document.activeElement).toBe(href ? host.querySelector('li > a') : main)
    }
    main.remove()
  })

  it('offers no end of what is over (ui_let_agent_end_live)', async () => {
    grants = [grant({ state: 'used_up' })]
    expect(await text()).toBe('rest')
  })

  it('offers none to someone who no longer runs the server', async () => {
    expect(await text()).toBe('rest')
  })
})
