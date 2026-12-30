import { describe, expect, it } from 'vitest'
import { arcTurns, cutSaid, RUN, RUN_SHOWN, weave, type Turn } from './arcStory'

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
  ],
} as unknown as Args[1]

const at = (day: number, hour = 9, minute = 0) => new Date(2026, 11, day, hour, minute).getTime()
let seq = 0
const ev = (type: string, when: number, handle: string, data: object = {}, object = 'PA-7') => ({ seq: ++seq, at: when, type, object, actor: { handle, kind: handle === 'system' ? 'system' : 'human', host_label: 'box-a' }, data }) as unknown as Args[2][number]
const move = (from: string, to: string, when: number, handle: string, reason?: string) => ev('ticket.transitioned', when, handle, { from, to, reason })
const focus = (when: number, line: string, data: object = {}, handle = 'lead') => ev('focus.changed', when, handle, { version: 1, changes: [line], ...data }, 'PA')
const kid = (n: number, more: object = {}) => ({ key: `PA-${n}`, title: `Part ${n}`, category: 'backlog', createdAt: at(4), createdBy: 'plan-1 on box-p', ...more }) as Args[3][number]
const words = (t: Turn) => t.parts.map((x) => (typeof x === 'string' ? x : 'by' in x ? x.by : x.ticket)).join('') + (t.said ? `: “${t.said}”` : '')
const told = (events: Args[2], kids: Args[3] = []) => arcTurns('PA-7', wf, events, kids).map(words)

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

describe('the moves between the entries', () => {
  const moves = (n: number, from = 0) => Array.from({ length: n }, (_, i) => ({ id: `m${i}`, at: from + i }))
  const drawn = (w: ReturnType<typeof weave<{ at: number }, { id: string; at: number }>>) => w.map((x) => (x.kind === 'item' ? 'entry' : x.kind === 'more' ? `more ${x.n}` : x.move.id))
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
