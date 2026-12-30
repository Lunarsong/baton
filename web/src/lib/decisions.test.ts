import { describe, expect, it } from 'vitest'
import type { ProblemDoc } from '../api/client'
import type { DecisionAnswerBatchResult, DecisionKind, DecisionRow, DecisionView } from '../api/types'
import {
  allInForceNote,
  askedByYouTo,
  answerBody,
  askedWhom,
  gatherInForce,
  leavesAllInForce,
  unrelatedFields,
  contextHeading,
  defaultNote,
  defaultText,
  elsewhereText,
  emptyOnScreen,
  firstTab,
  tabAfterRead,
  batchBody,
  batchSummary,
  blockMoreText,
  blockRows,
  decisionActions,
  deadlineProblem,
  deadlineText,
  delayText,
  nextWaiting,
  doneText,
  draftProblem,
  draftSummary,
  earliestDeadline,
  humanAddressee,
  isDecisionKey,
  liveMark,
  lintFixes,
  lintSegments,
  delegationText,
  newDraft,
  orderQueue,
  outcomeOf,
  PendingSend,
  pickOption,
  purposeOf,
  resultsByCard,
  SEED_KINDS,
  sendBlocked,
  sendingText,
  setMode,
  splitQueue,
  asksAnswer,
  leanWords,
  stricterKinds,
  strictOrder,
  undoWindowMs,
  UNDO_MS,
  whoAnswersText,
  wsOfDecision,
  cutText,
  ruleText,
  toLocalInput,
  fromLocalInput,
  parseTicketKeys,
  sendingWhat,
  tabWhy,
  TAB_WHY,
  unansweredText,
  urgencyTone,
  type Clock,
  type LintMatch,
  type Viewer,
} from './decisions'

describe('tabWhy', () => {
  const answer = { waiting_for: 'answer' } as Pick<DecisionRow, 'waiting_for' | 'asked'>
  const lean = { waiting_for: 'lean' } as Pick<DecisionRow, 'waiting_for' | 'asked'>
  const asked = { waiting_for: 'answer', asked: true } as Pick<DecisionRow, 'waiting_for' | 'asked'>
  it('the Decide tab says an answer, a lean, or both, as its rows ask (R406 part 4)', () => {
    expect(tabWhy('decide', [answer])).toBe(TAB_WHY.decide)
    expect(tabWhy('decide', [])).toBe(TAB_WHY.decide)
    expect(tabWhy('decide', [lean, asked])).toBe('Decisions that ask your view. Lean toward an option and say why in a line; whoever it asks decides.')
    expect(tabWhy('decide', [answer, lean])).toMatch(/^Decisions waiting for your answer, and decisions that ask your view\. .*lean toward an option and say why in a line\.$/)
    expect(tabWhy('ratify', [lean])).toBe(TAB_WHY.ratify)
  })
})

describe('asking several (R406)', () => {
  it('the kind title names each it is addressed to', () => {
    const k = { name: 'technical', roles: [], answerable_by: ['role:implementer'] } as unknown as Parameters<typeof whoAnswersText>[0]
    expect(whoAnswersText(k, ['rev-1', 'lead'])).toBe('humans only, any human member (it is addressed to rev-1 and lead)')
    expect(whoAnswersText(k, 'lead')).toBe('humans only, any human member (it is addressed to lead)')
  })
  it('the asked-by-you badge reads the viewer’s part', () => {
    expect(askedByYouTo(['lead', 'role:designer'], 'ines')).toBe('to your role')
    expect(askedByYouTo(['lead', 'role:designer'], 'lead')).toBe('to you')
    expect(askedByYouTo(['role:owner'], 'lead')).toBe('to your role')
    expect(askedByYouTo(['any_human'], 'lead')).toBe('to any human')
  })
})

const options = [
  { key: 'A', label: 'Discount first', trade_off: 'Matches the terms page' },
  { key: 'B', label: 'Gift card first', trade_off: 'Simpler; contradicts the terms' },
]

// Words a phone sends: combining marks, CRLF, a zero-width space, emoji, and
// space at either end, none of which may be changed on the way.
const hostile = '  A, but list the discount\r\nabove the gift card: Cafe\u0301 \u200b👍🏽 \t'

describe('newDraft (ui_no_preselect)', () => {
  it('marks the recommendation but chooses nothing: Send waits for a choice', () => {
    const d = newDraft({ recommendation: { option: 'A' } })
    expect(d.mode).toBe('')
    expect(d.option).toBe('')
    expect(draftProblem(d, options)).toBe('Choose an option, or answer another way.')
    expect(draftProblem(d, options, 'final')).toBe('Choose an option.')
  })
  it('chooses nothing for a final either', () => {
    expect(newDraft({ recommendation: { option: 'B' } }, 'final').option).toBe('')
  })
})

describe('newDraft', () => {
  it('a ratification card needs no choice', () => {
    const d = newDraft({ recommendation: { option: 'A' } }, 'ratify')
    expect(d.mode).toBe('ratify')
    expect(draftProblem(d, options)).toBe('')
    expect(answerBody(d, 3)).toEqual({ kind: 'ratify', expected_version: 3 })
  })
})

describe('answerBody (ui_answer_verbatim)', () => {
  it("sends a change's words and comment byte for byte", () => {
    const d = { ...setMode(pickOption(newDraft({}), 'A'), 'change'), text: hostile, comment: '\r\nCheck the email receipt too.  ' }
    const b = answerBody(d, 1)
    expect(b).toEqual({ kind: 'change', option: 'A', text: hostile, comment: '\r\nCheck the email receipt too.  ', expected_version: 1 })
    expect(new TextEncoder().encode(b.text!)).toEqual(new TextEncoder().encode(hostile))
  })
  it("sends other's words, a final's reasoning and an override's words as typed", () => {
    expect(answerBody({ ...newDraft({}), mode: 'other', text: hostile }, 2).text).toBe(hostile)
    const fin = answerBody({ ...pickOption(newDraft({}), 'B', 'final'), reasoning: hostile, evidence: 'https://ci.example.org/runs/1\ne_01ABC' }, 2)
    expect(fin).toMatchObject({ kind: 'final', option: 'B', reasoning: hostile, evidence: [{ url: 'https://ci.example.org/runs/1' }, { entry: 'e_01ABC' }] })
    const ov = answerBody({ ...setMode(newDraft({}), 'override'), option: 'B', text: hostile, comment: ' ' }, 4)
    expect(ov).toEqual({ kind: 'override', option: 'B', text: hostile, comment: ' ', expected_version: 4 })
  })
})

