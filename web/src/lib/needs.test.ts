import { describe, expect, it } from 'vitest'
import type { CheckRow, NeedsCounts, OwedRow } from '../api/types'
import { afterOf, arcStepsMeta, assignTarget, breakdown, changesCount, checkHref, checkKey, checkMarker, countText, elsewhereRow, forWords, groupWords, fyiMarkers, needsName, overdueText, partialCount, quietWords, refusalWhy, refusedWords, reviewWords, rowHref, rowKey, rowTitle, satisfiedWords, titleWithCount, UNREAD_LINE, unreadOf, waitedText } from './needs'

describe('forWords on a project’s plan or outcome (BAT-245)', () => {
  const row = { kind: 'approval', by: 'plan-1', owed_by: 'lead', asked_by: 'lead' } as const
  it('says the viewer asked for it, or whose person they are, never the planner’s', () => {
    expect(forWords({ ...row, for: 'you' }, 'lead')).toBe('for you, as you asked for it')
    expect(forWords({ ...row, for: 'person', asked_by: 'coord-1' }, 'lead')).toBe('for you, as coord-1’s person')
  })
  it('says who shared it, who asks the viewer’s view, and on the quiet line whom it waits on', () => {
    expect(forWords({ ...row, for: 'you', shared_by: 'lead' }, 'sam')).toBe('for you, shared by lead')
    expect(forWords({ ...row, for: 'you', shared_by: 'lead', lean: true }, 'sam')).toBe('lead asks your view')
    expect(forWords(row, 'sam')).toBe('for lead')
  })
  it('names nobody where it waits on everyone who may approve it', () => {
    expect(forWords({ kind: 'approval', for: 'you', by: 'plan-1', owed_by: 'arcs_approvers' }, 'lead')).toBe('')
  })
})

describe('forWords asking several (R406)', () => {
  it('a decision every person may answer that asks two agents is "for you"', () => {
    expect(forWords({ kind: 'decision', for: 'you', owed_by: 'impl-1', addressees: ['impl-1', 'impl-2'] }, 'lead')).toBe('for you')
  })
  it('names those a row cut by their count', () => {
    expect(forWords({ kind: 'decision', for: 'role', owed_by: 'role:r9', addressees: ['role:r0', 'role:r9'], addressees_omitted: 8 }, 'rae')).toBe('for you, as r9, and r0 and 8 more')
    expect(forWords({ kind: 'decision', for: 'role', owed_by: 'role:r0', addressees: ['role:r0'], addressees_omitted: 9 }, 'rae')).toBe('for you, as r0, and 9 more')
  })
  it('reads the viewer’s part whole when the row’s fit cut owed_by', () => {
    expect(forWords({ kind: 'decision', for: 'role', owed_by: 'role:design…', addressees: ['role:lead-team', 'role:designer'], addressees_omitted: 8 }, 'ines')).toBe('for you, as designer, and lead-team and 8 more')
    expect(forWords({ kind: 'decision', for: 'you', owed_by: 'alexandra-s…', addressees: ['alexandra-smith'], addressees_omitted: 9 }, 'alexandra-smith')).toBe('for you and 9 more')
  })
})

describe('forWords: whom a Decide or Approve row is for (R406)', () => {
  it('says for you, as a role the viewer holds, or as an agent’s person', () => {
    expect(forWords({ kind: 'decision', for: 'you', owed_by: 'lead' }, 'lead')).toBe('for you')
    expect(forWords({ kind: 'decision', for: 'role', owed_by: 'role:designer' }, 'ines')).toBe('for you, as designer')
    expect(forWords({ kind: 'approval', for: 'person', owed_by: 'lead', by: 'impl-1' }, 'lead')).toBe('for you, as impl-1’s person')
    expect(forWords({ kind: 'proposal', for: 'person', owed_by: 'lead', by: 'plan-1' }, 'lead')).toBe('for you, as plan-1’s person')
  })
  it('names whom it is for when it is not asked of the viewer', () => {
    expect(forWords({ kind: 'decision', owed_by: 'sam' }, 'lead')).toBe('for sam')
    expect(forWords({ kind: 'approval', owed_by: 'lead' }, 'sam')).toBe('for lead')
    expect(forWords({ kind: 'decision', owed_by: 'role:owner' }, 'sam')).toBe('for role owner')
    expect(forWords({ kind: 'decision', owed_by: 'lead' }, 'lead')).toBe('for you')
  })
  it('says nothing on other rows, or with no one named', () => {
    expect(forWords({ kind: 'question', for: 'you', owed_by: 'lead' }, 'lead')).toBe('')
    expect(forWords({ kind: 'proposal' }, 'lead')).toBe('')
  })
  it('names everyone a decision asks, the viewer’s part first (R406)', () => {
    const r = { kind: 'decision' as const, addressees: ['lead', 'role:designer'] }
    expect(forWords({ ...r, for: 'you', owed_by: 'lead' }, 'lead')).toBe('for you and designer')
    expect(forWords({ ...r, for: 'role', owed_by: 'role:designer' }, 'ines')).toBe('for you, as designer, and lead')
    expect(forWords({ ...r, owed_by: 'lead' }, 'sam')).toBe('for lead and designer')
    expect(forWords({ kind: 'decision', for: 'you', owed_by: 'lead', addressees: ['rev-1', 'lead', 'role:qa'] }, 'lead')).toBe('for you, rev-1 and qa')
  })
})

