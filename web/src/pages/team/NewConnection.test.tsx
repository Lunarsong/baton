// @vitest-environment jsdom
// BAT-D120: wherever a person makes a new agent's connection, attach starts
// ticked beside read and write, is sent when left, and is not when unticked;
// a connection left to read keeps it off. An agent joining a workspace
// through the connection it has starts from what that connection holds. A
// handle that is typed becomes a new account only when the server has none by
// that name, however late or old a list of them is. Nothing is sent that the
// dialog has not shown, nor after Cancel (BAT-265).
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import type { ConnectionRow } from '../../api/types'
import { lateCode, notKnown, UNANSWERED } from '../../lib/addAgent'
import { keys } from '../../api/queries'
import { clearCache, invalidate, useApi } from '../../api/useApi'
import { ToastProvider } from '../../ui/Toast'
import { GrantDialog } from '../AdminGrants'
import { AddAgentDialog } from './AddAgent'
import { AddConnectionDialog, PermissionsDialog } from './Connections'
import { InviteDialog } from './MemberDialogs'

const theMembers = [
  { handle: 'lead', kind: 'human', access: 'admin', roles: [] },
  { handle: 'impl-9', kind: 'agent', access: 'agent', roles: ['implementer'] },
]
let members: object[] = theMembers
let connections: ConnectionRow[] = []
let accounts = ['impl-9']
/** Whether the viewer, an operator and no member anywhere, is an admin of every workspace. */
let admin = true
/** Whether the viewer is an operator. */
let operator = true
/** The workspace impl-3 to impl-7 are in already, as agent.list says when asked of one. */
let inAlready = ''
/** What the next write is answered with, instead of being taken. */
let refuse: (() => unknown) | undefined
/** Holds or fails a read, by its path and the agent or workspace it asks of; or a write, by "POST " and its path. */
let hold: ((path: string, of?: string) => Promise<void> | undefined) | undefined
const sent: { path: string; handle?: string; body: { scopes?: string[]; confirm?: string[]; workspace?: string; handle?: string; roles?: string[] } }[] = []
const answers: Record<string, () => unknown> = {
  '/v1/workspaces': () => ({ workspaces: [{ key: 'PA', name: 'Project A' }] }),
  '/v1/workspaces/{ws}/members': () => ({ members }),
  '/v1/workspaces/{ws}/members/{handle}': () => ({ member: { handle: 'impl-8', kind: 'agent', access: 'agent', roles: ['implementer'] } }),
  '/v1/people': () => ({ people: [{ handle: 'lead', operator: true }] }),
  '/v1/agents': () => ({ agents: [{ handle: 'impl-9', display_name: 'impl-9', version: 1, workspaces: ['PB'], hosts: [] }] }),
  '/v1/connections': () => ({ connections }),
}
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      PATCH: vi.fn(async (path: string, init: { body: { scopes?: string[] } }) => (sent.push({ path, body: init.body }), { data: {} })),
      GET: vi.fn(async (path: string, init?: { params?: { path?: { handle?: string }; query?: { agent?: string; in?: string } } }) => {
        const handle = init?.params?.path?.handle ?? ''
        if (/^\/v1\/(agents|people)\/\{handle\}$/.test(path) && !accounts.includes(handle)) throw new (real.ApiError as typeof ApiError)({ status: 404, code: 'not_found', detail: `No ${handle}.` } as ApiError['problem'])
        await hold?.(path, init?.params?.query?.agent ?? init?.params?.query?.in)
        if (path === '/v1/agents' && init?.params?.query?.in) return { data: { agents: ['impl-3', 'impl-4', 'impl-5', 'impl-6', 'impl-7'].map((h) => ({ handle: h, version: 1, workspaces: ['PB'], hosts: [], in_workspace: init.params!.query!.in === inAlready })) } }
        return { data: answers[path]?.() ?? {} }
      }),
      POST: vi.fn(async (path: string, init: { params?: { path?: { handle?: string } }; body: { scopes?: string[] } }) => {
        sent.push({ path, handle: init.params?.path?.handle, body: init.body })
        await hold?.(`POST ${path}`)
        const no = refuse
        refuse = undefined
        if (no) throw no()
        return { data: { member: { version: 1 }, connection: { id: 'c_9', version: 1 }, invitation_link: path === '/v1/people' && !accounts.includes((init.body as { handle?: string }).handle ?? '') ? 'https://baton.example/i/1' : undefined, enrolment_code: 'bt_e_x', enroll_command: '', code_expires_at: 0 } }
      }),
    },
  }
})
vi.mock('../../session', async (orig) => {
  const me = { person: { handle: 'lead', get operator() { return operator } } }
  return { ...((await orig()) as object), useMe: () => me, useSession: () => ({ me, isAdmin: () => admin, membership: () => undefined }) }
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
  operator = true
  for (const c of cleanup) c()
  cleanup = []
  members = theMembers
  connections = []
  accounts = ['impl-9']
  inAlready = ''
  refuse = undefined
  hold = undefined
  sent.length = 0
  clearCache()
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
/** Holds the reads that match until the function it returns is called. */
const holdReads = (match: (path: string, of?: string) => boolean) => {
  let release = () => {}
  const until = new Promise<void>((r) => (release = r))
  hold = (path, of) => (match(path, of) ? until : undefined)
  return async () => {
    await act(async () => release())
    for (let i = 0; i < 4; i++) await settle()
  }
}

const fill = async (host: HTMLElement, name: string, value: string) =>
  act(async () => {
    const el = host.querySelector<HTMLInputElement>(`input[name="${name}"]`)!
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })

const choose = async (host: HTMLElement, name: string, value: string) => {
  await act(async () => {
    const el = host.querySelector<HTMLSelectElement>(`select[name="${name}"]`)!
    Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('change', { bubbles: true }))
  })
  await settle()
}
/** No answer came to a write, which the server may have stored. */
const unanswered = () => new ApiError({ status: 0, code: 'network', detail: 'The server could not be reached.', fix: '' } as ApiError['problem'])

const failReads = (match: (path: string, of?: string) => boolean) => {
  hold = (path, of) => (match(path, of) ? Promise.reject(new ApiError({ status: 500, code: 'internal', detail: 'It broke.', fix: '' } as ApiError['problem'])) : undefined)
}
/** The button that acts, whatever it says; why it cannot be pressed, as it names it; and every way to press it. */
const act1 = (host: HTMLElement) => host.querySelector<HTMLButtonElement>('button[type="submit"]')!
const why = (host: HTMLElement) => document.getElementById(act1(host).getAttribute('aria-describedby')!)?.textContent
const blocked = (host: HTMLElement) => act1(host).getAttribute('aria-disabled') === 'true'
const pressEveryWay = async (host: HTMLElement) => {
  await act(async () => act1(host).click())
  await act(async () => host.querySelector('form')!.requestSubmit())
  await settle()
}
const statuses = (host: HTMLElement) => [...host.querySelectorAll('[role="status"]')].map((x) => x.textContent).filter(Boolean)
const paths = () => sent.map((s) => s.path)
const STOPPING = 'Stopping: one request is on its way, and nothing more is sent.'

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
    await press(host, 'Make the agent')
    return sent.map((s) => s.path)
  }
  const joins = ['/v1/workspaces/{ws}/members', '/v1/agents/{handle}/connections']
  const making = ['/v1/agents', joins[1]]
  it('starts a new agent on the workspace’s default role, says whose it is, and sends it unless the person changes it (BAT-304)', async () => {
    answers['/v1/workspaces/{ws}/config'] = () => ({ config: { default_role: 'builder' } })
    cleanup.push(() => delete answers['/v1/workspaces/{ws}/config'])
    const host = await mount(<AddConnectionDialog ws="PA" newHandle="rev-30" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    const role = () => host.querySelector<HTMLInputElement>('input[name="agent_role"]')!.value
    expect([role(), host.textContent]).toEqual(['builder', expect.stringContaining('It starts on PA’s default for new agents, builder: choose another, or type a new one.')])
    await label(host)
    await fill(host, 'agent_role', '')
    await press(host, 'Make the agent')
    expect([role(), sent]).toEqual(['', []])
    act(() => cleanup.pop()!())
    const again = await mount(<AddConnectionDialog ws="PA" newHandle="rev-31" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await label(again)
    await press(again, 'Make the agent')
    expect(sent.find((s) => s.path === making[0])?.body.roles).toEqual(['builder'])
  })
  it('opens on a new agent when A new agent… was chosen with nothing typed, and not on the first one the workspace has (BAT-304)', async () => {
    const asksForItsHandle = async (newHandle?: string) =>
      !!(await mount(<AddConnectionDialog ws="PA" newHandle={newHandle} title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)).querySelector('input[name="agent_handle"]')
    expect([await asksForItsHandle(''), await asksForItsHandle()]).toEqual([true, false])
  })
  it('tells an admin what a new name does, that they answer for the agent and who sees it; an operator, only what it does (BAT-322)', async () => {
    const hint = async () => (await mount(<AddConnectionDialog ws="PA" newHandle="" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)).textContent
    expect(await hint()).toContain('It joins PA as an agent; a name no agent has yet makes a new one.')
    operator = false
    expect(await hint()).toContain('A new name makes a new agent, for PA only. You answer for it, and lead sees that you made it.')
  })
  it('makes a new agent for the one workspace, and offers an agent that exists every one (BAT-322)', async () => {
    const one = answers['/v1/workspaces']
    answers['/v1/workspaces'] = () => ({ workspaces: [{ key: 'PA', name: 'Project A' }, { key: 'PB', name: 'Project B' }] })
    cleanup.push(() => (answers['/v1/workspaces'] = one))
    const host = await mount(<AddConnectionDialog ws="PA" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await click(host, 'PB')
    expect([box(host, 'PA').checked, box(host, 'PB').checked, host.textContent]).toEqual([true, true, expect.stringContaining('The agent must be a member of each.')])
    // Another agent, by a name nobody has: PB, ticked before, is neither offered nor sent.
    await choose(host, 'agent', '*other')
    await fill(host, 'agent_handle', 'rev-14')
    await fill(host, 'agent_role', 'reviewer')
    await label(host)
    expect([box(host, 'PB'), host.textContent]).toEqual([undefined, expect.stringContaining('A new agent starts in one workspace: you can add it to another afterwards.')])
    await press(host, 'Make the agent')
    expect((connectionSent() as { workspaces?: string[] }).workspaces).toEqual(['PA'])
  })
  // The refusals' words are lib/newAgent.test.ts's; here, where each shows and what the next press sends (BAT-322).
  const refusal = (code: string, more: object) => () => new ApiError({ status: 400, code, detail: 'The server’s words.', fix: 'Its fix.', ...more } as ApiError['problem'])
  const underName = (host: HTMLElement) => {
    const el = host.querySelector<HTMLInputElement>('input[name="agent_handle"]')!
    const of = (el.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent)
    return { text: of.join(' '), invalid: el.getAttribute('aria-invalid'), focused: document.activeElement === el }
  }
  const refusing = async (handle: string, why: () => unknown) => {
    refuse = why
    const host = await mount(<AddConnectionDialog ws="PA" newHandle={handle} title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await fill(host, 'agent_role', 'reviewer')
    await label(host)
    await press(host, 'Make the agent')
    await settle()
    // What was refused; from here on, what the next press sends.
    expect(sent.splice(0).map((r) => r.path)).toEqual(['/v1/agents'])
    return host
  }
  it('says under the name why it is refused, takes the focus there, and not the server’s words; another name takes it back', async () => {
    operator = false
    const host = await refusing('rev-l3', refusal('validation_failed', { field: 'handle', like: 'rev-13' }))
    expect(underName(host)).toEqual({ text: expect.stringContaining('rev-l3 reads like rev-13: choose a different name.'), invalid: 'true', focused: true })
    expect(host.textContent).not.toContain('The server’s words.')
    await fill(host, 'agent_handle', 'rev-14')
    expect(underName(host).invalid).not.toBe('true')
    await press(host, 'Make the agent')
    expect(paths()).toEqual(making)
  })
  it('says under the name that the month is full, whatever name is typed', async () => {
    operator = false
    const host = await refusing('rev-40', refusal('access_required', { limit: 10, next_at: Date.now() + 86_400_000, who_can: { actors: ['lead'] } }))
    await fill(host, 'agent_handle', 'rev-41')
    expect(underName(host).text).toMatch(/PA’s admins have made 10 new agents in 30 days, .* or ask lead to make it now\./)
  })
  it('adds the agent that has a name in use, when it is the one meant, and makes none', async () => {
    operator = false
    const host = await refusing('bot-7', refusal('validation_failed', { field: 'handle', taken: true }))
    await press(host, 'Add bot-7')
    expect(paths()).toEqual(joins)
  })
  it('asks for the powers ticked since before it adds the agent that has the name, and forgets that it was asked once taken back', async () => {
    operator = false
    const host = await refusing('bot-7', refusal('validation_failed', { field: 'handle', taken: true }))
    await click(host, 'decide')
    await press(host, 'Add bot-7')
    expect(sent).toEqual([])
    await press(host, 'Cancel')
    await press(host, 'Make the agent')
    await press(host, 'Give these permissions')
    expect(paths()).toEqual(making)
    sent.length = 0
    act(() => cleanup.pop()!())
    const again = await refusing('bot-7', refusal('validation_failed', { field: 'handle', taken: true }))
    await click(again, 'decide')
    await press(again, 'Add bot-7')
    await press(again, 'Give these permissions')
    expect([paths(), connectionSent()?.confirm]).toEqual([joins, ['decide']])
  })
  it('says of an agent it can’t add why, and what to do, not that its name is another’s', async () => {
    operator = false
    accounts = ['impl-9', 'rev-1']
    for (const [code, field, text] of [
      ['validation_failed', 'handle', 'rev-1 is in PA already: choose it under Agent to add a connection for it.'],
      ['validation_failed', 'access', 'rev-1 is a person: choose a different name for the agent.'],
      ['invalid_reference', 'handle', 'rev-1 is disabled: ask lead to enable it, or choose a different name.'],
    ]) {
      refuse = refusal(code, { field })
      expect(await typed('rev-1')).toEqual([joins[0]])
      expect(underName(document.body).text).toContain(text)
      sent.length = 0
      act(() => cleanup.pop()!())
    }
  })
  it('asks again for an agent whose making got no answer, under the same key, and goes on to its connection', async () => {
    operator = false
    refuse = unanswered
    expect(await typed('rev-13')).toEqual(['/v1/agents'])
    const [first] = sent.splice(0)
    accounts = ['impl-9', 'rev-13']
    await press(document.body, 'Make the agent')
    expect([paths(), sent[0].body]).toEqual([making, first.body])
  })
  it('asks an operator about a name that reads like another, and makes it at the next press', async () => {
    const host = await refusing('rev-l3', refusal('confirmation_required', { needed: ['like_handle'], like: 'rev-13' }))
    expect([underName(host).text, sent]).toEqual([expect.stringContaining('rev-l3 reads like rev-13: choose a different name, or make it anyway.'), []])
    await press(host, 'Make it anyway')
    expect(sent[0]).toMatchObject({ path: '/v1/agents', body: { handle: 'rev-l3', confirm: ['like_handle'] } })
  })
  it('tells one who has just lost the role whom to ask', async () => {
    operator = false
    const host = await refusing('rev-42', refusal('access_required', { status: 403, who_can: { actors: ['lead'] } }))
    expect(host.querySelector('[role="alert"]')!.textContent).toMatch(/^You don’t look after Project A now, or it is archived: ask lead to add rev-42\.Details/)
  })
  it('gives an agent that has an account no second one, when the list of agents does not name it', async () => {
    accounts = ['impl-9', 'rev-1']
    expect(await typed('rev-1')).toEqual(joins)
  })
  it('makes the account of a handle nobody has', async () => {
    expect(await typed('rev-2')).toEqual(making)
    // One write makes it and puts it in the workspace, in its role there (BAT-322).
    expect(sent[0].body).toMatchObject({ handle: 'rev-2', workspace: 'PA', roles: ['reviewer'] })
  })
  it('sends nothing when it is closed while the server is asked for the account', async () => {
    accounts = ['rev-3']
    const release = holdReads((path) => path === '/v1/agents/{handle}')
    const sentThen = await typed('rev-3')
    act(() => cleanup.pop()!())
    await release()
    expect([sentThen, sent]).toEqual([[], []])
  })

  it('cannot be pressed until the agents are read, says why, and then takes the agent it shows', async () => {
    const release = holdReads((path) => path === '/v1/workspaces/{ws}/members')
    const host = await mount(<AddConnectionDialog ws="PA" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await label(host)
    const agent = host.querySelector<HTMLSelectElement>('select[name="agent"]')!
    act1(host).focus()
    await pressEveryWay(host)
    expect([blocked(host), act1(host).disabled, act1(host).textContent, document.activeElement === act1(host)]).toEqual([true, false, 'Add connection', true])
    expect([why(host), statuses(host), agent.selectedOptions[0].textContent]).toEqual(['Loading the members of PA…', ['Loading the members of PA…'], 'Loading…'])
    await release()
    expect([sent, blocked(host), agent.value]).toEqual([[], false, 'impl-9'])
    await press(host, 'Add connection')
    expect(sent.map((s) => [s.path, s.handle])).toEqual([['/v1/agents/{handle}/connections', 'impl-9']])
  })
  it('offers a failed read of the agents again, with what was typed kept, and gives the agent the focus', async () => {
    failReads((path) => path === '/v1/workspaces/{ws}/members')
    const host = await mount(<AddConnectionDialog ws="PA" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await label(host)
    await pressEveryWay(host)
    expect([blocked(host), sent, host.querySelector('[role="alert"]')?.textContent]).toEqual([true, [], expect.stringContaining('PA’s members could not be read.')])
    hold = undefined
    const again = host.querySelector<HTMLButtonElement>('[data-testid="try-again"]')!
    again.focus()
    await act(async () => again.click())
    await settle()
    expect([blocked(host), host.querySelector('[role="alert"]'), host.querySelector<HTMLInputElement>('input[name="host_label"]')!.value]).toEqual([false, null, 'box-k'])
    expect(document.activeElement).toBe(host.querySelector('select[name="agent"]'))
  })

  const enrolling = async (handle: string, held: string) => {
    const onClose = vi.fn()
    const onAdded = vi.fn()
    const host = await mount(<AddConnectionDialog ws="PA" newHandle={handle} title="Enrol an agent" onClose={onClose} onAdded={onAdded} />)
    await fill(host, 'agent_role', 'reviewer')
    await label(host)
    const release = holdReads((path) => path === held)
    await press(host, 'Make the agent')
    return { host, onClose, onAdded, release }
  }
  const left = (host: HTMLElement) => host.querySelector('[data-testid="add-connection-left"]')?.textContent
  it('sends nothing more once cancelled, and says the account that was made', async () => {
    const { host, onClose, onAdded, release } = await enrolling('rev-5', 'POST /v1/agents')
    await press(host, 'Cancel')
    expect([why(host), onClose.mock.calls.length]).toEqual([STOPPING, 0])
    await release()
    expect([paths(), left(host), onAdded.mock.calls.length]).toEqual([['/v1/agents'], 'rev-5 is made, and is in PA, with no connection: none was made. Its row on Team adds one.', 0])
    await press(host, 'Close')
    expect(onClose).toHaveBeenCalledTimes(1)
  })
  it('says the account and the membership made before a refusal, when cancelled after it', async () => {
    const { host, onClose, release } = await enrolling('rev-6', 'POST /v1/agents/{handle}/connections')
    refuse = () => new ApiError({ status: 403, code: 'access_required', detail: 'Not here.', fix: '' } as ApiError['problem'])
    await release()
    expect(paths()).toEqual(making)
    // What is left is the connection: the form says so, and another press makes no second agent.
    expect([host.textContent, act1(host).textContent]).toEqual([expect.stringContaining('rev-6 is made, and is in PA. What is left is its connection.'), 'Add connection'])
    await press(host, 'Add connection')
    expect(paths()).toEqual([...making, making[1]])
    await press(host, 'Cancel')
    expect([left(host), onClose.mock.calls.length]).toEqual(['rev-6 is made, and is in PA, with no connection: none was made. Its row on Team adds one.', 0])
  })
  it('sends nothing more when cancelled after its powers were given', async () => {
    accounts = ['rev-10']
    const host = await mount(<AddConnectionDialog ws="PA" newHandle="rev-10" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await fill(host, 'agent_role', 'reviewer')
    await label(host)
    await click(host, 'decide')
    await press(host, 'Make the agent')
    const release = holdReads((path) => path.startsWith('POST '))
    await press(host, 'Give these permissions')
    await press(host, 'Cancel')
    await release()
    expect([paths(), left(host)]).toEqual([['/v1/workspaces/{ws}/members'], 'rev-10 is now a member of PA, with no connection: none was made. Its row on Team adds one.'])
  })
  it('shows the code when the request on its way at Cancel was the last', async () => {
    const { host, onClose, onAdded, release } = await enrolling('rev-7', 'POST /v1/agents/{handle}/connections')
    await press(host, 'Cancel')
    await release()
    expect([onAdded.mock.calls.length, onClose.mock.calls.length, left(host)]).toEqual([1, 0, undefined])
  })
  it('does not close a dialog opened since, when the answer to a request on its way comes after this one has gone', async () => {
    const { host, onClose, release } = await enrolling('rev-14', 'POST /v1/agents')
    refuse = () => new ApiError({ status: 403, code: 'access_required', detail: 'Not here.', fix: '' } as ApiError['problem'])
    await press(host, 'Cancel')
    act(() => cleanup.pop()!())
    await release()
    expect([paths(), onClose.mock.calls.length]).toEqual([['/v1/agents'], 0])
  })
  it('can be tried again, under the same key, after a Cancel whose request got no answer', async () => {
    const { host, onAdded, release } = await enrolling('rev-15', 'POST /v1/agents')
    refuse = unanswered
    await press(host, 'Cancel')
    await release()
    await press(host, 'Make the agent')
    const asked = sent.map((s) => [s.path, (s.body as { idempotency_key?: string }).idempotency_key])
    expect([asked[1], paths().slice(2), onAdded.mock.calls.length]).toEqual([asked[0], [joins[1]], 1])
  })
  it('stays, saying so, when nobody can tell whether the request on its way at Cancel was stored', async () => {
    const { host, onClose, release } = await enrolling('rev-8', 'POST /v1/agents')
    refuse = () => new ApiError({ status: 0, code: 'network', detail: 'The server could not be reached.', fix: '' } as ApiError['problem'])
    await press(host, 'Cancel')
    await release()
    expect([paths(), onClose.mock.calls.length, host.querySelector('[role="alert"]')?.textContent]).toEqual([['/v1/agents'], 0, expect.stringContaining('The server could not be reached.')])
    await press(host, 'Cancel')
    expect(onClose).toHaveBeenCalledTimes(1)
  })
  it('says what was made after a double click on Cancel too', async () => {
    const { host, onClose, release } = await enrolling('rev-9', 'POST /v1/agents')
    await press(host, 'Cancel')
    await press(host, 'Cancel')
    expect([why(host), onClose.mock.calls.length]).toEqual([STOPPING, 0])
    await release()
    expect([paths(), left(host), onClose.mock.calls.length]).toEqual([['/v1/agents'], 'rev-9 is made, and is in PA, with no connection: none was made. Its row on Team adds one.', 0])
  })
  it('closes at a second Cancel once ten seconds bring no answer, says what was made before, and still shows a code that comes later', async () => {
    const { host, onAdded, release } = await enrolling('rev-11', 'POST /v1/agents/{handle}/connections')
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    await act(async () => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Cancel')!.click())
    await act(async () => void vi.advanceTimersByTime(10_000))
    vi.useRealTimers()
    expect([why(host), left(host)]).toEqual(['Still no answer to the request on its way. Cancel again closes this without it.', undefined])
    await press(host, 'Cancel')
    expect([left(host), onAdded.mock.calls.length]).toEqual([`rev-11 is made, and is in PA. ${UNANSWERED}`, 0])
    await release()
    expect(onAdded).toHaveBeenCalledTimes(1)
  })
  it('does not say that no connection was made when nobody can tell', async () => {
    const { host, release } = await enrolling('rev-12', 'POST /v1/agents/{handle}/connections')
    refuse = unanswered
    await release()
    await press(host, 'Cancel')
    expect(left(host)).toBe(`rev-12 is made, and is in PA. ${UNANSWERED}`)
  })

  const responsible = (host: HTMLElement) => host.querySelector<HTMLSelectElement>('select[name="responsible"]')!
  it('sends the responsible human it shows: nobody until the members are read, and where the viewer is none of them, the one chosen', async () => {
    members = [{ handle: 'ada', kind: 'human', access: 'admin', roles: [] }, { handle: 'impl-9', kind: 'agent', access: 'agent', roles: [] }]
    const release = holdReads((path) => path === '/v1/workspaces/{ws}/members')
    const host = await dialog()
    await label(host)
    await pressEveryWay(host)
    expect([responsible(host).selectedOptions[0].textContent, blocked(host), sent]).toEqual(['Loading…', true, []])
    await release()
    await press(host, 'Add connection')
    expect([responsible(host).selectedOptions[0].textContent, sent, host.textContent]).toEqual(['Choose a person…', [], expect.stringContaining('Choose who answers for it.')])
    await choose(host, 'responsible', 'ada')
    await press(host, 'Add connection')
    expect(sent.map((s) => (s.body as { responsible?: string }).responsible)).toEqual(['ada'])
  })
  it('shows the agent it would send when the workspace no longer has it, not the first of those it has', async () => {
    const host = await mount(<AddConnectionDialog ws="PA" agent="impl-1" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    expect(host.querySelector<HTMLSelectElement>('select[name="agent"]')!.selectedOptions[0].textContent).toBe('impl-1 (not in PA now)')
  })
  it('keeps Another agent, and its handle, when the workspace changes, and takes back the asking for its powers', async () => {
    const host = await mount(<AddConnectionDialog choices={[{ key: 'PA', name: 'Project A' }, { key: 'PC', name: 'Project C' }]} newHandle="rev-13" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await fill(host, 'agent_role', 'reviewer')
    await label(host)
    await click(host, 'decide')
    await press(host, 'Make the agent')
    expect(act1(host).textContent).toBe('Give these permissions')
    await choose(host, 'workspace', 'PC')
    await settle()
    expect([blocked(host), host.querySelector<HTMLInputElement>('input[name="agent_handle"]')?.value, act1(host).textContent]).toEqual([false, 'rev-13', 'Make the agent'])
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
  it('sends nothing when it is closed while the server is asked for the account', async () => {
    accounts = ['pat']
    const release = holdReads((path) => path === '/v1/people/{handle}')
    const sentThen = await invited('pat')
    act(() => cleanup.pop()!())
    await release()
    expect([sentThen, sent]).toEqual([[], []])
  })
  it('asks again for an account it may have made, under the same key, so the lost link is told of', async () => {
    const links: unknown[] = []
    const host = await mount(<InviteDialog ws="PA" onClose={() => {}} onInvited={async (_, link) => void links.push(link)} />)
    await fill(host, 'handle', 'kim')
    refuse = () => new ApiError({ status: 0, code: 'network', detail: 'The server could not be reached.' } as ApiError['problem'])
    await press(host, 'Invite')
    accounts = ['kim']
    await press(host, 'Invite')
    const asked = sent.map((s) => [s.path, (s.body as { idempotency_key?: string }).idempotency_key])
    expect(asked.map(([path]) => path)).toEqual(['/v1/people', '/v1/people', '/v1/workspaces/{ws}/members'])
    expect(asked[1]).toEqual(asked[0])
    expect(links).toEqual([{ title: 'Invitation for kim', url: undefined, expiresAt: undefined }])
  })
  it('sends nothing more once cancelled, and shows the link of the account that was made', async () => {
    const onClose = vi.fn()
    const onInvited = vi.fn()
    const host = await mount(<InviteDialog ws="PA" onClose={onClose} onInvited={onInvited} />)
    await fill(host, 'handle', 'lee')
    const release = holdReads((path) => path === 'POST /v1/people')
    await press(host, 'Invite')
    await press(host, 'Cancel')
    await release()
    expect([paths(), onInvited.mock.calls.length, onClose.mock.calls.length]).toEqual([['/v1/people'], 0, 0])
    const left = host.querySelector('[data-testid="invite-left"]')!
    expect(left.textContent).toContain('lee now has an account, and was added to no workspace. Invite a person adds them.')
    expect(left.textContent).toContain('https://baton.example/i/1')
    await press(host, 'Close')
    expect(onClose).toHaveBeenCalledTimes(1)
  })
  it('shows the link of an account made for one handle once another is typed, and does not say it was not added when nobody can tell', async () => {
    const host = await mount(<InviteDialog ws="PA" onClose={() => {}} onInvited={async () => {}} />)
    await fill(host, 'handle', 'max')
    const release = holdReads((path) => path === 'POST /v1/workspaces/{ws}/members')
    await press(host, 'Invite')
    refuse = unanswered
    await release()
    expect(host.textContent).not.toContain('https://baton.example/i/1')
    await fill(host, 'handle', 'noa')
    expect(host.textContent).toContain('https://baton.example/i/1')
    await press(host, 'Cancel')
    expect(host.querySelector('[data-testid="invite-left"]')!.textContent).toContain(`max now has an account. ${UNANSWERED}`)
  })
})

describe('An account the server does not answer for', () => {
  it.each([
    [403, 'access_required'],
    [0, 'network'],
  ])('is not made: the refusal shows, and nothing is sent (%s %s)', async (status, code) => {
    accounts = ['pat', 'rev-4']
    hold = async (path) => {
      if (path.endsWith('/{handle}') && !path.includes('members')) throw new ApiError({ status, code, detail: `No answer: ${code}.`, fix: '' } as ApiError['problem'])
    }
    const invite = await mount(<InviteDialog ws="PA" onClose={() => {}} onInvited={async () => {}} />)
    await fill(invite, 'handle', 'pat')
    await press(invite, 'Invite')
    const enrol = await mount(<AddConnectionDialog ws="PA" newHandle="rev-4" title="Enrol an agent" onClose={() => {}} onAdded={() => {}} />)
    await fill(enrol, 'agent_role', 'reviewer')
    await fill(enrol, 'host_label', 'box-k')
    await press(enrol, 'Make the agent')
    for (const host of [invite, enrol]) expect(host.querySelector('[role="alert"]')?.textContent).toContain(`No answer: ${code}.`)
    expect(sent).toEqual([])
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

// BAT-84: the workspaces' list names its admins to an operator outside it.
describe('An operator outside the workspace', () => {
  const list = answers['/v1/workspaces']
  beforeEach(() => {
    admin = false
    answers['/v1/workspaces'] = () => ({ workspaces: [{ key: 'PA', name: 'Project A', admins: ['ada', 'bo'] }] })
  })
  afterEach(() => {
    admin = true
    answers['/v1/workspaces'] = list
  })
  const at = (host: HTMLElement, id: string) => host.querySelector(`[data-testid="${id}"]`)?.textContent
  const add = (agent?: string) => mount(<AddAgentDialog ws="PA" choices={[{ key: 'PA', name: 'Project A' }]} agent={agent} onClose={() => {}} onDone={() => {}} onNew={() => {}} />)

  it('is told whom to ask before choosing an agent, and is offered no new one', async () => {
    const host = await add()
    expect(at(host, 'add-agent-through-only')).toBe('You are no admin of Project A, so you add an agent there through a connection it has: for a new agent, or a separate connection, ask ada or bo, Project A’s admins, to add it.')
    expect(host.textContent).not.toContain('A new agent…')
  })

  it('who is an admin there is told nothing of it, and is offered a new one', async () => {
    admin = true
    const host = await add()
    expect(at(host, 'add-agent-through-only')).toBeUndefined()
    expect(host.textContent).toContain('A new agent…')
  })

  it('is told so, with no form, of an agent whose one connection holds a projects level', async () => {
    connections = [{ id: 'c_1', handle: 'impl-9', host_label: 'box-p', workspaces: ['PB'], scopes: ['read', 'write', 'arcs'], enrolled_at: 1, version: 1 } as unknown as ConnectionRow]
    const host = await add('impl-9')
    expect(at(host, 'add-agent-admin-only')).toBe('Only an admin of Project A adds a member there, and impl-9 has no connection you may give Project A: ask ada or bo, Project A’s admins, to add impl-9.')
    expect(host.querySelectorAll('input, select')).toHaveLength(0)
  })

  it('is told so, with no form, of a new agent', async () => {
    const host = await mount(<AddConnectionDialog title="Add connection" ws="PA" newHandle="impl-20" onClose={() => {}} onAdded={() => {}} />)
    expect(at(host, 'new-agent-admin-only')).toBe('Only an admin of Project A adds a new agent there: ask ada or bo, Project A’s admins, to add it.')
    expect(host.querySelectorAll('input, select, form')).toHaveLength(0)
  })
})

describe('Add to a workspace', () => {
  const dialog = (agent: string) => mount(<AddAgentDialog ws="PA" agent={agent} onClose={() => {}} onDone={() => {}} />)

  it('starts a new connection with attach ticked, for an agent with none to extend, and says who answers for it', async () => {
    const host = await dialog('impl-9')
    expect([ticked(host), host.textContent]).toEqual([['read', 'write', 'attach'], expect.stringContaining('You are its responsible human.')])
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

  const inPB: ConnectionRow = { id: 'c_1', agent: 'impl-5', host_label: 'box-a', workspaces: ['PB'], scopes: ['read', 'write'], responsible: 'lead', live_sessions: 0, version: 1, enrolled_at: 1 }
  const extended = '/v1/agents/{handle}/connections/{id}/workspaces'
  const two = [{ key: 'PA', name: 'Project A' }, { key: 'PC', name: 'Project C' }]
  const pick = async (host: HTMLElement, ...agents: string[]) => {
    for (const a of agents) await act(async () => host.querySelector<HTMLElement>(`[data-testid="agent-picker-row"][data-agent="${a}"]`)!.click())
    await press(host, `Next: ${agents.length === 1 ? '1 agent' : `${agents.length} agents`}`)
    await settle()
  }

  it('cannot be pressed until the agent’s details are read: it says why once, keeps its words and the focus, and sends nothing then or after', async () => {
    connections = [inPB]
    const release = holdReads((path) => path === '/v1/connections')
    const host = await dialog('impl-5')
    act1(host).focus()
    await pressEveryWay(host)
    expect([blocked(host), act1(host).disabled, act1(host).getAttribute('aria-busy'), act1(host).textContent, document.activeElement === act1(host)]).toEqual([true, false, null, 'Add to PA', true])
    expect([why(host), statuses(host)]).toEqual(['Reading what impl-5 has now…', ['Reading what impl-5 has now…']])
    await release()
    expect([sent, blocked(host), why(host), statuses(host), document.activeElement === act1(host)]).toEqual([[], false, '', [], true])
    await press(host, 'Add to PA')
    expect(paths()).toEqual([extended])
  })
  it('reads the agent again when it is opened again: what an earlier opening read is not what it has now', async () => {
    connections = [inPB]
    await dialog('impl-5')
    act(() => cleanup.pop()!())
    connections = [{ ...inPB, scopes: ['read'], version: 2 }]
    const release = holdReads((path) => path === '/v1/connections')
    const host = await dialog('impl-5')
    await pressEveryWay(host)
    expect([blocked(host), sent]).toEqual([true, []])
    await release()
    expect([blocked(host), ticked(host), sent]).toEqual([false, ['read'], []])
  })
  it('names the next workspace when the agent is in the one chosen, and adds it there only at a press made then', async () => {
    connections = [inPB]
    inAlready = 'PA'
    const releaseA = holdReads((path, of) => path === '/v1/agents' && of === 'PA')
    const host = await mount(<AddAgentDialog choices={two} agent="impl-5" onClose={() => {}} onDone={() => {}} />)
    expect([act1(host).textContent, blocked(host)]).toEqual(['Add to Project A', true])
    await pressEveryWay(host)
    const releaseC = holdReads((path, of) => path === '/v1/agents' && of === 'PC')
    await releaseA()
    // Project C is chosen, and what the agent has there is not read yet.
    expect([act1(host).textContent, blocked(host), host.querySelector<HTMLSelectElement>('select[name="workspace"]')!.value]).toEqual(['Add to Project C', true, 'PC'])
    await pressEveryWay(host)
    await releaseC()
    expect([sent, blocked(host), why(host)]).toEqual([[], false, 'impl-5 is in Project A already, so Add now adds it to Project C.'])
    await press(host, 'Add to Project C')
    expect(sent.map((s) => [s.path, s.body.workspace])).toEqual([[extended, 'PC']])
  })
  it('takes back the asking for its powers when the workspace changes under it', async () => {
    connections = [{ ...inPB, scopes: ['read', 'write', 'decide'] }]
    const host = await mount(<AddAgentDialog choices={two} agent="impl-5" onClose={() => {}} onDone={() => {}} />)
    await press(host, 'Add to Project A')
    expect(host.textContent).toContain('They apply in Project A too.')
    inAlready = 'PA'
    await act(async () => invalidate(keys.agents))
    for (let i = 0; i < 4; i++) await settle()
    expect([act1(host).textContent, host.querySelector('[data-testid="permission-confirm"]'), sent]).toEqual(['Add to Project C', null, []])
  })
  const three = [...two, { key: 'PD', name: 'Project D' }]
  const read = async () => {
    for (let i = 0; i < 4; i++) await settle()
  }
  /** The server's list of agents changes, and the page hears of it. */
  const joins = async (ws: string) => {
    inAlready = ws
    await act(async () => invalidate(keys.agents))
    await read()
  }
  it('chooses no other workspace when the agent is in the one the person chose: it says so, and Add waits for their choice', async () => {
    connections = [inPB]
    inAlready = 'PC'
    const host = await mount(<AddAgentDialog choices={three} agent="impl-5" onClose={() => {}} onDone={() => {}} />)
    await choose(host, 'workspace', 'PC')
    await read()
    await pressEveryWay(host)
    const picked = host.querySelector<HTMLSelectElement>('select[name="workspace"]')!.selectedOptions[0].textContent
    expect([picked, blocked(host), why(host), sent]).toEqual(['Choose a workspace…', true, 'impl-5 is in Project C already. Choose another workspace.', []])
    await choose(host, 'workspace', 'PD')
    await read()
    expect([blocked(host), why(host)]).toEqual([false, ''])
    await press(host, 'Add to Project D')
    expect(sent.map((s) => s.body.workspace)).toEqual(['PD'])
  })
  it('takes no press of the pointer that began before what it now adds to was on show', async () => {
    connections = [inPB]
    inAlready = 'PA'
    const down = async (host: HTMLElement) => act(async () => void act1(host).dispatchEvent(new MouseEvent('pointerdown', { bubbles: true })))
    const up = async (host: HTMLElement) => {
      await act(async () => void act1(host).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 })))
      await settle()
    }
    const release = holdReads((path) => path === '/v1/agents')
    const host = await mount(<AddAgentDialog choices={three} agent="impl-5" onClose={() => {}} onDone={() => {}} />)
    await down(host)
    await release()
    expect([act1(host).textContent, blocked(host)]).toEqual(['Add to Project C', false])
    await up(host)
    expect(sent).toEqual([])
    // The next press begins on Project C, which someone else adds it to before the press ends.
    await down(host)
    await joins('PC')
    expect([act1(host).textContent, blocked(host)]).toEqual(['Add to Project D', false])
    await up(host)
    expect(sent).toEqual([])
    await down(host)
    await up(host)
    expect(sent.map((s) => s.body.workspace)).toEqual(['PD'])
  })
  it('stays on the workspace an unanswered Add may have reached, and tries it again under the same key', async () => {
    connections = [inPB]
    const host = await mount(<AddAgentDialog choices={two} agent="impl-5" onClose={() => {}} onDone={() => {}} />)
    // Refused, so nothing was added: another workspace may be chosen.
    refuse = () => new ApiError({ status: 403, code: 'access_required', detail: 'Not here.', fix: '' } as ApiError['problem'])
    await press(host, 'Add to Project A')
    expect(host.querySelector<HTMLSelectElement>('select[name="workspace"]')!.disabled).toBe(false)
    sent.length = 0
    refuse = unanswered
    await press(host, 'Add to Project A')
    await joins('PA')
    expect([act1(host).textContent, why(host), host.textContent]).toEqual(['Add to Project A', '', expect.stringContaining('Part of this may be added here already')])
    await press(host, 'Add to Project A')
    const asked = sent.map((s) => [s.body.workspace, (s.body as { idempotency_key?: string }).idempotency_key])
    expect([asked.length, asked[1]]).toEqual([2, asked[0]])
  })
  /** Adds impl-5 the separate way, whose connection is answered with no; then goes back to the picker. */
  const half = async (host: HTMLElement, no: () => unknown) => {
    await pick(host, 'impl-5')
    await fill(host, 'role-impl-5', 'reviewer')
    const release = holdReads((path) => path === 'POST /v1/agents/{handle}/connections')
    await press(host, 'Add impl-5')
    refuse = no
    await release()
    await press(host, 'Back')
  }
  const halfSaid = (host: HTMLElement) => host.querySelector('[data-testid="add-agent-half"]')?.textContent
  it('tells of an agent left a member with no connection, though the person goes back and adds another', async () => {
    const onDone = vi.fn()
    const host = await mount(<AddAgentDialog ws="PA" onClose={() => {}} onDone={onDone} />)
    await half(host, () => new ApiError({ status: 403, code: 'access_required', detail: 'Not here.', fix: '' } as ApiError['problem']))
    await act(async () => host.querySelector<HTMLElement>('[data-testid="agent-picker-row"][data-agent="impl-5"]')!.click())
    connections = [{ ...inPB, agent: 'impl-3' }]
    await pick(host, 'impl-3')
    await press(host, 'Add impl-3')
    expect([paths().at(-1), halfSaid(host), onDone.mock.calls.length]).toEqual([extended, expect.stringContaining('impl-5 is now a member of PA with no connection'), 0])
    await press(host, 'Keep')
    expect(onDone.mock.calls).toEqual([[{ ws: 'PA', extended: ['impl-3'], codes: [] }]])
  })
  it('does not say that an agent has no connection when nobody can tell', async () => {
    const host = await mount(<AddAgentDialog ws="PA" onClose={() => {}} onDone={() => {}} />)
    await half(host, unanswered)
    await press(host, 'Cancel')
    expect(halfSaid(host)).toBe(`impl-5 is now a member of PA. ${UNANSWERED} Remove it from PA, or keep it for another try.`)
  })
  it('offers a failed read again, says so once, keeps what was typed, and gives its part the focus', async () => {
    connections = [inPB]
    failReads((path, of) => path === '/v1/connections' && of === 'impl-3')
    const host = await mount(<AddAgentDialog ws="PA" onClose={() => {}} onDone={() => {}} />)
    await pick(host, 'impl-5', 'impl-3')
    await fill(host, 'role-impl-5', 'rev')
    await pressEveryWay(host)
    expect([blocked(host), sent, statuses(host)]).toEqual([true, [], []])
    expect([host.querySelector('[role="alert"]')?.textContent, why(host)]).toEqual([expect.stringContaining('impl-3’s connections could not be read.'), 'Nothing can be added until this is read: try again above.'])
    const release = holdReads((path) => path === '/v1/connections')
    const again = host.querySelector<HTMLButtonElement>('[data-testid="try-again"]')!
    again.focus()
    await act(async () => again.click())
    await settle()
    expect([blocked(host), document.activeElement === again, why(host)]).toEqual([true, true, 'Reading what impl-5 and impl-3 have now…'])
    await release()
    expect([blocked(host), sent, host.querySelector<HTMLInputElement>('input[name="role-impl-5"]')!.value, document.activeElement?.tagName, document.activeElement?.textContent]).toEqual([false, [], 'rev', 'H3', expect.stringContaining('impl-3')])
    await press(host, 'Add 2 agents')
    expect(sent.map((s) => [s.path, s.handle, s.body.roles?.[0]])).toEqual([[extended, 'impl-5', 'rev'], [extended, 'impl-3', 'implementer']])
  })
  it('offers it again when whether the agent is in the workspace could not be read', async () => {
    connections = [inPB]
    failReads((path, of) => path === '/v1/agents' && of === 'PA')
    const host = await mount(<AddAgentDialog choices={two} agent="impl-5" onClose={() => {}} onDone={() => {}} />)
    await pressEveryWay(host)
    expect([blocked(host), sent, host.querySelector('[role="alert"]')?.textContent]).toEqual([true, [], expect.stringContaining('Whether impl-5 is in Project A already could not be read.')])
    hold = undefined
    await press(host, 'Try again')
    await settle()
    expect([blocked(host), host.querySelector('[role="alert"]'), sent]).toEqual([false, null, []])
  })
  it('sends nothing more once cancelled: a membership made with no connection is told of, with Remove', async () => {
    const onClose = vi.fn()
    const onDone = vi.fn()
    const host = await mount(<AddAgentDialog ws="PA" agent="impl-5" onClose={onClose} onDone={onDone} />)
    await fill(host, 'role-impl-5', 'reviewer')
    const release = holdReads((path) => path.startsWith('POST '))
    await press(host, 'Add to PA')
    await press(host, 'Cancel')
    expect(why(host)).toBe(STOPPING)
    await release()
    expect([paths(), onDone.mock.calls.length, onClose.mock.calls.length]).toEqual([['/v1/workspaces/{ws}/members'], 0, 0])
    expect(host.querySelector('[data-testid="add-agent-half"]')?.textContent).toContain('impl-5 is now a member of PA with no connection')
    await press(host, 'Keep')
    expect(onClose).toHaveBeenCalledTimes(1)
  })
  it.each([[['read', 'write']], [['read', 'write', 'decide']]])('adds no further agent once cancelled, and tells of those added as Add does (%s)', async (scopes) => {
    connections = [{ ...inPB, scopes }]
    const onClose = vi.fn()
    const onDone = vi.fn()
    const host = await mount(<AddAgentDialog ws="PA" onClose={onClose} onDone={onDone} />)
    await pick(host, 'impl-5', 'impl-3')
    const release = holdReads((path) => path.startsWith('POST '))
    await press(host, 'Add 2 agents')
    if (scopes.includes('decide')) await press(host, 'Give these permissions')
    await press(host, 'Cancel')
    await release()
    expect(sent.map((s) => s.handle)).toEqual(['impl-5'])
    expect([onDone.mock.calls, onClose.mock.calls.length]).toEqual([[[{ ws: 'PA', extended: ['impl-5'], codes: [] }]], 0])
  })
})

describe('What a dialog can no longer say itself', () => {
  const inPB: ConnectionRow = { id: 'c_1', agent: 'impl-5', host_label: 'box-a', workspaces: ['PB'], scopes: ['read', 'write', 'decide'], responsible: 'lead', live_sessions: 0, version: 1, enrolled_at: 1 }
  const toasts = (host: HTMLElement) => [...host.querySelectorAll('[data-testid="toast"]')].map((t) => t.textContent!.replace(/\+\d+$/, ''))
  const told = vi.fn()
  let reads: string[] = []
  /** Reads of Team's lists, as its page holds them. */
  function Lists() {
    const read = (name: string) => async () => reads.push(name)
    useApi(keys.team, read('team'))
    useApi(`${keys.agents}:page`, read('agents'))
    useApi(`${keys.people}:page`, read('people'))
    useApi(`${keys.members('PA')}:page`, read('members'))
    useApi(`${keys.connections('PA')}:page`, read('connections'))
    return null
  }
  const lists = ['agents', 'connections', 'members', 'people', 'team']
  /** The dialog as its page holds it, until it closes; the toasts stay. */
  function Page({ dialog }: { dialog: (close: () => void) => React.ReactNode }) {
    const [open, setOpen] = useState(true)
    return (
      <ToastProvider>
        <Lists />
        {open && dialog(() => setOpen(false))}
      </ToastProvider>
    )
  }
  const open = async (dialog: (close: () => void) => React.ReactNode) => {
    told.mockClear()
    reads = []
    return mount(<Page dialog={dialog} />)
  }
  const invite = (close: () => void) => <InviteDialog ws="PA" onClose={close} onInvited={told} />
  const enrol = (close: () => void) => <AddConnectionDialog ws="PA" agent="impl-9" title="Add a connection" onClose={close} onAdded={told} />
  const add = (close: () => void) => <AddAgentDialog ws="PA" agent="impl-5" onClose={close} onDone={told} />
  /** Cancel, ten seconds with no answer, and Cancel again. */
  const giveUp = async (host: HTMLElement) => {
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    await act(async () => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Cancel')!.click())
    await act(async () => void vi.advanceTimersByTime(10_000))
    vi.useRealTimers()
    await press(host, 'Cancel')
  }

  it.each([
    ['Invite a person', invite, 'handle', 'kim', 'Invite', '/v1/people', '', [notKnown('kim'), 'kim’s account was made after all, and its invitation link was not shown: a reset link on Server admin gives a new one.']],
    ['Add connection', enrol, 'host_label', 'box-k', 'Add connection', '/v1/agents/{handle}/connections', '', [notKnown('impl-9'), lateCode('impl-9', 'box-k')]],
    ['Add agents', add, 'role-impl-5', 'reviewer', 'Add to PA', '/v1/agents/{handle}/connections', 'Keep', [lateCode('impl-5', 'impl-5-pa')]],
  ])('%s: what is shown once and comes after the way out of a request that hangs is told in a toast', async (_, dialog, field, value, button, path, then, said) => {
    const host = await open(dialog)
    await fill(host, field, value)
    const release = holdReads((p) => p === `POST ${path}`)
    await press(host, button)
    await giveUp(host)
    if (then) await press(host, then)
    expect([host.querySelector('dialog'), toasts(host), paths().at(-1)]).toEqual([null, said.slice(0, -1), path])
    reads = []
    await release()
    expect([toasts(host), told.mock.calls, paths().at(-1), reads.filter((r) => r === 'team')]).toEqual([said, [], path, ['team']])
  })

  it.each([
    ['Invite a person', invite, 'handle', 'kim', 'Invite', 'kim'],
    ['Add connection', enrol, 'host_label', 'box-k', 'Add connection', 'impl-9'],
    ['Add agents', add, 'role-impl-5', 'reviewer', 'Add to PA', 'impl-5'],
  ])('%s: Cancel after a first request with no answer says that it is not known, in a toast that stays, and reads Team’s lists again', async (_, dialog, field, value, button, who) => {
    const host = await open(dialog)
    await fill(host, field, value)
    refuse = unanswered
    await press(host, button)
    // What is typed since is not what was asked for.
    if (field === 'handle') await fill(host, 'handle', 'noa')
    reads = []
    vi.useFakeTimers({ toFake: ['setTimeout'] })
    await act(async () => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Cancel')!.click())
    await act(async () => void vi.advanceTimersByTime(60_000))
    vi.useRealTimers()
    await settle()
    expect([host.querySelector('dialog'), toasts(host), [...new Set(reads)].sort()]).toEqual([null, [notKnown(who)], lists])
  })
  it('says nothing of a request that was refused, or of none', async () => {
    const host = await open(enrol)
    await fill(host, 'host_label', 'box-k')
    refuse = () => new ApiError({ status: 403, code: 'access_required', detail: 'Not here.', fix: '' } as ApiError['problem'])
    await press(host, 'Add connection')
    await press(host, 'Cancel')
    expect([host.querySelector('dialog'), toasts(host), paths().length]).toEqual([null, [], 1])
  })
  it('reads Team’s lists again when Cancel says what was made', async () => {
    const host = await open((close) => <AddConnectionDialog ws="PA" newHandle="rev-20" title="Enrol an agent" onClose={close} onAdded={told} />)
    await fill(host, 'agent_role', 'reviewer')
    await fill(host, 'host_label', 'box-k')
    const release = holdReads((p) => p === 'POST /v1/agents')
    await press(host, 'Make the agent')
    await press(host, 'Cancel')
    reads = []
    await release()
    expect([host.querySelector('[data-testid="add-connection-left"]') !== null, [...new Set(reads)].sort()]).toEqual([true, lists])
  })

  /** Presses a button as the browser says a pointer did: which it was, and how many clicks it counts. */
  const pressAs = async (host: HTMLElement, text: string, pointerType: string, detail: number) => {
    await act(async () => {
      const b = [...host.querySelectorAll('button')].find((x) => x.textContent === text)!
      // A browser's event is stamped by the page's own clock, jsdom's by the time of day.
      b.dispatchEvent(Object.defineProperty(new PointerEvent('pointerdown', { bubbles: true, pointerType }), 'timeStamp', { value: performance.now() }))
      b.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }))
    })
    await settle()
  }
  it.each([
    ['Add agents', add, '', 'Add to PA', '/v1/agents/{handle}/connections/{id}/workspaces'],
    ['Add connection', enrol, 'decide', 'Add connection', '/v1/agents/{handle}/connections'],
    ['Permissions', (close: () => void) => <PermissionsDialog m={{ ...inPB, scopes: ['read'] }} onClose={close} onDone={told} />, 'decide', 'Save permissions', '/v1/agents/{handle}/connections/{id}'],
  ])('%s: a double click, or a double tap, on the button that asks does not give the powers', async (_, dialog, power, button, path) => {
    connections = [inPB]
    const host = await open(dialog)
    if (power) await click(host, power)
    if (host.querySelector('[name="host_label"]')) await fill(host, 'host_label', 'box-k')
    await pressAs(host, button, 'mouse', 1)
    expect(document.activeElement?.getAttribute('data-testid')).toBe('permission-confirm')
    const give = 'Give these permissions'
    await pressAs(host, give, 'mouse', 2)
    await pressAs(host, give, 'touch', 1)
    expect(sent).toEqual([])
    await act(async () => new Promise((r) => setTimeout(r, 550)))
    // A slow double click, as a person's own setting allows.
    await pressAs(host, give, 'mouse', 2)
    expect(sent).toEqual([])
    await pressAs(host, give, 'touch', 1)
    expect(paths()).toEqual([path])
  })
  it('gives the powers at a mouse’s first click, however soon', async () => {
    connections = [inPB]
    const host = await open(add)
    await pressAs(host, 'Add to PA', 'mouse', 1)
    await pressAs(host, 'Give these permissions', 'mouse', 1)
    expect(sent).toHaveLength(1)
  })
})