describe('answerBody', () => {
  it("sends only the kind's own members, and no comment when none was typed", () => {
    expect(answerBody(pickOption(newDraft({}), 'A'), 1)).toEqual({ kind: 'option', option: 'A', expected_version: 1 })
    expect(answerBody({ ...setMode(newDraft({}), 'delegate'), delegateTo: 'role:reviewer', text: 'left over' }, 1)).toEqual({ kind: 'delegate', delegate_to: 'role:reviewer', expected_version: 1 })
    expect(answerBody({ ...setMode(newDraft({}), 'other'), option: 'A', text: 'x' }, 1)).toEqual({ kind: 'other', text: 'x', expected_version: 1 })
  })
  it('keeps the option a change is tied to when another is picked', () => {
    const d = pickOption({ ...setMode(pickOption(newDraft({}), 'A'), 'change'), text: 'words' }, 'B')
    expect(d).toMatchObject({ mode: 'change', option: 'B', text: 'words' })
  })
})

describe('draftProblem', () => {
  it('asks for what each kind needs', () => {
    expect(draftProblem({ ...setMode(newDraft({}), 'change') }, options)).toBe('Choose the option your change is to.')
    expect(draftProblem({ ...setMode(pickOption(newDraft({}), 'A'), 'change'), text: ' \u200b ' }, options)).toBe('Write the change.')
    expect(draftProblem({ ...setMode(newDraft({}), 'other') }, options)).toBe('Write your answer.')
    // Round 3, R3-18: one verb, hand.
    expect(draftProblem({ ...setMode(newDraft({}), 'delegate') }, options)).toBe('Choose who to hand it to.')
    expect(draftProblem({ ...pickOption(newDraft({}), 'A', 'final'), reasoning: 'Covers every case.' }, options)).toBe('Give at least one piece of evidence: a web address or an entry id.')
    expect(draftProblem({ ...pickOption(newDraft({}), 'A'), comment: 'é'.repeat(2049) }, options)).toBe('The comment is 2 bytes over the limit of 4,096 bytes.')
    expect(draftProblem(pickOption(newDraft({}), 'Z'), options)).toBe('Choose an option.')
  })
})

describe('purposeOf', () => {
  it('reads what a queue row waits for', () => {
    expect(purposeOf({ state: 'answered', waiting_for: 'ratify' })).toBe('ratify')
    expect(purposeOf({ state: 'delegated', waiting_for: 'final' })).toBe('final')
    expect(purposeOf({ state: 'open' })).toBe('answer')
  })
})

/** A clock the test moves by hand. */
function fakeClock() {
  let now = 1_000
  let timers: { at: number; fn: () => void; id: number }[] = []
  let id = 0
  const c: Clock & { advance(ms: number): void } = {
    now: () => now,
    set: (fn, ms) => {
      timers.push({ at: now + ms, fn, id: ++id })
      return id
    },
    clear: (t) => {
      timers = timers.filter((x) => x.id !== t)
    },
    advance(ms: number) {
      now += ms
      const due = timers.filter((x) => x.at <= now)
      timers = timers.filter((x) => x.at > now)
      for (const x of due) x.fn()
    },
  }
  return c
}

describe('PendingSend (ui_undo_window)', () => {
  it('sends only when the 10 s window ends, and undo stops it', () => {
    const clock = fakeClock()
    let sent = 0
    const p = new PendingSend(() => sent++, undoWindowMs(undefined), clock)
    p.start()
    expect(p.waiting).toBe(true)
    clock.advance(9_999)
    expect(sent).toBe(0)
    expect(sendingText(p.left())).toBe('Sending in 1 s')
    clock.advance(1)
    expect(sent).toBe(1)
    const q = new PendingSend(() => sent++, undoWindowMs(undefined), clock)
    q.start()
    clock.advance(8_000)
    expect(q.undo()).toBe(true)
    clock.advance(5_000)
    expect(sent).toBe(1)
    expect(q.undo()).toBe(false)
    // Undo at the window's last moment still stops it.
    const r = new PendingSend(() => sent++, undoWindowMs(undefined), clock)
    r.start()
    clock.advance(9_999)
    expect(r.undo()).toBe(true)
    clock.advance(1)
    expect(sent).toBe(1)
  })
})

describe('PendingSend.sendNow (ruling R91)', () => {
  it('sends exactly once, at once, and cancels the timer', () => {
    const clock = fakeClock()
    let sent = 0
    const p = new PendingSend(() => sent++, undoWindowMs(undefined), clock)
    p.start()
    clock.advance(3_000)
    expect(p.sendNow()).toBe(true)
    expect(sent).toBe(1)
    expect(p.waiting).toBe(false)
    expect(p.left()).toBe(0)
    // The window's end sends nothing more, and neither does a second press or an undo.
    clock.advance(10_000)
    expect(sent).toBe(1)
    expect(p.sendNow()).toBe(false)
    expect(p.undo()).toBe(false)
    expect(sent).toBe(1)
  })

  it('does nothing before Send, or after Undo', () => {
    const clock = fakeClock()
    let sent = 0
    const p = new PendingSend(() => sent++, undoWindowMs(undefined), clock)
    expect(p.sendNow()).toBe(false)
    p.start()
    expect(p.undo()).toBe(true)
    expect(p.sendNow()).toBe(false)
    clock.advance(20_000)
    expect(sent).toBe(0)
  })
})

describe('undoWindowMs (ui_undo_hook_bound)', () => {
  it('lets the test hook shorten the window, never lengthen it or go below nothing', () => {
    expect(undoWindowMs(undefined)).toBe(UNDO_MS)
    expect(undoWindowMs(300)).toBe(300)
    expect(undoWindowMs(60_000)).toBe(UNDO_MS)
    expect(undoWindowMs(-5)).toBe(0)
    expect(undoWindowMs('0')).toBe(UNDO_MS)
  })
})