describe('quietWords: Decide’s and Approve’s quiet line (R406)', () => {
  it('says how many more the viewer may answer, and of whom', () => {
    expect(quietWords('decide', 2, ['lead'], 'sam')).toBe('2 more you may answer, asked of lead.')
    expect(quietWords('decide', 3, ['lead', 'role:designer'], 'sam')).toBe('3 more you may answer, asked of lead and role designer.')
    expect(quietWords('decide', 3, ['lead', 'sam', 'ines'], 'omar')).toBe('3 more you may answer, asked of lead, sam and ines.')
  })
  it('says "and others" when a fourth is named', () => {
    expect(quietWords('decide', 5, ['lead', 'sam', 'ines', 'omar'], 'theo')).toBe('5 more you may answer, asked of lead, sam, ines and others.')
  })
  it('says how many approvals wait on whom', () => {
    expect(quietWords('approve', 1, ['lead'], 'sam')).toBe('1 waits on lead.')
    expect(quietWords('approve', 2, ['lead'], 'sam')).toBe('2 wait on lead.')
    expect(quietWords('approve', 1, [], 'sam')).toBe('1 more you may approve.')
  })
})

describe('rowTitle: a question citing a picture', () => {
  const q = (what: string, truncated?: boolean) => rowTitle({ kind: 'question', what, truncated } as OwedRow, 'lead')
  const id = 'at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y'
  it('reads each cited picture as "(picture)", whole or cut by the row’s budget', () => {
    expect(q(`Is this the right logo? ![logo](attachment:${id}) Or ![b](attachment:${id})`)).toBe('Is this the right logo? (picture) Or (picture)')
    for (const cut of [`![logo](attachment:${id.slice(0, 9)}`, '![logo](attach', '![logo]', '![lo']) expect(q(`Is this the right logo? ${cut}`, true)).toBe('Is this the right logo? (picture)')
    // The row's truncated says its words were cut: an opener left open goes; uncut words keep it (R286).
    expect(q('We must **decide by Friday whether the…', true)).toBe('We must decide by Friday whether the…')
    expect(q('Pass *args and **kwargs')).toBe('Pass *args and **kwargs')
    // A link says its words; a code span keeps its own (R283).
    expect(q('A [link](https://example.com) and `![x](y)` stay.')).toBe('A link and ![x](y) stay.')
  })
  it('reads a question that starts with a fenced block as its plain words (R283, BAT-91)', () => {
    const long = 'Three levels: the summary row for each month, the line per order with its refunds, and the raw export.'
    expect(q(['```', long, '```', '', 'Which level should the accounts file start from?'].join('\n'))).toBe(`${long} Which level should the accounts file start from?`)
    // The row's words cut inside the block by the server's budget.
    expect(q(['```', 'Three levels: the summary row for each month, the li'].join('\n'))).toBe('Three levels: the summary row for each month, the li')
    expect(q('> Is **may_approve** on for _every_ role?')).toBe('Is may_approve on for every role?')
  })
})

const counts = (c: Partial<NeedsCounts>): NeedsCounts => ({ total: 0, decide: 0, ratify: 0, approve: 0, answer: 0, unblock: 0, review: 0, check: 0, fyi: 0, asked: 0, finished: 0, answers: 0, requests: 0, ...c })

describe('titleWithCount (ui_count_visible)', () => {
  it('puts the count before the title, so a background tab shows it', () => {
    expect(titleWithCount('PA board · Baton', 19)).toBe('(19) PA board · Baton')
  })
  it('puts none while the count is unknown or zero', () => {
    expect(titleWithCount('Dashboard · Baton', undefined)).toBe('Dashboard · Baton')
    expect(titleWithCount('Dashboard · Baton', 0)).toBe('Dashboard · Baton')
  })
  it('marks a count a busy server read in part "+", as the bar does, at 0 too (R225)', () => {
    expect(titleWithCount('Dashboard · Baton', 3, true)).toBe('(3+) Dashboard · Baton')
    expect(titleWithCount('Dashboard · Baton', 0, true)).toBe('(0+) Dashboard · Baton')
    expect(titleWithCount('Dashboard · Baton', undefined, true)).toBe('Dashboard · Baton')
  })
})

describe('countText (ui_count_unknown)', () => {
  it('says "–" while the count is not known, never 0', () => {
    expect(countText(undefined)).toBe('–')
    expect(countText(counts({ total: 0 }))).toBe('0')
    expect(countText(counts({ total: 19 }))).toBe('19')
    expect(needsName(counts({ total: 19 }))).toBe('Dashboard, 19')
    expect(needsName(undefined)).toBe('Dashboard, –')
  })
})

describe('breakdown', () => {
  it('names each counted section, as the tooltip says it (R107)', () => {
    expect(breakdown(counts({ total: 19, decide: 2, approve: 8, answer: 2, unblock: 4, check: 3, fyi: 3, asked: 1 }))).toBe('2 to decide · 8 to approve · 2 to answer · 4 to unblock · 3 to check')
    expect(breakdown(counts({ total: 1, ratify: 1 }))).toBe('1 to ratify')
  })
  it('never counts FYI or what the viewer asked of others', () => {
    expect(breakdown(counts({ fyi: 4, asked: 2 }))).toBe('Nothing waits on you')
    expect(breakdown(undefined)).toBe('Not counted yet')
  })
})

describe('a count a busy server read in part (ui_count_partial; R225)', () => {
  it('marks the count partial when a counted section was not read, and says which', () => {
    const c = { ...counts({ total: 3, decide: 2, unblock: 1 }), unread: ['check', 'fyi'] }
    expect(countText(c)).toBe('3+')
    expect(needsName(c)).toBe('Dashboard, 3+')
    expect(breakdown(c)).toBe('2 to decide · 1 to unblock · Check not read: the server is busy')
    expect(partialCount(c)).toBe(true)
    const r = { ...counts({ total: 3, decide: 3 }), unread: ['review'] }
    expect(countText(r)).toBe('3+')
    expect(breakdown(r)).toBe('3 to decide · Review not read: the server is busy')
  })
  it('keeps the count whole when only uncounted parts were not read', () => {
    const c = { ...counts({ total: 2, decide: 2 }), unread: ['asked'] }
    expect(countText(c)).toBe('2')
    expect(breakdown(c)).toBe('2 to decide')
    expect(partialCount(c)).toBe(false)
    expect(countText({ ...counts({ total: 0 }), unread: ['check', 'fyi'] })).toBe('0+')
  })
})

