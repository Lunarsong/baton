import { describe, expect, it } from 'vitest'
import { approvable, batches, chosen, MANY_MAX, outcome, plan, refusalLine, resultLine, selectable } from './approveSelected'

describe('Approve selected', () => {
  it('offers a checkbox only on a ticket approval asked of the viewer', () => {
    expect(selectable({ kind: 'approval', ticket: 'PA-1' })).toBe(true)
    expect(selectable({ kind: 'approval', ticket: 'PA-1', lean: true })).toBe(false)
    expect(selectable({ kind: 'approval' })).toBe(false)
    expect(selectable({ kind: 'proposal', ticket: 'PA-1' })).toBe(false)
    // A plan is approved on its own page: no checkbox, and Select all leaves it out.
    expect(selectable({ kind: 'approval', ticket: 'PA-6', owed_by: 'arcs_approvers' })).toBe(false)
    expect(selectable({ kind: 'approval', ticket: 'PA-6', owed_by: 'lead', asked_by: 'lead' })).toBe(false)
    expect(approvable([{ kind: 'approval', ticket: 'PA-6', owed_by: 'arcs_approvers' }, { kind: 'approval', ticket: 'PA-8' }], undefined).map((r) => r.ticket)).toEqual(['PA-8'])
  })

  it('selects every approvable row in the section, the folded ones too, once each, in the section’s order', () => {
    const row = (ticket: string, extra: Partial<{ kind: string; lean: boolean }> = {}) => ({ kind: 'approval', ticket, what: ticket, workspace: 'PA', state: 'awaiting-approval', ...extra })
    const shown = [row('PA-1'), row('PA-2', { kind: 'proposal' })]
    const whole = [...shown, row('PA-3'), row('PA-4', { lean: true }), row('PA-5'), row('PA-1')]
    expect(approvable(shown, whole).map((r) => r.ticket)).toEqual(['PA-1', 'PA-3', 'PA-5'])
    // Before the whole section is read, the rows shown.
    expect(approvable(shown, undefined).map((r) => r.ticket)).toEqual(['PA-1'])
  })

  it('plans each ticket from its row and the version read; a moved or missing one is not approved, with why', () => {
    const rows = [
      { ticket: 'PA-1', state: 'awaiting-approval' },
      { ticket: 'PA-2', state: 'awaiting-approval' },
      { ticket: 'PA-3', state: 'awaiting-approval' },
      { ticket: 'PA-4', state: 'held' },
    ]
    const read = new Map([
      ['PA-1', { state: 'awaiting-approval', version: 7 }],
      ['PA-2', { state: 'approved', version: 9 }],
      ['PA-4', { state: 'held', version: 2 }],
    ])
    const label = (st: string) => ({ approved: 'Approved', 'awaiting-approval': 'Awaiting approval' })[st] ?? st
    const got = plan(rows, read, (st) => (st === 'awaiting-approval' ? 'approved' : undefined), label)
    expect(got.planned).toEqual([{ key: 'PA-1', version: 7, to: 'approved' }])
    expect(got.not).toEqual([
      { key: 'PA-2', line: 'PA-2: It moved to Approved since this list was read.' },
      { key: 'PA-3', line: 'PA-3: It is no longer waiting in Awaiting approval.' },
      { key: 'PA-4', line: 'PA-4: You may not approve it from here.' },
    ])
  })

  it('approves only the rows selected and still shown, in the list’s order', () => {
    const shown = ['PA-1', 'PA-2', 'PA-3', 'PA-4']
    expect(chosen(new Set(['PA-3', 'PA-1', 'PA-9']), shown)).toEqual(['PA-1', 'PA-3'])
    expect(chosen(new Set(), shown)).toEqual([])
  })

  it('sends one call per target state, at most 200 tickets each', () => {
    const many = Array.from({ length: 201 }, (_, i) => ({ key: `PA-${i + 1}`, version: 3, to: 'approved' }))
    const got = batches([...many, { key: 'PB-1', version: 2, to: 'accepted' }])
    expect(got.map((b) => [b.to, b.tickets.length])).toEqual([
      ['approved', MANY_MAX],
      ['approved', 1],
      ['accepted', 1],
    ])
    expect(got[2].tickets[0]).toEqual({ key: 'PB-1', expected_version: 2 })
  })

  it('splits the results into approved and not approved, each refusal in plain words with its key once', () => {
    const got = outcome([
      { index: 0, key: 'PA-1', status: 200 },
      {
        index: 1,
        key: 'PA-2',
        status: 409,
        problem: {
          code: 'blocked',
          detail: 'PA-2 has 1 blocker finding open that stops the move to approved.',
          open: { 'findings.blocker': 1 },
        },
      },
    ])
    expect(got.approved).toEqual(['PA-1'])
    expect(got.not).toEqual([{ key: 'PA-2', line: 'PA-2: 1 blocker finding is open. Resolve or decline it, then approve.' }])
  })

  it('says each common refusal in plain words, and any other by its detail without API paths', () => {
    const line = (status: number, problem: Parameters<typeof refusalLine>[2]) => refusalLine('PA-3', status, problem)
    expect(line(409, { code: 'blocked', open: { 'findings.blocker': 2 } })).toBe('PA-3: 2 blocker findings are open. Resolve or decline them, then approve.')
    expect(line(409, { code: 'blocked', waits: [{ id: 'w1' }] })).toBe('PA-3: 1 wait is open. Wait for it to close, then approve.')
    expect(line(409, { code: 'blocked', open: { questions: 1 }, waits: [{ id: 'w1' }] })).toBe('PA-3: 1 question and 1 wait are open. Close them, then approve.')
    expect(line(409, { code: 'version_conflict', detail: 'PA-3 is at version 9, not 8.' })).toBe('PA-3: It changed since this list was read. Open it, then approve it again.')
    expect(line(403, { code: 'human_only' })).toBe('PA-3: Only a person may approve it.')
    expect(line(404, { code: 'not_found', detail: 'Ticket PA-3 was not found.' })).toBe('PA-3: You have no access to it.')
    expect(line(422, { code: 'summary_edit_required', detail: 'PA-3 needs its summary edited; ticket.get (GET /v1/tickets/PA-3) shows it.' })).toBe('PA-3 needs its summary edited; ticket.get shows it.')
    expect(line(409, { code: 'claim_required', detail: 'Claim it first.' })).toBe('PA-3: Claim it first.')
    expect(line(500, undefined)).toBe('PA-3: Refused (500).')
  })

  it('says the result in one line', () => {
    expect(resultLine(5, 2)).toBe('Approved 5. 2 not approved:')
    expect(resultLine(1, 0)).toBe('Approved 1.')
    expect(resultLine(0, 1)).toBe('Approved 0. 1 not approved:')
  })
})