describe('sendingText', () => {
  it('counts down in whole seconds', () => {
    expect(sendingText(8_000)).toBe('Sending in 8 s')
    expect(sendingText(7_001)).toBe('Sending in 8 s')
    expect(sendingText(0)).toBe('Sending in 0 s')
  })
})

let n = 0
function row(over: Partial<DecisionRow> = {}): DecisionRow {
  n++
  return { key: `PA-D${n}`, kind: 'scope', state: 'open', question: `q${n}`, raised_at: n, raised_by: 'impl-1', urgency: 'normal', version: 1, workspace: 'PA', ...over }
}
const NOW = Date.UTC(2026, 9, 14, 12, 0)

describe('orderQueue (ui_overdue_first)', () => {
  it('lists the overdue first, then by the work held up', () => {
    const a = row({ blocks: ['PA-1'], blocks_count: 1 })
    const b = row({ deadline: NOW - 60_000, on_deadline: 'escalate' })
    const c = row({ blocks: ['PA-2', 'PA-3', 'PA-4'], blocks_count: 3 })
    const d = row({ overdue: true, blocks: ['PA-5', 'PA-6'], blocks_count: 2 })
    expect(orderQueue([a, b, c, d], NOW).map((r) => r.key)).toEqual([d.key, b.key, c.key, a.key])
  })
})

describe('orderQueue', () => {
  it('then by urgency, deadline and age', () => {
    const a = row({ urgency: 'low' })
    const b = row({ urgency: 'urgent' })
    const c = row({ urgency: 'urgent', deadline: NOW + 3_600_000 })
    expect(orderQueue([a, b, c], NOW).map((r) => r.key)).toEqual([c.key, b.key, a.key])
  })
})

describe('delayText', () => {
  it("states each row's cost of delay", () => {
    const fri = new Date(2026, 9, 16, 17, 0).getTime()
    const now = new Date(2026, 9, 14, 12, 0).getTime()
    expect(delayText(row({ blocks: ['PA-42', 'PA-50'], blocks_count: 2, deadline: fri, on_deadline: 'escalate' }), now)).toBe('blocks PA-42, PA-50 · escalates Fri 17:00')
    expect(delayText(row({ blocks: ['PA-42'], blocks_count: 7, deadline: fri, on_deadline: 'apply_default' }), now)).toBe('blocks PA-42 +6 · default applies Fri 17:00')
    // Nothing held up and nothing due says nothing (audit F22).
    expect(delayText(row({}), now)).toBe('')
    expect(delayText(row({ deadline: now - 1, on_deadline: 'keep_waiting' }), now)).toMatch(/^overdue since \w{3} \d\d:\d\d$/)
    const far = new Date(2026, 10, 30, 9, 5).getTime()
    expect(delayText(row({ deadline: far, on_deadline: 'keep_waiting' }), now)).toBe('due 2026-11-30 09:05')
  })
})

// Round 3, R3-23: Next keeps to the list the person came from.
describe('nextWaiting', () => {
  it('takes the next of the list it came from, its tab first and its filters kept', () => {
    const urgent = row({ urgency: 'urgent', blocks: ['PA-1'], blocks_count: 1 })
    const low = row({ urgency: 'low' })
    const ratifyLow = row({ urgency: 'low', waiting_for: 'ratify' })
    const rows = [urgent, low, ratifyLow]
    expect(nextWaiting(rows, 'PA-D0', NOW)?.key).toBe(urgent.key)
    expect(nextWaiting(rows, 'PA-D0', NOW, '?urgency=low')?.key).toBe(low.key)
    expect(nextWaiting(rows, 'PA-D0', NOW, '?tab=ratify')?.key).toBe(ratifyLow.key)
    expect(nextWaiting(rows, 'PA-D0', NOW, '?ws=QA')).toBeUndefined()
  })
})

// Round 3, R3-22: the ticket and Decide say a deadline in one way.
describe('deadlineText', () => {
  it('says what happens at the deadline, as Decide does', () => {
    const fri = new Date(2026, 9, 16, 17, 0).getTime()
    const now = new Date(2026, 9, 14, 12, 0).getTime()
    expect(deadlineText({ deadline: fri, on_deadline: 'escalate', state: 'open' }, now)).toBe('escalates Fri 17:00')
    expect(deadlineText({ deadline: fri, on_deadline: 'apply_default', state: 'open' }, now)).toBe('default applies Fri 17:00')
    expect(deadlineText({ deadline: fri, state: 'open' }, now)).toBe('due Fri 17:00')
    expect(deadlineText({ state: 'open' }, now)).toBe('')
  })
})

// Round 3, R3-03: an answer's "unblocked" means the ticket no longer waits
// on this decision; it can move only when nothing else blocks it.
describe('doneText and the tickets an answer unblocked', () => {
  const ack = { decision: {}, unblocked: ['PA-7'], unblocked_count: 1 }
  const dr = { ...newDraft({}), mode: 'option' as const, option: 'A' }
  const opts = [{ key: 'A', label: 'Discount first' }]
  it('says the ticket can move only when no other decision holds it', () => {
    expect(doneText(dr, opts, ack, undefined, 'PA-7', false)).toBe('Sent · A: Discount first · PA-7 can move now')
    expect(doneText(dr, opts, ack, undefined, 'PA-7', false, ['PA-D2'])).toBe('Sent · A: Discount first · PA-7 still waits on PA-D2')
    expect(doneText(dr, opts, ack, undefined, 'PA-7', false, ['PA-D2', 'PA-D3'])).toBe('Sent · A: Discount first · PA-7 still waits on 2 more decisions')
  })
  it('elsewhere, says the tickets no longer wait on it', () => {
    expect(doneText(dr, opts, ack)).toBe('Sent · A: Discount first · PA-7 no longer waits on this')
  })
})

