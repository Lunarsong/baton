import { describe, expect, it } from 'vitest'
import type { Config, ItemRow } from '../api/types'
import { afterChoice, afterLine, checkPlan, emptyPlan, handoffBody, isMine, moveFields, partitionItems, readyLine, settleIndex, type HandoffPlan } from './handoff'

const item = (id: string, owner: string | undefined, state: ItemRow['state'] = 'open'): ItemRow => ({ id, owner, state, text: id, position: 0, version: 1 }) as ItemRow

describe('the writer’s own items (ticket.Mine)', () => {
  it('counts the writer’s handle and the roles the writer holds, and nothing else', () => {
    expect(isMine('lead', 'lead', [])).toBe(true)
    expect(isMine('role:implementer', 'lead', ['implementer'])).toBe(true)
    expect(isMine('role:reviewer', 'lead', ['implementer'])).toBe(false)
    expect(isMine('impl-2', 'lead', ['implementer'])).toBe(false)
    expect(isMine(undefined, 'lead', ['implementer'])).toBe(false)
  })
  it('splits the open items into the writer’s and everyone else’s, leaving settled ones out', () => {
    const { mine, others } = partitionItems([item('a', 'lead'), item('b', 'impl-2'), item('c', 'role:implementer'), item('d', 'lead', 'done'), item('e', undefined)], 'lead', ['implementer'])
    expect(mine.map((i) => i.id)).toEqual(['a', 'c'])
    expect(others.map((i) => i.id)).toEqual(['b', 'e'])
  })
})

describe('handoff.write’s body (one command)', () => {
  const mine = [{ id: 'i1' }, { id: 'i2' }, { id: 'i3' }]
  const plan: HandoffPlan = {
    ...emptyPlan(),
    settle: { i1: { to: 'done', reason: '', ticket: '' }, i2: { to: 'moved', reason: ' Support’s answer belongs there ', ticket: 'pa-31' } },
    summaryOn: true,
    status: 'The email sends.',
    nextStep: '',
    moveOn: true,
    to: 'in-review',
  }
  it('settles the chosen items in order, then edits the summary and moves, each with its own version', () => {
    expect(handoffBody({ stopped_at: ' Stopped. ', next: ['Review'] }, mine, plan, { ticket: 7, summary: 4 })).toEqual({
      stopped_at: 'Stopped.',
      next: ['Review'],
      settle: [
        { id: 'i1', to: 'done' },
        { id: 'i2', to: 'moved', reason: 'Support’s answer belongs there', ticket: 'PA-31' },
      ],
      summary: { expected_version: 4, status: 'The email sends.' },
      transition: { to: 'in-review', expected_version: 7 },
    })
  })
  it('sends the hand-off alone when nothing else is chosen', () => {
    expect(handoffBody({ stopped_at: 'Stopped.', next: [] }, mine, emptyPlan(), { ticket: 7, summary: 4 })).toEqual({ stopped_at: 'Stopped.' })
  })
  it('names the row a refusal points at', () => {
    expect(settleIndex('settle[1].ticket')).toBe(1)
    expect(settleIndex('summary.status')).toBeUndefined()
  })
  it('asks for a reason to drop or move, a ticket to move to, and a target to move', () => {
    const bad: HandoffPlan = { ...emptyPlan(), settle: { i1: { to: 'dropped', reason: '', ticket: '' }, i2: { to: 'moved', reason: 'x', ticket: '' } }, moveOn: true, summaryOn: true }
    expect(checkPlan(mine, bad, false)).toEqual({
      i1: 'Say why it is dropped.',
      i2: 'Name the ticket it moves to, such as PA-9.',
      summary: 'Write the status or the next step, or untick Also edit the summary.',
      move: 'Choose where it moves, or untick Also move to….',
    })
    expect(checkPlan(mine, { ...emptyPlan('reopened'), moveOn: true }, true)).toEqual({ move: 'This move needs a reason.' })
  })
  it('moves an item only to another ticket of this workspace', () => {
    const to = (ticket: string): HandoffPlan => ({ ...emptyPlan(), settle: { i1: { to: 'moved', reason: 'Belongs there.', ticket } } })
    expect(checkPlan(mine, to('PB-4'), false, [], 'PA-16')).toEqual({ i1: 'PB-4 is not a ticket of this workspace. Choose one of PA.' })
    expect(checkPlan(mine, to('PA-16'), false, [], 'PA-16')).toEqual({ i1: 'An item moves to another ticket. Choose one other than PA-16.' })
    expect(checkPlan(mine, to('PA-31'), false, [], 'PA-16')).toEqual({})
  })
})

