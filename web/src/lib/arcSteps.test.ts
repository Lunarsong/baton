import { describe, expect, it } from 'vitest'
import type { components } from '../api/schema'
import { arcMoves, firstApproval } from './arcSteps'

type Workflow = components['schemas']['Workflow']

// The default arc workflow's shape (internal/workflow/arcs.go's seed), cut to what the tab reads.
const wf: Workflow = {
  initial: 'idea',
  states: [
    { name: 'idea', category: 'backlog', label: 'Idea' },
    { name: 'to-shape', category: 'ready', label: 'To shape' },
    { name: 'shaping', category: 'active', label: 'Shaping' },
    { name: 'plan-review', category: 'review', label: 'Plan review', approvers: 'arcs' },
    { name: 'building', category: 'active', label: 'Building' },
    { name: 'dropped', category: 'closed', label: 'Dropped' },
  ],
  transitions: [
    { from: ['idea'], to: 'to-shape', label: 'shape this', guards: { human_only: true } },
    { from: ['to-shape'], to: 'shaping', guards: { requires_claim: true } },
    { from: ['shaping'], to: 'plan-review', label: 'submit plan' },
    { from: ['plan-review'], to: 'building', label: 'approve plan' },
    { from: ['plan-review'], to: 'shaping', label: 'send back', guards: { human_only: true, requires_reason: true } },
    { from: ['idea', 'shaping'], to: 'dropped', label: 'drop', guards: { human_only: true, requires_reason: true } },
  ],
} as Workflow

describe('arcMoves', () => {
  const moves = arcMoves(wf)
  const at = (from: string, to: string) => moves.find((m) => m.from === from && m.to === to)

  it('lists each move a shared rule allows once per step it leaves, rows by the steps’ order', () => {
    expect(moves.map((m) => `${m.from}->${m.to}`)).toEqual(['idea->to-shape', 'idea->dropped', 'to-shape->shaping', 'shaping->plan-review', 'shaping->dropped', 'plan-review->shaping', 'plan-review->building'])
  })

  it('says who may make each move as the arcs permission and the guards decide', () => {
    expect(at('plan-review', 'building')).toEqual({ from: 'plan-review', to: 'building', label: 'Approve plan', humanOnly: false, who: 'A person at edit level, or an agent at edit and approve: the projects permission decides' })
    expect(at('plan-review', 'shaping')?.who).toBe('A person at edit level, with a reason; never an agent')
    expect(at('idea', 'to-shape')?.who).toBe('A person at edit level; never an agent')
    expect(at('to-shape', 'shaping')).toMatchObject({ label: '', who: 'Anyone who may move tickets, once they claim the project' })
    expect(at('shaping', 'plan-review')?.who).toBe('Anyone who may move tickets')
  })

  it('opens on the plan’s approval, not the human-only send back out of the same step', () => {
    expect(firstApproval(wf, moves)).toMatchObject({ from: 'plan-review', to: 'building' })
    expect(firstApproval({ ...wf, states: wf.states!.map((s) => ({ ...s, approvers: undefined })) }, moves)).toMatchObject({ from: 'idea', to: 'to-shape' })
  })
})
