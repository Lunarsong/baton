// @vitest-environment jsdom
// R106's mark in words (R170), and the one stateLabel helper (R31).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Config, CurrentView } from '../../api/types'
import { behindSaid, behindWords } from '../../lib/behind'
import { basic } from '../../lib/fixtures.test-util'
import { stateDescription, stateLabel } from '../../lib/workflow'
import { NotMoved } from './TicketHeader'
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('Not moved: three reasons, each in words (R170)', () => {
  it.each([
    ['working_unmoved', "an agent worked on this but hasn't moved it"],
    ['items_settled_unmoved', 'items settled but not moved'],
    ['handoff_unmoved', 'handed off a day ago and nobody picked it up'],
  ])('%s', (code, full) => {
    expect(behindWords(code).full).toBe(full)
  })

  it('reads a code it does not know by its name', () => {
    expect(behindWords('stale_pr').full).toBe('stale_pr')
  })

  it("says each of a ticket's reasons and how it clears, under the header", () => {
    const cur = { flags: { behind: { reasons: ['items_settled_unmoved', 'handoff_unmoved'], since_seq: 9 } } } as unknown as CurrentView
    const host = mount(<NotMoved cur={cur} />)
    const n = host.querySelector('[data-testid="ticket-not-moved-notice"]')
    expect(n?.getAttribute('role')).toBe('status')
    expect(n?.textContent).toContain('Not moved: items settled but not moved; handed off a day ago and nobody picked it up.')
    expect(n?.textContent).toContain('Pick it up, or ask a person who should. It clears when someone claims it or the ticket moves.')
  })

  it('names the agent and the state when it worked on the ticket (R381, R386)', () => {
    const cur = { flags: { behind: { reasons: ['working_unmoved'], since_seq: 9, by: 'plan-1' } } } as unknown as CurrentView
    const n = mount(<NotMoved cur={cur} state="Backlog" />).querySelector('[data-testid="ticket-not-moved-notice"]')
    expect(n?.textContent).toContain("Not moved: plan-1 worked on this but hasn't moved it out of Backlog.")
  })

  it('names who made the newest change after several reasons, which the flag does not order (R386)', () => {
    const cur = { flags: { behind: { reasons: ['working_unmoved', 'handoff_unmoved'], since_seq: 9, by: 'impl-1' } } } as unknown as CurrentView
    const n = mount(<NotMoved cur={cur} state="Ready" />).querySelector('[data-testid="ticket-not-moved-notice"]')
    expect(n?.textContent).toContain("Not moved: an agent worked on this but hasn't moved it; handed off a day ago and nobody picked it up. The newest change is impl-1's.")
  })

  it.each([
    ['working_unmoved', 'plan-1', 'Backlog', "plan-1 worked on this but hasn't moved it out of Backlog"],
    ['working_unmoved', 'plan-1', undefined, "plan-1 worked on this but hasn't moved it"],
    // One wording for a stale hand-off everywhere (R389).
    ['handoff_unmoved', 'impl-1', 'Doing', 'impl-1 handed it off a day ago and nobody picked it up'],
    ['working_unmoved', undefined, 'Backlog', "an agent worked on this but hasn't moved it"],
  ])('behindSaid(%s, %s, %s)', (code, by, state, want) => {
    expect(behindSaid(code, by, state)).toBe(want)
  })

  it('draws nothing for a ticket that is not behind', () => {
    const host = mount(<NotMoved cur={{ flags: {} } as unknown as CurrentView} />)
    expect(host.textContent).toBe('')
  })
})

describe('stateLabel: one helper names a state by its label (R31)', () => {
  const cfg: Config = {
    ...basic,
    workflow: { ...basic.workflow, states: (basic.workflow.states ?? []).map((s) => (s.name === 'in-progress' ? { ...s, label: 'Doing', description: 'Being built.' } : s)) },
  }

  it('gives the label, else the key', () => {
    expect(stateLabel(cfg, 'in-progress')).toBe('Doing')
    expect(stateLabel(cfg, 'backlog')).toBe('backlog')
    expect(stateLabel(undefined, 'ready')).toBe('ready')
    expect(stateDescription(cfg, 'in-progress')).toBe('Being built.')
    expect(stateDescription(cfg, 'backlog')).toBeUndefined()
  })
})
