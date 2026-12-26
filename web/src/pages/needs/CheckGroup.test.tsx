// @vitest-environment jsdom
// A Check group's line (R403; design-work check-noise B): one agent's
// tickets in one situation are one line, said of them all, never "5
// times"; Show opens its tickets under it, each its key, title, state and
// why, opening the ticket; Acknowledge moves the group's own marker, by
// its line's at and id.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, Config } from '../../api/types'
import { checkLineKey, groupWords } from '../../lib/needs'
import { ToastProvider } from '../../ui/Toast'
import { CheckRowView } from './rows'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { scope: 'check', moved: true } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a) } }
})
const cfg = { workflow: { states: [{ name: 'in-progress', label: 'In progress', category: 'active' }] } } as unknown as Config
const TITLES = ['Retry failed uploads once', 'Show the export’s progress', 'Round invoice totals per line', 'Let support void a gift card', 'Email a receipt after a refund']
const member = (i: number): CheckRow => ({ id: `e1.${10 + i}`, at: 1000 + i, source: 'behind', workspace: 'PA', ticket: `PA-${i + 1}`, title: TITLES[i], state: 'in-progress', code: 'handoff_unmoved', actor: 'impl-1', what: '' })
const section = vi.fn(async (..._a: unknown[]) => ({ section: 'check', count: 5, more: 0, checks: TITLES.map((_, i) => member(i)) }))
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, needsSection: (...a: unknown[]) => section(...a), useConfig: () => ({ data: { config: cfg, arc_workflow_effective: { states: [{ name: 'building', label: 'Building', category: 'active' }] } } }) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: ['admin'], name: 'Project A' }), isAdmin: () => true }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockClear()
  section.mockClear()
})

const now = 1000 + 2 * 3600_000
const line: CheckRow = {
  id: 'e1.14',
  at: 1004,
  source: 'behind',
  workspace: 'PA',
  actor: 'impl-1',
  code: 'handoff_unmoved',
  count: 5,
  group: 'g1.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  tickets: ['PA-1', 'PA-2', 'PA-3', 'PA-4', 'PA-5'],
  stale_at: 1004,
  what: 'impl-1 handed off 5 tickets that nobody picked up',
}

function draw(r: CheckRow) {
  const box = document.createElement('div')
  document.body.append(box)
  const root = createRoot(box)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <ul>
            <CheckRowView r={r} now={now} />
          </ul>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    box.remove()
  })
  return box
}

const click = async (el: Element | null | undefined) => {
  if (!el) throw new Error('nothing to click')
  await act(async () => (el as HTMLElement).click())
}

