// @vitest-environment jsdom
// BAT-D120: wherever a person makes a new agent's connection, attach starts
// ticked beside read and write, is sent when left, and is not when unticked;
// a connection left to read keeps it off. An agent joining a workspace
// through the connection it has starts from what that connection holds. A
// handle that is typed becomes a new account only when the server has none by
// that name, however late or old a list of them is.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { ApiError } from '../../api/client'
import type { ConnectionRow } from '../../api/types'
import { GrantDialog } from '../AdminGrants'
import { AddAgentDialog } from './AddAgent'
import { AddConnectionDialog } from './Connections'
import { InviteDialog } from './MemberDialogs'

let connections: ConnectionRow[] = []
let accounts = ['impl-9']
let hold: Promise<void> | undefined
const sent: { path: string; body: { scopes?: string[]; confirm?: string[] } }[] = []
const answers: Record<string, () => unknown> = {
  '/v1/workspaces': () => ({ workspaces: [{ key: 'PA', name: 'Project A' }] }),
  '/v1/workspaces/{ws}/members': () => ({
    members: [
      { handle: 'lead', kind: 'human', access: 'admin', roles: [] },
      { handle: 'impl-9', kind: 'agent', access: 'agent', roles: ['implementer'] },
    ],
  }),
  '/v1/workspaces/{ws}/members/{handle}': () => ({ member: { handle: 'impl-8', kind: 'agent', access: 'agent', roles: ['implementer'] } }),
  '/v1/people': () => ({ people: [{ handle: 'lead' }] }),
  '/v1/agents': () => ({ agents: [{ handle: 'impl-9', display_name: 'impl-9', version: 1, workspaces: ['PB'], hosts: [] }] }),
  '/v1/connections': () => ({ connections }),
}
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      GET: vi.fn(async (path: string, init?: { params?: { path?: { handle?: string } } }) => {
        const handle = init?.params?.path?.handle ?? ''
        if (/^\/v1\/(agents|people)\/\{handle\}$/.test(path) && !accounts.includes(handle)) throw new (real.ApiError as typeof ApiError)({ status: 404, code: 'not_found', detail: `No ${handle}.` } as ApiError['problem'])
        if (path === '/v1/connections') await hold
        return { data: answers[path]?.() ?? {} }
      }),
      POST: vi.fn(async (path: string, init: { body: { scopes?: string[] } }) => {
        sent.push({ path, body: init.body })
        return { data: { member: { version: 1 }, connection: { id: 'c_9', version: 1 }, enrolment_code: 'bt_e_x', enroll_command: '', code_expires_at: 0 } }
      }),
    },
  }
})
vi.mock('../../session', async (orig) => {
  const me = { person: { handle: 'lead', operator: true } }
  return { ...((await orig()) as object), useMe: () => me, useSession: () => ({ me, isAdmin: () => true, membership: () => undefined }) }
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
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  connections = []
  accounts = ['impl-9']
  hold = undefined
  sent.length = 0
})

const settle = () => act(async () => new Promise((r) => setTimeout(r, 20)))

async function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter>{el}</MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  await settle()
  await settle()
  return host
}

const box = (host: HTMLElement, name: string) =>
  [...host.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].find((i) => (i.labels?.[0]?.textContent ?? '').trim().startsWith(name))!
