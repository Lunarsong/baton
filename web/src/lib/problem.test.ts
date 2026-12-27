import { describe, expect, it } from 'vitest'
import { ApiError, type ProblemDoc } from '../api/client'
import { allowedOf, allowedText, conflictText, endedText, eventVerb, failureText, omittedOf, pendingText, problemCount, problemText, uiText, violationText, whoCanText } from './problem'

const base = { type: 'urn:baton:problem:x', title: '', retryable: false, fix: '' }

describe('a place the focus refuses', () => {
  const full = { code: 'too_many_in_now', field: 'now', count: 5, limit: 3, detail: 'Now holds 5 arcs; now_max is 3. Fix: move 2 to Next, or raise now_max.' }
  const refusal = { ...base, code: 'focus_invalid', status: 422, detail: 'Placing PA-1 at now #2 (at least 1) leaves the focus with 1 problem.', fix: 'Make room with focus.change, or send the move with another place.', violations: [full] }

  it('says how many Now takes, and what to do, in the web’s words', () => {
    expect(violationText(full)).toBe('Now would hold 5 projects; it takes at most 3. Take 2 out of Now, or raise “Projects in Now, at most” in Change focus.')
    expect(violationText({ code: 'too_many_in_now', detail: 'Now is over its limit.' })).toBe('Now is full. Take a project out of Now, or raise “Projects in Now, at most” in Change focus.')
    expect(violationText({ code: 'not_an_arc', detail: 'PA-9 is not an arc.' })).toBe('PA-9 is not a project.')
  })

  it('says where it was to go, and where room is made', () => {
    expect(uiText(refusal.detail)).toBe('Placing PA-1 in Now, at place 2, leaves the focus with 1 problem.')
    expect(uiText('Placing PA-1 at next #3 leaves the focus with 2 problems.')).toBe('Placing PA-1 in Next, at place 3, leaves the focus with 2 problems.')
    expect(uiText(refusal.fix)).toBe('Make room in Change focus, or choose another place.')
  })

  it('on one line, says which problem the focus has', () => {
    expect(problemText({ ...refusal, detail: 'The focus has 1 problem.', fix: '' } as ProblemDoc)).toBe(`The focus has 1 problem. ${violationText(full)}`)
  })
})

describe('projects in refusals (R457)', () => {
  it('says project where the API says arc, and effort for a smaller arc', () => {
    expect(uiText('PA-9 is not an arc. Fix: name an arc, or take it out.')).toBe('PA-9 is not a project. Fix: name a project, or take it out.')
    expect(uiText('PA-9 is not inside PA-3. Fix: except only the smaller arcs inside the paused arc.')).toBe('PA-9 is not inside PA-3. Fix: except only the efforts inside the paused project.')
    expect(uiText('An arc in Now has a smaller arc; Arcs and an arcs level.')).toBe('A project in Now has an effort; Projects and a projects level.')
  })

  it('keeps a quoted name, which is the stored value (R459)', () => {
    expect(uiText('2 tickets have the arc type "arc", so it keeps its name while any ticket has it')).toBe('2 tickets have the project type "arc", so it keeps its name while any ticket has it')
  })
  it('keeps the API’s names: arc_type, arcs_propose, arc.create, paths', () => {
    expect(uiText('Set arc_type, hold arcs_propose, call arc.create on /v1/workspaces/PA/arcs.')).toBe('Set arc_type, hold arcs_propose, call arc.create on /v1/workspaces/PA/arcs.')
  })
  it('reads the same in problemText', () => {
    expect(problemText({ ...base, status: 422, code: 'focus_invalid', detail: 'PA-9 is not an arc.', fix: 'Name an arc, or take it out.' })).toBe('PA-9 is not a project. Name a project, or take it out.')
  })
})

