// @vitest-environment jsdom
// A connection's card (BAT-68): what the agent may do there, and one press
// for a permission it lacks, only where the viewer may change the connection.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { ConnectionRow } from '../../api/types'
import { ApiError, type ProblemDoc } from '../../api/client'
import { ConnectionItem } from './Connections'

const sent: { scopes?: string[]; confirm?: string[]; expected_version?: number }[] = []
let answer: () => Promise<unknown> = async () => ({ sessions_ended: 0 })
let session: Record<string, unknown> = {}
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      GET: vi.fn(async (path: string, init: { params: { path: { id: string } } }) => {
        if (path === '/v1/sessions/{id}') return { data: { session: { id: init.params.path.id, acting_roles: { PA: 'implementer' }, ...session } } }
        throw new Error('not read here')
      }),
      PATCH: vi.fn(async (_path: string, init: { body: (typeof sent)[number] }) => {
        sent.push(init.body)
        return { data: await answer() }
      }),
    },
  }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  sent.length = 0
  session = {}
  answer = async () => ({ sessions_ended: 0 })
})

const now = Date.now()
let n = 0
const row = (o: Partial<ConnectionRow> = {}): ConnectionRow => ({
  id: 'c_1', agent: 'impl-1', host_label: 'box-a', workspaces: ['PA'], scopes: ['read', 'write', 'arcs_propose'], responsible: 'lead', enrolled_at: 1, responsible_confirmed_at: 1,
  live_sessions: 1, latest_session: { id: `s_${++n}`, started_at: now }, last_used_at: now, version: 3, ...o,
})

async function card(m: ConnectionRow, changes = true, manages = true) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const asked: string[] = []
  const said: string[] = []
  let reread = 0
  const draw = (m: ConnectionRow) =>
    act(async () =>
      root.render(
        <MemoryRouter>
          <ConnectionItem
            m={m}
            now={now}
            viewer={{ manages: () => manages, changes: () => changes, mine: () => true, me: 'someone' }}
            reissue={{ busy: false, run: async () => {} }}
            give={{ ask: (_, sc) => void asked.push(sc), done: async (text) => void said.push(text), reread: async () => void reread++ }}
            onRevoke={() => {}}
            onRescope={() => {}}
            onRevokeSession={() => {}}
          />
        </MemoryRouter>,
      ),
    )
  await draw(m)
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const gives = () => [...host.querySelectorAll<HTMLElement>('[data-give]')]
  const press = (sc: string) => act(async () => gives().find((b) => b.dataset.give === sc)!.click())
  return { host, asked, said, draw, press, gives: () => gives().map((b) => b.dataset.give).join(), reread: () => reread }
}