describe('the move’s fields (Also move to…)', () => {
  const cfg = { fields: { head_revision: { type: 'revision' }, verification: { type: 'table', columns: ['check', 'result', 'evidence'] } } } as unknown as Config
  const targets = [
    { to: 'in-review', needs: ['fields.head_revision', 'fields.verification', 'reason'] },
    { to: 'in-progress', needs: [] },
  ]
  it('asks for the fields the chosen move still needs, typed from the config', () => {
    expect(moveFields(cfg, targets, 'in-review').map((sp) => [sp.path, sp.kind])).toEqual([
      ['fields.head_revision', 'revision'],
      ['fields.verification', 'table'],
    ])
    expect(moveFields(cfg, targets, 'in-progress')).toEqual([])
    expect(moveFields(cfg, targets, '')).toEqual([])
  })
  it('checks each before sending, and sends them with the move', () => {
    const specs = moveFields(cfg, targets, 'in-review')
    const plan: HandoffPlan = { ...emptyPlan('in-review'), fields: { 'fields.head_revision': 'not-hex' } }
    expect(checkPlan([], plan, false, specs)).toEqual({ 'fields.head_revision': '7 to 40 hexadecimal characters.', 'fields.verification': 'Fill in at least one row.' })
    const rows = [{ check: 'unit tests', result: 'pass', evidence: 'ok' }]
    const ok: HandoffPlan = { ...plan, fields: { 'fields.head_revision': ' a1b2c3d4 ', 'fields.verification': [...rows, { check: '', result: '', evidence: '' }] } }
    expect(checkPlan([], ok, false, specs)).toEqual({})
    expect(handoffBody({ stopped_at: 'Stopped.', next: [] }, [], ok, { ticket: 3, summary: 1 }, specs).transition).toEqual({ to: 'in-review', expected_version: 3, fields: { head_revision: 'a1b2c3d4', verification: rows } })
    // Unticked, the move and its fields are neither checked nor sent.
    expect(checkPlan([], { ...plan, moveOn: false }, false, specs)).toEqual({})
    expect(handoffBody({ stopped_at: 'Stopped.', next: [] }, [], { ...ok, moveOn: false }, { ticket: 3, summary: 1 }, specs).transition).toBeUndefined()
  })
  it('asks for the summary fields the move needs, as it asks for its fields, and sends them in the summary edit (R189)', () => {
    const t = [{ to: 'done', needs: ['summary.goal', 'summary.status', 'fields.head_revision'] }]
    expect(moveFields(cfg, t, 'done').map((sp) => [sp.path, sp.kind])).toEqual([
      ['summary.goal', 'summary'],
      ['summary.status', 'summary'],
      ['fields.head_revision', 'revision'],
    ])
    // Also edit the summary ticked: its own status stands for the move's.
    expect(moveFields(cfg, t, 'done', true).map((sp) => sp.path)).toEqual(['summary.goal', 'fields.head_revision'])
    const specs = moveFields(cfg, t, 'done')
    const plan: HandoffPlan = { ...emptyPlan('done'), fields: { 'summary.goal': '', 'summary.status': 'Merged.', 'fields.head_revision': 'a1b2c3d4' } }
    expect(checkPlan([], plan, false, specs)['summary.goal']).toBeTruthy()
    const ok: HandoffPlan = { ...plan, fields: { ...plan.fields, 'summary.goal': 'Totals add up.' } }
    expect(checkPlan([], ok, false, specs)).toEqual({})
    const b = handoffBody({ stopped_at: 'Stopped.', next: [] }, [], ok, { ticket: 3, summary: 4 }, specs)
    expect(b.summary).toEqual({ expected_version: 4, goal: 'Totals add up.', status: 'Merged.' })
    expect(b.transition).toEqual({ to: 'done', expected_version: 3, fields: { head_revision: 'a1b2c3d4' } })
    const edited = handoffBody({ stopped_at: 'Stopped.', next: [] }, [], { ...ok, summaryOn: true, status: 'Shipped.' }, { ticket: 3, summary: 4 }, moveFields(cfg, t, 'done', true))
    expect(edited.summary).toEqual({ expected_version: 4, status: 'Shipped.', goal: 'Totals add up.' })
    // The edit's own status stands for the move's, so the edit must carry one.
    const nextOnly: HandoffPlan = { ...ok, summaryOn: true, nextStep: 'Tag it.' }
    expect(checkPlan([], nextOnly, false, moveFields(cfg, t, 'done', true), '', t[0].needs).summary).toBe('The move needs the status. Write it here.')
    expect(checkPlan([], { ...nextOnly, status: 'Shipped.' }, false, moveFields(cfg, t, 'done', true), '', t[0].needs)).toEqual({})
  })
})

