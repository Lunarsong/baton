// @vitest-environment jsdom
// The Dashboard's Review row (needs-3.html): what its writer asks, from the
// ticket's last hand-off ("impl-1 asks: “3 findings fixed”"), and, on a row
// that waits on a role, who else holds that role ("rev-1 also holds this
// role"), from member.list, the viewer aside.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { HandoffBrief, MemberView, OwedRow } from '../../api/types'
import { alsoHoldsWords, askWords, ASK_CHARS } from '../../lib/needs'
import { ToastProvider } from '../../ui/Toast'
import { OwedRowView } from './rows'

const at = Date.UTC(2026, 10, 4, 14, 20)
const h = 60 * 60_000
let handoff: HandoffBrief | undefined
let members: Pick<MemberView, 'handle' | 'roles'>[] = []
const reads = { ticket: [] as (string | undefined)[], members: [] as (string | undefined)[] }
/** What each read was asked for, each key once, whatever the renders. */
const once = () => ({ ticket: [...new Set(reads.ticket)], members: [...new Set(reads.members)] })
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    useConfig: () => ({}),
    useTicket: (k?: string) => {
      reads.ticket.push(k)
      return { data: k ? { current: { last_handoff: handoff } } : undefined }
    },
    useMembers: (ws?: string) => {
      reads.members.push(ws)
      return { data: ws ? { members } : undefined }
    },
  }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  reads.ticket = []
  reads.members = []
})

const base = {
  section: 'review',
  kind: 'review',
  workspace: 'PA',
  ticket: 'PA-12',
  what: 'Export coupons as CSV',
  state: 'in-review',
  by: 'impl-1',
  owed_by: 'role:reviewer',
  since: at - 3 * h,
  read: 'ticket.get',
} as OwedRow

const brief = (stopped_at: string, created_at = at - 3 * h - 60_000) => ({ id: 'e_h', by: { handle: 'impl-1', kind: 'agent' }, stopped_at, created_at }) as HandoffBrief

function mount(r: OwedRow) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <ul>
            <OwedRowView r={r} now={at} kindOf={() => 'agent'} onChanged={() => {}} />
          </ul>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('Dashboard Review row: the ask and the role’s other holders', () => {
  it('says what its writer asks, before whose it is, and who else holds the role, after it', () => {
    handoff = brief('3 findings fixed')
    members = [
      { handle: 'lead', roles: ['reviewer'] },
      { handle: 'impl-1', roles: ['implementer'] },
      { handle: 'rev-1', roles: ['reviewer', 'qa'] },
    ]
    const host = mount(base)
    expect(host.querySelector('[data-testid="needs-row-ask"]')?.textContent).toBe('impl-1 asks: “3 findings fixed”')
    expect(host.querySelector('[data-testid="needs-row-also"]')?.textContent).toBe('rev-1 also holds this role')
    const meta = host.textContent ?? ''
    expect(meta.indexOf('impl-1 asks')).toBeLessThan(meta.indexOf('for reviewer'))
    expect(meta.indexOf('for reviewer')).toBeLessThan(meta.indexOf('rev-1 also holds'))
    expect(once()).toEqual({ ticket: ['PA-12'], members: ['PA'] })
  })

  it('reads no members for a row that waits on the viewer, and draws neither line without its read', () => {
    handoff = undefined
    members = [{ handle: 'rev-1', roles: ['reviewer'] }]
    const host = mount({ ...base, owed_by: undefined })
    expect(host.querySelector('[data-testid="needs-row-ask"]')).toBeNull()
    expect(host.querySelector('[data-testid="needs-row-also"]')).toBeNull()
    expect(host.textContent).toContain('for you, from impl-1')
    expect(once()).toEqual({ ticket: ['PA-12'], members: [undefined] })
  })

  it('reads nothing for a row of another kind', () => {
    handoff = brief('3 findings fixed')
    const host = mount({ ...base, section: 'approve', kind: 'approval' } as OwedRow)
    expect(host.querySelector('[data-testid="needs-row-ask"]')).toBeNull()
    expect(once()).toEqual({ ticket: [undefined], members: [undefined] })
  })
})

describe('askWords', () => {
  it('quotes a hand-off written by the time the ticket came into review, and none written after', () => {
    expect(askWords(brief('3 findings fixed', at - 4 * h), at - 3 * h)).toBe('impl-1 asks: “3 findings fixed”')
    expect(askWords(brief('3 findings fixed', at - 3 * h), at - 3 * h)).toBe('impl-1 asks: “3 findings fixed”')
    expect(askWords(brief('Back to it after the review', at - 2 * h), at - 3 * h)).toBeUndefined()
    expect(askWords(undefined, at)).toBeUndefined()
  })

  it('cuts a long stop to ASK_CHARS with an ellipsis', () => {
    const words = askWords(brief('x'.repeat(400)), at)!
    const quoted = words.slice('impl-1 asks: “'.length, -1)
    expect([...quoted]).toHaveLength(ASK_CHARS)
    expect(quoted.endsWith('…')).toBe(true)
    expect(askWords(brief('y'.repeat(ASK_CHARS)), at)).toBe(`impl-1 asks: “${'y'.repeat(ASK_CHARS)}”`)
  })
})

describe('alsoHoldsWords', () => {
  const m = (handle: string, ...roles: string[]) => ({ handle, roles })
  it('names the role’s other holders, the viewer aside', () => {
    expect(alsoHoldsWords('role:reviewer', [m('lead', 'reviewer'), m('rev-1', 'reviewer')], 'lead')).toBe('rev-1 also holds this role')
    expect(alsoHoldsWords('role:reviewer', [m('rev-1', 'reviewer'), m('rev-2', 'reviewer')], 'lead')).toBe('rev-1 and rev-2 also hold this role')
    expect(alsoHoldsWords('role:reviewer', [m('rev-1', 'reviewer'), m('rev-2', 'reviewer'), m('rev-3', 'reviewer')], 'lead')).toBe('rev-1 and 2 others also hold this role')
  })
  it('says nothing when nobody else holds it, or the row waits on no role', () => {
    expect(alsoHoldsWords('role:reviewer', [m('lead', 'reviewer'), m('impl-1', 'implementer')], 'lead')).toBeUndefined()
    expect(alsoHoldsWords('lead', [m('rev-1', 'reviewer')], 'lead')).toBeUndefined()
    expect(alsoHoldsWords('role:reviewer', undefined, 'lead')).toBeUndefined()
  })
})
