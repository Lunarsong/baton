import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { problemAt, problemsByState, problemWords } from './workflowProblems'

describe('problemAt: a field set (R208)', () => {
  it('opens Required fields for a problem in a state’s required_one_of', () => {
    const c = { workflow: { initial: 'backlog', states: [{ name: 'done', category: 'done' }] } } as Config
    expect(problemAt({ field: 'workflow.states.done.required_one_of[0]' }, c)).toEqual({ state: 'done', part: 'required_one_of', tab: 'fields' })
    expect(problemAt({ field: 'workflow.states[0].required_one_of[1][0]' }, c)).toEqual({ state: 'done', part: 'required_one_of', tab: 'fields' })
  })
})

const cfg = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', category: 'ready', awaits_human: true, label: 'Ready' },
      { name: 'doing', category: 'done', label: 'Doing' },
    ],
    transitions: [
      { from: ['backlog'], to: 'ready' },
      { from: ['ready', 'doing'], to: 'backlog' },
    ],
  },
} as unknown as Config

const label = (k: string) => cfg.workflow.states?.find((s) => s.name === k)?.label ?? k

describe('problemAt', () => {
  it('finds the state a problem names in each of the server’s forms', () => {
    expect(problemAt({ field: 'workflow.states[1].awaits_human' }, cfg)).toEqual({ state: 'ready', part: 'awaits_human', tab: 'states' })
    expect(problemAt({ field: 'workflow.states.doing.category' }, cfg)).toEqual({ state: 'doing', part: 'category', tab: 'states' })
    expect(problemAt({ field: 'workflow.states.doing' }, cfg)).toEqual({ state: 'doing', part: '', tab: 'states' })
    expect(problemAt({ field: 'workflow.states[0].required_fields[1]' }, cfg)).toEqual({ state: 'backlog', part: 'required_fields', tab: 'fields' })
    expect(problemAt({ field: 'workflow.transitions[1].from[1]' }, cfg)).toEqual({ state: 'doing', part: '', tab: 'moves' })
    expect(problemAt({ field: 'workflow.transitions[0].to' }, cfg)).toEqual({ state: 'backlog', part: '', tab: 'moves' })
    expect(problemAt({ field: 'state_map.review' }, cfg)).toEqual({ state: 'review', part: 'state_map', tab: 'states' })
    expect(problemAt({ field: 'workflow.initial' }, cfg)).toEqual({ state: 'backlog', part: 'initial', tab: 'states' })
    expect(problemAt({ field: 'state_map' }, cfg).state).toBe('')
    expect(problemAt({}, cfg).state).toBe('')
  })

  it('groups problems by their state, and those naming none under the empty key', () => {
    const by = problemsByState(
      [
        { code: 'approval_no_exit', field: 'workflow.states[1].awaits_human' },
        { code: 'remap_too_large', field: 'state_map' },
        { code: 'category_in_use', field: 'workflow.states.doing.category' },
      ],
      cfg,
    )
    expect([...by.keys()]).toEqual(['ready', '', 'doing'])
  })
})

describe('problemWords', () => {
  it('says what is wrong and how to fix it in the state’s own name', () => {
    const v = { code: 'approval_no_exit', field: 'workflow.states[1].awaits_human', detail: 'the state "ready" awaits a human…' }
    const w = problemWords(v, problemAt(v, cfg), label, 3)
    expect(w.what).toBe('Ready waits for a person, but no human-only move leads from Ready to an open state, so its 3 tickets could never be approved.')
    expect(w.fix).toBe('Make a move from Ready to an open state human only, or turn Awaits a human off.')
    expect(w.moves).toBe(true)
    const c = { code: 'category_in_use', field: 'workflow.states.doing.category' }
    expect(problemWords(c, problemAt(c, cfg), label, 3).what).toBe('Doing holds 3 tickets, and its new category would close or reopen them with no move.')
  })

  it('falls back to the server’s words for a problem it does not word', () => {
    const v = { code: 'config_invalid', field: 'workflow.states.doing.label', detail: 'the label is over 40 characters' }
    expect(problemWords(v, problemAt(v, cfg), label, 0)).toEqual({ what: 'the label is over 40 characters', fix: '', moves: false })
  })
})