describe('failureText: why a request failed, in a toast', () => {
  const said = (p: Partial<ProblemDoc>) => failureText(new ApiError({ ...base, ...p } as ProblemDoc))
  it('says a refusal in the web’s words, its fix with it: an operation is a place here, an arc a project', () => {
    expect(said({ status: 403, code: 'access_required', detail: 'PA-9 is not an arc.', fix: 'Read ticket.get again.' })).toBe('PA-9 is not a project. Read the ticket\'s page again.')
  })
  it('says a session is over, whatever the server calls it, with why when it says', () => {
    expect(said({ status: 401, code: 'unauthenticated', detail: 'decision.answer needs a credential.', fix: 'Start a new session.' })).toBe('Your session ended. Sign in again.')
    expect(said({ status: 401, code: 'session_ended', end_reason: 'revoked', detail: 'Session s_01 has ended.', fix: 'Sign in again.' } as never)).toBe('Your session ended because it was revoked. Sign in again.')
  })
  it('keeps an error of the page’s own', () => expect(failureText(new Error('No clipboard here.'))).toBe('No clipboard here.'))
})

describe('whoCanText', () => {
  it('names the kind, credential, access and actors', () => {
    expect(whoCanText({ kind: 'human', credential: 'web_session', access: ['admin', 'member'], actors: ['lead'] })).toBe(
      'A human with a web session and access admin or member: lead.',
    )
  })
})

describe('allowed targets of a refusal', () => {
  it('lists each target with its notes', () => {
    const p = {
      ...base,
      status: 422,
      code: 'transition_not_allowed',
      detail: 'PA-7 cannot move from backlog to done.',
      allowed: [
        { to: 'ready', needs: [], pending: ['summary.goal'] },
        { to: 'wont-fix', human_only: true, needs: ['fields.wont_fix_reason'] },
      ],
    } as ProblemDoc
    expect(allowedText(allowedOf(p))).toBe('ready; wont-fix (human-only; needs won’t fix reason)')
    expect(allowedText(allowedOf(p), (st) => (st === 'wont-fix' ? "Won't fix" : 'Ready'))).toBe("Ready; Won't fix (human-only; needs won’t fix reason)")
  })
})

describe('conflictText (ui_conflict_names_actor)', () => {
  it('names who changed the object, from the newest event', () => {
    const p = {
      ...base,
      status: 409,
      code: 'version_conflict',
      detail: '',
      events_since: [
        { seq: 5, type: 'ticket.updated', at: 1, actor: { handle: 'impl-1', host_label: 'box-a' } },
        { seq: 7, type: 'ticket.updated', at: 2, actor: { handle: 'impl-1', host_label: 'box-b' } },
      ],
    } as ProblemDoc
    expect(conflictText('PA-7', p)).toBe('PA-7 changed since you loaded it: impl-1 on box-b edited it.')
  })
  it('says only that it changed when no event is given', () => {
    expect(conflictText('PA-7', { ...base, status: 409, code: 'version_conflict', detail: '' } as ProblemDoc)).toBe(
      'PA-7 changed since you loaded it.',
    )
  })
})

