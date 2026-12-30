// @vitest-environment jsdom
// R465 (d17b C4): the line under a title says what an item is. A project's
// or an effort's header: "Project · 2 of 8 steps done" under the title; a
// ticket's facts start with its type, "Task ·" before the state's pill, and
// the type is not a fact of its own after the priority.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { CurrentView, TicketView } from '../../api/types'
import { basic } from '../../lib/fixtures.test-util'
import { TicketFacts, TicketHeader, typeWord } from './TicketHeader'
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
  act(() => root.render(<MemoryRouter>{el}</MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const ticket = (over: Partial<TicketView> = {}) =>
  ({ key: 'PA-6', title: 'Apply the discount code before the gift card', type: 'task', state: 'in-progress', category: 'active', priority: 'normal', version: 3, ...over }) as TicketView
const noop = () => {}
const header = (t: TicketView, steps?: { done: number; total: number }) =>
  mount(<TicketHeader t={t} cur={undefined} members={[]} now={0} canWrite movePrimary editing={false} onAsk={noop} onEdit={noop} onMove={noop} config={basic} arc={{ editBrief: false }} steps={steps} />)

describe('the type word (R465)', () => {
  it('leads a ticket’s facts, before its state’s pill, and is not a fact after the priority', () => {
    const host = mount(<TicketFacts t={ticket()} cur={undefined} members={[]} now={0} config={basic} />)
    const first = host.querySelector('[data-fgrp]')!
    expect(first.firstElementChild!.getAttribute('data-testid')).toBe('ticket-type')
    expect(first.firstElementChild!.textContent!.trim()).toBe('Task ·')
    expect(first.children[1]!.getAttribute('data-testid')).toBe('ticket-state')
    expect(first.textContent).toMatch(/^Task · in-progress/)
    expect(first.textContent).not.toMatch(/normal\s*task/)
    expect(Array.from(first.children).filter((c) => c.textContent === 'task')).toHaveLength(0)
  })

  it('draws a project’s steps under its title, and an effort’s with its own word', () => {
    const project = header(ticket({ key: 'PA-8', type: 'arc', state: 'plan-review' }), { done: 2, total: 8 })
    expect(project.querySelector('[data-testid="ticket-steps"]')!.textContent).toBe('Project · 2 of 8 steps done')
    expect(project.querySelectorAll('[data-testid="ticket-steps"] [data-bar="segments"] i')).toHaveLength(8)
    const effort = header(ticket({ key: 'PA-13', type: 'arc', state: 'building', parent: 'PA-1' }), { done: 1, total: 5 })
    expect(effort.querySelector('[data-testid="ticket-steps"]')!.textContent).toBe('Effort · 1 of 5 steps done')
  })

  it('draws no steps line until the counts are given', () => {
    const host = header(ticket({ key: 'PA-8', type: 'arc', state: 'plan-review' }))
    expect(host.querySelector('[data-testid="ticket-steps"]')).toBeNull()
  })

  it('names a type by its own word, and the arc type as a project or an effort', () => {
    expect(typeWord(ticket({ type: 'bug' }))).toBe('Bug')
    expect(typeWord(ticket({ type: 'arc' }))).toBe('Project')
    expect(typeWord(ticket({ type: 'arc', parent: 'PA-1' }))).toBe('Effort')
    expect(typeWord(ticket({ type: 'epic' }), 'epic')).toBe('Project')
  })
})

describe('what is still to do on an approved ticket (BAT-187)', () => {
  const cur = (count: number) => ({ items: { items: [], count } }) as unknown as CurrentView
  const facts = (t: Partial<TicketView>, c: CurrentView | undefined) => mount(<TicketFacts t={ticket({ category: 'review', ...t })} cur={c} members={[]} now={0} config={basic} />).querySelector<HTMLElement>('[data-testid="ticket-to-do"]')

  it('is a chip after the state, as the card has it', () => {
    const chip = facts({ state: 'approved' }, cur(2))!
    expect(chip.textContent).toBe('2 to do')
    expect(chip.title).toBe('Approved, with 2 open items to do before it is closed')
    expect(chip.previousElementSibling!.getAttribute('data-testid')).toBe('ticket-state')
  })

  it('is on no other: none open, a ticket in review, a project, one not read yet', () => {
    expect(facts({ state: 'approved' }, cur(0))).toBeNull()
    expect(facts({ state: 'in-review' }, cur(2))).toBeNull()
    expect(facts({ state: 'approved', type: 'arc' }, cur(2))).toBeNull()
    expect(facts({ state: 'approved' }, undefined)).toBeNull()
  })
})
