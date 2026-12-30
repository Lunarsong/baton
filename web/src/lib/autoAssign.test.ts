// Automatic assignment's words and request fields (BAT-225): each line is
// worded from the server's reason and detail, and Automatic is sent only
// where the server files it.
import { describe, expect, it } from 'vitest'
import type { Config, MemberView } from '../api/types'
import { AUTOMATIC, type AssignedView } from '../ui/picker/types'
import rule from '../../../internal/assign/rule.go?raw'
import reach from '../../../internal/ticket/reach.go?raw'
import { autoStateHint, AWAY_DAYS, createAssign, createdWords, newTicketGroups, newTicketLine, noFitWhy, OPEN_CAP, questionLine, questionTo, readyState, stateName, ticketLine } from './autoAssign'

const cfg = { workflow: { initial: 'backlog', states: [{ name: 'backlog', category: 'backlog' }, { name: 'ready', category: 'ready' }, { name: 'done', category: 'done' }] } } as unknown as Config
const sure: AssignedView = { to: 'impl-2', sure: true, reason: 'similar', n: 3, tickets: ['PA-7', 'PA-9', 'PA-10'] }
const none = (reason: AssignedView['reason'], more: Partial<AssignedView> = {}): AssignedView => ({ sure: false, reason, n: 0, ...more })

describe('createAssign', () => {
  it('sends assign auto and no assignees when Automatic files in the ready state', () => {
    expect(readyState(cfg)).toBe('ready')
    // Its words name it by label, else by its key with a capital.
    expect(stateName(cfg, 'ready')).toBe('Ready')
    expect(stateName(cfg, 'in-progress')).toBe('In progress')
    expect(stateName({ workflow: { initial: 'todo', states: [{ name: 'todo', label: 'To do', category: 'backlog' }] } } as unknown as Config, 'todo')).toBe('To do')
    expect(createAssign([AUTOMATIC], cfg, 'ready')).toEqual({ assign: 'auto', assignees: [] })
  })
  it('sends no assign auto for another state, where the server would still file it in ready', () => {
    expect(createAssign([AUTOMATIC], cfg, 'backlog')).toEqual({ assignees: [] })
  })
  it('sends named assignees as chosen', () => {
    expect(createAssign(['impl-1', 'sam'], cfg, 'backlog')).toEqual({ assignees: ['impl-1', 'sam'] })
  })
})

describe('the ticket line, from auto_assigned', () => {
  const o = { type: 'bug', inReady: true, ready: 'ready' }
  it('names the pick and the similar tickets it worked on', () => {
    expect(ticketLine(sure, o)).toEqual({ sure: true, to: 'impl-2', why: 'worked on 3 similar tickets', tickets: ['PA-7', 'PA-9', 'PA-10'] })
  })
  it('says what happens instead, by where the ticket is', () => {
    expect(ticketLine(none('no_history'), o)).toEqual({ sure: false, words: 'Not assigned: no agent has worked on a ticket like this yet. Any agent whose role may start it can take it now it is in ready.' })
    expect(ticketLine(none('no_history'), { ...o, inReady: false })).toMatchObject({ words: expect.stringContaining('can take it once it is in ready.') })
  })
  it('words each reason and detail from the server', () => {
    expect(noFitWhy(none('not_sure', { best: 'impl-1', n: 1 }), 'bug')).toBe('the board is not sure (best match impl-1, 1 similar ticket)')
    expect(noFitWhy(none('no_agent', { detail: 'role' }), 'bug')).toBe('the agents who worked on similar tickets may not start a bug')
    expect(noFitWhy(none('no_agent', { detail: 'disabled', best: 'impl-2' }), 'bug')).toBe('impl-2, who worked on similar tickets, is disabled')
    expect(noFitWhy(none('no_agent', { detail: 'away', best: 'impl-2' }), 'bug')).toBe('impl-2, who worked on similar tickets, has not started a session in 7 days')
    expect(noFitWhy(none('busy', { detail: 'open', best: 'impl-2' }), 'bug')).toBe('impl-2 has 5 or more open tickets')
    expect(noFitWhy(none('busy', { detail: 'claims', best: 'impl-2' }), 'bug')).toBe('impl-2 is at its claim limit')
  })
  it('adds no instead line when an admin keeps assignees for people', () => {
    expect(ticketLine(none('human_only'), o)).toEqual({ sure: false, words: "Not assigned: an admin has made assignees a person's choice." })
  })
})

describe("New ticket's line under Automatic", () => {
  const o = { type: 'task', state: 'ready', ready: 'ready', filesIn: true }
  it('waits for an answer, then names the pick', () => {
    expect(newTicketLine(undefined, o).state).toBe('pending')
    expect(newTicketLine(sure, o)).toMatchObject({ line: 'Automatic: impl-2 · worked on 3 similar tickets: PA-7, PA-9, PA-10.', state: 'sure' })
  })
  it('says before Create that a new server has no one to pick', () => {
    expect(newTicketLine(none('no_history'), o)).toEqual({ line: 'Automatic: nobody yet. No agent has worked on a ticket like this yet. Any agent whose role may start it can take it once it is in ready.', state: 'none' })
    expect(newTicketLine(none('not_sure', { best: 'impl-1', n: 1 }), o).state).toBe('unsure')
  })
  it('says the board picks nobody in a state Automatic does not file in', () => {
    expect(newTicketLine(sure, { ...o, state: 'backlog', filesIn: false })).toEqual({ line: 'Automatic files a ticket in ready. In backlog, the board picks nobody: choose ready, or name its assignees.', state: 'none' })
  })
})

