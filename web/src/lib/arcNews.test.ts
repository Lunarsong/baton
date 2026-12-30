import { describe, expect, it } from 'vitest'
import { arcNews, MOST, type News } from './arcNews'
import { arcTurns } from './arcStory'

type Args = Parameters<typeof arcTurns>
const wf = {
  initial: 'idea',
  states: [
    { name: 'idea', category: 'backlog' },
    { name: 'shaping', category: 'active' },
    { name: 'plan-review', category: 'review', approvers: 'arcs' },
    { name: 'building', label: 'Building', category: 'active' },
    { name: 'checking', label: 'Checking', category: 'review', approvers: 'arcs' },
    { name: 'done', category: 'done' },
    { name: 'dropped', category: 'closed' },
  ],
  transitions: [
    { from: ['shaping'], to: 'plan-review' },
    { from: ['plan-review'], to: 'building' },
    { from: ['plan-review'], to: 'shaping', guards: { requires_reason: true } },
    { from: ['checking'], to: 'building', guards: { requires_reason: true } },
  ],
} as unknown as Args[1]
// Rae looked on Tuesday the 8th at 13:00, after event 100, and reads on Saturday the 12th.
const at = (day: number, hour = 9, minute = 0) => new Date(2026, 11, day, hour, minute).getTime()
const NOW = at(12, 13)
let seq = 100
const ev = (type: string, when: number, handle: string, data: object, object = 'PA-7') => ({ seq: ++seq, at: when, type, object, actor: { handle, kind: handle === 'system' ? 'system' : 'human' }, data }) as unknown as Args[2][number]
const move = (from: string, to: string, when: number, handle: string) => ev('ticket.transitioned', when, handle, { from, to, reason: 'Why' })
const focus = (when: number, line: string, handle = 'lead') => ev('focus.changed', when, handle, { version: 1, changes: [`PA-7: ${line}`] }, 'PA')
const paused = (when: number, by?: string) => focus(when, 'now #1 to paused #1', by)
const back = (when: number, by?: string) => focus(when, 'paused #1 to now #1', by)
const kid = (n: number, more: object = {}) => ({ key: `PA-${n}`, title: `Part ${n}`, category: 'backlog', createdAt: at(4), createdBy: 'lead', ...more }) as News['kids'][number] & Args[3][number]
const done = (n: number, by = 'impl-1 on box-a', more: object = {}) => kid(n, { category: 'done', finishedAt: at(11), finishedBy: by, ...more })
const opened = (n: number, by = 'plan-1 on box-p', when = at(10)) => kid(n, { createdAt: when, createdBy: by })
const entry = (type: string, more: object = {}) => ({ id: `e_${++seq}`, seq, type, state: 'current', author: 'impl-1', author_kind: 'agent', ...more }) as News['entries'][number]

interface Seen extends Partial<Omit<News, 'since' | 'turns' | 'kids'>> {
  events?: Args[2]
  kids?: ReturnType<typeof kid>[]
  since?: Partial<News['since']>
}
const news = ({ events = [], kids = [], since, ...more }: Seen) => {
  const look = { since_seq: 100, since_at: at(8, 13), count: kids.length, keys: kids.map((k) => k.key), ...since }
  return arcNews({ me: 'rae', since: look, turns: arcTurns('PA-7', wf, events, kids, { cut: more.cut, since: { seq: look.since_seq, at: look.since_at } }), kids, entries: [], ...more }, NOW)
}

