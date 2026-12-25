// @vitest-environment jsdom
// A the Dashboard row's lines (R465, R472; d15c, d17b C4): by kind, the project
// it belongs to over its title; in a project's group, its kind in small
// capitals and its effort; a ticket's type and state leading its meta, a
// project's or an effort's steps below it. The project comes from the row's
// arc and the read's arcs, so no row reads a ticket for it.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, OwedRow } from '../../api/types'
import { api } from '../../api/client'
import { arcsByKey } from '../../lib/needsGroup'
import { ToastProvider } from '../../ui/Toast'
import { CheckRowView, NeedsRowLines, OwedRowView } from './rows'

vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: cfg }), useTicket: () => ({}), useMembers: () => ({}) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let gets: ReturnType<typeof vi.spyOn>
// The arc workflow, for the tests that draw an arc's approval row; none for the rest.
let cfg: unknown
let cleanup: (() => void)[] = []
beforeEach(() => {
  gets = vi.spyOn(api, 'GET').mockReturnValue(new Promise(() => {}) as never)
})
afterEach(() => {
  cfg = undefined
  for (const c of cleanup) c()
  cleanup = []
  vi.restoreAllMocks()
})

const arcs = arcsByKey([
  { key: 'PA-1', title: 'Gift cards', steps: 7, steps_done: 0 },
  { key: 'PA-13', title: 'Gift card refunds', parent: 'PA-1', steps: 5, steps_done: 1 },
  { key: 'PA-8', title: 'Receipts a shopper can check against what they paid', steps: 8, steps_done: 2 },
])
const D2 = { section: 'decide', kind: 'decision', workspace: 'PA', object: 'PA-D2', ticket: 'PA-5', arc: 'PA-1', what: 'Should the second payment take PayPal?', since: 0, for: 'lead' } as unknown as OwedRow
const refund = { ...D2, object: 'PA-D9', ticket: 'PA-14', arc: 'PA-13' } as OwedRow
const reply = { id: 'r1', source: 'reply', at: 0, workspace: 'PA', ticket: 'PA-6', arc: 'PA-1', ticket_type: 'task', state: 'in-progress', title: 'Apply the discount code before the gift card', what: 'The terms page and the FAQ disagree.' } as CheckRow
const plan = { section: 'approve', kind: 'approval', owed_by: 'arcs_approvers', workspace: 'PA', ticket: 'PA-8', arc: 'PA-8', ticket_type: 'arc', state: 'plan-review', what: 'Receipts a shopper can check against what they paid', since: 0 } as unknown as OwedRow
const arcWorkflow = { config: { arc_type: 'arc' }, arc_workflow_effective: { states: [{ name: 'shaping', category: 'open' }, { name: 'plan-review', category: 'open', approvers: 'arcs_approvers' }, { name: 'building', category: 'open' }] } }
const stale = { id: 's1', source: 'stale', at: 0, workspace: 'PA', ticket: 'PA-13', arc: 'PA-13', ticket_type: 'arc', state: 'building', what: 'Gift card refunds' } as CheckRow

