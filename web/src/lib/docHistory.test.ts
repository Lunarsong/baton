import { describe, expect, it } from 'vitest'
import { approvalWords, compareWords, markedParts, noteWords, pickPair, restoreWords, sessionWords, togglePick, unchangedWords, withoutHeading } from './docHistory'

describe('docHistory', () => {
  it('reads doc.history’s marked words as parts, taken out before put in', () => {
    expect(markedParts('## Finding A guest finds an order [-with its number,-]{+from the link,+} as PA-D7 settled. {+The link works.+}')).toEqual([
      { kind: 'same', text: '## Finding A guest finds an order ' },
      { kind: 'del', text: 'with its number,' },
      { kind: 'ins', text: 'from the link,' },
      { kind: 'same', text: ' as PA-D7 settled. ' },
      { kind: 'ins', text: 'The link works.' },
    ])
    expect(markedParts('')).toEqual([])
    expect(markedParts(undefined)).toEqual([])
    expect(markedParts('[-a b-]')).toEqual([{ kind: 'del', text: 'a b' }])
  })

  it('drops the heading line the card draws, and keeps a heading that changed', () => {
    const parts = markedParts('## Finding an order later A guest {+now+} finds it.')
    expect(withoutHeading(parts, 'Finding an order later')).toEqual([
      { kind: 'same', text: 'A guest ' },
      { kind: 'ins', text: 'now' },
      { kind: 'same', text: ' finds it.' },
    ])
    const renamed = markedParts('## [-Old-]{+New+} name Text.')
    expect(withoutHeading(renamed, 'New name')).toEqual(renamed)
    expect(withoutHeading(markedParts('## Only'), 'Only')).toEqual([])
  })

  it('names an approval as a person’s, an agent’s with its session, or with edits', () => {
    expect(approvalWords({})).toBeUndefined()
    expect(approvalWords({ approved_by: 'lead' })).toBe('approved by lead')
    expect(approvalWords({ approved_by: 'review-1', approver_session_id: 's_01JABCDEF7RMA' })).toBe('approved by review-1, an agent')
    expect(approvalWords({ approved_by: 'lead', edited: true })).toBe('approved with edits by lead')
    expect(sessionWords('s_01JABCDEF7RMA')).toBe('s_…7RMA')
    expect(sessionWords('s_1')).toBe('s_1')
  })

  it('says what a row is when it has no note', () => {
    expect(noteWords({ number: 3, note: 'Which address sends the receipt' })).toBe('Which address sends the receipt')
    expect(noteWords({ number: 3, restore_of: 1 })).toBe('Restores version 1')
    expect(noteWords({ number: 1, import_commit: '9f45a08' })).toBe('Imported from a repository')
    expect(noteWords({ number: 1 })).toBe('The first version')
  })

  it('keeps at most two versions chosen, older first', () => {
    expect(togglePick([], 7)).toEqual([7])
    expect(togglePick([7], 5)).toEqual([7, 5])
    expect(togglePick([7, 5], 3)).toEqual([5, 3])
    expect(togglePick([7, 5], 7)).toEqual([5])
    expect(pickPair([7, 5])).toEqual([5, 7])
    expect(pickPair([7])).toBeUndefined()
  })

  it('counts the diff and names the sections it leaves alone', () => {
    expect(compareWords([{ change: 'changed' }, { change: 'renamed' }, { change: 'added' }])).toBe('2 sections changed · 1 added')
    expect(compareWords([{ change: 'added' }])).toBe('1 section added')
    expect(compareWords([], 0)).toBe('No section changed')
    expect(compareWords([{ change: 'changed' }], 3)).toBe('1 section changed · 3 more')
    const outline = [{ id: 'h1' }, { id: 'h2' }, { id: 'h3' }, { id: 'h4' }, { id: 'h5' }]
    expect(unchangedWords(outline, [{ id: 'h3' }, { id: 'h5' }])).toBe('Sections 1, 2 and 4 are unchanged.')
    expect(unchangedWords(outline.slice(0, 2), [{ id: 'h2' }])).toBe('Section 1 is unchanged.')
    expect(unchangedWords(outline.slice(0, 1), [{ id: 'h1' }])).toBeUndefined()
  })

  it('asks Restore’s question in the design’s words', () => {
    expect(restoreWords(4, 7)).toEqual({
      title: 'Restore version 4?',
      body: 'This saves version 8 with version 4’s text and pictures. Versions 5 to 7 stay in the history, and comments stay on their sections.',
      primary: 'Restore as version 8',
    })
    expect(restoreWords(6, 7).body).toBe('This saves version 8 with version 6’s text and pictures. Version 7 stays in the history, and comments stay on their sections.')
  })
})
