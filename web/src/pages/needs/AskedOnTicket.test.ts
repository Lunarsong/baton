// The ticket's Accept, Reply and Reopen (R263): under an answer to a
// question the viewer asked, while their You asked row still offers them;
// nobody else's view, and no other answer, gets them.
import { describe, expect, it } from 'vitest'
import type { EntryRow, OwedRow } from '../../api/types'
import { askedRowOf, myAnswered } from './asked'

const row = (x: Partial<EntryRow>) => ({ type: 'note', author: 'lead', state: 'open', ...x }) as EntryRow
const stream = [
  row({ id: 'e_q', type: 'question', author: 'lead', state: 'answered', why: { reason: 'answered', by: 'e_a' } as EntryRow['why'] }),
  row({ id: 'e_a', type: 'answer', author: 'impl-2', target: 'e_q' }),
  row({ id: 'e_q2', type: 'question', author: 'ana', state: 'answered', why: { reason: 'answered', by: 'e_a2' } as EntryRow['why'] }),
  row({ id: 'e_a2', type: 'answer', author: 'impl-2', target: 'e_q2' }),
  row({ id: 'e_q3', type: 'question', author: 'lead', state: 'open' }),
]
const asked = (x: Partial<OwedRow>) => ({ kind: 'question', workspace: 'PA', ticket: 'PA-62', object: 'e_q', state: 'answered', answer: { by: 'impl-2', at: 1 }, ...x }) as OwedRow

describe('the ticket’s answers to the viewer’s questions', () => {
  it('maps each answer to the question it settled, for the viewer’s own answered questions only', () => {
    expect([...myAnswered(stream, 'lead')]).toEqual([['e_a', 'e_q']])
    expect([...myAnswered(stream, 'ana')]).toEqual([['e_a2', 'e_q2']])
    expect([...myAnswered(stream, 'rev-1')]).toEqual([])
    expect([...myAnswered(stream, '')]).toEqual([])
  })

  it('offers them only while the viewer’s You asked row for that question is answered, with its answer', () => {
    const rows = [asked({ object: 'e_other' }), asked({}), asked({ ticket: 'PA-63' })]
    expect(askedRowOf(rows, 'PA-62', 'e_q')).toBe(rows[1])
    expect(askedRowOf([asked({ state: 'open' })], 'PA-62', 'e_q')).toBeUndefined()
    expect(askedRowOf([asked({ answer: undefined })], 'PA-62', 'e_q')).toBeUndefined()
    expect(askedRowOf([asked({ kind: 'decision' })], 'PA-62', 'e_q')).toBeUndefined()
    expect(askedRowOf(undefined, 'PA-62', 'e_q')).toBeUndefined()
  })
})
