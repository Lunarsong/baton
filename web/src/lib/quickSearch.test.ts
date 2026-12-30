import { describe, expect, it } from 'vitest'
import { countWords, enough, marked, placeWords, rowHref, wholeKey, type SearchRow } from './quickSearch'

const ws = new Set(['PA', 'SHOP2'])
const show = (text: string, typed: string) =>
  marked(text, typed)
    .map((p) => (p.marked ? `[${p.text}]` : p.text))
    .join('')

describe('a key typed whole', () => {
  it.each([
    ['PA-12', 'PA-12'],
    [' pa-12 ', 'PA-12'],
    ['pa-d7', 'PA-D7'],
    ['Pa-P3', 'PA-P3'],
    ['shop2-1', 'SHOP2-1'],
  ])('%s leads to %s', (typed, key) => expect(wholeKey(typed, ws)).toBe(key))
  it.each(['PA-', 'PA-0', 'PB-12', 'PA-12 export', 'PA-12.png', 'sha-256', ''])('%s is no key of the reader’s', (typed) => expect(wholeKey(typed, ws)).toBeUndefined())
  it('is none while the workspaces are not known', () => expect(wholeKey('PA-12', undefined)).toBeUndefined())
})

it('searches from two letters of one word', () => {
  expect(['', ' ', 'e', 'a b', '--', '“e”'].filter(enough)).toEqual([])
  expect(['ex', 'a ex', 'é1', '在庫'].filter(enough)).toEqual(['ex', 'a ex', 'é1', '在庫'])
})

describe('the marks', () => {
  it.each([
    ['Export loses umlauts', 'export', '[Export] loses umlauts'],
    ['the reexported file', 'export', 'the re[export]ed file'],
    ['Müller and Mu\u0308ller', 'muller', '[Müller] and [Mu\u0308ller]'],
    ['Straße 5', 'strasse', '[Straße] 5'],
    ['a text on an extra', 'ex', 'a text on an [ex]tra'],
    ['PA-12, PA-123 and XPA-12', 'pa-12', '[PA-12], PA-123 and XPA-12'],
    ['gift card total', 'card gift', '[gift] [card] total'],
    ['在庫の数', '庫', '在[庫]の数'],
    ['nothing here', 'export', 'nothing here'],
    ['“Export”, he said', '“export”', '“[Export]”, he said'],
  ])('%s by %s', (text, typed, want) => expect(show(text, typed)).toBe(want))
})

const now = Date.UTC(2026, 11, 30, 12)
const row = (r: Partial<SearchRow>): SearchRow => ({ key: 'PA-8', title: 'T', state: 'done', updated_at: now, in: 'entry', ...r })

it('says where the words are, for every place the server names', () => {
  const at = Date.UTC(2026, 10, 14, 12)
  expect(placeWords(row({ type: 'note', by: 'impl-2', at }), 'lead', now)).toBe('Note by impl-2, 14 Nov')
  expect(placeWords(row({ type: 'answer', by: 'lead', at }), 'lead', now)).toBe('Your answer, 14 Nov')
  expect(placeWords(row({ type: 'finding', by: 'impl-2', at, entry_state: 'superseded' }), 'lead', now)).toBe('Finding by impl-2, 14 Nov, superseded')
  expect(placeWords(row({ type: 'question', entry_state: 'declined' }), 'lead', now)).toBe('Question, declined')
  const places: SearchRow['in'][] = ['key', 'title', 'goal', 'status', 'next step', 'notes', 'field', 'step', 'dropped step']
  expect(places.map((p) => placeWords(row({ in: p }), 'lead', now))).toEqual(['', 'Title', 'Goal', 'Status', 'Next step', 'Notes', 'A field', 'Step', 'Dropped step'])
})

it('leads to the entry that has the words, else to the ticket', () => {
  expect(rowHref(row({ id: 'e_1' }))).toBe('/t/PA-8#entry-e_1')
  expect(rowHref(row({ in: 'step', id: 's_1' }))).toBe('/t/PA-8')
  expect(rowHref(row({ in: 'goal' }))).toBe('/t/PA-8')
})

it('counts what it shows, and says when there are more', () => {
  expect([countWords(0, false), countWords(1, false), countWords(4, false), countWords(20, true)]).toEqual(['', '1 ticket', '4 tickets, a match in the title first, then the newest', 'The first 20 tickets. One more word finds fewer'])
})
