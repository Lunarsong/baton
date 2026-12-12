import { describe, expect, test } from 'vitest'
import type { Config, Target } from '../api/types'
import { approvalHeading, approvalLabel, approvalMoves, approvalOwedWords, approvalWhere, reviewOutcome, viewerMoves, whoApproves } from './approvalCall'
import { basic } from './fixtures.test-util'
import { plan } from './approveSelected'
import { configTargets } from './workflow'

const lead = { human: true, access: 'admin', roles: ['owner'] }
const agent = { human: false, access: 'agent', roles: ['implementer'] }
const viewer = { human: true, access: 'viewer', roles: [] }

// ticket.get's next_transitions for a ticket in awaiting-approval, as the server lists them.
const next: Target[] = [
  { to: 'approved', label: 'approve', human_only: true, needs: [] },
  { to: 'in-review', label: 'reject', human_only: true, needs: [] },
  { to: 'wont-fix', human_only: true, needs: ['fields.wont_fix_reason'] },
]

describe('approvalMoves (ui_approval_awaits_human, ui_approval_viewer; the owner\'s report F4)', () => {
  test('a ticket awaiting approval asks a human who may write: Approve first, Reject beside it, never the close', () => {
    const m = approvalMoves(basic, 'awaiting-approval', next, lead)
    expect(m?.primary?.to).toBe('approved')
    expect(m?.approve.to).toBe('approved')
    expect(m?.others.map((t) => t.to)).toEqual(['in-review'])
    expect(approvalLabel(m!.primary!)).toBe('Approve')
    expect(approvalHeading(m!.primary!)).toBe('Waiting for your approval')
    expect(approvalWhere(m!)).toBe('Approve moves it to approved; Reject, to in-review.')
  })

  test('a state that does not await a human asks nothing, though its close to wont-fix is human-only', () => {
    for (const state of ['backlog', 'ready', 'in-progress', 'in-review', 'approved']) {
      expect(approvalMoves(basic, state, configTargets(basic, state), lead), state).toBeUndefined()
    }
    expect(approvalMoves(basic, 'done', configTargets(basic, 'done'), lead), 'done: reopen is human-only, not an approval').toBeUndefined()
  })

  test('an agent and a viewer are never asked', () => {
    expect(approvalMoves(basic, 'awaiting-approval', next, agent)).toBeUndefined()
    expect(approvalMoves(basic, 'awaiting-approval', next, viewer)).toBeUndefined()
  })

  test('a move that names roles asks only a human holding one', () => {
    const roled: Target[] = next.map((t) => (t.label ? { ...t, roles: ['reviewer'] } : t))
    expect(approvalMoves(basic, 'awaiting-approval', roled, lead)).toBeUndefined()
    expect(approvalMoves(basic, 'awaiting-approval', roled, { ...lead, roles: ['reviewer'] })?.primary?.to).toBe('approved')
  })

  test('with no move named, the human-only moves that do not close the ticket; a move named otherwise heads the call by its name', () => {
    const unnamed: Target[] = [
      { to: 'approved', human_only: true, needs: [] },
      { to: 'wont-fix', human_only: true, needs: [] },
    ]
    const m = approvalMoves(basic, 'awaiting-approval', unnamed, lead)
    expect(m?.primary?.to).toBe('approved')
    expect(m?.others).toEqual([])
    expect(approvalLabel(m!.primary!)).toBe('Move to approved')
    expect(approvalHeading({ to: 'shipped', label: 'sign off' })).toBe('Waiting for you to sign off')
  })
})

describe('approvalMoves for one who may make only the other edges (ui_approve_first_edge; review round 1, S1)', () => {
  // Approve names the role owner, Reject the role approver: pat, an approver, owes the wait (ruling 29's union).
  const split: Target[] = [
    { to: 'approved', label: 'approve', human_only: true, roles: ['owner'], needs: [] },
    { to: 'in-review', label: 'reject', human_only: true, roles: ['approver'], needs: [] },
    { to: 'wont-fix', human_only: true, needs: [] },
  ]
  const pat = { human: true, access: 'member', roles: ['approver'] }

  test('Approve stays the first approving edge, whoever may make it; one who may only reject gets Reject alone, and no Approve', () => {
    const m = approvalMoves(basic, 'awaiting-approval', split, pat)
    expect(m?.approve.to).toBe('approved')
    expect(m?.primary).toBeUndefined()
    expect(m?.others.map((t) => t.to)).toEqual(['in-review'])
    expect(viewerMoves(m!).map((t) => t.to)).toEqual(['in-review'])
    expect(whoApproves(m!.approve)).toBe('role owner')
    expect(approvalWhere(m!)).toBe('Reject moves it to in-review.')
  })

  test('the edges come in the config’s order whatever order the targets are given in', () => {
    const m = approvalMoves(basic, 'awaiting-approval', [split[1], split[2], split[0]], { ...pat, roles: ['owner', 'approver'] })
    expect(m?.primary?.to).toBe('approved')
    expect(m?.others.map((t) => t.to)).toEqual(['in-review'])
  })

  test('the Waits block names who owes the wait: you, for one who may act on it; else every role of the union, not only the first', () => {
    expect(approvalOwedWords(basic, 'awaiting-approval', split, true)).toBe('you')
    expect(approvalOwedWords(basic, 'awaiting-approval', split, false)).toBe('role owner or approver')
    expect(approvalOwedWords(basic, 'awaiting-approval', next, false)).toBe('any person')
    expect(approvalOwedWords(basic, 'in-review', [], false)).toBeUndefined()
  })

  test('what a move did is read from the edge taken, not the button pressed', () => {
    const m = approvalMoves(basic, 'awaiting-approval', split, pat)
    expect(reviewOutcome(m, 'in-review')).toBe('rejected')
    expect(reviewOutcome(m, 'approved')).toBe('approved')
    expect(reviewOutcome(m, 'wont-fix')).toBe('moved')
  })
})

