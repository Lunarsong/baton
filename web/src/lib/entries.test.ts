import { AUTOMATIC } from '../ui/picker/types'
import { describe, expect, it } from 'vitest'
import type { EntryRow } from '../api/types'
import { ACTIVITY_CHIPS, answeredBy, answeredQuestions, answerShown, appendBody, checkEntry, chipOf, drawnCollapsed, emptyDraft, filterQuery, groupStream, mayMake, moveCandidates, moveWhoText, NO_FILTERS, questionsAnswered, questionsToMe, runText, timeline, whyText } from './entries'
import { clock } from './format'
import { verifiedFix } from './summary'

let n = 0
function row(over: Partial<EntryRow> = {}): EntryRow {
  n++
  return { id: `e_${String(n).padStart(26, '0')}`, type: 'note', state: 'current', version: 1, seq: n, created_at: n, author: 'impl-1', author_kind: 'agent', excerpt: `entry ${n}`, ...over }
}
const gone = (reason: 'superseded' | 'withdrawn' | 'aged' = 'superseded') => row({ state: reason === 'aged' ? 'current' : reason, why: { reason, at: 1, by: reason === 'superseded' ? 'e_X' : undefined } })

describe('groupStream (ui_collapsed_runs)', () => {
  it('groups three or more collapsed entries in a row, and leaves shorter runs as lines', () => {
    const a = row()
    const runOf3 = [gone(), gone('withdrawn'), gone('aged')]
    const b = row()
    const pair = [gone(), gone()]
    const items = groupStream([a, ...runOf3, b, ...pair])
    expect(items.map((i) => i.kind)).toEqual(['entry', 'run', 'entry', 'entry', 'entry'])
    const run = items[1]
    expect(run.kind === 'run' && run.rows).toEqual(runOf3)
    expect(runText(runOf3)).toBe('1 superseded, 1 withdrawn, 1 older than 14 days')
  })
})

describe('checkEntry (ui_verified_needs_evidence)', () => {
  it('asks for evidence before a verified entry is sent', () => {
    const d = { ...emptyDraft('note'), body: 'All runs pass.', confidence: 'verified' as const }
    expect(checkEntry(d).evidence).toBe(verifiedFix)
    expect(checkEntry({ ...d, evidence: 'https://ci.example.org/runs/1' })).toEqual({})
  })
})

describe('checkEntry', () => {
  it("needs each type's own fields", () => {
    expect(checkEntry(emptyDraft('note')).body).toBe('Write the entry.')
    expect(Object.keys(checkEntry({ ...emptyDraft('handoff') }))).toEqual(['stopped_at'])
    expect(Object.keys(checkEntry({ ...emptyDraft('evidence'), body: 'x' }))).toEqual(['evidence_key'])
    expect(Object.keys(checkEntry({ ...emptyDraft('question'), body: 'x' }))).toEqual(['addressee'])
    expect(checkEntry({ ...emptyDraft('question'), body: 'x', addressee: 'role:reviewer' })).toEqual({})
    expect(Object.keys(checkEntry({ ...emptyDraft('finding'), body: 'x' }))).toEqual(['severity'])
    expect(checkEntry({ ...emptyDraft('handoff'), stopped_at: 'x', next: 'a\nb\nc\nd\ne' }).next).toBe('At most 4 next steps.')
  })
  it('counts the body in bytes of UTF-8: 16,384 at most', () => {
    expect(checkEntry({ ...emptyDraft('note'), body: '検'.repeat(5461) })).toEqual({})
    expect(checkEntry({ ...emptyDraft('note'), body: '検'.repeat(5462) }).body).toBe('2 bytes over the limit of 16,384 bytes.')
  })
})

describe('appendBody (ui_entry_type_fields)', () => {
  it("sends only the type's own fields, under fields", () => {
    const d = { ...emptyDraft('finding'), body: 'Zero lines round to -0.00.', severity: 'blocker', at: 'checkout/totals.go:88', addressee: 'lead', stopped_at: 'left over' }
    expect(appendBody(d)).toEqual({ type: 'finding', body: 'Zero lines round to -0.00.', fields: { severity: 'blocker', at: 'checkout/totals.go:88' } })
    const h = { ...emptyDraft('handoff'), stopped_at: 'F3 fixed.', next: 'Re-check F3\n\n', branch: 'fix/totals', paths: 'checkout/totals.go', severity: 'major' }
    expect(appendBody(h)).toEqual({ type: 'handoff', fields: { stopped_at: 'F3 fixed.', next: ['Re-check F3'], work: { branch: 'fix/totals', paths: ['checkout/totals.go'] } } })
    expect(appendBody({ ...emptyDraft('note'), body: 'x', evidence_key: 'k' })).toEqual({ type: 'note', body: 'x' })
  })
})