describe('splitQueue', () => {
  it('puts ratifications on their own tab', () => {
    const a = row({ waiting_for: 'answer' })
    const b = row({ waiting_for: 'ratify' })
    const c = row({ waiting_for: 'final' })
    expect(splitQueue([a, b, c])).toEqual({ decide: [a, c], ratify: [b] })
  })
  it('lists one asked only the viewer’s view on Decide, as the Dashboard counts it, saying who asks, never to answer in a batch or in place (review 38d, F2)', () => {
    const a = row({ waiting_for: 'answer' })
    const l = row({ waiting_for: 'lean', shared_by: 'lead' })
    expect(splitQueue([a, l])).toEqual({ decide: [a, l], ratify: [] })
    expect(leanWords(l)).toBe('lead asks your view')
    expect(leanWords(a)).toBeUndefined()
    expect([a, l].filter(asksAnswer)).toEqual([a])
  })
})

const homeMatch = (start: number, end: number, field = 'text'): LintMatch => ({ field, start, end, rule: 'home-path', fix: 'Mark it as a path on its host: [PATH](host:LABEL).' })

describe('lintSegments (ui_lint_highlight)', () => {
  it("marks each match in the user's words, which join back unchanged", () => {
    const text = 'See the trace at /home/dev/traces/run3 and /Users/dev/x.'
    const m1 = homeMatch(17, 38)
    const m2 = homeMatch(43, 55)
    const segs = lintSegments(text, [m2, m1, homeMatch(0, 3, 'comment')], 'text')
    expect(segs.map((s) => s.text)).toEqual(['See the trace at ', '/home/dev/traces/run3', ' and ', '/Users/dev/x', '.'])
    expect(segs.filter((s) => s.match).map((s) => s.match)).toEqual([m1, m2])
    expect(segs.map((s) => s.text).join('')).toBe(text)
  })
})

describe('lintFixes (ui_lint_every_fix)', () => {
  it('lists the fix of a match inside another, which gets no mark of its own', () => {
    const text = 'See /home/dev/notes.txt for it.'
    const home: LintMatch = { field: 'text', start: 4, end: 23, rule: 'home-path', fix: 'Mark it as a path on its host: [PATH](host:LABEL).' }
    const user: LintMatch = { field: 'text', start: 10, end: 13, rule: 'user-name', fix: 'Leave the account name out.' }
    const marks = lintSegments(text, [user, home], 'text').filter((s) => s.match)
    expect(marks.map((s) => s.text)).toEqual(['/home/dev/notes.txt'])
    const fixes = lintFixes(text, [user, home], 'text')
    expect(fixes.map((s) => [s.text, s.match?.rule])).toEqual([
      ['/home/dev/notes.txt', 'home-path'],
      ['dev', 'user-name'],
    ])
  })
})

describe('lintSegments (ui_lint_code_points)', () => {
  it('counts offsets in code points, so an emoji before a match does not move the mark', () => {
    const text = '👍🏽 trace: /home/dev/run3'
    const start = Array.from(text).indexOf('/')
    const segs = lintSegments(text, [homeMatch(start, start + 14)], 'text')
    expect(segs.find((s) => s.match)?.text).toBe('/home/dev/run3')
    expect(segs.map((s) => s.text).join('')).toBe(text)
  })
})

describe('lintSegments', () => {
  it("reads a batch item's field names, and leaves words without a match whole", () => {
    expect(lintSegments('a /home/x', [homeMatch(2, 9, 'answers[2].text')], 'text').map((s) => !!s.match)).toEqual([false, true])
    expect(lintSegments('words', [], 'text')).toEqual([{ text: 'words' }])
  })
})

function problem(code: string, more: Record<string, unknown> = {}): ProblemDoc {
  return { type: 'about:blank', title: '', status: 409, code: code as ProblemDoc['code'], detail: 'd', fix: 'f', retryable: false, ...more }
}

describe('outcomeOf', () => {
  it("reads a refusal as the card's result", () => {
    expect(outcomeOf(problem('version_conflict')).kind).toBe('amended')
    const closed = outcomeOf(problem('decision_closed', { answer: { kind: 'change', text: hostile } }))
    expect(closed.kind === 'closed' && closed.answer?.text).toBe(hostile)
    const lint = outcomeOf(problem('redaction_lint', { matches: [homeMatch(0, 3)] }))
    expect(lint.kind === 'lint' && lint.matches).toHaveLength(1)
    expect(outcomeOf(problem('human_only_decision')).kind).toBe('refused')
    expect(outcomeOf(problem('outcome_unknown')).kind).toBe('unknown')
  })
})

describe('sendBlocked (ui_amended_disables_send)', () => {
  it('stops Send while the decision changed since the card read it', () => {
    expect(sendBlocked({ outcome: outcomeOf(problem('version_conflict')) })).toBe(true)
    expect(sendBlocked({ mark: 'amended' })).toBe(true)
    expect(sendBlocked({ mark: 'answered' })).toBe(true)
    expect(sendBlocked({})).toBe(false)
    expect(sendBlocked({ outcome: outcomeOf(problem('redaction_lint')) })).toBe(false)
  })
})

describe('liveMark', () => {
  it("marks a card for another's change to its decision, not for the viewer's own answer", () => {
    expect(liveMark({ type: 'decision.amended', object: 'PA-D7' }, 'PA-D7')).toBe('amended')
    expect(liveMark({ type: 'decision.answered', object: 'PA-D7', actor: { session: 's_2' } }, 'PA-D7', 's_1')).toBe('answered')
    expect(liveMark({ type: 'decision.answered', object: 'PA-D7', actor: { session: 's_1' } }, 'PA-D7', 's_1')).toBeUndefined()
    expect(liveMark({ type: 'decision.answered', object: 'PA-D8' }, 'PA-D7')).toBeUndefined()
    expect(liveMark({ type: 'decision.taken', object: 'PA-D7' }, 'PA-D7')).toBeUndefined()
  })
})

describe('resultsByCard (ui_batch_by_index)', () => {
  it("matches each result to its card by the result's index", () => {
    const r = (index: number, status: number, code?: string): DecisionAnswerBatchResult => ({ index, key: `PA-D${index + 10}`, status, problem: code ? (problem(code) as DecisionAnswerBatchResult['problem']) : undefined })
    const got = resultsByCard([r(2, 422, 'redaction_lint'), r(0, 201), r(1, 409, 'version_conflict')], 3)
    expect(got.map((x) => x?.key)).toEqual(['PA-D10', 'PA-D11', 'PA-D12'])
    expect(batchSummary(got)).toBe('1 sent, 1 amended since read, 1 not sent: words to change, kept as written')
  })
})