describe('unreadOf (ui_needs_unread; R225)', () => {
  it('names the sections the read left out, so each shows its line and Retry, not an empty section', () => {
    expect([...unreadOf(['asked', 'check', 'fyi'])]).toEqual(['asked', 'check', 'fyi'])
    expect(unreadOf(undefined).size).toBe(0)
    expect(unreadOf(null).size).toBe(0)
    expect(UNREAD_LINE).toBe('Not read in time: the server is busy.')
  })
})

describe('changesCount', () => {
  it('reads the count again on the events that can change it', () => {
    for (const t of ['decision.raised', 'proposal.created', 'enrolment.requested', 'wait.added', 'wait.satisfied', 'item.updated', 'ticket.transitioned', 'entry.appended']) expect(changesCount(t)).toBe(true)
    for (const t of ['ticket.updated', 'summary.updated', 'member.added']) expect(changesCount(t)).toBe(false)
  })
})

describe('rows', () => {
  const row = (r: Partial<OwedRow>): OwedRow => ({ section: 'approve', kind: 'approval', workspace: 'PA', what: 'Gift card codes', since: 0, read: 'ticket.get', ...r })
  it('opens an approval on its ticket’s review step, sending nothing (ruling 27)', () => {
    expect(rowHref(row({ ticket: 'PA-9' }))).toBe('/t/PA-9?review&from=needs')
  })
  it('opens an approval one is asked only to weigh in on at its ticket, where the weigh-in card is, never the review step (R406 part 4)', () => {
    expect(rowHref(row({ ticket: 'PA-9', lean: true, shared_by: 'lead' }))).toBe('/t/PA-9')
  })
  it('opens a decision’s card, a request’s and a proposal’s', () => {
    expect(rowHref(row({ section: 'decide', kind: 'decision', object: 'PA-D8' }))).toBe('/d/PA-D8')
    expect(rowHref(row({ kind: 'enrolment_request', object: 'er_1' }))).toBe('/approve/er_1')
    expect(rowHref(row({ kind: 'proposal', operation: 'doc.save', object: 'PA-P3', doc: 'PA-12' }))).toBe('/w/PA/docs/PA-12?proposal=PA-P3')
    expect(rowHref(row({ kind: 'proposal', operation: 'focus.change', object: 'PA-P3' }))).toBe('/w/PA/arcs/focus?proposal=PA-P3')
    expect(rowHref(row({ kind: 'proposal', operation: 'item.update', object: 'PA-P3' }))).toBe('/p/PA-P3')
    expect(rowHref(row({ kind: 'proposal', object: 'PA-P2' }))).toBe('/p/PA-P2')
  })
  it('opens a question to the viewer on its composer, and one the viewer asked at its answer, never a composer (R270)', () => {
    const q = row({ section: 'answer', kind: 'question', ticket: 'PA-7', object: 'e_Q' })
    expect(rowHref(q)).toBe('/t/PA-7?reply=e_Q')
    const answered = { ...q, state: 'answered', answer: { by: 'impl-2', at: 5, entry: 'e_A', text: 'Yes.' } }
    expect(rowHref(answered, true)).toBe('/t/PA-7#entry-e_A')
    // No answer's entry on the row (open, or marked answered naming none): the question's.
    expect(rowHref(q, true)).toBe('/t/PA-7#entry-e_Q')
    expect(rowHref({ ...answered, answer: { by: 'impl-2', at: 5 } }, true)).toBe('/t/PA-7#entry-e_Q')
    // Reply on a You asked row links without asked, so it keeps the composer.
    expect(rowHref(answered)).toBe('/t/PA-7?reply=e_Q')
  })
  it('names the ticket to assign on a wait for an unassigned ticket (ruling 29)', () => {
    const r = row({ section: 'unblock', kind: 'ticket', ticket: 'PA-16', what: 'Assign PA-8: PA-16 waits on it' })
    expect(assignTarget(r)).toBe('PA-8')
    expect(rowKey(r)).toBe('PA-8')
    expect(rowHref(r)).toBe('/t/PA-8')
    expect(assignTarget(row({ section: 'unblock', kind: 'ticket', ticket: 'PA-16', what: 'PA-16 waits on PA-8: Totals' }))).toBeUndefined()
  })
  it('says how long, in words', () => {
    const now = 10 * 24 * 3600_000
    expect(overdueText(now - 3600_000, now)).toBe('Overdue 1 h')
    expect(waitedText(now - 4 * 24 * 3600_000, now)).toBe('waited 4 days')
    expect(waitedText(now - 24 * 3600_000, now)).toBe('waited 1 day')
  })
})

