import { describe, expect, it } from 'vitest'
import { arcTurns, cutSaid, EARLIER, RUN, RUN_SHOWN, weave, type Turn } from './arcStory'

type Args = Parameters<typeof arcTurns>
const wf = {
  initial: 'idea',
  states: [
    { name: 'idea', category: 'backlog' },
    { name: 'to-shape', category: 'ready' },
    { name: 'shaping', category: 'active' },
    { name: 'plan-review', category: 'review', approvers: 'arcs' },
    { name: 'building', label: 'Building', category: 'active' },
    { name: 'checking', label: 'Checking', category: 'review', approvers: 'arcs' },
    { name: 'done', category: 'done' },
    { name: 'dropped', category: 'closed' },
  ],
  transitions: [
    { from: ['idea'], to: 'to-shape', guards: { human_only: true } },
    { from: ['shaping'], to: 'plan-review' },
    { from: ['plan-review'], to: 'building' },
    { from: ['plan-review'], to: 'shaping', guards: { requires_reason: true } },
    { from: ['plan-review', 'building'], to: 'dropped', guards: { requires_reason: true } },
    { from: ['checking'], to: 'building', guards: { requires_reason: true } },
    { from: ['building'], to: 'shaping', guards: { requires_reason: true } },
  ],
} as unknown as Args[1]

const at = (day: number, hour = 9, minute = 0) => new Date(2026, 11, day, hour, minute).getTime()
let seq = 0
const ev = (type: string, when: number, handle: string, data: object = {}, object = 'PA-7') => ({ seq: ++seq, at: when, type, object, actor: { handle, kind: handle === 'system' ? 'system' : 'human', host_label: 'box-a' }, data }) as unknown as Args[2][number]
const move = (from: string, to: string, when: number, handle: string, reason?: string) => ev('ticket.transitioned', when, handle, { from, to, reason })
const focus = (when: number, line: string, data: object = {}, handle = 'lead') => ev('focus.changed', when, handle, { version: 1, changes: [line], ...data }, 'PA')
const kid = (n: number, more: object = {}) => ({ key: `PA-${n}`, title: `Part ${n}`, category: 'backlog', createdAt: at(4), createdBy: 'plan-1 on box-p', ...more }) as Args[3][number]
const words = (t: Turn) => t.parts.map((x) => (typeof x === 'string' ? x : 'by' in x ? x.by : x.ticket)).join('') + (t.said ? `: “${t.said}”` : '')
const told = (events: Args[2], kids: Args[3] = [], known: Args[4] = {}) => arcTurns('PA-7', wf, events, kids, known).map(words)
/** An event as a redaction leaves it: who took its words out, when and why. */
const redacted = <E extends object>(e: E): E => ({ ...e, data: { redacted_by: 'ann', at: at(20), reason: 'Names a customer' } })