const ticked = (host: HTMLElement) => ['read', 'write', 'attach', 'decide', 'propose', 'provision'].filter((n) => box(host, n).checked)
const click = async (host: HTMLElement, name: string) => act(async () => box(host, name).click())
const press = async (host: HTMLElement, text: string) => {
  await act(async () => [...host.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!.click())
  await settle()
}
const connectionSent = () => sent.find((s) => s.path === '/v1/agents/{handle}/connections')?.body

const fill = async (host: HTMLElement, name: string, value: string) =>
  act(async () => {
    const el = host.querySelector<HTMLInputElement>(`input[name="${name}"]`)!
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })

describe('Add connection', () => {
  const dialog = () => mount(<AddConnectionDialog ws="PA" agent="impl-9" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
  const label = (host: HTMLElement) => fill(host, 'host_label', 'box-k')

  it('starts with attach ticked, and sends it with no confirmation', async () => {
    const host = await dialog()
    expect(ticked(host)).toEqual(['read', 'write', 'attach'])
    await label(host)
    await press(host, 'Add connection')
    expect(connectionSent()?.scopes).toEqual(['read', 'write', 'attach'])
    expect(connectionSent()?.confirm).toBeUndefined()
  })
  it('sends what is left when the person unticks attach', async () => {
    const host = await dialog()
    await click(host, 'attach')
    expect(ticked(host)).toEqual(['read', 'write'])
    await label(host)
    await press(host, 'Add connection')
    expect(connectionSent()?.scopes).toEqual(['read', 'write'])
  })
  it('keeps attach off a connection left to read', async () => {
    const host = await dialog()
    await click(host, 'write')
    expect(ticked(host)).toEqual(['read'])
    await label(host)
    await press(host, 'Add connection')
    expect(connectionSent()?.scopes).toEqual(['read'])
  })

  const typed = async (handle: string) => {
    const host = await mount(<AddConnectionDialog ws="PA" newHandle={handle} title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await fill(host, 'agent_role', 'reviewer')
    await label(host)
    await press(host, 'Add connection')
    return sent.map((s) => s.path)
  }
  const joins = ['/v1/workspaces/{ws}/members', '/v1/agents/{handle}/connections']
  it('gives an agent that has an account no second one, when the list of agents does not name it', async () => {
    accounts = ['impl-9', 'rev-1']
    expect(await typed('rev-1')).toEqual(joins)
  })
  it('makes the account of a handle nobody has', async () => {
    expect(await typed('rev-2')).toEqual(['/v1/agents', ...joins])
  })
})

describe('Invite a person', () => {
  const invited = async (handle: string) => {
    const host = await mount(<InviteDialog ws="PA" onClose={() => {}} onInvited={async () => {}} />)
    await fill(host, 'handle', handle)
    await press(host, 'Invite')
    return sent.map((s) => s.path)
  }
  it('gives a person who has an account no second one, when the list of people does not name them', async () => {
    accounts = ['pat']
    expect(await invited('pat')).toEqual(['/v1/workspaces/{ws}/members'])
  })
  it('makes the account of a handle nobody has', async () => {
    expect(await invited('sam')).toEqual(['/v1/people', '/v1/workspaces/{ws}/members'])
  })
})

describe('New grant, for a coordinator to add agents', () => {
  it('starts with attach ticked, and takes it off with write, so a grant left with neither names none', async () => {
    const host = await mount(<GrantDialog ws="PA" operator onClose={() => {}} onDone={() => {}} />)
    const on = () => ['read', 'write', 'attach', 'decide'].filter((n) => box(host, n).checked)
    expect(on()).toEqual(['read', 'write', 'attach'])
    await click(host, 'write')
    expect(on()).toEqual(['read'])
    await click(host, 'write')
    expect(on()).toEqual(['read', 'write', 'attach'])
    await click(host, 'attach')
    expect(on()).toEqual(['read', 'write'])
  })
})

describe('Add to a workspace', () => {
  const dialog = (agent: string) => mount(<AddAgentDialog ws="PA" agent={agent} onClose={() => {}} onDone={() => {}} />)

  it('starts a new connection with attach ticked, for an agent with none to extend', async () => {
    expect(ticked(await dialog('impl-9'))).toEqual(['read', 'write', 'attach'])
  })
  it('carries out an Add pressed before the agent’s connections are read, once they are', async () => {
    let release = () => {}
    hold = new Promise<void>((r) => (release = r))
    connections = [{ id: 'c_1', agent: 'impl-8', host_label: 'box-a', workspaces: ['PB'], scopes: ['read', 'write'], responsible: 'lead', live_sessions: 0, version: 1, enrolled_at: 1 }]
    const host = await dialog('impl-8')
    await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="add-agent-add"]')!.click())
    expect(sent).toEqual([])
    await act(async () => release())
    await settle()
    expect(sent.map((s) => s.path)).toEqual(['/v1/agents/{handle}/connections/{id}/workspaces'])
  })
  it('starts from what the connection it has holds, so that connection keeps exactly that', async () => {
    connections = [{ id: 'c_1', agent: 'impl-8', host_label: 'box-a', workspaces: ['PB'], scopes: ['read', 'write'], responsible: 'lead', live_sessions: 0, version: 1, enrolled_at: 1 }]
    const host = await dialog('impl-8')
    const way = () => host.querySelector('[data-testid="add-agent-join"]')!.getAttribute('data-way')
    expect([ticked(host), way()]).toEqual([['read', 'write'], 'extend'])
    // write off and on again is the connection as it was.
    await click(host, 'write')
    expect([ticked(host), way()]).toEqual([['read'], 'separate'])
    await click(host, 'write')
    expect([ticked(host), way()]).toEqual([['read', 'write'], 'extend'])
  })
})