describe('a permission given from its card', () => {
  it('offers a button for each it lacks, and what it holds has none', async () => {
    const c = await card(row())
    expect(c.gives()).toBe('attach,decide,propose,provision')
    expect(c.host.querySelector('[data-give="decide"]')!.textContent).toBe('Answer decisions…, decide: allow it on box-a')
    expect([...c.host.querySelectorAll('[data-held]')].map((x) => x.textContent)).toEqual(['See tickets, read', 'Change tickets, write', 'projects · Propose only'])
  })
  it('offers none to a viewer who may not change the connection, who still sees what it lacks', async () => {
    const c = await card(row(), false)
    expect(c.gives()).toBe('')
    expect(c.host.querySelector('[data-scope="attach"]')!.textContent).toBe('Not yet: Attach pictures and files, attach')
    expect(c.host.querySelector('[data-scope="decide"]')!.textContent).toBe('Not yet: Answer decisions, decide')
  })
  it('gives attach with one press: the whole set at the version shown, then says it can be used now', async () => {
    const c = await card(row())
    await c.press('attach')
    expect(sent).toHaveLength(1)
    expect(sent[0]).toMatchObject({ scopes: ['read', 'write', 'attach', 'arcs_propose'], expected_version: 3 })
    expect(sent[0].confirm).toBeUndefined()
    expect(c.said).toEqual(['impl-1 can use attach on box-a now; Baton tells it with its next reply.'])
  })
  it('asks first for a stronger one, and sends nothing', async () => {
    const c = await card(row())
    for (const sc of ['decide', 'propose', 'provision']) await c.press(sc)
    expect(c.asked).toEqual(['decide', 'propose', 'provision'])
    expect(sent).toEqual([])
  })
  it('sends one at a time: a press while another is on its way sends nothing', async () => {
    let go = () => {}
    answer = () => new Promise((r) => (go = () => r({ sessions_ended: 0 })))
    const c = await card(row({ scopes: ['read'] }))
    await c.press('attach')
    await c.press('attach')
    await c.press('write')
    expect(sent.map((x) => x.scopes)).toEqual([['read', 'attach']])
    await act(async () => go())
    expect(c.said).toHaveLength(1)
  })
  it('says a refusal on the card, and reads the row again', async () => {
    answer = async () => {
      throw new Error('box-a changed meanwhile')
    }
    const c = await card(row())
    await c.press('attach')
    expect(c.said).toEqual([])
    expect(c.reread()).toBe(1)
    expect(c.host.querySelector('[role="alert"]')).not.toBeNull()
  })
  it('says who changed the connection meanwhile, not the versions', async () => {
    answer = async () => {
      throw new ApiError({ status: 409, code: 'version_conflict', detail: 'Connection c_1 is at version 4; you sent 3.', events_since: [{ seq: 9, type: 'connection.updated', actor: { handle: 'ana', kind: 'human' } }] } as unknown as ProblemDoc)
    }
    const c = await card(row())
    await c.press('attach')
    expect(c.host.querySelector('[role="alert"]')!.textContent).toBe("box-a changed since you loaded it: ana changed the connection's permissions. Nothing was given. Press again to give it.")
  })
  it('offers one its live session does not hold yet, and gives it with the same set', async () => {
    session = { session_scopes: ['read', 'write'] }
    const c = await card(row({ scopes: ['read', 'write', 'attach'] }))
    expect(c.gives()).toBe('attach,decide,propose,provision')
    await c.press('attach')
    expect(sent[0].scopes).toEqual(['read', 'write', 'attach'])
  })
  it('keeps the focus in its place when the button gives way', async () => {
    const m = row()
    const c = await card(m)
    c.host.querySelector<HTMLElement>('[data-give="attach"]')!.focus()
    await c.draw({ ...m, scopes: ['read', 'write', 'attach'], version: 4 })
    expect((document.activeElement as HTMLElement).dataset.scope).toBe('attach')
  })
})

describe('what a card says of its connection', () => {
  const status = (h: HTMLElement) => h.querySelector('[data-testid="connection-status"]')!.textContent
  it('is in use while a session lives, and names where that acts when it is not everywhere', async () => {
    const c = await card(row({ workspaces: ['PA', 'PB'] }))
    expect(status(c.host)).toBe('in use now')
    expect(c.host.querySelector('[data-testid="connection-acts"]')!.textContent).toBe('in PA')
    const one = await card(row())
    expect(one.host.querySelector('[data-testid="connection-acts"]')).toBeNull()
  })
  it('is not in use without one, and says when it was last used, or that it never was', async () => {
    const c = await card(row({ live_sessions: 0, latest_session: undefined, last_used_at: now - 3 * 3_600_000 }))
    expect(status(c.host)).toBe('not in use')
    expect(c.host.querySelector('[data-testid="connection-last-use"]')!.textContent).toBe('last used 3 h ago')
    const never = await card(row({ live_sessions: 0, latest_session: undefined, last_used_at: undefined, enrolled_at: now }))
    expect(never.host.querySelector('[data-testid="connection-last-use"]')!.textContent).toBe('enrolled just now, never used')
    // Another viewer is not told when it was used, so the card does not say never.
    const untold = await card(row({ live_sessions: 0, latest_session: undefined, last_used_at: undefined, enrolled_at: now }), false, false)
    expect(untold.host.querySelector('[data-testid="connection-last-use"]')!.textContent).toBe('enrolled just now')
  })
  it('of a disconnected one, not what it may do', async () => {
    const c = await card(row({ revoked_at: now, live_sessions: 0 }))
    expect(status(c.host)).toBe('revoked just now')
    expect(c.host.querySelector('[data-testid="connection-permissions"]')).toBeNull()
  })
})