describe('a project’s turns (BAT-82)', () => {
  it('tells how it was added, planned, sent back with the reason, sent again and approved, in the workflow’s own shape', () => {
    const step = (n: number, when: number) => ev('item.added', when, 'plan-1', { text: `Step ${n}` }, `i_${n}`)
    const events = [ev('ticket.created', at(1), 'lead'), move('idea', 'to-shape', at(1, 10), 'lead'), move('to-shape', 'shaping', at(2), 'plan-1'), step(1, at(2)), step(2, at(2)), step(3, at(2)),
      ev('item.updated', at(2, 10), 'plan-1', { set: { state: 'dropped' }, reason: 'Twice the same' }, 'i_3'), move('shaping', 'plan-review', at(2, 11), 'plan-1'),
      move('plan-review', 'shaping', at(3), 'lead', 'Refunds are missing.'), step(4, at(3, 10)), move('shaping', 'plan-review', at(3, 11), 'plan-1'), move('plan-review', 'building', at(4), 'lead'), focus(at(4), 'PA-7: later to now #1 (at least 1)', { arc: 'PA-7', place: 'now #1 (at least 1)' })]
    expect(told(events, [kid(8, { createdBy: 'lead', createdAt: at(4, 9, 5) }), kid(9, { createdBy: 'lead', createdAt: at(4, 9, 6) })])).toEqual([
      'lead added the project', 'lead asked for a plan', 'plan-1 sent the plan for approval: 2 steps', 'lead sent the plan back: “Refunds are missing.”', 'plan-1 sent the plan again, with 1 step more',
      'lead approved the plan, put it in Now and opened its first 2 tickets'])
  })

  it('tells pauses and moves between Now, Next and Later, and not a new place within one', () => {
    expect(told([focus(at(5), 'PA-7: now #1 (at least 1) to paused #1'), focus(at(6), 'PA-7: paused #1 to paused #2'), focus(at(7), 'PA-7: paused #2 to now #1 (at least 1)'), focus(at(8), 'PA-7: now #1 (at least 1) to now #3'),
      focus(at(9), 'PA-7: now #3 to next #1'), focus(at(10), 'PA-70: next #1 to paused #1'), focus(at(11), 'PA-7: next #1 to later', {}, 'system')])).toEqual(
      ['lead paused the project', 'lead brought the project back into Now', 'lead moved the project from Now to Next'])
  })

  it('gives a place in the focus its own line when no version says that the approval gave it', () => {
    expect(told([move('plan-review', 'building', at(4), 'lead'), focus(at(4, 9, 1), 'PA-7: later to now #1 (at least 1)')])).toEqual(['lead approved the plan', 'lead moved the project from Later to Now'])
  })

  it('reads a version stored whole from the place the project had before', () => {
    const whole = (when: number, body: object) => ev('focus.changed', when, 'lead', { version: 2, body }, 'PA')
    expect(told([focus(at(5), 'PA-7: later to next #2'), whole(at(6), { next: [{ arc: 'PA-7' }] }), whole(at(7), { next: [{ arc: 'PA-70' }], paused: [{ arc: 'PA-7' }] }), whole(at(8), { now: [{ arc: 'PA-7' }] })])).toEqual(
      ['lead moved the project from Later to Next', 'lead paused the project', 'lead brought the project back into Now'])
  })

  it('names tickets opened together on one line, and says one alone by its title', () => {
    const kids = [kid(13), kid(14, { createdAt: at(4, 15) }), kid(15, { createdAt: at(5) }), kid(20, { createdAt: at(6) }), kid(21, { createdAt: at(6) }), kid(22, { createdAt: at(6) }), kid(23, { createdAt: at(6) }), kid(24, { createdAt: at(6) })]
    expect(told([ev('ticket.created', at(1), 'lead')], [...kids, kid(2, { createdAt: at(1) - 1 })])).toEqual(
      ['lead added the project', 'plan-1 opened 2 tickets: PA-13 and PA-14', 'plan-1 opened PA-15: Part 15', 'plan-1 opened 5 tickets: PA-20, PA-21, PA-22 and 2 more'])
  })

  it('says each of a few finished tickets by its title, and two hundred in a week as one line a day', () => {
    const done = (n: number, when: number, by = 'lead', category = 'done') => kid(n, { createdAt: undefined, category, finishedAt: when, finishedBy: by })
    expect(told([], [done(8, at(8)), done(9, at(8, 10)), done(10, at(9), 'lead', 'closed')])).toEqual(['PA-8 is finished: Part 8', 'PA-9 is finished: Part 9', 'PA-10 was closed, not built: Part 10'])
    const many = arcTurns('PA-7', wf, [], Array.from({ length: 200 }, (_, i) => done(100 + i, at(7 + (i % 5), 9, i % 60), i % 2 ? 'lead' : 'ann')))
    expect(many).toHaveLength(5)
    expect(many.map((t) => t.n)).toEqual([40, 40, 40, 40, 40])
    expect(words(many[0]!)).toBe('40 tickets finished: PA-100, PA-160, PA-220 and 37 more')
    expect(many[0]!.by).toBeUndefined()
  })

  it('tells steps added, finished and dropped once the plan is approved, those of one day together', () => {
    const add = (id: string, when: number) => ev('item.added', when, 'plan-1', { text: `Step ${id}` }, id)
    const set = (id: string, state: string, when: number, reason?: string) => ev('item.updated', when, 'lead', { set: { state }, reason }, id)
    expect(told([add('a', at(1)), add('b', at(1)), add('c', at(1)), move('plan-review', 'building', at(2), 'lead'), add('d', at(3)), set('a', 'done', at(4)), set('b', 'done', at(4, 10)), set('c', 'dropped', at(5), 'Not needed'), set('d', 'done', at(6)), set('d', 'open', at(7))])).toEqual(
      ['lead approved the plan', 'plan-1 added a step: Step d', 'lead finished 2 steps', 'lead dropped a step: Step c: “Not needed”'])
  })

  it('leaves out what the project’s own end does, its steps closed and its leave from the focus, and keeps one dropped before on the same day', () => {
    const add = (id: string) => ev('item.added', at(1), 'plan-1', { text: `Step ${id}` }, id)
    const drop = (id: string, when: number, reason?: string) => ev('item.updated', when, 'lead', { set: { state: 'dropped' }, reason }, id)
    expect(told([add('a'), add('b'), add('c'), move('plan-review', 'building', at(2), 'lead'), drop('a', at(5), 'Not needed'), move('building', 'dropped', at(5, 10), 'lead', 'No budget'), focus(at(5, 10), 'PA-7: paused #1 to later', { arc: 'PA-7', place: 'later' }), drop('b', at(5, 10)), drop('c', at(5, 10))])).toEqual(
      ['lead approved the plan', 'lead dropped a step: Step a: “Not needed”', 'lead dropped the project: “No budget”'])
  })

  it('tells the end: dropped with its reason, reopened, accepted', () => {
    expect(told([move('plan-review', 'dropped', at(5), 'lead', 'No budget'), move('dropped', 'building', at(6), 'lead', 'Budget came'), focus(at(6), 'PA-7: later to next #1', { arc: 'PA-7' }), move('building', 'checking', at(7), 'plan-1'), move('checking', 'done', at(8), 'lead')])).toEqual(
      ['lead dropped the project: “No budget”', 'lead reopened the project and put it in Next: “Budget came”', 'plan-1 moved it to Checking', 'lead accepted the outcome'])
  })
})

