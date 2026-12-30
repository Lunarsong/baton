// @vitest-environment jsdom
// The Lint page's agent checks (R297, R306): each agent warned in 7 days,
// its asks left in notes, its decisions sent without their pictures and its
// answers sent as notes, each count with its newest places as links and
// "and N more" past them; the agents cut from the reply counted below.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { components } from '../api/schema'
import { AgentChecksPanel, checkPlace } from './AdminLint'

type Out = components['schemas']['AgentCheckCountsOut']
let reply: { data?: Out; error?: unknown } = {}
vi.mock('../api/useApi', () => ({ forgetOnClear: () => {}, useApi: () => reply, invalidate: () => {} }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(out: Out) {
  reply = { data: out }
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MemoryRouter>
        <AgentChecksPanel ws="PA" />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}

const ask = (ticket: string, entry?: string) => ({ at: 1, code: 'ask_as_question' as const, object: entry ? ('entry' as const) : ('summary' as const), ticket, entry })
const step = (i: number) => ({ at: 0, code: i < 7 ? ('step_measure' as const) : ('plan_long' as const), object: 'item' as const, ticket: 'PA-3', item: `it_${i}` })

describe('checkPlace', () => {
  it('leads an entry to its place on the ticket, a summary to its ticket and a decision to its page', () => {
    expect(checkPlace({ object: 'entry', ticket: 'PA-7', entry: 'en_1' })).toEqual({ text: 'PA-7 · entry', to: '/t/PA-7#entry-en_1' })
    expect(checkPlace({ object: 'summary', ticket: 'PA-8' })).toEqual({ text: 'PA-8 · summary', to: '/t/PA-8' })
    expect(checkPlace({ object: 'decision', decision: 'PA-D3' })).toEqual({ text: 'PA-D3 · decision', to: '/d/PA-D3' })
  })

  it('leads an arc’s step to the step on its arc, a title to its ticket and a plan to its arc', () => {
    expect(checkPlace({ object: 'item', ticket: 'PA-3', item: 'it_1' })).toEqual({ text: 'PA-3 · step', to: '/t/PA-3#step-it_1' })
    expect(checkPlace({ object: 'ticket', ticket: 'PA-9' })).toEqual({ text: 'PA-9 · title', to: '/t/PA-9' })
    expect(checkPlace({ object: 'plan', ticket: 'PA-3' })).toEqual({ text: 'PA-3 · plan', to: '/t/PA-3' })
  })
})

describe('AgentChecksPanel', () => {
  it('counts each agent’s asks, decisions without pictures and answers sent as notes, each with its places, and the agents cut', () => {
    const el = mount({
      since: 0,
      cut: 2,
      agents: [
        {
          agent: 'impl-2',
          asks: 12,
          pictures: 0,
          answers: 0,
          plans: 14,
          trackers: 0,
          duplicates: 0,
          places: [
            ...Array.from({ length: 10 }, (_, i) => ask(`PA-${i + 10}`, `en_${i}`)),
            { at: 0, code: 'choices_as_question', object: 'entry', ticket: 'PA-30', entry: 'en_30' },
            ...Array.from({ length: 14 }, (_, i) => step(i)),
          ],
        },
        {
          agent: 'impl-1',
          asks: 4,
          pictures: 1,
          answers: 2,
          plans: 4,
          trackers: 1,
          duplicates: 0,
          places: [
            { at: 2, code: 'answer_as_note', object: 'entry', ticket: 'PA-9', entry: 'en_9' },
            { at: 2, code: 'steps_without_tickets', object: 'plan', ticket: 'PA-3' },
            { at: 2, code: 'ticket_without_step', object: 'ticket', ticket: 'PA-10' },
            { at: 2, code: 'outside_tracker', object: 'ticket', ticket: 'PA-11' },
            ask('PA-7', 'en_1'),
            ask('PA-8'),
            { at: 1, code: 'choices_as_question', object: 'entry', ticket: 'PA-12', entry: 'en_12' },
            { at: 1, code: 'pictures_not_in_decision', object: 'decision', decision: 'PA-D3' },
            { at: 1, code: 'step_measure', object: 'item', ticket: 'PA-3', item: 'it_4' },
          ],
        },
      ],
    })
    const rows = [...el.querySelectorAll('[data-testid="lint-agent-row"]')]
    expect(rows.map((r) => r.getAttribute('data-agent'))).toEqual(['impl-2', 'impl-1'])
    expect([...el.querySelectorAll('th')].map((h) => h.textContent)).toEqual([
      'Agent',
      'Asks outside Answer and Decide',
      'Decisions without pictures',
      'Answers sent as notes',
      'Plans as tasks, tickets on no step',
      'Other trackers’ issues',
      'Near-duplicates',
    ])
    const [, , , plans1, trackers1] = [...rows[1].querySelectorAll('[data-testid="lint-agent-count"]')]
    expect(plans1.getAttribute('data-count')).toBe('4')
    expect([...plans1.querySelectorAll('a')].map((a) => a.textContent)).toEqual(['PA-3 · plan', 'PA-10 · no step', 'PA-3 · step'])
    expect(plans1.textContent).toContain('and 1 more')
    expect([...trackers1.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/t/PA-11'])
    const [asks2, pics2, answers2] = [...rows[0].querySelectorAll('[data-testid="lint-agent-count"]')]
    expect(asks2.getAttribute('data-count')).toBe('12')
    expect(asks2.querySelectorAll('a')).toHaveLength(10)
    expect(asks2.textContent).toContain('and 2 more')
    expect(pics2.getAttribute('data-count')).toBe('0')
    expect(pics2.querySelectorAll('a')).toHaveLength(0)
    expect(answers2.getAttribute('data-count')).toBe('0')
    // Five codes' places in one count: the newest ten, as in every other.
    const plans2 = rows[0].querySelectorAll('[data-testid="lint-agent-count"]')[3]
    expect(plans2.querySelectorAll('a')).toHaveLength(10)
    expect(plans2.textContent).toContain('and 4 more')
    const [asks1, pics1, answers1] = [...rows[1].querySelectorAll('[data-testid="lint-agent-count"]')]
    // A question that offers choices is an ask, linked beside the others.
    expect([...asks1.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/t/PA-7#entry-en_1', '/t/PA-8', '/t/PA-12#entry-en_12'])
    expect(asks1.textContent).toContain('and 1 more')
    expect([...pics1.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/d/PA-D3'])
    expect(pics1.textContent).not.toContain('more')
    expect(answers1.getAttribute('data-count')).toBe('2')
    expect([...answers1.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['/t/PA-9#entry-en_9'])
    expect(answers1.textContent).toContain('and 1 more')
    expect(el.querySelector('[data-testid="lint-agent-cut"]')?.textContent).toContain('2 more agents left out')
  })

  it('says no agent was warned, and shows no cut, when the window holds none', () => {
    const el = mount({ since: 0, agents: [] })
    expect(el.querySelectorAll('[data-testid="lint-agent-row"]')).toHaveLength(0)
    expect(el.textContent).toContain('No agent was warned in the last 7 days.')
    expect(el.querySelector('[data-testid="lint-agent-cut"]')).toBeNull()
  })

  // The find check (find-step plan, section 9; R414): each agent's
  // near-duplicates, warned and refused, beside the other checks. A warning
  // names the ticket filed; a refusal, which filed nothing, the ticket it
  // was refused beside.
  it('counts each agent’s near-duplicates, warned and refused, each with its place', () => {
    const dup = (object: 'ticket' | 'refusal', ticket: string): components['schemas']['AgentCheckPlace'] => ({ at: 2, code: 'possible_duplicate', object, ticket })
    const el = mount({
      since: 0,
      agents: [{ agent: 'impl-2', asks: 0, pictures: 0, answers: 0, plans: 0, trackers: 0, duplicates: 3, places: [dup('refusal', 'PA-4'), dup('ticket', 'PA-21'), dup('refusal', 'PA-4')] }],
    })
    expect([...el.querySelectorAll('th')].map((th) => th.textContent)).toContain('Near-duplicates')
    const cells = [...el.querySelectorAll('[data-testid="lint-agent-count"]')]
    const dups = cells.find((c) => c.getAttribute('data-label') === 'Near-duplicates')!
    expect(dups.getAttribute('data-count')).toBe('3')
    expect([...dups.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['refused beside PA-4', '/t/PA-4'],
      ['PA-21 · warned', '/t/PA-21'],
      ['refused beside PA-4', '/t/PA-4'],
    ])
    expect(cells.filter((c) => c.getAttribute('data-label') !== 'Near-duplicates').every((c) => c.getAttribute('data-count') === '0')).toBe(true)
  })
})
