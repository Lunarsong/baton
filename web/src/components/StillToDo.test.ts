// What the approve step lists and sends (BAT-187): the approver's own words
// on the ticket in the last day, and the asks of what is ticked and written.
import { describe, expect, it } from 'vitest'
import type { EntryRow } from '../api/types'
import { asksOf, ownLines } from './StillToDo'

const now = Date.UTC(2026, 11, 30, 9, 0)
const HOUR = 60 * 60_000
const row = (id: string, over: Partial<EntryRow> = {}) =>
  ({ id, type: 'note', state: 'open', author: 'lead', author_kind: 'human', created_at: now - HOUR, excerpt: `words of ${id}`, truncated: false, ...over }) as EntryRow
const ids = (rows: EntryRow[], me = 'lead', words?: Record<string, string>) => ownLines(rows, me, now, words).map((l) => l.id)

describe('ownLines', () => {
  it('says what each line is, and whom it answers', () => {
    const rows = [
      row('a', { type: 'answer', target: 'q' }),
      row('own', { type: 'answer', target: 'mine' }),
      row('mine', { type: 'question', addressee: 'impl-1' }),
      row('any', { type: 'question' }),
      row('q', { type: 'question', author: 'impl-1', author_kind: 'agent' }),
      row('d', { type: 'decision', decision: 'PA-D7' }),
      row('n'),
    ]
    expect(ownLines(rows, 'lead', now).map((l) => l.what)).toEqual(['Your answer to impl-1', 'Your answer', 'Your question to impl-1', 'Your question', 'Your answer to PA-D7', 'Your note'])
  })

  it('leaves out what is older than a day, taken back, or somebody else’s', () => {
    expect(ids([row('new'), row('day', { created_at: now - 24 * HOUR }), row('gone', { state: 'withdrawn' }), row('old', { state: 'superseded' }), row('pat', { author: 'pat' }), row('bot', { author_kind: 'agent' })])).toEqual(['new'])
  })

  it('knows a long handle by the 20 bytes a row keeps of it', () => {
    expect(ids([row('a', { author: 'a-very-long-handle-o' })], 'a-very-long-handle-of-a-person')).toEqual(['a'])
  })

  it('gives an answer to a decision its comment, and lists none without one', () => {
    const rows = [row('d1', { type: 'decision', excerpt: '', decision: 'PA-D7' }), row('d2', { type: 'decision', excerpt: '', decision: 'PA-D8' })]
    expect(ownLines(rows, 'lead', now, { d1: 'And hide it in the footer', d2: ' ' }).map((l) => [l.id, l.words])).toEqual([['d1', 'And hide it in the footer']])
  })

  it('marks words a row cut', () => {
    expect(ownLines([row('a', { excerpt: 'Hide the', truncated: true })], 'lead', now)[0]!.words).toBe('Hide the…')
    // A corrected question's are those that hold now (BAT-325).
    expect(ownLines([row('q', { type: 'question', excerpt: 'On Tuesday?', correction: { id: 'c', seq: 2, created_at: 2, author: 'lead', excerpt: 'On Thursday?' } })], 'lead', now)[0]!.words).toBe('On Thursday?')
  })
})

describe('asksOf', () => {
  it('sends the ticks, then the line, and nothing when nothing is asked', () => {
    expect(asksOf({ ticked: ['e_2', 'e_1'], text: ' Name the sender ' })).toEqual([{ entry: 'e_2' }, { entry: 'e_1' }, { text: 'Name the sender' }])
    expect(asksOf({ ticked: [], text: '  ' })).toBeUndefined()
  })
})