describe('a story whose words were redacted, or that is not read whole', () => {
  it('tells a move whose words were redacted from the moves around it, and never the redaction’s reason as the mover’s', () => {
    const events = [ev('ticket.created', at(1), 'lead'), move('idea', 'to-shape', at(1, 10), 'lead'), move('to-shape', 'shaping', at(2), 'plan-1'), move('shaping', 'plan-review', at(2, 11), 'plan-1'),
      redacted(move('plan-review', 'shaping', at(3), 'lead', 'Ask Jo Doe.')), move('shaping', 'plan-review', at(3, 11), 'plan-1'), redacted(move('plan-review', 'dropped', at(4), 'lead', 'Jo Doe left.'))]
    expect(told(events, [], { state: 'dropped' })).toEqual(['lead added the project', 'lead asked for a plan', 'plan-1 sent the plan for approval', 'lead sent the plan back (what it said was redacted)',
      'plan-1 sent the plan again', 'lead dropped the project (what it said was redacted)'])
    // Nor where it went, when nothing says that.
    expect(told(events)).toContain('lead moved the project (what it said was redacted)')
  })

  it('names a step by its text as it stands: neither one it had before, nor one that was redacted', () => {
    const add = (id: string) => ev('item.added', at(3), 'plan-1', { text: 'Ask Jo Doe' }, id)
    const events = [move('plan-review', 'building', at(2), 'lead'), add('a'), ev('item.updated', at(4), 'plan-1', { set: { text: 'Ask the customer' } }, 'a'), ev('item.updated', at(5), 'lead', { set: { state: 'done' } }, 'a')]
    expect(told(events, [], { steps: new Map([['a', 'Ask the customer']]) })).toEqual(['lead approved the plan', 'plan-1 added a step: Ask the customer', 'lead finished a step: Ask the customer'])
    expect(told([events[0]!, redacted(add('b'))])).toEqual(['lead approved the plan', 'plan-1 added a step'])
  })

  it('begins a story that is not read whole where its history begins, and claims nothing of what came before', () => {
    const events = [ev('ticket.updated', at(10), 'lead'), ev('item.updated', at(11), 'lead', { set: { state: 'done' } }, 'a'), ev('focus.changed', at(12), 'lead', { version: 9, body: { next: [{ arc: 'PA-7' }] } }, 'PA'),
      focus(at(13), 'PA-7: next #1 to paused #1'), move('building', 'shaping', at(14), 'lead', 'Rethink it'), move('shaping', 'plan-review', at(15), 'plan-1')]
    const kids = [kid(8, { category: 'done', finishedAt: at(9) }), kid(9, { category: 'done', finishedAt: at(12, 10) }), kid(10, { createdAt: at(12, 11) })]
    const known = { cut: true, state: 'plan-review', steps: new Map([['a', 'Take a gift card']]) }
    expect(told(events, kids, known)).toEqual(['lead finished a step: Take a gift card', 'PA-9 is finished: Part 9', 'plan-1 opened PA-10: Part 10', 'lead paused the project', 'lead moved it to shaping: “Rethink it”', 'plan-1 sent the plan for approval'])
    // The steps before an approval are the plan's to tell: shaped again, none is told on its own.
    expect(told([ev('item.updated', at(11), 'lead', { set: { state: 'done' } }, 'a')], [], { ...known, state: 'shaping' })).toEqual([])
  })

  it('keeps what the first approval opened and the steps done after it when the plan is shaped and approved again', () => {
    const add = (id: string, when: number) => ev('item.added', when, 'plan-1', { text: `Step ${id}` }, id)
    const events = [move('plan-review', 'building', at(2), 'lead'), add('a', at(3)), ev('item.updated', at(4), 'lead', { set: { state: 'done' } }, 'a'), move('building', 'shaping', at(5), 'lead', 'Rethink it'), add('b', at(6)),
      move('shaping', 'plan-review', at(7), 'plan-1'), move('plan-review', 'building', at(8), 'lead')]
    const by = (n: number, when: number) => kid(n, { createdBy: 'lead', createdAt: when })
    expect(told(events, [by(8, at(2, 9, 5)), by(9, at(2, 9, 6)), by(10, at(8, 9, 5))])).toEqual(['lead approved the plan and opened its first 2 tickets', 'lead finished a step: Step a', 'lead moved it to shaping: “Rethink it”',
      'plan-1 sent the plan for approval: 2 steps', 'lead approved the plan and opened a ticket'])
  })

  it('says of a ticket merged into another that it was, and of an outcome sent back that it was', () => {
    expect(told([], [kid(8, { createdAt: undefined, category: 'closed', finishedAt: at(8), mergedInto: 'PA-9' })])).toEqual(['PA-8 was merged into PA-9: Part 8'])
    expect(told([move('checking', 'building', at(5), 'lead', 'The total is wrong')])).toEqual(['lead sent the outcome back: “The total is wrong”'])
  })
})