describe("New ticket's State hint under Automatic, from files_in", () => {
  const named = { workflow: { initial: 'backlog', states: [{ name: 'backlog', label: 'Backlog', category: 'backlog' }, { name: 'ready', label: 'Ready', category: 'ready' }] } } as unknown as Config
  it('promises Ready only once the server says the create files it there', () => {
    expect(autoStateHint(named, undefined, 'ready')).toBe('Automatic files it in Ready if it may move there, where agents see it.')
    expect(autoStateHint(named, { state: 'ready' }, 'ready')).toBe('Automatic files it in Ready, where agents see it.')
  })
  it('says where a guard keeps it, and why, in the server’s words', () => {
    expect(autoStateHint(named, { state: 'backlog', not_ready: 'ready', why: 'role_not_held: the move needs the role gatekeeper' }, 'ready')).toBe(
      'Automatic files it in Backlog: the move needs the role gatekeeper. Agents see it once it is in Ready.',
    )
    expect(autoStateHint(named, { state: 'backlog', not_ready: 'ready', why: "required_fields_missing: Ready's required fields are not all filled" }, 'ready')).toBe(
      "Automatic files it in Backlog: Ready's required fields are not all filled. Agents see it once it is in Ready.",
    )
  })
})

describe("a question's To under Automatic", () => {
  it('names who works on the ticket, and why', () => {
    const on: AssignedView = { to: 'impl-2', sure: true, reason: 'on_ticket', n: 0 }
    expect(questionLine(on, { block: false, ticket: { holder: 'impl-2', assignees: [] } }).line).toBe("Goes to impl-2: impl-2 holds this ticket's claim.")
    expect(questionLine(on, { block: false, ticket: { summaryBy: 'impl-2', assignees: [] } }).line).toBe("Goes to impl-2: impl-2 last wrote this ticket's summary.")
    expect(questionLine(on, { block: false, ticket: { assignees: ['impl-2'] } }).line).toBe("Goes to impl-2: impl-2 is this ticket's only assignee.")
  })
  it('names the board pick and its tickets', () => {
    expect(questionLine(sure, { block: false }).line).toBe('Goes to impl-2: it worked on 3 similar tickets: PA-7, PA-9, PA-10.')
  })
  it('with no fit, says who answers, by whether the asker waits', () => {
    expect(questionLine(none('no_history'), { block: true }).line).toBe('No agent fits: any person here may answer, and the ticket waits for one.')
    expect(questionLine(none('no_history'), { block: false }).line).toBe('No agent fits yet: a person on this ticket answers.')
  })
  it('sends assign auto with no addressee, and block when the asker waits', () => {
    expect(questionTo(AUTOMATIC, false)).toEqual({ assign: 'auto' })
    expect(questionTo(AUTOMATIC, true)).toEqual({ assign: 'auto', block: true })
    expect(questionTo('role:reviewer', true)).toEqual({ addressee: 'role:reviewer' })
  })
})

describe('the toast after Create, from the reply', () => {
  const o = { ready: 'ready', type: 'task' }
  it('says whom the server assigned, never the preview', () => {
    expect(createdWords('PA-12', sure, o)).toBe('PA-12 created in ready and assigned automatically to impl-2.')
    expect(createdWords('PA-12', none('no_history'), o)).toBe('PA-12 created in ready. Not assigned: no agent has worked on a ticket like this yet.')
  })
  it("passes on the server's words when it filed elsewhere", () => {
    expect(createdWords('PA-12', sure, { ...o, notReady: 'Filed in backlog: ready’s required fields are not met.' })).toBe('PA-12 created. Filed in backlog: ready’s required fields are not met.')
  })
})

describe("New ticket's groups", () => {
  const m = (handle: string, kind: 'human' | 'agent', roles: string[], access: MemberView['access'] = kind === 'agent' ? 'agent' : 'member'): MemberView => ({ handle, kind, roles, access, display_name: handle, version: 1 })
  it('offers Agents and People, no Roles, and no viewer', () => {
    const g = newTicketGroups([m('lead', 'human', ['owner'], 'admin'), m('watch', 'human', [], 'viewer'), m('impl-2', 'agent', ['implementer'])])
    expect(g.map((x) => x.kind)).toEqual(['agents', 'people'])
    expect(g.flatMap((x) => x.options.map((o) => o.value))).toEqual(['impl-2', 'lead'])
  })
})

describe('the server’s eligibility numbers in the words', () => {
  it('says the away and busy limits the board uses: RecentSessionMs in internal/ticket/reach.go and openCap in internal/assign/rule.go', () => {
    const ms = /RecentSessionMs\s*=\s*([\d *]+)/.exec(reach)?.[1]
    const cap = /openCap\s*=\s*(\d+)/.exec(rule)?.[1]
    expect(ms && cap).toBeTruthy()
    const days = ms!.split('*').reduce((a, n) => a * Number(n), 1) / 86_400_000
    expect(AWAY_DAYS).toBe(days)
    expect(OPEN_CAP).toBe(Number(cap))
    const v = { reason: 'no_agent', detail: 'away', best: 'impl-1', n: 2, sure: false } as AssignedView
    expect(noFitWhy(v, 'task')).toBe(`impl-1, who worked on similar tickets, has not started a session in ${days} days`)
    expect(noFitWhy({ ...v, reason: 'busy', detail: 'open' }, 'task')).toBe(`impl-1 has ${cap} or more open tickets`)
  })
})