describe('the ready line (ticket.ReadyMine)', () => {
  const base = { workspace: 'Project A', role: 'implementer', openWaits: 0, assignees: [{ handle: 'impl-2', agent: true }, { handle: 'lead', agent: false }] }
  it('names the assignees and the hand-off’s role on an active ticket that waits on nothing', () => {
    expect(readyLine({ ...base, category: 'active' })).toBe(
      'impl-2 and lead, assigned, and any agent acting as implementer in Project A, the hand-off’s role. It is active and waits on nothing, so the agents find it in their ready list now and in their next session’s digest, and lead sees it on the board as theirs.',
    )
  })
  it('lists nobody while a wait is open, in any category (R180)', () => {
    expect(readyLine({ ...base, category: 'active', openWaits: 2 })).toMatch(/^Nobody yet\. It waits on 2 open waits/)
    expect(readyLine({ ...base, category: 'ready', openWaits: 1 })).toMatch(/^Nobody yet\. It waits on an open wait/)
  })
  it('names an unassigned ready ticket’s takers, and draws no line in other states', () => {
    expect(readyLine({ ...base, category: 'ready', assignees: [] })).toMatch(/^Any agent in Project A whose role may start it/)
    expect(readyLine({ ...base, category: 'review' })).toBeUndefined()
    expect(readyLine({ ...base, category: 'done' })).toBeUndefined()
  })
})

describe('the claim after the hand-off (ui_park_needs_wait)', () => {
  it('offers Park only with an open wait, and picks Park then and Release without one', () => {
    expect(afterChoice(undefined, true, 0)).toEqual({ after: 'release', parkOff: true })
    expect(afterChoice(undefined, true, 1)).toEqual({ after: 'park', parkOff: false })
    expect(afterChoice('park', true, 0)).toEqual({ after: 'release', parkOff: true })
    expect(afterChoice('keep', true, 2)).toEqual({ after: 'keep', parkOff: false })
  })

  it('keeps the claim when the writer does not hold it, and sends release or park alone', () => {
    expect(afterChoice('park', false, 1).after).toBe('keep')
    const f = { stopped_at: 'here', next: [] }
    const v = { ticket: 3, summary: 1 }
    expect(handoffBody(f, [], emptyPlan(), v)).toEqual({ stopped_at: 'here' })
    expect(handoffBody(f, [], emptyPlan(), v, [], 'release')).toEqual({ stopped_at: 'here', release: true })
    expect(handoffBody(f, [], emptyPlan(), v, [], 'park')).toEqual({ stopped_at: 'here', park: true })
  })

  it('says who picks it up after a release or a park, in the ready list’s order', () => {
    const base = { state: 'Doing', openWaits: 0, assignees: ['lead'], role: 'implementer' }
    expect(afterLine({ ...base, after: 'release' })).toBe(
      'nobody holds it after this. It is in Doing and waits on nothing, so lead and any agent acting as implementer find it in their ready list, after the work they hold and parked work coming back to them.',
    )
    expect(afterLine({ ...base, after: 'park', openWaits: 1, wait: { kind: 'decision', target: 'PA-D9' } })).toMatch(
      /^implementer, the role you park it in\. It stays in Doing, parked on PA-D9\. When PA-D9 is answered it comes back to implementer’s ready list/,
    )
    expect(afterLine({ ...base, after: 'release', openWaits: 2 })).toBe('nobody holds it after this. It is in Doing and waits on its 2 open waits, so it is in no ready list until they close.')
    expect(afterLine({ ...base, after: 'keep' })).toMatch(/^you\. You still hold it/)
  })
})