describe('a project’s turns since the reader looked', () => {
  const look = (since: { seq: number; at: number }, events: Args[2], kids: Args[3] = []) => arcTurns('PA-7', wf, events, kids, { since }).map((t) => `${t.fresh ? 'new: ' : ''}${words(t)}`)
  it('divide a day’s line at the look, so that none stands for some before it and some after', () => {
    const add = (n: number, when: number) => ev('item.added', when, 'plan-1', { text: `Step ${n}` }, `i_${n}`)
    const events = [move('plan-review', 'building', at(4), 'lead'), add(1, at(5, 9)), add(2, at(5, 10)), add(3, at(5, 14)), focus(at(5, 15), 'PA-7: later to paused #1')]
    const done = (n: number, when: number) => kid(n, { createdAt: at(4, 12), category: 'done', finishedAt: when, finishedBy: 'impl-1' })
    expect(look({ seq: events[2]!.seq, at: at(5, 13) }, events, [done(8, at(5, 11)), done(9, at(5, 16)), kid(10, { createdAt: at(5, 12) }), kid(11, { createdAt: at(5, 17) }), kid(12, { createdAt: at(5, 18) })])).toEqual([
      'lead approved the plan', 'plan-1 opened 2 tickets: PA-8 and PA-9', 'plan-1 added 2 steps', 'PA-8 is finished: Part 8', 'plan-1 opened PA-10: Part 10',
      'new: plan-1 added a step: Step 3', 'new: lead paused the project', 'new: PA-9 is finished: Part 9', 'new: plan-1 opened 2 tickets: PA-11 and PA-12'])
  })
  it('tell of tickets opened after the look on a line of their own, not on that of an approval before it', () => {
    const events = [move('plan-review', 'building', at(4, 9), 'lead')]
    const kids = [kid(8, { createdAt: at(4, 9), createdBy: 'lead' }), kid(9, { createdAt: at(4, 9) + 20 * 60_000, createdBy: 'lead' })]
    expect(look({ seq: events[0]!.seq, at: at(4, 9) + 10 * 60_000 }, events, kids)).toEqual(['lead approved the plan and opened its first ticket', 'new: lead opened PA-9: Part 9'])
  })
  it('take an event’s place by its number: one written while the last look was being noted is new', () => {
    const e = focus(at(5, 13), 'PA-7: later to paused #1')
    expect(look({ seq: e.seq - 1, at: at(5, 14) }, [e])).toEqual(['new: lead paused the project'])
    expect(look({ seq: e.seq, at: at(5, 12) }, [e])).toEqual(['lead paused the project'])
  })
})