async function draw(row: ReactNode, lines?: 'kind' | 'project'): Promise<HTMLElement> {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  const list = <ul>{row}</ul>
  await act(async () => root.render(<MemoryRouter><ToastProvider>{lines ? <NeedsRowLines.Provider value={{ arcs, group: lines }}>{list}</NeedsRowLines.Provider> : list}</ToastProvider></MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}
const text = (el: HTMLElement, id: string) => el.querySelector(`[data-testid="${id}"]`)?.textContent ?? null

describe("a Dashboard row's lines", () => {
  it('by kind, names its project over the title and its ticket under it, reading no ticket', async () => {
    const el = await draw(<OwedRowView r={D2} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'kind')
    const main = el.querySelector('li > div')!
    expect(main.firstElementChild?.getAttribute('data-testid')).toBe('needs-row-project')
    expect(text(el, 'needs-row-project')).toBe('Gift cards')
    expect(text(el, 'needs-row-arc')).toBe('holds PA-5')
    expect(gets.mock.calls.filter((c: unknown[]) => String(c[0]).startsWith('/v1/tickets/'))).toEqual([])
  })
  it("names an effort with its project; in a project's group, the kind in small capitals and the effort", async () => {
    expect(text(await draw(<OwedRowView r={refund} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'kind'), 'needs-row-project')).toBe('Gift cards › Gift card refunds')
    const el = await draw(<OwedRowView r={refund} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'project')
    expect(text(el, 'needs-row-kind')).toBe('Decide · in Gift card refunds')
    expect(text(el, 'needs-row-project')).toBeNull()
  })
  it("leads a ticket's meta with its type and state; an effort's steps go below", async () => {
    const el = await draw(<CheckRowView r={reply} now={0} testid="needs-fyi-row" />, 'kind')
    const meta = el.querySelector('[data-testid="needs-row-meta"]')!
    expect(meta.firstElementChild?.textContent).toBe('Task · in-progress')
    const ef = await draw(<CheckRowView r={stale} now={0} />, 'kind')
    expect(text(ef, 'needs-row-type')).toBe('Effort · 1 of 5 steps')
    expect(ef.querySelector('[data-testid="needs-row-meta"] [data-testid="needs-row-type"]')).toBeNull()
    expect(text(ef, 'needs-row-project')).toBe('Gift cards')
  })
  it("says an approval's state once: leading its meta by its label, or as \"in …\" where no type leads it", async () => {
    cfg = { config: { workflow: { states: [{ name: 'awaiting-approval', label: 'Awaiting approval', category: 'review' }] } } }
    const r = { section: 'approve', kind: 'approval', owed_by: 'lead', workspace: 'PA', ticket: 'PA-6', ticket_type: 'task', state: 'awaiting-approval', what: 'Gift card codes', since: 0 } as unknown as OwedRow
    const led = await draw(<OwedRowView r={r} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'kind')
    expect(text(led, 'needs-row-type')).toBe('Task · Awaiting approval')
    expect(text(led, 'needs-row-meta')).not.toContain('in Awaiting approval')
    const plain = await draw(<OwedRowView r={r} now={0} kindOf={() => 'human'} onChanged={() => {}} />)
    expect(text(plain, 'needs-row-type')).toBeNull()
    expect(text(plain, 'needs-row-meta')).toContain('in Awaiting approval')
  })
  it('in another list, draws neither line and names the project by its key', async () => {
    const el = await draw(<OwedRowView r={D2} now={0} kindOf={() => 'human'} onChanged={() => {}} />)
    expect(text(el, 'needs-row-project')).toBeNull()
    expect(text(el, 'needs-row-type')).toBeNull()
    expect(text(el, 'needs-row-arc')).toBe('holds PA-5 in PA-1')
  })

  it("in its project's group, a plan to approve names neither the project nor its key: \"Its plan: 8 steps\"; by kind it names both", async () => {
    cfg = arcWorkflow
    const grouped = await draw(<OwedRowView r={plan} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'project')
    expect(text(grouped, 'needs-row-link')).toBe('Its plan: 8 steps, waiting for your approval')
    const byKind = await draw(<OwedRowView r={plan} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'kind')
    expect(text(byKind, 'needs-row-link')).toBe('Plan for PA-8 Receipts a shopper can check against what they paid')
  })

  it('leads each meta part but the first with its dot, so a line the meta wraps never ends in one', async () => {
    const el = await draw(<OwedRowView r={{ ...D2, decision_kind: 'technical', by: 'impl-1' } as OwedRow} now={0} kindOf={() => 'human'} onChanged={() => {}} />, 'kind')
    const parts = [...el.querySelector('[data-testid="needs-row-meta"]')!.children]
    expect(parts.map((p) => p.textContent)).toContain('technical')
    const dot = (n: ChildNode | null) => n instanceof HTMLElement && n.hasAttribute('data-meta-dot') && n.getAttribute('aria-hidden') === 'true'
    expect(parts.map((p) => dot(p.firstChild))).toEqual(parts.map((_, i) => i > 0))
    expect(parts.map((p) => dot(p.lastChild))).toEqual(parts.map(() => false))
  })
})