describe('mayMake (ui_entry_moves_allowed)', () => {
  const me = { handle: 'lead', access: 'admin', roles: ['owner'] }
  it('offers a move to those its who_can names, and not to others', () => {
    // Withdraw and accepting an answer: the author alone.
    expect(mayMake({ actors: ['lead'] }, me)).toBe(true)
    expect(mayMake({ actors: ['impl-1'] }, me)).toBe(false)
    // Decline and supersede: any human, besides the author.
    expect(mayMake({ kind: 'human', actors: ['impl-1'] }, me)).toBe(true)
    expect(mayMake({ kind: 'human', actors: ['impl-1'], roles: ['reviewer'] }, me)).toBe(true)
    expect(mayMake({ kind: 'agent', actors: ['impl-1'] }, me)).toBe(false)
    // Resolve: any writer.
    expect(mayMake({ access: ['admin', 'member', 'agent'], actors: [] }, me)).toBe(true)
    expect(mayMake({ access: ['admin', 'member', 'agent'], actors: [] }, { ...me, access: 'viewer' })).toBe(false)
    expect(mayMake({ kind: 'human', access: ['admin'], actors: [] }, { ...me, access: 'member' })).toBe(false)
    // Roles named.
    expect(mayMake({ roles: ['reviewer'], actors: [] }, me)).toBe(false)
    expect(mayMake({ roles: ['owner'], actors: [] }, me)).toBe(true)
  })
})

describe('words', () => {
  it('says why an entry collapsed', () => {
    expect(whyText({ why: { reason: 'superseded', by: 'e_X', at: 1 } })).toBe('superseded by')
    expect(whyText({ why: { reason: 'declined', actor: 'rev-1', at: 1 } })).toBe('declined by rev-1')
    expect(whyText({ why: { reason: 'before_handoff', by: 'e_H', at: 1 } })).toBe('older than the last hand-off')
    expect(whyText({ why: { reason: 'overridden', by: 'e_O', at: 1 } })).toBe('overridden by')
    // R209: a question closed with its ticket names who moved the ticket,
    // the state it moved to and when.
    const at = new Date(2026, 10, 4, 14, 40).getTime()
    expect(whyText({ why: { reason: 'closed', actor: 'lead', state: 'done', at } }, at + 60_000)).toBe('closed with the ticket when lead moved it to done · 14:40')
    expect(whyText({ why: { reason: 'closed', actor: 'lead', state: 'wont-fix', at } }, at + 60_000, () => "Won't fix")).toBe("closed with the ticket when lead moved it to Won't fix · 14:40")
    expect(whyText({ why: { reason: 'closed', at } }, at + 60_000)).toBe('closed with the ticket · 14:40')
    // On another day: its day, as every time on a ticket says it (dayClock).
    expect(whyText({ why: { reason: 'closed', at } }, new Date(2026, 10, 20, 9, 0).getTime())).toBe('closed with the ticket · 4\u00a0Nov')
    expect(runText([row({ type: 'question', state: 'closed', why: { reason: 'closed', at: 1 } }), row({ type: 'question', state: 'closed', why: { reason: 'closed', at: 1 } })])).toBe('2 closed with the ticket')
    expect(whyText({ why: { reason: 'reclassified', actor: 'lead', at: 1 } })).toBe('reclassified by lead: its answer is out of force')
  })
  it('reads all entries by default, 20 a page', () => {
    expect(filterQuery(NO_FILTERS)).toEqual({ type: undefined, state: 'all', author_kind: undefined, confidence: undefined, cursor: undefined, limit: 20 })
    expect(filterQuery({ types: ['finding'], state: 'open', author_kind: 'agent', confidence: 'verified' }, 'c1')).toMatchObject({ type: ['finding'], state: 'open', author_kind: 'agent', confidence: 'verified', cursor: 'c1' })
  })
})

describe('a reply (ui_reply_target)', () => {
  const reply = { ...emptyDraft('note', '', 'e_f1'), body: 'Reproduced.' }
  it('sends what it answers, as a note alone, and keeps it for a note again', () => {
    expect(appendBody(reply)).toEqual({ type: 'note', body: 'Reproduced.', fields: { target: 'e_f1' } })
    const status = { ...reply, type: 'status' as const }
    expect(appendBody(status)).toEqual({ type: 'status', body: 'Reproduced.' })
    expect(appendBody({ ...status, type: 'note' })).toEqual(appendBody(reply))
  })
  it('is no note that was an answer: a question’s target stays the answer’s', () => {
    expect(appendBody({ ...emptyDraft('answer', 'e_q1'), body: 'Yes.', type: 'note' })).toEqual({ type: 'note', body: 'Yes.' })
    expect(appendBody({ ...reply, type: 'answer', target: 'e_q1' }).fields).toEqual({ target: 'e_q1' })
  })
})