describe('batchBody', () => {
  it("carries the batch's key and each item's own version, without item keys", () => {
    const b = batchBody(
      [
        { decision: 'PA-D10', body: answerBody(pickOption(newDraft({}), 'A'), 1) },
        { decision: 'PA-D11', body: answerBody({ ...setMode(pickOption(newDraft({}), 'B'), 'change'), text: hostile }, 2) },
      ],
      'web:KEY',
    )
    expect(b).toEqual({
      idempotency_key: 'web:KEY',
      answers: [
        { decision: 'PA-D10', kind: 'option', option: 'A', expected_version: 1 },
        { decision: 'PA-D11', kind: 'change', option: 'B', text: hostile, expected_version: 2 },
      ],
    })
  })
})

function view(over: Partial<DecisionView> = {}): DecisionView {
  return {
    key: 'PA-D7',
    kind: 'scope',
    state: 'open',
    question: 'Which applies first?',
    addressee: 'role:owner',
    addressees: ['role:owner'],
    answers: [],
    blocks: ['PA-42'],
    blocks_count: 1,
    changed: { at: 1, seq: 1, by: { handle: 'impl-1', kind: 'agent' } },
    raised: { at: 1, seq: 1, by: { handle: 'impl-1', kind: 'agent' } },
    evidence: [],
    human_only: true,
    in_force: false,
    options,
    urgency: 'normal',
    version: 1,
    who_can: { kind: 'human', roles: ['owner'], actors: ['lead'] },
    ...over,
  }
}
const lead: Viewer = { handle: 'lead', human: true, access: 'admin', roles: ['owner'] }
const dev: Viewer = { handle: 'dev-1', human: true, access: 'member', roles: [] }
const watcher: Viewer = { handle: 'viewer-1', human: true, access: 'viewer', roles: ['owner'] }
const impl: Viewer = { handle: 'impl-1', human: false, access: 'agent', roles: ['implementer'] }

describe('decisionActions (ui_decision_actions_allowed)', () => {
  it('offers each action only to those allowed', () => {
    const scope = decisionActions(view(), lead, SEED_KINDS)
    expect(scope).toMatchObject({ answer: true, delegate: true, ratify: false, override: false, amend: false, reopen: false, raiseLater: false })
    // dev-1 holds no role: scope names none, so any human member answers it.
    expect(decisionActions(view(), dev, SEED_KINDS).answer).toBe(true)
    // reversal names owner: dev-1 is not offered it; a viewer is offered nothing.
    expect(decisionActions(view({ kind: 'reversal', who_can: { kind: 'human', roles: ['owner'], actors: ['lead'] } }), dev, SEED_KINDS).answer).toBe(false)
    expect(Object.values(decisionActions(view(), watcher, SEED_KINDS)).some(Boolean)).toBe(false)
    // merge is not delegable.
    expect(decisionActions(view({ kind: 'merge' }), lead, SEED_KINDS).delegate).toBe(false)
    // An agent's answer in force: a human with authority may override it; not one human-backed.
    const answered = view({ kind: 'technical', state: 'answered', in_force: true, human_only: false })
    expect(decisionActions(answered, lead, SEED_KINDS).override).toBe(true)
    expect(decisionActions({ ...answered, human_backed: true }, lead, SEED_KINDS).override).toBe(false)
    // The raiser amends before any answer, and withdraws; the agent never answers here.
    expect(decisionActions(view(), impl, SEED_KINDS)).toMatchObject({ answer: false, amend: false, withdraw: false })
    const mine = view({ raised: { at: 1, seq: 1, by: { handle: 'lead', kind: 'human' } } })
    expect(decisionActions(mine, lead, SEED_KINDS)).toMatchObject({ amend: true, withdraw: true })
    // Ratification goes to ratified_by alone.
    const pending = view({ kind: 'technical', state: 'answered', ratification: 'pending', ratified_by: 'lead', in_force: true })
    expect(decisionActions(pending, lead, SEED_KINDS).ratify).toBe(true)
    expect(decisionActions(pending, dev, SEED_KINDS).ratify).toBe(false)
    // Moot: the raiser or a human reopens it.
    expect(decisionActions(view({ state: 'moot' }), dev, SEED_KINDS).reopen).toBe(true)
  })
})

describe('decisionActions', () => {
  it('lets an admin answer after escalation, on the record', () => {
    const esc = view({ kind: 'reversal', escalated_at: 5, who_can: { kind: 'human', roles: ['owner'], actors: [] } })
    expect(decisionActions(esc, { handle: 'admin-2', human: true, access: 'admin', roles: [] }, SEED_KINDS).answer).toBe(true)
  })
})

describe('stricterKinds (ui_kind_stricter_only)', () => {
  it('offers only stricter kinds: human-only before agent-answerable, then the config order', () => {
    expect(stricterKinds(SEED_KINDS, 'technical').map((k) => k.name)).toEqual(['reversal', 'product-direction', 'merge', 'scope', 'process'])
    expect(stricterKinds(SEED_KINDS, 'scope').map((k) => k.name)).toEqual(['reversal', 'product-direction', 'merge'])
    expect(stricterKinds(SEED_KINDS, 'reversal')).toEqual([])
  })
})

describe('strictOrder', () => {
  it('puts a human-only kind listed late before every agent-answerable kind', () => {
    const kinds: DecisionKind[] = [
      { name: 'technical', answerable_by: ['any'] },
      { name: 'legal', answerable_by: ['human'] },
    ]
    expect(strictOrder(kinds).map((k) => k.name)).toEqual(['legal', 'technical'])
  })
})

describe('deadlineProblem (ui_earliest_deadline)', () => {
  it("says the earliest deadline the kind allows, before the server refuses it", () => {
    const technical = SEED_KINDS.find((k) => k.name === 'technical')!
    const now = new Date(2026, 9, 14, 9, 30).getTime()
    expect(earliestDeadline(technical, now)).toBe(now + 4 * 3_600_000)
    expect(deadlineProblem(now + 3_600_000, technical, now)).toBe('technical allows a deadline no earlier than Wed 13:30 (4 h from now).')
    expect(deadlineProblem(now + 4 * 3_600_000, technical, now)).toBe('')
  })
})