describe('the mark where what is new begins', () => {
  const drawn = (items: { at: number }[], moves: { id: string; at: number }[], from: number) =>
    weave(items, (x) => x.at, moves, () => false, { item: (x) => x.at > from, move: (m) => m.at > from }).map((x) => (x.kind === 'new' ? '--' : x.kind === 'item' ? 'entry' : x.kind === 'more' ? `more ${x.n}` : x.move.id))
  const moves = (n: number, from = 0) => Array.from({ length: n }, (_, i) => ({ id: `m${i}`, at: from + i }))
  it('stands before the first new entry or move, once, and nowhere when none is', () => {
    expect(drawn([{ at: 1 }, { at: 5 }, { at: 7 }], [{ id: 'a', at: 2 }, { id: 'b', at: 6 }], 2)).toEqual(['entry', 'a', '--', 'entry', 'b', 'entry'])
    expect(drawn([{ at: 1 }, { at: 9 }], [{ id: 'a', at: 2 }, { id: 'b', at: 6 }], 2)).toEqual(['entry', 'a', '--', 'b', 'entry'])
    expect(drawn([{ at: 1 }], [{ id: 'a', at: 2 }], 2)).toEqual(['entry', 'a'])
  })
  it('divides a long run, so that it is never folded away with what is old', () => {
    expect(drawn([], moves(RUN + 4), RUN)).toEqual([`more ${RUN + 1 - RUN_SHOWN}`, ...moves(RUN + 1).slice(-RUN_SHOWN).map((m) => m.id), '--', ...moves(RUN + 4).slice(RUN + 1).map((m) => m.id)])
  })
  it('stands below the line a cut story begins with', () => {
    expect(drawn([], [{ id: EARLIER, at: 3 }, { id: 'a', at: 3 }], 2)).toEqual([EARLIER, '--', 'a'])
  })
})

describe('the moves between the entries', () => {
  it('leaves the line a cut story begins with out of a long run’s count', () => {
    expect(drawn(weave([], () => 0, [{ id: EARLIER, at: 0 }, ...moves(RUN + 1)], () => false)).slice(0, 2)).toEqual([EARLIER, `more ${RUN + 1 - RUN_SHOWN}`])
  })
  const moves = (n: number, from = 0) => Array.from({ length: n }, (_, i) => ({ id: `m${i}`, at: from + i }))
  const drawn = (w: ReturnType<typeof weave<{ at: number }, { id: string; at: number }>>) => w.map((x) => (x.kind === 'item' ? 'entry' : x.kind === 'more' ? `more ${x.n}` : x.kind === 'new' ? '--' : x.move.id))
  it('puts each before the first entry later than it, one as old as an entry after it', () => {
    expect(drawn(weave([{ at: 1 }, { at: 5 }], (x) => x.at, [{ id: 'a', at: 0 }, { id: 'b', at: 1 }, { id: 'c', at: 9 }], () => false))).toEqual(['a', 'entry', 'b', 'entry', 'c'])
  })
  it('folds a run longer than RUN to its last ones, and opens it', () => {
    expect(drawn(weave([], () => 0, moves(RUN), () => false))).toHaveLength(RUN)
    expect(drawn(weave([], () => 0, moves(RUN + 1), () => false))).toEqual([`more ${RUN + 1 - RUN_SHOWN}`, ...moves(RUN + 1).slice(-RUN_SHOWN).map((m) => m.id)])
    expect(drawn(weave([], () => 0, moves(RUN + 1), (id) => id === 'more-m0'))).toEqual([`more ${RUN + 1 - RUN_SHOWN}`, ...moves(RUN + 1).map((m) => m.id)])
  })
})

describe('a long reason', () => {
  it('is cut at a word, and a short one stands', () => {
    expect(cutSaid('Refunds are missing.')).toBeUndefined()
    expect(cutSaid('word '.repeat(28))).toBeUndefined()
    const cut = cutSaid('word '.repeat(40))!
    expect(cut.length).toBeLessThanOrEqual(121)
    expect(cut).toMatch(/word…$/)
  })
})