describe('timeline (ui_thread_answers; R121b)', () => {
  it('is oldest first, each answer an item of its own at its time, which its question leads to', () => {
    const q = row({ type: 'question', state: 'answered' })
    const note = row()
    const a1 = row({ type: 'answer', target: q.id, author: 'lead', author_kind: 'human', why: { reason: 'reply', by: 'x', at: 5 } })
    const a2 = row({ type: 'answer', target: q.id })
    q.why = { reason: 'answered', by: a2.id, at: 4 }
    const orphan = row({ type: 'answer', target: 'e_not_loaded' })
    // entry.list's order: newest first.
    const t = timeline([orphan, a2, note, a1, q])
    expect(t.rows.map((r) => r.id)).toEqual([q.id, a1.id, note.id, a2.id, orphan.id])
    expect(t.replies.get(q.id)?.map((r) => r.id)).toEqual([a1.id, a2.id])
    expect(t.replies.has('e_not_loaded')).toBe(false)
    // "2 answers" leads to the one that closed the question, else the first.
    expect(answerShown(q, t.replies.get(q.id)!)?.id).toBe(a2.id)
    expect(answerShown(row({ type: 'question' }), t.replies.get(q.id)!)?.id).toBe(a1.id)
    // The answered question with an answer in the timeline is drawn whole, not as a line.
    expect(drawnCollapsed(q, t.replies)).toBe(false)
    expect(drawnCollapsed(gone(), t.replies)).toBe(true)
  })
})

describe('the activity chips', () => {
  it('name the chip a filter makes; Questions shows the answers too', () => {
    expect(ACTIVITY_CHIPS.map((c) => c.label)).toEqual(['All', 'Notes', 'Questions', 'Findings', 'Evidence'])
    expect(chipOf([])).toBe('all')
    expect(chipOf(['answer', 'question'])).toBe('question')
    expect(chipOf(['finding'])).toBe('finding')
    expect(chipOf(['status'])).toBe('')
  })
})

describe('moveWhoText', () => {
  it('says who may make a move', () => {
    expect(moveWhoText({ actors: ['rev-1'] })).toBe('Only rev-1.')
    expect(moveWhoText({ kind: 'human', actors: ['rev-1'] })).toBe('Any human or rev-1.')
    expect(moveWhoText({ kind: 'human', actors: ['rev-1'], roles: ['reviewer', 'owner'] })).toBe('Any human or role reviewer or owner or rev-1.')
    expect(moveWhoText({ access: ['admin', 'member', 'agent'], actors: [] })).toBe('Anyone with access admin, member or agent.')
  })
})

describe('moveCandidates (ui_entry_move_candidates)', () => {
  it('offers only what the server accepts: a newer entry that stands, a restatement, an entry since a question by someone else', () => {
    const older = row({ type: 'note' })
    const finding = row({ type: 'finding', state: 'open', author: 'rev-1' })
    const note = row({ type: 'note' })
    const withdrawn = row({ type: 'finding', state: 'withdrawn' })
    const restated = row({ type: 'finding', state: 'open' })
    const rows = [older, finding, note, withdrawn, restated]
    const ids = (xs: { id: string }[]) => xs.map((x) => x.id)
    expect(ids(moveCandidates('resolved', finding, rows))).toEqual([note.id, restated.id])
    expect(ids(moveCandidates('superseded', finding, rows))).toEqual([restated.id])
    expect(ids(moveCandidates('superseded', older, rows))).toEqual([finding.id, note.id, withdrawn.id, restated.id])
    // What answered a question (R209 item 2): any entry since it, of any
    // type, by anyone but its asker, not withdrawn; never one before it.
    const before = row({ type: 'note', author: 'lead' })
    const q = row({ type: 'question', state: 'open', author: 'impl-1' })
    const own = row({ type: 'answer', author: 'impl-1' })
    const theirs = row({ type: 'answer', author: 'lead' })
    const done = row({ type: 'status', author: 'lead', excerpt: 'Done.' })
    const takenBack = row({ type: 'note', author: 'rev-1', state: 'withdrawn' })
    const said = row({ type: 'note', author: 'rev-1' })
    expect(ids(moveCandidates('answered', q, [before, q, own, theirs, done, takenBack, said]))).toEqual([theirs.id, done.id, said.id])
  })
})