describe('whoAnswersText', () => {
  it('says who may answer each seed kind, and a human addressee makes any kind human-only', () => {
    const k = (name: string) => SEED_KINDS.find((x) => x.name === name)
    // Round 3, R3-48: one clause, led in by its caller.
    expect(whoAnswersText(k('reversal'))).toBe('humans with role owner only')
    expect(whoAnswersText(k('scope'))).toBe('humans only, any human member')
    expect(whoAnswersText(k('process'))).toBe('any human member, or agents with role coordinator')
    expect(whoAnswersText(k('technical'))).toBe('any human member, or an agent it is addressed to or that holds the role addressed')
    expect(whoAnswersText(k('technical'), 'role:owner')).toBe('humans only, any human member (it is addressed to role owner)')
    expect(humanAddressee('role:owner', new Set())).toBe(true)
    expect(humanAddressee('rev-1', new Set(['lead']))).toBe(false)
  })
})

describe('blockRows (ui_decision_block_cap)', () => {
  it('shows 3 decisions, then counts the rest and the superseded on one line', () => {
    const brief = (i: number) => ({ key: `PA-D${i}`, kind: 'scope', state: 'open' as const, question: `q${i}` })
    const b = blockRows({ decisions: [brief(1), brief(2), brief(3), brief(4)], more: ['PA-D5', 'PA-D6'], more_count: 1, superseded: 2 })
    expect(b.rows.map((r) => r.key)).toEqual(['PA-D1', 'PA-D2', 'PA-D3'])
    expect(blockMoreText(b.more, b.superseded)).toBe('+4 · +2 superseded')
  })
})

describe('blockRows', () => {
  it('says nothing more when nothing more', () => {
    const b = blockRows({ decisions: [], more: null, more_count: 0, superseded: 0 })
    expect(blockMoreText(b.more, b.superseded)).toBe('')
  })
})

describe('Decide’s tabs (ruling R107)', () => {
  it('opens on the first tab that holds items: Decide, then Ratify, then Approve', () => {
    expect(firstTab({ decide: 2, ratify: 1, approve: 1 })).toBe('decide')
    expect(firstTab({ decide: 0, ratify: 1, approve: 3 })).toBe('ratify')
    expect(firstTab({ decide: 0, ratify: 0, approve: 3 })).toBe('approve')
    expect(firstTab({ decide: 0, ratify: 0, approve: 0 })).toBe('decide')
  })
  describe('the tab after a read (ruling R107; ui_tab_kept_once_engaged)', () => {
    const empty = { decide: 0, ratify: 0, approve: 2 }
    it('moves to the first tab with items on the first read, and once more on the next', () => {
      expect(tabAfterRead('decide', empty, { stands: false, reads: 0, engaged: false })).toBe('approve')
      expect(tabAfterRead('decide', empty, { stands: false, reads: 1, engaged: false })).toBe('approve')
      expect(tabAfterRead('decide', empty, { stands: false, reads: 2, engaged: false })).toBeUndefined()
      expect(tabAfterRead('decide', { decide: 1, ratify: 0, approve: 2 }, { stands: false, reads: 0, engaged: false })).toBeUndefined()
    })
    it('never moves a tab the person chose', () => {
      expect(tabAfterRead('decide', empty, { stands: true, reads: 0, engaged: false })).toBeUndefined()
    })
    it('keeps the tab once a card is open or a batch is on screen, so a sent card keeps its Next', () => {
      expect(tabAfterRead('decide', empty, { stands: false, reads: 1, engaged: true })).toBeUndefined()
      // The first read still chooses: nothing is on screen yet.
      expect(tabAfterRead('decide', empty, { stands: false, reads: 0, engaged: true })).toBe('approve')
    })
  })
  describe('the empty state on a phone (decision-phone.html; ui_sent_card_keeps_tools)', () => {
    it('shows on the Answer or Ratify tab, read, with nothing listed and no card open', () => {
      expect(emptyOnScreen('decide', { known: true, listed: 0, open: false })).toBe(true)
      expect(emptyOnScreen('ratify', { known: true, listed: 0, open: false })).toBe(true)
      expect(emptyOnScreen('decide', { known: false, listed: 0, open: false })).toBe(false)
      expect(emptyOnScreen('decide', { known: true, listed: 1, open: true })).toBe(false)
      expect(emptyOnScreen('approve', { known: true, listed: 0, open: false })).toBe(false)
      expect(emptyOnScreen('decided', { known: true, listed: 0, open: false })).toBe(false)
    })
    it('does not show while a card sent as the tab’s last stays open, so the search and Filters stay under it', () => {
      expect(emptyOnScreen('decide', { known: true, listed: 0, open: true })).toBe(false)
      expect(emptyOnScreen('ratify', { known: true, listed: 0, open: true })).toBe(false)
    })
  })
  it('points an empty tab to where the work is', () => {
    expect(elsewhereText('decide', { decide: 0, ratify: 1, approve: 2 })).toEqual([
      { tab: 'ratify', text: '1 answer waits for your ratification' },
      { tab: 'approve', text: '2 wait for your approval' },
    ])
    expect(elsewhereText('approve', { decide: 3, ratify: 0, approve: 0 })).toEqual([{ tab: 'decide', text: '3 decisions wait for your answer' }])
    expect(elsewhereText('ratify', { decide: 0, ratify: 0, approve: 0 })).toEqual([])
  })
})

describe('contextHeading (ruling R99)', () => {
  it('lifts a plain heading on the first line out as the section’s header, keeping the rest as written', () => {
    expect(contextHeading('## Why we ask\n\nThe totals differ by a cent.')).toEqual({ heading: 'Why we ask', body: 'The totals differ by a cent.' })
    expect(contextHeading('# Background #\nLine two.')).toEqual({ heading: 'Background', body: 'Line two.' })
  })
  it('leaves any other context whole, under "Why this is asked"', () => {
    for (const c of ['The totals differ.\n## Later heading', '## **Bold** heading\nText', '#hashtag first', '', '##   \nText']) expect(contextHeading(c)).toEqual({ body: c })
  })
  it('keeps a heading-only context as its header, with no body', () => {
    expect(contextHeading('### Only a heading')).toEqual({ heading: 'Only a heading', body: '' })
  })
})