describe('approvalMoves from the config (ui_approval_awaits_human, ui_approval_viewer)', () => {
  const mine = (cfg: Config, state: string, v: typeof lead) => !!approvalMoves(cfg, state, configTargets(cfg, state), v)
  test("the board's drop and pick: only in a state that awaits a human, and only for one who may move it", () => {
    expect(mine(basic, 'awaiting-approval', lead)).toBe(true)
    expect(mine(basic, 'in-review', lead)).toBe(false)
    expect(mine(basic, 'backlog', lead)).toBe(false)
    expect(mine(basic, 'awaiting-approval', agent)).toBe(false)
    expect(mine(basic, 'awaiting-approval', viewer)).toBe(false)
  })

  test('a config whose approval edges name a role asks only its holders', () => {
    const cfg: Config = {
      ...basic,
      workflow: {
        ...basic.workflow!,
        transitions: (basic.workflow!.transitions ?? []).map((t) => (t.label === 'approve' || t.label === 'reject' ? { ...t, guards: { ...t.guards, allowed_roles: ['reviewer'] } } : t)),
      },
    }
    expect(mine(cfg, 'awaiting-approval', lead)).toBe(false)
    expect(mine(cfg, 'awaiting-approval', { ...lead, roles: ['reviewer'] })).toBe(true)
  })
})

describe('approvalMoves when Approve is open to agents (ui_approve_forward; the owner\'s report of a blue Review and reject)', () => {
  // The workspace opened Approve to agents: awaiting-approval → approved is no longer human-only; Reject still is.
  const opened = structuredClone(basic)
  for (const e of opened.workflow.transitions ?? []) if (e.label === 'approve') e.guards = { ...(e.guards ?? {}), human_only: false }
  const targets = configTargets(opened, 'awaiting-approval')

  test('Approve is still the primary, and Reject a move back beside it, never the primary', () => {
    expect(targets.find((t) => t.to === 'approved')?.human_only).toBeFalsy()
    const m = approvalMoves(opened, 'awaiting-approval', targets, lead)
    expect(m?.approve.to).toBe('approved')
    expect(m?.primary?.to).toBe('approved')
    expect(m?.others.map((t) => t.to)).toEqual(['in-review'])
    expect(approvalHeading(m!.primary!)).toBe('Waiting for your approval')
    expect(reviewOutcome(m, 'approved')).toBe('approved')
    expect(reviewOutcome(m, 'in-review')).toBe('rejected')
  })

  test('one who may not make Approve gets Reject alone, never promoted to the primary', () => {
    const roled = targets.map((t) => (t.to === 'approved' ? { ...t, roles: ['owner'] } : t))
    const m = approvalMoves(opened, 'awaiting-approval', roled, { ...lead, roles: ['approver'] })
    expect(m?.approve.to).toBe('approved')
    expect(m?.primary).toBeUndefined()
    expect(m?.others.map((t) => t.to)).toEqual(['in-review'])
  })

  test('Approve selected sends the approving move, not the move back', () => {
    const toOf = (st: string) => approvalMoves(opened, st, configTargets(opened, st), lead)?.primary?.to
    expect(plan([{ ticket: 'PA-1', state: 'awaiting-approval' }], new Map([['PA-1', { state: 'awaiting-approval', version: 3 }]]), toOf).planned).toEqual([{ key: 'PA-1', version: 3, to: 'approved' }])
  })

  test('who owes the wait reads Approve too, as the server does (ruling 29)', () => {
    const roled = targets.map((t) => (t.to === 'approved' ? { ...t, roles: ['lead'] } : t.to === 'in-review' ? { ...t, roles: ['approver'] } : t))
    expect(approvalOwedWords(opened, 'awaiting-approval', roled, false)).toBe('role approver or lead')
  })
})
