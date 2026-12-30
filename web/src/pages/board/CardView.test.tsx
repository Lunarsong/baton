// @vitest-environment jsdom
// BAT-138 (the owner's BAT-D81, option C): a held card has no holder line.
// It says so in a chip in its flag row, the lease's ring and minutes in
// words, "held · 15 min", or "held by impl-2 · 15 min" when the holder is
// not an assignee; the host, the responsible human and the lease are in the
// chip's hover text and accessible name. The foot shows the assignees only.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import type { Card } from '../../api/types'
import { card } from '../../lib/fixtures.test-util'
import { briefsByKey, CardView, type CardViewProps } from './CardView'

const MIN = 60_000
const now = Date.UTC(2026, 10, 10, 9, 0)
let host: HTMLDivElement

beforeAll(() => {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

afterEach(() => host?.remove())

function draw(c: Card, forYouHref?: string, more: Partial<CardViewProps> = {}): HTMLElement {
  host = document.createElement('div')
  document.body.append(host)
  const noop = () => {}
  act(() => {
    createRoot(host).render(
      <MemoryRouter>
        <CardView card={c} now={now} draggable={false} dragging={false} waiting={false} showMove={false} onDragStart={noop} onDragEnd={noop} onMove={noop} onFocusCard={noop} onOpen={noop} forYouHref={forYouHref} {...more} />
      </MemoryRouter>,
    )
  })
  return host.querySelector('[data-testid="card"]')!
}

const held = (over: Partial<Card> = {}) =>
  card('PA-1', {
    assignees: ['plan-1'],
    holder: { actor: 'plan-1', host_label: 'box-a', responsible: 'lead', expires_at: now + 15 * MIN, lease_s: 15 * 60 },
    ...over,
  })

it('a held card draws a chip in its flag row, no holder line, and the assignees alone in its foot', () => {
  const el = draw(held())
  expect(el.querySelector('[data-testid="card-holder"]')).toBeNull()
  const chip = el.querySelector<HTMLElement>('[data-testid="card-held"]')!
  expect(chip.textContent).toBe('held · 15 min')
  // One name for the chip, its hover text and its accessible name: the ring and words inside are not read again.
  expect(chip.getAttribute('role')).toBe('img')
  expect(chip.getAttribute('aria-label')).toBe('Held by plan-1 on box-a, lead’s agent; lease 15 min left')
  expect(chip.title).toBe(chip.getAttribute('aria-label'))
  expect(chip.querySelectorAll('[title]')).toHaveLength(0)
  // The ring empties as the lease runs down.
  expect(chip.querySelector('circle[data-fill]')!.getAttribute('data-fill')).toBe('100')
  // First in the flag row, as the design draws it.
  expect(chip.parentElement!.firstElementChild).toBe(chip)
  const foot = el.querySelector('[data-testid="card-assignees"]')!
  expect(Array.from(foot.querySelectorAll<HTMLElement>('[data-handle]')).map((e) => e.dataset.handle)).toEqual(['plan-1'])
  expect(el.querySelectorAll('[data-handle="plan-1"]')).toHaveLength(1)
})

it('names a holder that is not an assignee, and a lease that runs down empties the ring', () => {
  const el = draw(held({ assignees: [], holder: { actor: 'impl-2', host_label: 'box-b', expires_at: now + 5 * MIN, lease_s: 20 * 60, not_renewing: true } }))
  const chip = el.querySelector<HTMLElement>('[data-testid="card-held"]')!
  expect(chip.textContent).toBe('held by impl-2 · 5 min · not renewing')
  expect(chip.getAttribute('aria-label')).toBe('Held by impl-2 on box-b; lease 5 min left; renewals have stopped')
  expect(chip.dataset.low).toBe('')
  expect(chip.querySelector('circle[data-fill]')!.getAttribute('data-fill')).toBe('25')
  expect(el.textContent).toContain('No assignee')
})

it('a card nobody holds has no chip', () => {
  const el = draw(card('PA-2', { assignees: ['plan-1'] }))
  expect(el.querySelector('[data-testid="card-held"]')).toBeNull()
})

// BAT-163 (the owner's choice C): a Not moved card carries nothing for it;
// the board's head says it in one line. Its claim flags stay.
it('a Not moved card carries no badge and no empty flag row, and keeps its claim flags', () => {
  const quiet = draw(card('PA-9', { assignees: ['plan-1'], behind: 'working_unmoved', behind_by: 'plan-1' }))
  expect(quiet.querySelector('[data-testid="card-not-moved"]')).toBeNull()
  expect(quiet.textContent).not.toContain('Not moved')
  expect(quiet.querySelector('[class*="cardFlags"]')).toBeNull()
  const unheld = draw(card('PA-13', { assignees: ['impl-2'], behind: 'handoff_unmoved', behind_by: 'impl-2', claim_flags: ['unheld'] }))
  expect(unheld.textContent).not.toContain('Not moved')
  expect(unheld.textContent).toContain('unheld')
  const since = Date.now() - 60_000
  const goesBack = draw(card('PA-14', { behind: 'handoff_unmoved', behind_by: 'impl-2', claim_flags: ['quiet'], quiet: { since, until: since + 4 * 3_600_000, back_to: 'ready', actor: 'impl-2' } }))
  expect(goesBack.querySelector('[data-testid="card-quiet"]')?.getAttribute('aria-label')).toContain('it goes back to ')
})

// Review 40a F5: a card over its size loses lean_on, whole. Its For you
// chip then opens the ticket, and its title says only what is true: the
// viewer is asked their view on it, not on its approval.
it('an approved card says how many of its items are still to do, and draws no chip at none (BAT-187)', () => {
  const chip = draw(card('PA-8', { to_do: 1 })).querySelector<HTMLElement>('[data-testid="card-to-do"]')!
  expect(chip.textContent).toBe('1 to do')
  expect(chip.title).toBe('Approved, with 1 open item to do before it is closed')
  host.remove()
  expect(draw(card('PA-7')).querySelector('[data-testid="card-to-do"]')).toBeNull()
})

it('a lean chip says what it opens: the decision, the ticket’s approval, or, on a card cut to its size, the ticket', () => {
  const lean = (over: Partial<Card>) => draw(card('PA-4', { owed_by_me: 'lean', ...over }), '/t/PA-4').querySelector<HTMLElement>('[data-testid="for-you"]')!.title
  expect(lean({ lean_on: 'PA-D3' })).toBe('You are asked your view on a decision it waits on: opens its card, where you lean')
  expect(lean({})).toBe('You are asked your view on its approval: opens the ticket, where you lean')
  expect(lean({ truncated: true })).toBe('You are asked your view on it: opens the ticket, where you lean')
})

// BAT-293: a card that lost something else to its size, its holder's person
// for one, keeps its whole title and says so.
it('ends a title in "…" when the title was cut, and not when something else on the card was', () => {
  const title = (over: Partial<Card>) => draw(card('PA-4', { title: 'Count the discount', ...over }), '/t/PA-4').querySelector('[data-card-link]')!.textContent
  expect(title({ truncated: true })).toBe('Count the discount…')
  expect(title({ truncated: true, title_whole: true })).toBe('Count the discount')
  expect(title({})).toBe('Count the discount')
})

// R465 (d17b C4): a card in a project or an effort names it, its key and
// title, then the type word leads its steps; the card's top keeps its key
// and type. Without the brief (a reply that names none) the line is the key alone.
describe('a card’s project or effort line', () => {
  const effort = { key: 'PA-13', title: 'Gift card refunds', parent: 'PA-1', steps: 5, steps_done: 1 }
  const line = (el: HTMLElement) => el.querySelector<HTMLElement>('[data-testid="card-arc"]')
  it('names an effort by key and title, then Effort leads its steps, and the top still says the type', () => {
    const el = draw(card('PA-14', { arc: 'PA-13' }), undefined, { arcBrief: effort })
    expect(el.querySelector('[class*="cardTop"]')!.textContent).toMatch(/^PA-14task/)
    expect(line(el)!.querySelector('[data-testid="card-arc-name"]')!.textContent).toBe('PA-13 Gift card refunds')
    expect(line(el)!.querySelector('[data-testid="card-arc-steps"]')!.textContent).toBe('Effort · 1 of 5 steps')
    expect(line(el)!.querySelectorAll('[data-bar="segments"] i')).toHaveLength(5)
  })
  it('says Project for an arc with no parent, and marks a cut title', () => {
    const el = draw(card('PA-6', { arc: 'PA-1' }), undefined, { arcBrief: { key: 'PA-1', title: 'Gift cards for every', truncated: true, steps: 7, steps_done: 1 } })
    expect(line(el)!.querySelector('[data-testid="card-arc-name"]')!.textContent).toBe('PA-1 Gift cards for every…')
    expect(line(el)!.querySelector('[data-testid="card-arc-steps"]')!.textContent).toBe('Project · 1 of 7 steps')
  })
  it('keeps the key alone without a brief, and draws no line in the arc’s own lane', () => {
    const bare = draw(card('PA-6', { arc: 'PA-1' }))
    expect(line(bare)!.textContent).toBe('Project PA-1')
    expect(line(bare)!.querySelector('[data-testid="card-arc-steps"]')).toBeNull()
    expect(line(draw(card('PA-6', { arc: 'PA-1' }), undefined, { arcBrief: effort, inArcLane: true }))).toBeNull()
  })
})

// The board keeps each project's and effort's brief by key across its reads:
// the newest of each, every one it has seen (a card shown from an older read
// still finds its arc), and an unchanged brief's own object, so its cards do
// not redraw.
describe('briefsByKey', () => {
  const a = { key: 'PA-1', title: 'Gift cards', steps: 7, steps_done: 1 }
  const b = { key: 'PA-13', title: 'Gift card refunds', parent: 'PA-1', steps: 5, steps_done: 1 }
  it('keeps what it has, takes the newest, and returns the same map when nothing changed', () => {
    const first = briefsByKey({}, [a, b])
    expect(first).toEqual({ 'PA-1': a, 'PA-13': b })
    expect(briefsByKey(first, [{ ...a }, { ...b }])).toBe(first)
    expect(briefsByKey(first, null)).toBe(first)
    const next = briefsByKey(first, [{ ...b, steps_done: 2 }])
    expect(next['PA-13']!.steps_done).toBe(2)
    expect(next['PA-1']).toBe(a)
  })
})