describe('a Check group’s line (ui_check_group_line; R403)', () => {
  it('is one line for the agent’s hand-offs, said of them all, with Show and its own Acknowledge, never “5 times”', () => {
    const box = draw(line)
    const row = box.querySelector('[data-testid="needs-check-row"]')
    expect(row?.getAttribute('data-group')).toBe(line.group)
    expect(row?.textContent).toContain('impl-1 handed off 5 tickets that nobody picked up')
    expect(box.querySelector('[data-testid="needs-row-why"]')?.textContent).toBe('Not moved for a day; nobody is working on them')
    expect(row?.textContent).toContain('you can pick them up, move them or reassign them')
    expect(row?.textContent).not.toContain('5 times')
    expect(box.querySelector('[data-testid="needs-group-show"]')?.getAttribute('aria-expanded')).toBe('false')
    expect(box.querySelector('[data-testid="needs-group-acknowledge"]')?.getAttribute('aria-label')).toBe('Acknowledge the 5 tickets')
    // Each says whose tickets it acts on: the line's words describe it.
    for (const b of ['needs-group-show', 'needs-group-acknowledge']) {
      const by = box.querySelector(`[data-testid="${b}"]`)?.getAttribute('aria-describedby')
      expect(by && document.getElementById(by)?.textContent).toBe('impl-1 handed off 5 tickets that nobody picked up')
    }
  })

  it('Show opens its tickets under it, each its key, title, state and why, opening the ticket; Hide closes them', async () => {
    const box = draw(line)
    await click(box.querySelector('[data-testid="needs-group-show"]'))
    expect(section).toHaveBeenCalledWith({ section: 'check', group: line.group, limit: 50, cursor: undefined })
    const rows = [...box.querySelectorAll('[data-testid="needs-group-ticket"]')]
    expect(rows.map((r) => r.getAttribute('data-key'))).toEqual(['PA-1', 'PA-2', 'PA-3', 'PA-4', 'PA-5'])
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('/t/PA-1')
    expect(rows[0].querySelector('a')?.textContent).toBe('PA-1Retry failed uploads once')
    expect(rows[0].querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe('In progresshanded off a day ago')
    const show = box.querySelector('[data-testid="needs-group-show"]')
    expect(show?.getAttribute('aria-expanded')).toBe('true')
    expect(show?.textContent).toContain('Hide')
    await click(show)
    expect(box.querySelectorAll('[data-testid="needs-group-ticket"]')).toHaveLength(0)
  })

  it('Acknowledge moves the group’s own marker to its line', async () => {
    const box = draw(line)
    await click(box.querySelector('[data-testid="needs-group-acknowledge"]'))
    expect(post).toHaveBeenCalledWith('/v1/read-markers', { body: { scope: 'check', group: line.group, at: line.at, id: line.id } })
  })

  // Lines as the section draws them, keyed as it keys them, under the page's heading.
  function drawLines(rs: CheckRow[], onChanged?: (said?: string) => void) {
    const box = document.createElement('div')
    document.body.append(box)
    const root = createRoot(box)
    const render = (rs: CheckRow[]) =>
      act(() =>
        root.render(
          <MemoryRouter>
            <ToastProvider>
              <h1 tabIndex={-1}>Dashboard</h1>
              <ul>
                {rs.map((r) => (
                  <CheckRowView key={checkLineKey(r)} r={r} now={now} onChanged={onChanged} />
                ))}
              </ul>
            </ToastProvider>
          </MemoryRouter>,
        ),
      )
    render(rs)
    cleanup.push(() => {
      act(() => root.unmount())
      box.remove()
    })
    return { box, render }
  }
  const other: CheckRow = { ...line, id: 'e1.20', at: 1010, actor: 'impl-2', count: 2, group: 'g1.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Z', tickets: ['PA-7', 'PA-8'], what: 'impl-2 handed off 2 tickets that nobody picked up' }

  it('Acknowledge moves the focus to the next line, else the page’s heading, and says what it acknowledged', async () => {
    const said = vi.fn()
    const { box } = drawLines([line, other], said)
    const [first, second] = box.querySelectorAll('[data-testid="needs-group-acknowledge"]')
    await click(first)
    expect(document.activeElement).toBe(box.querySelectorAll('[data-testid="needs-group-show"]')[1])
    expect(said).toHaveBeenCalledWith('Acknowledged: impl-1 handed off 5 tickets that nobody picked up.')
    await click(second)
    expect(document.activeElement).toBe(box.querySelectorAll('[data-testid="needs-group-show"]')[0])
    box.remove()
    const alone = drawLines([other], said)
    await click(alone.box.querySelector('[data-testid="needs-group-acknowledge"]'))
    expect(document.activeElement).toBe(alone.box.querySelector('h1'))
  })

  it('Acknowledge on an open middle line moves the focus to the next line, past the line’s own tickets', async () => {
    const third: CheckRow = { ...other, id: 'e1.30', at: 1020, actor: 'impl-3', group: 'g1.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9W', what: 'impl-3 handed off 2 tickets that nobody picked up' }
    const { box } = drawLines([line, other, third])
    const shows = () => box.querySelectorAll('[data-testid="needs-group-show"]')
    await click(shows()[1])
    expect(box.querySelectorAll('[data-testid="needs-group-ticket"]').length).toBeGreaterThan(0)
    await click(box.querySelectorAll('[data-testid="needs-group-acknowledge"]')[1])
    expect(document.activeElement).toBe(shows()[2])
  })

  it('stays open when a ticket joins the line, its tickets read again', async () => {
    const { box, render } = drawLines([line])
    await click(box.querySelector('[data-testid="needs-group-show"]'))
    const sixth = { ...member(4), id: 'e1.15', at: 1005, ticket: 'PA-6', title: 'Refund a gift card' }
    section.mockResolvedValueOnce({ section: 'check', count: 6, more: 0, checks: [...TITLES.map((_, i) => member(i)), sixth] })
    await act(async () => render([{ ...line, id: 'e1.15', at: 1005, count: 6, tickets: [...line.tickets!, 'PA-6'] }]))
    expect(box.querySelector('[data-testid="needs-group-show"]')?.getAttribute('aria-expanded')).toBe('true')
    expect([...box.querySelectorAll('[data-testid="needs-group-ticket"]')].map((r) => r.getAttribute('data-key'))).toEqual(['PA-1', 'PA-2', 'PA-3', 'PA-4', 'PA-5', 'PA-6'])
  })
})

describe('groupWords (R403)', () => {
  it('says a stale group, and a worked-on one, of them all', () => {
    expect(groupWords({ ...line, source: 'stale', code: undefined, actor: 'docs-1', count: 3, span_s: 86400, stale_at: undefined })).toEqual({
      title: '3 tickets have not changed in 1 day',
      why: 'assigned to docs-1, and nobody is working on them',
      where: 'you can ask docs-1 or pick them up',
    })
    const worked = groupWords({ ...line, code: 'working_unmoved', count: 2, stale_at: undefined })
    expect(worked).toMatchObject({ title: "impl-1 worked on 2 tickets but hasn't moved them", why: 'Not moved for a day', where: 'you can move them on' })
    expect(groupWords({ ...line, code: 'working_unmoved', count: 2 })).toMatchObject({
      why: 'Not moved for a day; nothing has changed since: nobody is working on them',
      where: 'you can pick them up, move them or reassign them',
    })
  })
  it('leaves a row of one ticket to its own words', () => {
    expect(groupWords({ ...line, group: undefined, count: undefined })).toBeUndefined()
  })
})

describe('an arc’s line of steps with no ticket (R408)', () => {
  it('opens the arc at its plan from its words, as Show does', () => {
    const box = draw({ id: 'a1.2.000012', at: 1000, source: 'steps_without_tickets', workspace: 'PA', ticket: 'PA-2', title: 'Gift cards at checkout', state: 'building', actor: 'plan-1', code: 'planner', count: 12, group: 'g1.steps_without_tickets.t_1', what: '12 steps have no ticket · make tickets from them or settle them' })
    expect(box.querySelector('[data-testid="needs-arc-title"]')?.getAttribute('href')).toBe('/t/PA-2#plan')
    expect(box.querySelector('[data-testid="needs-arc-show"]')?.getAttribute('href')).toBe('/t/PA-2#plan')
    expect(box.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe('Gift cards at checkoutBuildingplan-1, your agent, planned it')
  })
  it('says its words from its count, which a person’s row carries in place of them', () => {
    const box = draw({ id: 'a1.2.000012', at: 1000, source: 'steps_without_tickets', workspace: 'PA', ticket: 'PA-2', title: 'Let support void a gift card at the till', state: 'building', actor: 'plan-1', code: 'planner', count: 12, group: 'g1.steps_without_tickets.t_1', what: '' })
    expect(box.querySelector('[data-testid="needs-arc-title"]')?.textContent).toBe('PA-212 steps have no ticket · make tickets from them or settle them')
    const one = draw({ id: 'a1.3.000001', at: 1000, source: 'steps_without_tickets', workspace: 'PA', ticket: 'PA-3', title: 'Receipts by email', state: 'building', actor: 'plan-1', code: 'planner', count: 1, group: 'g1.steps_without_tickets.t_2', what: '' })
    expect(one.querySelector('[data-testid="needs-arc-title"]')?.textContent).toBe('PA-31 step has no ticket · make a ticket from it or settle it')
  })
  it('says you planned it on the line of an arc the viewer planned', () => {
    const box = draw({ id: 'a1.4.000002', at: 1000, source: 'steps_without_tickets', workspace: 'PA', ticket: 'PA-4', title: 'Receipts by email', state: 'building', actor: 'lead', code: 'planner', count: 2, group: 'g1.steps_without_tickets.t_3', what: '' })
    expect(box.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe('Receipts by emailBuildingyou planned it')
  })
})

describe('an arc’s line of its every ticket closed (BAT-283)', () => {
  const closed = { id: 'a1.2.t000000000042', at: 1000, source: 'tickets_closed', workspace: 'PA', ticket: 'PA-2', title: 'Gift cards at checkout', state: 'building', actor: 'plan-1', code: 'planner', group: 'g1.tickets_closed.t_1', what: 'every ticket is closed · move it to Checking' } as const
  it('says the server’s words, opens the arc’s page, and is acknowledged alone', () => {
    const box = draw({ ...closed })
    expect(box.querySelector('[data-testid="needs-arc-title"]')?.textContent).toBe('PA-2every ticket is closed · move it to Checking')
    expect(box.querySelector('[data-testid="needs-arc-title"]')?.getAttribute('href')).toBe('/t/PA-2')
    expect(box.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe('Gift cards at checkoutBuildingplan-1, your agent, planned it')
    expect(box.querySelector('[data-testid="needs-arc-acknowledge"]')?.getAttribute('aria-label')).toBe('Acknowledge PA-2, whose every ticket is closed')
  })
  it('says why a person has it whose agent did not plan it', () => {
    expect(draw({ ...closed, actor: 'lead', code: 'asker' }).querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe('Gift cards at checkoutBuildingyou asked for its plan')
    expect(draw({ ...closed, actor: 'lead', code: 'assignee' }).querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe('Gift cards at checkoutBuildingit is assigned to you')
  })
})
