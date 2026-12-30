// BAT-163 (the owner's choice C): the board's one Not moved line and its
// list: each ticket's reason naming the agent, and the move it needs, as an
// agent's own Not moved rows say it (internal/ticket/behindmove.go), by the
// states' names.
import { describe, expect, it } from 'vitest'
import codesFile from '../../../internal/api/testdata/behind_codes.json'
import approvedFile from '../../../internal/workflow/testdata/stays_approved.json'
import type { CheckRow, Config } from '../api/types'
import { basic as seed, card } from './fixtures.test-util'
import { groupMemberWhy, movesToWork, notMovedMove, notMovedRows, notMovedWhy, notMovedWords, staysApproved, toDoOf } from './notMoved'

const basic = {
  workflow: {
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', category: 'ready' },
      { name: 'in-progress', category: 'active' },
      { name: 'in-review', category: 'review' },
      { name: 'done', category: 'done' },
      { name: 'wont-fix', category: 'closed' },
    ],
    transitions: [
      { from: ['backlog'], to: 'ready' },
      { from: ['ready'], to: 'in-progress' },
      { from: ['in-progress'], to: 'wont-fix', guards: { human_only: true } },
      { from: ['in-progress'], to: 'in-review' },
      { from: ['in-review'], to: 'done', guards: { human_only: true } },
    ],
  },
} as unknown as Config

const labelled = { workflow: { ...basic.workflow, states: basic.workflow!.states!.map((s) => (s.name === 'in-progress' ? { ...s, label: 'In progress' } : s)) } } as unknown as Config

describe('the move a Not moved ticket needs (BAT-163)', () => {
  it('goes into work by the workflow, through ready from a backlog', () => {
    expect(movesToWork(basic, 'ready')).toEqual(['in-progress'])
    expect(movesToWork(basic, 'backlog')).toEqual(['ready', 'in-progress'])
    expect(movesToWork(basic, 'in-review')).toEqual([])
  })

  it.each([
    ['working_unmoved', 'ready', 'Move it to in-progress'],
    ['working_unmoved', 'backlog', 'Move it to ready, then in-progress'],
    ['working_unmoved', 'in-review', 'Move it on'],
    ['claimed_unmoved', 'ready', 'Move it to in-progress, or release it'],
    ['items_settled_unmoved', 'in-progress', 'Move it to in-review'],
    // The only move on is one a person alone may take: no state is named.
    ['items_settled_unmoved', 'in-review', 'Move it on, or reopen an item if work is left'],
    ['handoff_unmoved', 'in-progress', 'Pick it up, or ask a person who should'],
    ['items_untouched', 'in-progress', 'Settle its items, or release it'],
    ['stale_pr', 'in-progress', 'Move it on'],
    // No open move to done from there is known here: no state is named.
    ['approved_unmoved', 'in-review', 'Close it'],
  ])('%s in %s: %s', (code, state, want) => {
    expect(notMovedMove(basic, state, code)).toBe(want)
  })

  it('an approved ticket closes by the first move to done that needs no person and no other review (BAT-269)', () => {
    const approved = (...edges: object[]) =>
      ({
        workflow: {
          states: [...basic.workflow!.states!, { name: 'approved', category: 'review' }, { name: 'shipped', category: 'done', label: 'Shipped' }],
          transitions: edges.map((guards, i) => ({ from: ['approved'], to: i === edges.length - 1 ? 'shipped' : 'done', guards })),
        },
      }) as unknown as Config
    expect(notMovedMove(approved({}, {}), 'approved', 'approved_unmoved')).toBe('Move it to done')
    expect(notMovedMove(approved({ review_by_other: 'session' }, {}), 'approved', 'approved_unmoved')).toBe('Move it to Shipped')
    expect(notMovedMove(approved({ human_only: true }, {}), 'approved', 'approved_unmoved')).toBe('Move it to Shipped')
  })

  it("names a state by its label (R31)", () => {
    expect(notMovedMove(labelled, 'ready', 'working_unmoved')).toBe('Move it to In progress')
  })
})

describe('why a ticket is Not moved, naming the agent (R381, R386)', () => {
  it.each([
    ['working_unmoved', 'plan-1', "plan-1 worked on this but hasn't moved it out of ready"],
    ['working_unmoved', undefined, "an agent worked on this but hasn't moved it out of ready"],
    ['handoff_unmoved', 'impl-2', 'impl-2 handed it off a day ago and nobody picked it up'],
    ['handoff_unmoved', undefined, 'handed off a day ago and nobody picked it up'],
    ['claimed_unmoved', 'impl-1', 'impl-1 holds it but has not moved it'],
    ['items_settled_unmoved', 'impl-1', 'impl-1 settled its items but did not move it'],
    ['approved_unmoved', 'impl-1', 'impl-1 has not closed it since it was approved'],
  ])('%s by %s', (code, by, want) => {
    expect(notMovedWhy(code, by, 'ready')).toBe(want)
  })

  it.each(codesFile.codes as string[])('%s never shows its code', (code) => {
    for (const text of [notMovedWhy(code, 'impl-1', 'ready'), notMovedMove(basic, 'ready', code)]) {
      expect(text).not.toContain(code)
      expect(text).not.toContain('_')
    }
  })
})