describe('what is new since the reader looked (BAT-82)', () => {
  it('says how the project stands, then what happened to its tickets and what was written', () => {
    const q = entry('question', { seq: 90, state: 'answered' })
    expect(news({ events: [paused(at(8, 17)), back(at(10, 9, 30))], kids: [done(8), done(9), opened(13), opened(14)], entries: [entry('note'), entry('answer', { author: 'lead', target: q.id }), q, entry('note', { seq: 80 })] })).toEqual([
      'paused by lead, and back since Thu\u00a009:30', '2 tickets finished', '2 tickets opened', '1 question answered', '1 new note'])
  })

  it('says nothing when nothing is new, or all that is new is the reader’s own', () => {
    expect(news({})).toBeUndefined()
    expect(news({ events: [paused(at(9), 'rae')], kids: [done(8, 'rae'), opened(9, 'rae on laptop')], entries: [entry('note', { author: 'rae' }), entry('note', { seq: 100 })] })).toBeUndefined()
  })

  it('says a pause that lasts, one that is over, and no more of one the reader ended', () => {
    expect(news({ events: [paused(at(9))] })).toEqual(['paused by lead'])
    expect(news({ events: [paused(at(9)), back(at(10)), paused(at(11), 'ann')] })).toEqual(['paused by ann'])
    expect(news({ events: [paused(at(9)), back(at(10), 'rae')] })).toBeUndefined()
    expect(news({ events: [paused(at(9), 'rae'), back(at(12, 9))] })).toEqual(['back since 09:00'])
    expect(news({ events: [paused(at(9)), back(at(10)), focus(at(11), 'now #1 to next #1')] })).toEqual(['paused by lead, and back since Thu\u00a009:00'])
    expect(news({ events: [focus(at(9), 'next #1 to now #1')] })).toEqual(['moved to Now by lead'])
    // The reader brought it back; where somebody moved it after that is news to them.
    expect(news({ events: [paused(at(9)), back(at(10), 'rae'), focus(at(11), 'now #1 to next #1')] })).toEqual(['moved to Next by lead'])
  })

  it('puts a project that was finished, dropped or sent back first, and says only its last move', () => {
    const rest = { kids: [done(8)] }
    expect(news({ ...rest, events: [paused(at(9)), move('building', 'dropped', at(10), 'lead')] })).toEqual(['dropped by lead', '1 ticket finished'])
    expect(news({ ...rest, events: [move('building', 'checking', at(9), 'plan-1'), move('checking', 'done', at(10), 'lead')] })).toEqual(['finished, its outcome accepted by lead', '1 ticket finished'])
    expect(news({ ...rest, events: [move('checking', 'building', at(9), 'lead'), paused(at(10))] })).toEqual(['outcome sent back by lead', 'paused by lead', '1 ticket finished'])
    expect(news({ events: [move('plan-review', 'shaping', at(9), 'lead')] })).toEqual(['plan sent back by lead'])
    expect(news({ events: [move('plan-review', 'shaping', at(9), 'lead'), move('shaping', 'plan-review', at(10), 'plan-1'), move('plan-review', 'building', at(11), 'system')], kids: [opened(8), opened(9)] })).toEqual(['plan approved', '2 tickets opened'])
    expect(news({ events: [move('shaping', 'plan-review', at(10), 'plan-1'), move('plan-review', 'building', at(11), 'rae')] })).toBeUndefined()
  })

  it('leaves out a ticket that the count beside it leaves out, as the reader changed it last', () => {
    expect(news({ kids: [done(8), done(9)], since: { count: 1, keys: ['PA-9'] } })).toEqual(['1 ticket finished'])
    // Past the keys the count names, which ones it leaves out is not known.
    expect(news({ kids: [done(8), done(9)], since: { count: 21, keys: ['PA-9'] } })).toEqual(['2 tickets finished'])
  })

  it('has five parts at most, and says that there is more', () => {
    const entries = ['note', 'finding', 'evidence', 'handoff'].map((x) => entry(x))
    expect(news({ kids: [done(8), opened(9)], entries: entries.slice(0, 3) })).toEqual(['1 ticket finished', '1 ticket opened', '1 new note', '1 new finding', '1 new piece of evidence'])
    const long = news({ kids: [done(8), opened(9)], entries })!
    expect(long).toHaveLength(MOST + 1)
    expect(long.at(-1)).toBe('and more')
  })

  it('counts at least what it has read when that begins after the look, and never as if it were all', () => {
    const page = [entry('note'), entry('note', { author: 'rae' }), entry('question', { state: 'open' })]
    expect(news({ entries: page, more: true })).toEqual(['at least 2 new entries'])
    expect(news({ entries: [...page, entry('note', { seq: 99 })], more: true })).toEqual(['1 new question', '1 new note'])
    const steps = [ev('ticket.updated', at(8, 15), 'lead', {}), ev('item.updated', at(9), 'lead', { set: { state: 'done' } }, 'a'), ev('item.updated', at(9), 'lead', { set: { state: 'done' } }, 'b'), move('building', 'checking', at(10), 'plan-1')]
    expect(news({ events: steps, cut: true, kids: [done(8), opened(9, 'plan-1', at(8, 14))] })).toEqual(['moved to Checking by plan-1', '1 ticket finished', '1 ticket opened', 'at least 2 steps done', 'and more'])
  })

  it('counts a question once: asked while it waits, answered once it is, by an answer or by a note marked as one', () => {
    const asked = entry('question', { state: 'open' })
    const note = entry('note')
    const told = entry('question', { state: 'answered', why: { reason: 'answered', at: at(10), by: note.id } })
    expect(news({ entries: [entry('answer', { target: told.id }), note, told, asked, entry('note', { state: 'withdrawn' })] })).toEqual(['1 new question', '1 question answered'])
  })

  it('knows the reader by the handle their entry’s row cuts', () => {
    const r = entry('note', { author: 'rae-of-the-long-hand', truncated: true })
    expect(news({ me: 'rae-of-the-long-handle', entries: [r], writer: () => 'rae-of-the-long-handle' })).toBeUndefined()
  })
})
