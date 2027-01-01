import { describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import type { EntryRow } from '../api/types'
import { changeSays, givenSays, heldWords, readId } from './answerWords'
import { appendBody, emptyDraft } from './entries'

const fix = { id: 'e_c1', seq: 7, created_at: 20, author: 'lead', excerpt: 'And on Thursday?' }
const refusal = (current?: object) => new ApiError({ type: '', title: '', status: 409, code: 'question_corrected', detail: '', current } as never)

describe('the words an answer names (ui_answer_as_read)', () => {
  it('are those the question is shown in: its correction’s, else its own', () => {
    const q = { id: 'e_q1' } as EntryRow
    expect(readId(q)).toBe('e_q1')
    expect(readId({ ...q, correction: fix })).toBe('e_c1')
    expect(appendBody({ ...emptyDraft('answer', 'e_q1'), body: 'Yes.' }, 'e_c1').fields).toEqual({ target: 'e_q1', as_read: 'e_c1' })
    expect(appendBody({ ...emptyDraft('note', '', 'e_q1'), body: 'Yes.' }, 'e_c1').fields).toEqual({ target: 'e_q1' })
  })
})

describe('the words that hold, from a refusal (ui_answer_held)', () => {
  it('are the correction’s, or the question’s own once it was taken back', () => {
    expect(heldWords(refusal(fix), 'e_q1')).toMatchObject({ id: 'e_c1', correction: fix, words: 'And on Thursday?', seq: 7 })
    expect(heldWords(refusal({ ...fix, id: 'e_q1', excerpt: 'On Tuesday?' }), 'e_q1')).toMatchObject({ id: 'e_q1', correction: undefined, words: 'On Tuesday?' })
    expect(heldWords(refusal(), 'e_q1')).toBeUndefined()
    expect(heldWords(new Error('offline'), 'e_q1')).toBeUndefined()
  })
  it('came by a correction, or by one being taken back', () => {
    expect(changeSays(undefined, 20)).toContain('was corrected')
    expect(changeSays(20, 10)).toContain('taken back')
    expect(changeSays(20, undefined)).toContain('taken back')
  })
})

describe('what an answer says of the words it was given to (ui_given_to)', () => {
  it('has the earlier words, none of a correction taken back or of words that are gone, and nothing where they hold', () => {
    expect(givenSays(undefined)).toBeUndefined()
    expect(givenSays({ excerpt: 'On **Tuesday**?' })).toBe('Written when the question still said: “On Tuesday?”')
    expect(givenSays({ excerpt: 'On Tuesday, and', truncated: true })).toContain('…”')
    expect(givenSays({ excerpt: 'On Tuesday?' }, true)).toBe('Written before the correction.')
    expect(givenSays({ taken_back: true })).toBe('Written to a correction of the question that was taken back since.')
    expect(givenSays({ excerpt: '' })).toBe('Written before the question was corrected.')
  })
})