describe("the line's rows and words", () => {
  it('lists the Not moved tickets in the order given, with their state', () => {
    const cards = {
      'PA-9': card('PA-9', { title: 'Plan the refund flow', behind: 'working_unmoved', behind_by: 'plan-1' }),
      'PA-5': card('PA-5', { title: 'Show refund status' }),
      'PA-13': card('PA-13', { title: 'Check the gift-card balance', behind: 'handoff_unmoved', behind_by: 'impl-2' }),
    }
    const state: Record<string, string> = { 'PA-9': 'ready', 'PA-5': 'backlog', 'PA-13': 'in-progress' }
    expect(notMovedRows(['PA-13', 'PA-5', 'PA-9'], cards, (k) => state[k], basic)).toEqual([
      { key: 'PA-13', title: 'Check the gift-card balance', why: 'impl-2 handed it off a day ago and nobody picked it up', move: 'Pick it up, or ask a person who should' },
      { key: 'PA-9', title: 'Plan the refund flow', why: "plan-1 worked on this but hasn't moved it out of ready", move: 'Move it to in-progress' },
    ])
  })

  it.each([
    [7, false, "7 tickets haven't moved"],
    [7, true, "7 haven't moved"],
    [1, false, "1 ticket hasn't moved"],
    [1, true, "1 hasn't moved"],
  ])('%i on a phone %s: %s', (n, phone, want) => {
    expect(notMovedWords(n, phone)).toBe(want)
  })
})

describe('an approved ticket with something still to do (BAT-187)', () => {
  const flow = (over: { states?: object[]; transitions?: object[] }) => ({ ...seed, workflow: { ...seed.workflow, ...over } }) as unknown as Config

  it('is one in a review state an approval leads into, as the server judges it', () => {
    const stays = (cfg: Config) => cfg.workflow!.states!.map((s) => s.name).filter((n) => staysApproved(cfg, n))
    expect(stays(seed)).toEqual(['approved'])
    const edges = (...e: object[]) => flow({ transitions: e })
    // Another's review out of a state that waits for nobody approves too; so does a move only a person makes out of a review state.
    expect(stays(edges({ from: ['in-review'], to: 'approved', guards: { review_by_other: 'session' } }))).toEqual(['approved'])
    expect(stays(edges({ from: ['in-review'], to: 'approved', guards: { human_only: true } }))).toEqual(['approved'])
    // Approve opened to agents approves still; an open move that is not the state's forward one does not.
    expect(stays(edges({ from: ['awaiting-approval'], to: 'approved' }))).toEqual(['approved'])
    expect(stays(edges({ from: ['awaiting-approval'], to: 'approved' }, { from: ['awaiting-approval'], to: 'done', label: 'approve' }))).toEqual([])
    // Not a person's move into review of work nobody has reviewed, nor a move back.
    expect(stays(edges({ from: ['in-progress'], to: 'approved', guards: { human_only: true } }))).toEqual([])
    expect(stays(edges({ from: ['awaiting-approval'], to: 'in-review', guards: { human_only: true } }))).toEqual([])
  })

  it("counts its open items, and no other ticket's nor a project's", () => {
    expect(toDoOf(seed, { type: 'task', state: 'approved' }, 2)).toBe(2)
    expect(toDoOf(seed, { type: 'task', state: 'approved' }, undefined)).toBe(0)
    expect(toDoOf(seed, { type: 'task', state: 'in-review' }, 2)).toBe(0)
    expect(toDoOf(seed, { type: 'arc', state: 'approved' }, 2)).toBe(0)
  })

  it('says what is left before the close, in the reason, the move and the group', () => {
    expect(notMovedWhy('approved_unmoved', 'impl-1', 'Approved', 1)).toBe('impl-1 still has 1 to do on it since it was approved')
    expect(notMovedMove(seed, 'approved', 'approved_unmoved', 1)).toBe('Do what is left on it, then move it to done')
    const row: CheckRow = { id: 'e3.14', at: 0, source: 'behind', what: '', read: '', code: 'approved_unmoved' }
    expect(groupMemberWhy({ ...row, to_do: 2 })).toBe('approved, still 2 to do')
    expect(groupMemberWhy(row)).toBe('approved, not closed for a day')
    const cards = { 'PA-8': card('PA-8', { title: 'Gift card codes', behind: 'approved_unmoved', behind_by: 'impl-1', to_do: 1 }) }
    expect(notMovedRows(['PA-8'], cards, () => 'approved', seed)).toMatchObject([{ why: 'impl-1 still has 1 to do on it since it was approved', move: 'Do what is left on it, then move it to done' }])
  })

  it('whose items are all settled needs its close, not a review it has had', () => {
    expect(notMovedMove(seed, 'approved', 'items_settled_unmoved')).toBe('Move it to done')
  })
})

// The server judges the same cases (internal/workflow TestStaysApproved).
describe('staysApproved, as the server says it', () => {
  it.each(approvedFile.map((c) => [c.name, c] as const))('%s', (_, c) => {
    const cfg = { workflow: { states: c.states, transitions: c.transitions } } as unknown as Config
    expect(c.states.map((x) => x.name).filter((x) => staysApproved(cfg, x))).toEqual(c.stays)
  })
})