describe('an arc’s Check line of steps with no ticket (R408; arc-step-tickets check-B)', () => {
  const row: CheckRow = {
    id: 'a3.2.000012',
    at: 1_700_000_000_000,
    source: 'steps_without_tickets',
    workspace: 'PA',
    ticket: 'PA-2',
    title: 'Gift cards at checkout',
    state: 'building',
    actor: 'plan-1',
    code: 'planner',
    count: 12,
    group: 'g3.steps_without_tickets.t_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
    what: '12 steps have no ticket · make tickets from them or settle them',
    read: 'item.list',
  }
  const label = (st: string) => (st === 'building' ? 'Building' : st)
  it('says the arc’s title, its state by its label and that the agent planned it', () => {
    expect(arcStepsMeta(row, label)).toEqual(['Gift cards at checkout', 'Building', 'plan-1, your agent, planned it'])
  })
  it('says the agent holds it when it holds the arc another planned', () => {
    expect(arcStepsMeta({ ...row, actor: 'build-1', code: 'holder' }, label)[2]).toBe('build-1, your agent, holds it')
  })
  it('says you planned it or you hold it when the row names the viewer', () => {
    expect(arcStepsMeta({ ...row, actor: 'pat' }, label, 'pat')[2]).toBe('you planned it')
    expect(arcStepsMeta({ ...row, actor: 'pat', code: 'holder' }, label, 'pat')[2]).toBe('you hold it')
    expect(arcStepsMeta(row, label, 'pat')[2]).toBe('plan-1, your agent, planned it')
  })
  it('is no Not moved group, though it names its group', () => {
    expect(groupWords(row)).toBeUndefined()
  })
})

describe('satisfiedWords', () => {
  it('says what a satisfied wait waited on, and that a ticket is done (needs.html)', () => {
    expect(satisfiedWords({ target: 'PA-5' })).toBe('No longer waits on PA-5: PA-5 is done')
    expect(satisfiedWords({ target: 'rev-1' })).toBe('No longer waits on rev-1')
    expect(satisfiedWords({ target: 'PA-D7' })).toBe('No longer waits on PA-D7')
    expect(satisfiedWords({ target: 'role:reviewer' })).toBe('No longer waits on role reviewer')
    expect(satisfiedWords({})).toBe('No longer waits')
  })
})