describe('cutText and ruleText', () => {
  it('marks a cut once, and names lint rules in words', () => {
    expect(cutText('With a discount code and a …', true)).toBe('With a discount code and a …')
    expect(cutText('With a discount code and a', true)).toBe('With a discount code and a…')
    expect(cutText('Whole.', false)).toBe('Whole.')
    expect(ruleText('abs-path')).toBe('a local path')
    expect(ruleText('new-rule')).toBe('new rule')
  })
})

describe('decision keys', () => {
  it('reads a key and its workspace', () => {
    expect(isDecisionKey('PA-D7')).toBe(true)
    expect(isDecisionKey('PA-7')).toBe(false)
    expect(wsOfDecision('BASIC-D12')).toBe('BASIC')
    expect(wsOfDecision('PA-D0')).toBeUndefined()
  })
})

describe('local times and ticket keys', () => {
  it('round-trips a datetime-local value, and reads typed keys', () => {
    const at = new Date(2026, 9, 16, 17, 0).getTime()
    expect(toLocalInput(at)).toBe('2026-10-16T17:00')
    expect(fromLocalInput('2026-10-16T17:00')).toBe(at)
    expect(fromLocalInput('')).toBeUndefined()
    expect(parseTicketKeys('pa-7, PA-8\nPA-7  PA-9')).toEqual(['PA-7', 'PA-8', 'PA-9'])
  })
})

describe('delegationText (ui_delegation_taken_back)', () => {
  const lead = { handle: 'lead', kind: 'human' }
  it('says a delegation was taken back once a human answered it directly', () => {
    expect(delegationText({ state: 'delegated', delegated_to: 'role:reviewer' })).toBe('role reviewer')
    expect(delegationText({ state: 'answered', delegated_to: 'role:reviewer', effective_answer: { kind: 'option', by: lead } } as never)).toBe(
      'role reviewer; taken back by lead, who answered directly',
    )
    expect(delegationText({ state: 'answered', delegated_to: 'rev-1', effective_answer: { kind: 'final', by: { handle: 'rev-1' } } } as never)).toBe(
      'rev-1, who answered it',
    )
    expect(delegationText({ state: 'open' })).toBeUndefined()
  })
})

describe('defaultText (audit F17)', () => {
  const now = new Date(2026, 9, 12, 9, 0).getTime()
  const at = new Date(2026, 9, 12, 21, 8).getTime()
  it('says what happens if nobody answers, as one sentence', () => {
    // One sentence, naming an option only when it applies (round 1, R1-39).
    expect(defaultText('B: Pay later', at, 'apply_default', now)).toMatch(/^If nobody answers by \w{3} 21:08, B: Pay later applies\.$/)
    expect(defaultText('B', at, 'escalate', now)).toMatch(/, it goes to the role’s humans and the admins\.$/)
    expect(defaultText('B', at, 'keep_waiting', now)).toMatch(/, it keeps waiting\.$/)
    // Round 3, R3-36: plain words, no API value.
    expect(defaultNote('B: On the account page', 'escalate', 'apply_default')).toBe(
      'The asker suggested B: On the account page as the default. No agent may answer this decision, so at the deadline it goes to the role’s humans and the admins instead of choosing B.',
    )
    expect(defaultNote('B', 'keep_waiting')).toBe('The asker suggested B as the default. At the deadline it keeps waiting instead of choosing B.')
    expect(defaultNote('B', 'apply_default')).toBe('')
  })
})

describe('unansweredText (decision.html\'s "If unanswered", R121b)', () => {
  const now = new Date(2026, 9, 12, 9, 0).getTime()
  const at = new Date(2026, 9, 12, 21, 8).getTime()
  it('says what happens at the deadline, naming an option only when it applies', () => {
    expect(unansweredText('B: Pay later', at, 'apply_default', now)).toMatch(/^B: Pay later applies at \w{3} 21:08$/)
    expect(unansweredText('B', at, 'escalate', now)).toMatch(/^It goes to the role’s humans and the admins at \w{3} 21:08$/)
    expect(unansweredText('B', at, 'keep_waiting', now)).toMatch(/^It keeps waiting after \w{3} 21:08$/)
  })
})

describe('sendingWhat (the Send bar\'s second line, R121b)', () => {
  const blank = newDraft({})
  it('names the choice, and a comment when there is one', () => {
    expect(sendingWhat({ ...blank, mode: 'option', option: 'B' }, options)).toBe('B: Gift card first')
    expect(sendingWhat({ ...blank, mode: 'option', option: 'B', comment: 'Keep the receipt order.' }, options)).toBe('B: Gift card first · with a comment')
    expect(sendingWhat({ ...blank, mode: 'change', option: 'A', text: 'A, for new carts.' }, options)).toBe('A: Discount first, with your changes')
    expect(sendingWhat({ ...blank, mode: 'other', text: 'Neither.' }, options)).toBe('Your own answer')
    expect(sendingWhat({ ...blank, mode: 'delegate', delegateTo: 'role:reviewer' }, options)).toBe('Hand it to role reviewer')
    expect(sendingWhat({ ...blank, mode: 'final', option: 'A' }, options)).toBe('A: Discount first, with your reasoning')
    expect(sendingWhat({ ...blank, mode: 'ratify', comment: '  ' }, options)).toBe('Ratify the answer')
    expect(sendingWhat({ ...blank, mode: 'override', option: 'B' }, options)).toBe('Override with B: Gift card first')
  })
})