describe('an answered question’s line and its answer’s head (replies-mark.html)', () => {
  const t = (h: number, m: number) => new Date(2026, 10, 4, h, m).getTime()
  const now = t(14, 30)
  it('names what answered it by author, type and time, and who marked it when that is someone else', () => {
    const note = row({ type: 'note', author: 'impl-2', created_at: t(13, 24) })
    const q = row({ type: 'question', state: 'answered', author: 'lead', why: { reason: 'answered', by: note.id, actor: 'lead', at: t(14, 22) } })
    expect(answeredBy(q, note, now)).toEqual({ name: `impl-2’s note of ${clock(t(13, 24))}`, marked: `marked by lead, ${clock(t(14, 22))}` })
    // Its author marked it (an answer, or Mark answered by the one asked): no "marked by".
    expect(answeredBy({ why: { ...q.why!, actor: 'impl-2' } }, note, now)).toEqual({ name: `impl-2’s note of ${clock(t(13, 24))}`, marked: undefined })
    // The answering entry is not in the stream: who marked it still shows.
    expect(answeredBy(q, undefined, now)).toEqual({ name: undefined, marked: `marked by lead, ${clock(t(14, 22))}` })
    expect(answeredBy(gone(), note, now)).toEqual({})
    // A note from another day, marked on another day: each time with its day, as the bar says it (dayClock).
    const old = row({ type: 'note', author: 'impl-2', created_at: new Date(2026, 9, 20, 9, 5).getTime() })
    expect(answeredBy({ why: { ...q.why!, by: old.id, at: t(14, 22) - 2 * 86_400_000 } }, old, now)).toEqual({ name: 'impl-2’s note of 20\u00a0Oct', marked: `marked by lead, Mon\u00a0${clock(t(14, 22))}` })
  })

  it('maps each answering entry to the question it answered', () => {
    const note = row({ type: 'note', author: 'impl-2' })
    const q = row({ type: 'question', state: 'answered', why: { reason: 'answered', by: note.id, at: 1 } })
    const open = row({ type: 'question', state: 'open' })
    const m = answeredQuestions([note, q, open, gone()])
    expect([...m.entries()].map(([k, v]) => [k, v.id])).toEqual([[note.id, q.id]])
  })
})

describe('questionsToMe (ui_answer_to_me)', () => {
  it('keeps the open questions that ask the writer, oldest first, never the writer’s own', () => {
    const toLead = row({ type: 'question', state: 'open', author: 'impl-2', addressee: 'lead' })
    const toRole = row({ type: 'question', state: 'open', author: 'impl-1', addressee: 'role:reviewer' })
    const toAny = row({ type: 'question', state: 'open', author: 'impl-1', addressee: 'any_human' })
    const own = row({ type: 'question', state: 'open', author: 'lead', addressee: 'any_human' })
    const toOther = row({ type: 'question', state: 'open', author: 'impl-1', addressee: 'rev-1' })
    const otherRole = row({ type: 'question', state: 'open', author: 'impl-1', addressee: 'role:owner' })
    const answered = row({ type: 'question', state: 'answered', author: 'impl-2', addressee: 'lead' })
    const qs = [toAny, answered, own, toOther, toLead, otherRole, toRole]
    expect(questionsToMe(qs, { handle: 'lead', roles: ['reviewer'] }).map((q) => q.id)).toEqual([toLead.id, toRole.id, toAny.id])
    expect(questionsToMe(qs, { handle: 'lead', roles: [] }).map((q) => q.id)).toEqual([toLead.id, toAny.id])
  })
})

describe('a question at Automatic (BAT-225)', () => {
  it('passes the check and sends assign auto with no addressee', () => {
    const d = { ...emptyDraft('question'), body: 'Which layout ships?', addressee: AUTOMATIC }
    expect(checkEntry(d).addressee).toBeUndefined()
    expect(appendBody(d).fields).toEqual({ assign: 'auto' })
  })
})

describe('questionsAnswered', () => {
  it('offers a question that names no one to whoever writes here but its asker (BAT-310)', () => {
    const unnamed = row({ type: 'question', state: 'open', author: 'impl-2' })
    const toOther = row({ type: 'question', state: 'open', author: 'impl-2', addressee: 'rev-1' })
    const note = row({ author: 'lead' })
    const of = (viewer: Parameters<typeof questionsAnswered>[2]) => questionsAnswered(note, [unnamed, toOther], viewer).map((q) => q.id)
    expect(of({ handle: 'lead', access: 'member', roles: [] })).toEqual([unnamed.id])
    expect(of({ handle: 'sam', access: 'viewer', roles: [] })).toEqual([])
  })

  it('offers the viewer’s own note that replies to an entry only the question it replies to (BAT-78)', () => {
    const [asked, other] = [row({ type: 'question', state: 'open', author: 'impl-2' }), row({ type: 'question', state: 'open', author: 'impl-2' })]
    const of = (viewer: string) => questionsAnswered(row({ author: 'lead', target: asked.id }), [asked, other], { handle: viewer, access: 'member', roles: [] }).map((q) => q.id)
    expect(of('lead')).toEqual([asked.id])
    expect(of('sam')).toEqual([asked.id, other.id])
  })
})