describe('checkHref: every Check and FYI row the server sends opens its page, or is news by design', () => {
  // Each source's row as the server builds it (internal/decision, wait,
  // item, identity and secevent's needs.go): its read, object, ticket and
  // workspace. Keyed by source, so a source the server adds fails the
  // typecheck until it is decided here.
  const at = 1_700_000_000_000
  const decided = (source: CheckRow['source']): CheckRow => ({ id: 'e3.10', at, source, workspace: 'PA', object: 'PA-D7', what: 'Which coupon table?', read: 'decision.get' })
  const security = (source: CheckRow['source'], code: string, operation = 'connection.get'): CheckRow => ({
    id: `s2026-01-02.a_1.${code}.${operation}.`,
    at,
    source,
    actor: 'impl-1',
    code,
    operation,
    count: 2,
    what: `impl-1 was refused ${code} calling ${operation} on 2026-01-02`,
  })
  // What a read without since never gives: the web sends none.
  type WithSince =
    | 'answered'
    | 'delegated'
    | 'ratified'
    | 'withdrawn'
    | 'reclassified'
    | 'question_answered'
    | 'wait_closed'
    | 'wait_cancelled'
    | 'claim_lost'
    | 'claim_lapsing'
  const sent: Record<Exclude<CheckRow['source'], WithSince>, { row: CheckRow; href: string | undefined }> = {
    default_applied: { row: decided('default_applied'), href: '/d/PA-D7' },
    delegation_resolved: { row: decided('delegation_resolved'), href: '/d/PA-D7' },
    agent_answer: { row: decided('agent_answer'), href: '/d/PA-D7' },
    answered_for_you: { row: decided('answered_for_you'), href: '/d/PA-D7' },
    moot: { row: decided('moot'), href: '/d/PA-D7' },
    superseded: { row: decided('superseded'), href: '/d/PA-D7' },
    overridden: { row: decided('overridden'), href: '/d/PA-D7' },
    stood: { row: decided('stood'), href: '/d/PA-D7' },
    wait_satisfied: { row: { id: 'e3.11', at, source: 'wait_satisfied', workspace: 'PA', ticket: 'PA-16', object: 'wt_1', what: 'The receipt wording', read: 'wait.get' }, href: '/t/PA-16' },
    item_dropped: { row: { id: 'e3.12', at, source: 'item_dropped', workspace: 'PB', ticket: 'PB-6', object: 'it_1', what: 'Check the margins', read: 'item.get' }, href: '/t/PB-6' },
    // The find step's rows open their ticket (find-step plan, section 2).
    merged: { row: { id: 'e3.20', at, source: 'merged', workspace: 'PA', ticket: 'PA-9', actor: 'impl-1', what: 'impl-1 merged PA-9 into PA-8', read: 'ticket.get' }, href: '/t/PA-9' },
    fixed_by: { row: { id: 'e3.21', at, source: 'fixed_by', workspace: 'PA', ticket: 'PA-12', what: 'PA-7 is done and may have fixed PA-12', read: 'ticket.get' }, href: '/t/PA-12' },
    not_duplicate: { row: { id: 'e3.22', at, source: 'not_duplicate', workspace: 'PA', ticket: 'PA-15', actor: 'impl-2', what: 'impl-2 filed PA-15 as distinct from PA-12', read: 'ticket.get' }, href: '/t/PA-15' },
    // A Not moved row opens its ticket (R179, CB1-G8).
    behind: { row: { id: 'e3.14', at, source: 'behind', workspace: 'PA', ticket: 'PA-2', actor: 'impl-1', code: 'handoff_unmoved', what: 'Not moved: handed off but not moved', read: 'ticket.get' }, href: '/t/PA-2' },
    // An agent's claim rows open their ticket (R226).
    claim_forced: { row: { id: 'e3.15', at, source: 'claim_forced', workspace: 'PA', ticket: 'PA-19', actor: 'impl-2', by: 'ops', reason: 'Ships today.', what: 'ops took over PA-19 from impl-2 while it was still renewing', read: 'ticket.get' }, href: '/t/PA-19' },
    claim_stranded: { row: { id: 'e3.16', at, source: 'claim_stranded', workspace: 'PA', ticket: 'PA-11', actor: 'impl-4', state: 'in-progress', code: 'abandoned', what: 'impl-4 ended its session still holding PA-11, and nobody holds it', read: 'ticket.get' }, href: '/t/PA-11' },
    claim_stopped: { row: { id: 'kc_1', at, source: 'claim_stopped', workspace: 'PA', ticket: 'PA-5', actor: 'impl-3', code: 'no_change', what: 'impl-3 was stopped on PA-5: 8 hours with no change, so its claim ended', read: 'ticket.get' }, href: '/t/PA-5' },
    stale: { row: { id: 't3.8.1', at, source: 'stale', workspace: 'PA', ticket: 'PA-8', actor: 'impl-1', state: 'in-progress', what: 'PA-8 has not changed in 24 hours, and nobody holds it', read: 'ticket.get' }, href: '/t/PA-8' },
    // An arc's line of steps with no ticket opens the arc at its plan (R408).
    steps_without_tickets: {
      row: { id: 'a3.2.000012', at, source: 'steps_without_tickets', workspace: 'PA', ticket: 'PA-2', count: 12, what: '12 steps have no ticket · make tickets from them or settle them', read: 'item.list' },
      href: '/t/PA-2#plan',
    },
    // An arc's line of its every ticket closed opens the arc's page (BAT-283).
    tickets_closed: {
      row: { id: 'a3.2.t000000000042', at, source: 'tickets_closed', workspace: 'PA', ticket: 'PA-2', what: 'every ticket is closed · move it to Checking', read: 'ticket.get' },
      href: '/t/PA-2',
    },
    // A reply on a ticket the person filed opens its entry (R241).
    reply: { row: { id: 'e3.15', at, source: 'reply', workspace: 'PA', ticket: 'PA-60', object: 'e_1', actor: 'coord-1', entry_type: 'note', title: 'A print view', what: 'Layout B fits A4.', read: 'entry.get' }, href: '/t/PA-60#entry-e_1' },
    // An entry that mentions the person opens it too (BAT-67; R254).
    mention: { row: { id: 'e3.16', at, source: 'mention', workspace: 'PA', ticket: 'PA-61', object: 'e_2', actor: 'impl-1', entry_type: 'note', title: 'Export', what: '@pat, B fits.', read: 'entry.get' }, href: '/t/PA-61#entry-e_2' },
    replied: { row: { id: 'e3.18', at, source: 'replied', workspace: 'PA', ticket: 'PA-61', object: 'e_2', actor: 'impl-1', entry_type: 'note', title: 'Export', what: '@pat, B fits.', read: 'entry.get' }, href: '/t/PA-61#entry-e_2' },
    pickup_refused: { row: { id: 's9', at, source: 'pickup_refused', object: 'er_1', code: 'install_mismatch', count: 1, what: 'a pickup of the request from box-k was refused', read: 'enrolment.get' }, href: '/approve/er_1' },
    grant_used: { row: { id: 'e0.40', at, source: 'grant_used', workspace: 'PA', object: 'g_1', actor: 'coord-1', what: 'coord-1 used a grant', read: 'grant.get' }, href: '/w/PA/admin/grants' },
    workspace_made: { row: { id: 'e0.41', at, source: 'workspace_made', workspace: 'XA', object: 'wg_1', actor: 'coord-1', what: 'coord-1 made the workspace XA, Project A2, as you allowed (1 of 3)', read: 'workspace_grant.list' }, href: '/w/XA' },
    // An agent that a workspace's admin made opens on Team (BAT-322).
    agent_made: { row: { id: 'e0.42', at, source: 'agent_made', workspace: 'PA', object: 'rev-13', by: 'pat', what: 'pat made the agent rev-13 for PA; to undo it, disable the account', read: 'agent.get' }, href: '/team?open=rev-13' },
    // A refusal opens where a person can do what the agent tried: its connection, on Team.
    human_only_refused: { row: security('human_only_refused', 'human_only'), href: '/team?open=impl-1' },
    connection_mismatch: { row: security('connection_mismatch', 'connection_mismatch', 'ticket.get'), href: '/team?open=impl-1' },
  }

  it.each(Object.entries(sent))('%s', (_, { row, href }) => {
    expect(checkHref(row)).toBe(href)
  })

  // A step's detail that mentions the person opens its arc with that step's detail open (R390, R393).
  it('a mention in a step’s detail', () => {
    expect(checkHref({ id: 'e3.17', at, source: 'mention', workspace: 'PA', ticket: 'PA-62', object: 'i_2', actor: 'lead', entry_type: 'step', title: 'Receipts', what: '@pat, the wording is yours.', read: 'item.get' })).toBe('/t/PA-62#step-i_2')
  })

  it('maps every read a row names to a path, and a refusal by its operation', () => {
    const reads = new Set(Object.values(sent).map(({ row }) => row.read ?? ''))
    expect([...reads].sort()).toEqual(['', 'agent.get', 'decision.get', 'enrolment.get', 'entry.get', 'grant.get', 'item.get', 'item.list', 'ticket.get', 'wait.get', 'workspace_grant.list'])
    for (const { href } of Object.values(sent)) expect(href).toBeDefined()
    expect(
      Object.values(sent)
        .filter(({ row }) => !row.read)
        .map(({ row }) => row.operation),
    ).toEqual(['connection.get', 'ticket.get'])
  })

  it('leaves a row with too little to link linkless: no object, no ticket, no workspace', () => {
    expect(checkHref({ ...decided('default_applied'), object: undefined })).toBeUndefined()
    expect(checkHref({ ...sent.grant_used.row, workspace: undefined })).toBeUndefined()
    expect(checkHref({ ...sent.pickup_refused.row, object: undefined })).toBeUndefined()
    // A row from a workspace the viewer is not in keeps only its id, time and source.
    expect(checkHref({ id: 'e9.1', at, source: 'agent_answer', what: '' })).toBeUndefined()
  })
})