describe('plain words (ui_plain_words)', () => {
  it('says what an event did, not its type', () => {
    expect(eventVerb('ticket.transitioned')).toBe('moved it')
    expect(eventVerb('config.changed')).toBe('changed the config')
  })
  it('says what a pending guard is, not its id', () => {
    expect(pendingText(['summary.goal', 'review_by_other', 'awaits_human'])).toBe('the goal summary, a review by someone else, a human approval')
    // Round 3, R3-20: the ledger's "wip" is the per-person limits, not the
    // column's, which is checked on every move.
    expect(pendingText(['wip'])).toBe('per-person WIP limits (not enforced yet)')
  })
  it("says a schema refusal's several fields and its fix without the violations member (BAT-101)", () => {
    expect(uiText("The request does not match the operation's schema: key and 10 more fields, each in violations.")).toBe(
      "The request does not match the operation's schema: key and 10 more fields, each listed here.",
    )
    expect(uiText('Correct every field listed in violations and resend.')).toBe('Correct every field listed here.')
    // A grant's broken limits are listed the same way; any other "violations" is left alone.
    expect(uiText('This use of grant 01J9 breaks 2 of its limits, each listed in violations.')).toBe('This use of grant 01J9 breaks 2 of its limits, each listed here.')
    expect(uiText('PA-3, "Fix the lint violations", is closed.')).toBe('PA-3, "Fix the lint violations", is closed.')
  })
  it("says Move anyway for a move's recorded confirmation, not the request member", () => {
    expect(uiText('Wait for these to close; a human may resend with "confirm_open_waits": true, which is recorded.')).toBe('Wait for these to close; a human may move it anyway, which is recorded.')
  })
  it('names the place in the UI instead of an API operation', () => {
    expect(uiText('Name an existing person; an operator creates accounts with person.create.')).toBe('Name an existing person; an operator creates accounts with Server admin.')
    expect(uiText('Ask someone named in who_can; ask lead.')).toBe('Ask lead.')
  })
  it('says what the account and connection events did', () => {
    expect(eventVerb('person.created')).toBe('created the account')
    expect(eventVerb('person.updated')).toBe('changed the account')
    expect(eventVerb('agent.created')).toBe('created the agent')
    expect(eventVerb('connection.added')).toBe('added the connection')
    expect(eventVerb('person.password_changed')).toBe('changed the password')
    expect(eventVerb('agent.updated')).toBe('changed the agent')
    expect(eventVerb('connection.updated')).toBe("changed the connection's permissions")
    expect(eventVerb('connection.confirmed')).toBe('confirmed the connection')
    expect(eventVerb('connection.revoked')).toBe('revoked the connection')
  })
  it("names Server admin and Team's actions for the account and connection operations", () => {
    expect(uiText('Use agent.create, then agent.update to enable it.')).toBe('Use Server admin, then Server admin to enable it.')
    expect(uiText('Ask an operator for person.reset_link.')).toBe('Ask an operator for a reset link from Server admin.')
    expect(uiText('Use connection.reissue_code.')).toBe('Use Reissue code.')
    expect(uiText('Use connection.revoke then connection.add.')).toBe('Use revoking the connection then adding a connection.')
    expect(uiText('Confirm it with connection.confirm.')).toBe('Confirm it with confirming the connection on your account page.')
    expect(uiText('No person is called impl-1; agent.get reads an agent.')).toBe('No person is called impl-1; Team reads an agent.')
    expect(uiText('Enrol it with connection.enroll.')).toBe('Enrol it with baton enroll.')
  })
  it('says how many a cut refusal lists, and where the rest are, without API paths', () => {
    expect(
      uiText('Correct every problem and resend. violations lists 12 of the 40; config.validate (POST /v1/workspaces/PA/config/validate, with the same config) lists every one.'),
    ).toBe('Correct every problem and resend. 12 of the 40 problems are listed; checking the config lists every one.')
    expect(uiText('allowed lists 3 of the 9; ticket.get (GET /v1/tickets/PA-7) lists every one in next_transitions.')).toBe(
      "3 of the 9 allowed moves are listed; the ticket's page lists every one.",
    )
  })
})

describe('problemCount (ui_true_count)', () => {
  it('counts the problems a refusal left out to fit, as well as those it lists', () => {
    const p = { ...base, status: 422, code: 'config_invalid', detail: '', violations: [{ code: 'x' }, { code: 'y' }], omitted: { violations: 38 } } as ProblemDoc
    expect(omittedOf(p)).toBe(38)
    expect(problemCount(p)).toBe(40)
    expect(problemCount({ ...p, omitted: undefined } as ProblemDoc)).toBe(2)
  })
})

describe('endedText', () => {
  it('says why a session ended, by its end reason', () => {
    const ended = (end_reason: string) => ({ ...base, status: 401, code: 'session_ended', detail: '', end_reason }) as ProblemDoc
    expect(endedText(ended('connection_revoked'))).toBe('Your session ended because its connection was revoked. Sign in again.')
    expect(endedText(ended('actor_disabled'))).toBe('Your session ended because your account was disabled. Sign in again.')
    expect(endedText(ended('unseen'))).toBe('Your session ended because it was idle too long. Sign in again.')
    expect(endedText({ ...base, status: 401, code: 'unauthenticated', detail: '' } as ProblemDoc)).toBe('Sign in to continue.')
  })
})

describe('uiText of workspace_archived (R364)', () => {
  it("names Server admin and drops the restore call beside it", () => {
    const fix =
      'An operator restores it on Server admin (workspace.restore, POST /v1/workspaces/PA/restore); until then it takes no writes and no sessions, and only operators read it.'
    expect(uiText(fix)).toBe('An operator restores it on Server admin; until then it takes no writes and no sessions, and only operators read it.')
  })
})