describe('askedWhom (the card\'s "impl-1 asked you", R121b)', () => {
  it('says you when it asks the viewer or a role they hold, else whom', () => {
    expect(askedWhom('lead', { handle: 'lead', roles: [] })).toBe('you')
    expect(askedWhom('role:owner', { handle: 'lead', roles: ['owner'] })).toBe('you, as owner')
    expect(askedWhom('role:reviewer', { handle: 'lead', roles: ['owner'] })).toBe('role reviewer')
    expect(askedWhom('any_human', { handle: 'lead', roles: [] })).toBe('any human')
    expect(askedWhom('rev-1', { handle: 'lead', roles: [] })).toBe('rev-1')
  })
  it('names everyone it asks, the viewer first, a role with its holders (R406)', () => {
    const holders = (label: string) => (label === 'designer' ? ['ines', 'omar', 'priya', 'theo'] : [])
    expect(askedWhom(['lead', 'role:designer'], { handle: 'lead', roles: [] }, holders)).toBe('you and designer (ines, omar, priya, theo)')
    expect(askedWhom(['lead', 'role:designer'], { handle: 'ines', roles: ['designer'] }, holders)).toBe('you, as designer, and lead')
    expect(askedWhom(['lead', 'role:designer'], { handle: 'sam', roles: [] })).toBe('lead and designer')
    expect(askedWhom(['rev-1', 'impl-2', 'lead'], { handle: 'lead', roles: [] })).toBe('you, rev-1 and impl-2')
    expect(askedWhom(['lead'], { handle: 'lead', roles: [] })).toBe('you')
    const many = () => ['a1', 'a2', 'a3', 'a4', 'a5', 'a6']
    expect(askedWhom(['lead', 'role:qa'], { handle: 'lead', roles: [] }, many)).toBe('you and qa (a1, a2, a3, a4 and 2 more)')
  })
})

describe('urgencyTone', () => {
  it('draws high in the warning tone and urgent in the danger tone', () => {
    expect(urgencyTone('urgent')).toBe('danger')
    expect(urgencyTone('high')).toBe('warning')
    expect(urgencyTone('normal')).toBe('neutral')
    expect(urgencyTone('low')).toBe('neutral')
  })
})

describe('leavesAllInForce (BAT-39, R198)', () => {
  const keys = (n: number, from = 1) => Array.from({ length: n }, (_, i) => `PA-D${from + i}`)
  it('is true once the decisions in force are more than Leaves in force lists, and none is superseded', () => {
    expect(leavesAllInForce(keys(21), '')).toBe(true)
    expect(leavesAllInForce(keys(20), '')).toBe(false)
    expect(leavesAllInForce([...keys(20), 'PA-D20'], '')).toBe(false)
    expect(leavesAllInForce(keys(21), 'pa-d3')).toBe(false)
    expect(leavesAllInForce(keys(21), 'PA-D99')).toBe(true)
  })
  it('counts only the keys the refusals named in force, gathered across refusals for the same tickets (R202)', () => {
    // 15 in force, and six keys typed in Leaves in force that none named.
    let known = gatherInForce({ blocks: '', keys: [] }, 'PA-1', keys(15))
    const typed = [...keys(4), ...keys(6, 90)]
    expect(leavesAllInForce(known.keys, '')).toBe(false)
    expect(unrelatedFields(typed, false)).toEqual({ unrelated_to: typed })
    // A second refusal names six more: 21 in force.
    known = gatherInForce(known, 'PA-1', keys(6, 16))
    expect(known.keys).toHaveLength(21)
    expect(leavesAllInForce(known.keys, '')).toBe(true)
    // Other tickets start over.
    expect(gatherInForce(known, 'PA-2', keys(3)).keys).toEqual(keys(3))
  })
  it('never sends unrelated_to beside unrelated_to_all (R202)', () => {
    expect(unrelatedFields(keys(4), true)).toEqual({ unrelated_to_all: true })
    expect(unrelatedFields([], false)).toEqual({})
  })
  it('says the form leaves them all in force, with the count', () => {
    expect(allInForceNote([...keys(21), 'PA-D3'])).toBe(
      'The tickets it blocks carry 21 answered decisions, more than Leaves in force lists (20). Asking leaves every one of them in force, and the decision names each.',
    )
  })
})

describe('who is offered a change of an agent’s own record (BAT-185)', () => {
  it('is whom the server says may change it, whatever the page makes of the kind', () => {
    const d = (may_change: boolean) => ({ key: 'PA-D1', kind: 'technical', state: 'answered', in_force: true, ratification: 'pending', ratified_by: 'lead', raised: { by: { handle: 'impl-1', kind: 'agent' } }, addressee: 'impl-1', own_record: { source: 'pull request 5', may_change } }) as never
    const v = { handle: 'lead', roles: [], human: true, access: 'member' } as never
    expect([decisionActions(d(true), v, []).override, decisionActions(d(false), v, []).override]).toEqual([true, false])
    expect(decisionActions(d(false), v, []).ratify).toBe(true)
  })
})

describe('an override of a decision recorded without options (BAT-185)', () => {
  const dr = { ...newDraft({}), mode: 'override' as const, text: 'Keep both.' }
  it('is the words alone, and names no option', () => {
    expect(draftProblem({ ...dr, text: ' ' }, [])).toBe('Write what you decide instead.')
    expect(draftProblem(dr, [])).toBe('')
    expect(answerBody(dr, 3)).toEqual({ kind: 'override', expected_version: 3, text: 'Keep both.' })
    expect(draftSummary(dr, [])).toBe('Change it, in your words.')
    expect(sendingWhat(dr, [])).toBe('Your change')
    expect(doneText(dr, [], { decision: {}, unblocked_count: 0 })).toBe('Changed · your words stand instead')
  })
  it('still asks for the option where there are some', () => {
    expect(draftProblem(dr, [{ key: 'A' }])).toBe('Choose the option that stands instead.')
  })
})

describe('the Ratify tab says what it holds (BAT-185)', () => {
  it('never calls what agents decided a sign-off that is needed', () => {
    expect(tabWhy('ratify', [], { records: 0, ratify: 1 })).toBe(TAB_WHY.ratify)
    expect(tabWhy('ratify', [], { records: 3, ratify: 0 })).toBe('Decisions agents made without asking you. Each stands by itself: confirm it, or change it.')
    // One whose kind is closed to agents stands by no day of its own.
    expect(tabWhy('ratify', [], { records: 3, ratify: 0, waits: true })).toBe('Decisions agents made without asking you: confirm each, or change it.')
    expect(tabWhy('ratify', [], { records: 3, ratify: 1 })).toBe(`${TAB_WHY.ratify} Under them, what agents decided without asking.`)
  })
})