describe('a Not moved row names its ticket, what the agent did and where a person moves it on (R179, CB1-G8)', () => {
  const at = 1_700_000_000_000
  const row = (code: string): CheckRow => ({ id: 'e3.14', at, source: 'behind', workspace: 'PA', ticket: 'PA-2', actor: 'impl-1', code, what: `Not moved: ${code}`, read: 'ticket.get' })

  // Its title names the ticket by its key and its why is in the warning's tone (needs-3.html; BAT-104).
  it.each([
    // The one wording for a stale hand-off, everywhere (R389, R403); the row's key leads it.
    ['handoff_unmoved', 'impl-1 handed it off a day ago and nobody picked it up', 'Not moved for a day', undefined],
    ['items_settled_unmoved', 'impl-1 settled its items on PA-2 but did not move it', 'Not moved for a day: items settled but not moved', undefined],
    ['working_unmoved', "impl-1 worked on PA-2 but hasn't moved it", 'Not moved for a day', undefined],
    // Its row falls due at half the idle limit, not after a day (R313).
    ['claimed_unmoved', 'impl-1 holds PA-2 but has not moved it', 'Not moved: claimed, unmoved', ['it hears this on its next call']],
    ['items_untouched', 'impl-1 has not touched its items on PA-2', 'Not moved for a day: items untouched', ['it hears this on its next call']],
    ['approved_unmoved', 'impl-1 has not closed PA-2 since it was approved', 'Not moved for a day', undefined],
  ])('%s', (code, title, why, notes) => {
    expect(refusedWords(row(code))).toEqual({ title, why, tone: 'warn', notes, where: 'you can move it on PA-2' })
    expect(checkKey(row(code))).toBe('PA-2')
    expect(checkHref(row(code))).toBe('/t/PA-2')
  })

  it('approved_unmoved with something still to do says so, and asks for no close yet (BAT-187)', () => {
    expect(refusedWords({ ...row('approved_unmoved'), to_do: 1 })).toMatchObject({ title: 'impl-1 still has 1 to do on PA-2 since it was approved', why: 'Not moved for a day', where: 'you can see what is left on PA-2' })
  })

  it('approved_unmoved: two or more are one line, said of them all (BAT-269)', () => {
    const line: CheckRow = { ...row('approved_unmoved'), ticket: undefined, group: 'g3.approved_unmoved.a_1', count: 2, tickets: ['PA-2', 'PA-3'] }
    expect(groupWords(line)).toMatchObject({ title: 'impl-1 has not closed 2 tickets since they were approved', why: 'Not moved for a day' })
  })

  // A said-done row falls due after behind_check_after_h.said_done (no row while unset), not after a day (BAT-251).
  it('done_unmoved: the row and its group line say it was said done and not moved since, never "for a day"', () => {
    expect(refusedWords(row('done_unmoved'))?.why).toBe("Said it's done, not moved since")
    const line: CheckRow = { ...row('done_unmoved'), ticket: undefined, group: 'g3.done_unmoved.a_1', count: 2, tickets: ['PA-2', 'PA-3'] }
    expect(groupWords(line)?.why).toBe("Said it's done, not moved since")
  })

  it('a ticket stale too is one row: both reasons, and what a person can do when nobody is working on it (ui_check_stale_fold; R403)', () => {
    const stale = 1_700_000_000_000
    expect(refusedWords({ ...row('handoff_unmoved'), stale_at: stale })).toEqual({
      title: 'impl-1 handed it off a day ago and nobody picked it up',
      why: 'Not moved, and nothing has changed since: nobody is working on it',
      tone: 'warn',
      notes: undefined,
      where: 'you can pick it up, move it or reassign it, on PA-2',
    })
    expect(refusedWords({ ...row('items_settled_unmoved'), stale_at: stale })).toMatchObject({
      why: 'Not moved for a day: items settled but not moved; nothing has changed since: nobody is working on it',
      where: 'you can pick it up, move it or reassign it, on PA-2',
    })
  })

  it("names the agent and the state a worked-on ticket hasn't moved out of (R381)", () => {
    const r = { ...row('working_unmoved'), state: 'backlog', span_s: 26 * 3600 }
    expect(refusedWords(r, () => 'Backlog')).toMatchObject({ title: "impl-1 worked on PA-2 but hasn't moved it out of Backlog", why: 'Not moved for a day' })
  })

  it('says how long a claimed ticket has stood unmoved in its state while held, as needs-3.html words it (BAT-104)', () => {
    const r = { ...row('claimed_unmoved'), state: 'ready', span_s: 26 * 3600 }
    expect(refusedWords(r, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 26 h while held')
    expect(refusedWords({ ...r, span_s: 3 * 86400 }, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 3 d while held')
    // Hours below 48, days from 48 h.
    expect(refusedWords({ ...r, span_s: 48 * 3600 - 1 }, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 47 h while held')
    expect(refusedWords({ ...r, span_s: 48 * 3600 }, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 2 d while held')
    // Under an hour, in minutes: the row falls due at half the idle limit (R313).
    expect(refusedWords({ ...r, span_s: 300 }, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 5 min while held')
    expect(refusedWords({ ...r, span_s: 3599 }, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 59 min while held')
    expect(refusedWords({ ...r, span_s: 3600 }, () => 'Ready')?.why).toBe('claimed, unmoved: in Ready for 1 h while held')
  })
})

describe('refusedWords: a refused row says what the agent tried, on what, why, and where a person can do it (BAT-36)', () => {
  const at = 1_700_000_000_000
  const why = 'only a person can do this, in the web UI'
  const refused = (over: Partial<CheckRow>): CheckRow => ({ id: 's2026-01-02.a_1.human_only', at, source: 'human_only_refused', actor: 'coord-1', code: 'human_only', count: 1, what: '', ...over })

  it('words a person-only read of a connection, and links to the agent on Team', () => {
    const r = refused({ operation: 'connection.get' })
    expect(refusedWords(r)).toEqual({ title: "coord-1 tried to read a connection's details", why, where: 'you can on Team' })
    expect(checkHref(r)).toBe('/team?open=coord-1')
    expect(refusedWords(refused({ operation: 'connection.update' }))?.title).toBe("coord-1 tried to change a connection's permissions")
    expect(checkHref(refused({ operation: 'connection.update' }))).toBe('/team?open=coord-1')
  })

  it('names the object by its key and links to it', () => {
    const move = refused({ operation: 'ticket.transition', workspace: 'PA', ticket: 'PA-2' })
    expect(refusedWords(move)).toEqual({ title: 'coord-1 tried to move PA-2', why, where: 'you can on PA-2' })
    expect(checkHref(move)).toBe('/t/PA-2')
    const cfg = refused({ operation: 'config.change', workspace: 'PA' })
    expect(refusedWords(cfg)?.title).toBe("coord-1 tried to change PA's settings")
    expect(checkHref(cfg)).toBe('/w/PA/admin/config')
    // An object outside the viewer's workspaces is not on the row: the words name its kind.
    expect(refusedWords(refused({ operation: 'ticket.transition' }))).toEqual({ title: 'coord-1 tried to move a ticket', why, where: 'nothing to do' })
    expect(checkHref(refused({ operation: 'config.change' }))).toBeUndefined()
  })

  it('reads an operation not listed by its name, with no page: nothing to do', () => {
    const r = refused({ operation: 'widget.frobnicate' })
    expect(refusedWords(r)).toEqual({ title: 'coord-1 tried to call widget.frobnicate', why, where: 'nothing to do' })
    expect(checkHref(r)).toBeUndefined()
  })

  it('says only that it was refused when the row names no operation', () => {
    expect(refusedWords(refused({}))).toEqual({ title: 'coord-1 was refused', why, where: 'nothing to do' })
    expect(checkHref(refused({}))).toBeUndefined()
  })

  it('words a connection used from another address, and links to the agent on Team to revoke it', () => {
    const r = refused({ source: 'connection_mismatch', code: 'connection_mismatch', operation: 'needs.get' })
    const where = 'if that was not coord-1, revoke its connection on Team'
    expect(refusedWords(r)).toEqual({ title: 'coord-1 tried to read the Dashboard from another address', why: 'its connection works only from the address and host it is bound to', where })
    expect(checkHref(r)).toBe('/team?open=coord-1')
    expect(refusedWords({ ...r, operation: undefined })?.title).toBe("coord-1's connection was used from another address")
  })

  it('gives a refused pickup its why; a code with no words shows the code', () => {
    const pickup: CheckRow = { id: 's9', at, source: 'pickup_refused', object: 'er_1', code: 'enrolment_denied', what: 'a pickup of the request from box-k was refused', read: 'enrolment.get' }
    expect(refusedWords(pickup)).toEqual({ title: 'a pickup of the request from box-k was refused', why: 'the request was denied' })
    expect(refusedWords({ ...pickup, code: 'install_mismatch' })?.why).toBe('refused: install_mismatch')
    expect(refusalWhy(undefined)).toBe('refused')
  })

  it('leaves every other row alone', () => {
    expect(refusedWords({ id: 'e3.10', at, source: 'default_applied', workspace: 'PA', object: 'PA-D7', what: 'Which coupon table?', read: 'decision.get' })).toBeUndefined()
  })
})

describe('Check and FYI markers (P-15)', () => {
  const c = (id: string, at: number, ws = 'PA', what = 'x'): CheckRow => ({ id, at, source: 'default_applied', workspace: ws, what })
  it('moves Check’s marker to the last row shown, never past it', () => {
    expect(checkMarker([c('e1.4', 10), c('e1.9', 30), c('e2.2', 20)])).toEqual({ at: 30, id: 'e1.9' })
    expect(checkMarker([])).toBeUndefined()
  })
  it('takes the row from a workspace the viewer is not in with the others (DC-G1)', () => {
    const away: CheckRow = { id: 'e7.3', at: 40, source: 'agent_answer', what: '' }
    expect(elsewhereRow(away)).toBe(true)
    expect(checkMarker([c('e1.4', 10), away])).toEqual({ at: 40, id: 'e7.3' })
  })
  it('moves each workspace’s FYI marker to its last row shown', () => {
    expect(fyiMarkers([c('e1.4', 10, 'PA'), c('e1.9', 30, 'PA'), c('e2.2', 20, 'PB'), { id: 's1', at: 5, source: 'moot', what: '' }])).toEqual([
      { workspace: 'PA', seq: 9 },
      { workspace: 'PB', seq: 2 },
    ])
  })
})

describe('afterOf', () => {
  it('sends the heads the read saw as event.list’s after', () => {
    expect(afterOf({ PB: 77, PA: 1131 })).toBe('PA:1131,PB:77')
    expect(afterOf(undefined)).toBe('')
  })
})

describe('a Review row (ui_needs_review_row)', () => {
  const now = Date.UTC(2026, 10, 4, 12, 0)
  const h = 3_600_000
  const label = (k: string) => ({ 'in-review': 'In review', review: 'Review' })[k] ?? k
  it('says when it goes stale within a day or once past, how long in its state, and whose it is (needs-3.html)', () => {
    expect(reviewWords({ due_at: now + 4 * h, since: now - 68 * h, state: 'in-review', owed_by: 'role:reviewer', by: 'impl-1' }, now, label)).toEqual({ stale: 'Stale in 4 h', age: 'in review 2 d', whose: 'for reviewer' })
    expect(reviewWords({ due_at: now + 48 * h, since: now - 24 * h, state: 'in-review', by: 'impl-2' }, now, label)).toEqual({ stale: undefined, age: 'in review 1 d', whose: 'for you, from impl-2' })
    expect(reviewWords({ due_at: now - 2 * h, overdue: true, since: now - 74 * h, state: 'review' }, now, label)).toEqual({ stale: 'Stale for 2 h', age: 'in Review 3 d', whose: 'for you' })
  })
  it('waits on anyone here when its owed_by is any_human, never on you (ui_review_anyone; R233)', () => {
    expect(reviewWords({ due_at: now + 48 * h, since: now - 24 * h, state: 'in-review', owed_by: 'any_human', by: 'impl-1' }, now, label).whose).toBe('for anyone here, from impl-1')
    expect(reviewWords({ due_at: now + 48 * h, since: now - 24 * h, state: 'in-review', owed_by: 'any_human' }, now, label).whose).toBe('for anyone here')
  })
})

describe('a claim’s Check row says what happened to an agent’s claim, on what, why, and where to act (ui_check_claim_words, needs-3.html)', () => {
  const at = Date.UTC(2026, 10, 4, 12, 0)
  const label = (k: string) => ({ 'in-progress': 'Doing' })[k] ?? k
  const row = (r: Partial<CheckRow>): CheckRow => ({ id: 'x', at, workspace: 'PA', read: 'ticket.get', what: '', source: 'stale', ...r })
  it('a takeover by force, in the danger’s tone, with its reason', () => {
    expect(refusedWords(row({ source: 'claim_forced', ticket: 'PA-19', actor: 'impl-2', by: 'ops', reason: 'Ships today.', progress_at: at - 4 * 60_000 }), label)).toEqual({
      title: 'ops took over PA-19 from impl-2, your agent',
      why: 'forced: impl-2 was still renewing, with progress 4 min before',
      tone: 'danger',
      notes: ['“Ships today.”'],
      where: 'you can see both on PA-19',
    })
  })
  it('stranded by an ended session, stopped at 8 hours, and stale, in the warning’s tone', () => {
    expect(refusedWords(row({ source: 'claim_stranded', ticket: 'PA-11', actor: 'impl-4', state: 'in-progress', code: 'abandoned' }), label)).toMatchObject({ title: 'impl-4 ended its session still holding PA-11', why: 'stranded in Doing', tone: 'warn', where: 'you can claim it or hand it on, on PA-11' })
    // One whose claim ran out, with no way back to ready (BAT-239).
    expect(refusedWords(row({ source: 'claim_stranded', ticket: 'PA-12', actor: 'impl-4', state: 'in-progress', code: 'lease' }), label)).toMatchObject({ title: 'impl-4’s claim on PA-12 ran out, and it stays', why: 'stranded in Doing', tone: 'warn', where: 'you can claim it or hand it on, on PA-12' })
    expect(refusedWords(row({ source: 'claim_stopped', ticket: 'PA-5', actor: 'impl-3', code: 'no_change' }), label)).toEqual({
      title: 'impl-3 was stopped on PA-5',
      why: '8 hours with no change to PA-5, so its claim ended',
      tone: 'warn',
      notes: ['it may start again once someone changes PA-5'],
      where: 'you can edit its summary or hand it on, on PA-5',
    })
    expect(refusedWords(row({ source: 'stale', ticket: 'PA-8', actor: 'impl-1', state: 'in-progress', span_s: 259_200, what: 'PA-8 has not changed in 3 days, and nobody is working on it' }), label)).toEqual({
      title: 'PA-8 has not changed in 3 days',
      // "Nobody is working on it", wherever Check says it (R403).
      why: 'assigned to impl-1, and nobody is working on it',
      tone: 'warn',
      where: 'you can ask impl-1 or pick it up, on PA-8',
    })
  })

  it('a stale row says its span from span_s, as the board’s badge does, never from the server’s words (ui_stale_span; R233)', () => {
    const stale = row({ source: 'stale', ticket: 'PA-8', actor: 'impl-1', state: 'in-progress', what: 'PA-8 has not changed in 24 hours, and nobody is working on it' })
    expect(refusedWords({ ...stale, span_s: 14_400 }, label)?.title).toBe('PA-8 has not changed in 4 h')
    expect(refusedWords({ ...stale, span_s: 86_400 }, label)?.title).toBe('PA-8 has not changed in 1 day')
  })
})

describe("checkHref: a mention in a document's comment opens the document at that comment (R329)", () => {
  it('links /w/:ws/docs/:key#comment-<id>, and the document alone without the comment', () => {
    const row: CheckRow = { id: 'e3.20', at: 1_700_000_000_000, source: 'mention', workspace: 'PA', ticket: 'PA-12', object: 'dc_4', actor: 'pat', entry_type: 'doc_comment', title: 'Guest checkout', what: '@lead, which address?', read: 'doc.read' }
    expect(checkHref(row)).toBe('/w/PA/docs/PA-12#comment-dc_4')
    expect(checkHref({ ...row, object: undefined })).toBe('/w/PA/docs/PA-12')
    expect(checkHref({ ...row, workspace: undefined })).toBe('/w/PA/docs/PA-12#comment-dc_4')
  })
})
