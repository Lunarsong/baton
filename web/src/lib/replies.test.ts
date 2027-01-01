import { describe, expect, it } from 'vitest'
import type { EntryLine, EntryRow, MemberView } from '../api/types'
import { cutToFit, wordEnds } from './cutWords'
import { answeredLine, answersTo, learn, lineOf, lineSays, lineWords, NO_REPLIES, relearn, renewed, repliesOf, repliesText } from './replies'

const row = (id: string, seq: number, over: Partial<EntryRow> = {}): EntryRow => ({ id, type: 'note', state: 'current', version: 1, seq, created_at: seq, author: 'impl-1', author_kind: 'agent', excerpt: `words of ${id}`, ...over })
const line = (id: string, seq: number, over: Partial<EntryLine> = {}): EntryLine => ({ ...lineOf(row(id, seq)), corrected: undefined, ...over })
const F = row('f', 1, { type: 'finding', author: 'codex-2' })

describe('the question an answer quotes (ui_answering_words)', () => {
  const fix = { id: 'c', seq: 3, created_at: 3, author: 'lead', excerpt: 'On Thursday?' }
  const was = { ...fix, id: 'q', seq: 1, excerpt: 'On Tuesday?' }
  const q = line('q', 1, { type: 'question', excerpt: 'On Tuesday?', correction: fix })
  const says = (over: Partial<EntryRow>, to = q) => answeredLine(row('a', 4, { type: 'answer', target: 'q', ...over }), learn(NO_REPLIES, { as_of_seq: 5, answering: [to] }), () => undefined)
  it('has the words it was given to: those that hold, unless given_to says others', () => {
    expect(says({})?.excerpt).toBe('On Thursday?')
    expect(says({}, { ...q, correction: undefined })?.excerpt).toBe('On Tuesday?')
    expect(says({ given_to: was })?.excerpt).toBe('On Tuesday?')
    expect(says({ given_to: { ...fix, excerpt: '', taken_back: true } }, { ...q, correction: undefined })?.excerpt).toBe('')
    // The question's own words are redacted, its correction's are not.
    expect(says({}, { ...q, redacted: true, excerpt: undefined })).toMatchObject({ excerpt: 'On Thursday?', redacted: false })
  })
  it('follows a correction that the page reads after the line, and leaves a note’s quote as it is', () => {
    const k = learn(NO_REPLIES, { as_of_seq: 2, answering: [{ ...q, correction: undefined }] })
    const a = row('a', 4, { type: 'answer', target: 'q' })
    expect(answeredLine(a, relearn(k, { id: 'q', state: 'answered', correction: fix } as never), () => undefined)?.excerpt).toBe('On Thursday?')
    expect(answeredLine(a, learn(k, { as_of_seq: 5, entries: [row('q', 1, { type: 'question', correction: fix })] }), () => undefined)?.excerpt).toBe('On Thursday?')
    expect(says({ type: 'note' })?.excerpt).toBe('On Tuesday?')
  })
})

describe('repliesOf (ui_reply_lines_new)', () => {
  const read = learn(NO_REPLIES, { as_of_seq: 9, replies: [{ entry: 'f', total: 5, lines: [line('c', 5), line('d', 6), line('e', 7)] }] })
  it('counts a reply loaded since its entry was read, once, and gives it its line', () => {
    const f = repliesOf([row('n', 12, { target: 'f' }), row('e', 7, { target: 'f' }), F], read).get('f')!
    expect([f.total, f.lines.map((l) => l.id)]).toEqual([6, ['c', 'd', 'e', 'n']])
    // Read again, the page names the new one itself.
    const again = learn(read, { as_of_seq: 12, replies: [{ entry: 'f', total: 6, lines: [line('d', 6), line('e', 7), line('n', 12)] }] })
    expect(repliesOf([row('n', 12, { target: 'f' }), F], again).get('f')!.total).toBe(6)
  })
  it('gives an entry whose page named no reply the ones that came since', () => {
    expect(repliesOf([row('n', 12, { target: 'f' }), F], NO_REPLIES).get('f')).toMatchObject({ total: 1, lines: [{ id: 'n', excerpt: 'words of n' }] })
    expect(repliesOf([row('x', 12, { type: 'correction', target: 'f' }), F], NO_REPLIES).size).toBe(0)
  })
  it('names a writer whole whose handle the row cut, when one member alone fits it', () => {
    const cut = row('n', 12, { target: 'f', author: 'implementer-of-the-e', truncated: true })
    const by = (...handles: string[]) => repliesOf([cut, F], NO_REPLIES, handles.map((handle) => ({ handle, kind: 'agent' })) as MemberView[]).get('f')!.lines[0]!.author
    expect(by('impl-1', 'implementer-of-the-exports-2')).toBe('implementer-of-the-exports-2')
    expect(by('implementer-of-the-exports-1', 'implementer-of-the-exports-2')).toBe('implementer-of-the-e')
  })
  it('knows what a row answers, from the read or a loaded row', () => {
    const r = row('n', 12, { target: 'f' })
    expect(answeredLine(r, NO_REPLIES, () => F)?.author).toBe('codex-2')
    expect(answeredLine(r, learn(NO_REPLIES, { as_of_seq: 1, answering: [line('f', 1, { author: 'codex-2-with-a-longer-name' })] }), () => F)?.author).toBe('codex-2-with-a-longer-name')
    expect([answersTo(row('q', 1, { type: 'answer', target: 'z' })), answersTo(row('q', 1, { type: 'finding', target: 'z' }))]).toEqual(['z', undefined])
  })
})

describe('a line (ui_reply_lines_say)', () => {
  it('says what became of its reply, and keeps none of the words taken back', () => {
    const k = learn(NO_REPLIES, { as_of_seq: 9, replies: [{ entry: 'f', total: 1, lines: [line('e', 7)] }] })
    const now = (state: string, reason: NonNullable<EntryRow['why']>['reason']) => relearn(k, { id: 'e', state, why: { reason, at: 9 } }).lines.get('e')!
    const said = [now('withdrawn', 'withdrawn'), line('e', 7, { redacted: true, excerpt: undefined }), now('superseded', 'corrected'), now('superseded', 'superseded'), now('current', 'aged')].map((l) => `${lineSays(l)}: ${lineWords(l)}`)
    expect(said).toEqual(['Withdrawn: ', 'Redacted: ', 'Corrected: words of e', 'Superseded: words of e', 'undefined: words of e'])
    expect(lineOf(row('e', 7, { state: 'withdrawn' })).excerpt).toBeUndefined()
  })
  it('leaves out the handle that only addressed the entry’s writer', () => {
    expect(lineWords(line('e', 7, { excerpt: '@codex-2 **Good** catch.' }), 'codex-2')).toBe('Good catch.')
    expect(lineWords(line('e', 7, { excerpt: '@codex-20 has it.' }), 'codex-2')).toBe('@codex-20 has it.')
  })
  it('counts answers as answers, and anything else as replies', () => {
    const a = line('a', 2, { type: 'answer' })
    expect([repliesText({ total: 1, lines: [a] }), repliesText({ total: 2, lines: [a, line('n', 3)] }), repliesText({ total: 1, lines: [line('n', 3)] })]).toEqual(['1 answer', '2 replies', '1 reply'])
  })
})

describe('a line whose entry is read again (ui_reply_lines_again)', () => {
  const read = learn(NO_REPLIES, { as_of_seq: 9, replies: [{ entry: 'f', total: 2, lines: [line('a', 5, { author: 'impl-1-whole' }), line('b', 6, { redacted: true, excerpt: undefined })] }] })
  it('says what the entry says now, and stays redacted when it was', () => {
    const marker = 'redacted by lead, 3 Dec: a token'
    const again = learn(read, { as_of_seq: 12, entries: [row('a', 5, { target: 'f', excerpt: marker }), row('b', 6, { target: 'f', excerpt: marker })] })
    expect(repliesOf([], again).get('f')!.lines).toMatchObject([{ id: 'a', author: 'impl-1-whole', excerpt: marker }, { id: 'b', redacted: true, excerpt: undefined }])
    expect(repliesOf([], again).get('f')!.total).toBe(2)
  })
})

describe('renewed', () => {
  it('keeps the older rows that the newest page still joins on to, and none past a gap', () => {
    const old = [row('c', 3), row('b', 2), row('a', 1)]
    expect(renewed(old, [row('d', 4), row('c', 3)])?.map((r) => r.id)).toEqual(['d', 'c', 'b', 'a'])
    expect(renewed(old, [row('f', 6), row('e', 5)])).toBeUndefined()
    expect(renewed(old, [])).toBeUndefined()
  })
})

describe('a cut line (ui_cut_at_word)', () => {
  const text = 'Reproduced with order 1048: the export keeps one.'
  it('ends at a word at every width, without the stop after it', () => {
    for (let n = 10; n < text.length; n++) {
      const cut = cutToFit(text, (end) => end <= n)
      expect(text.startsWith(cut) && /^[\s:.]/.test(text.slice(cut.length)), cut).toBe(true)
    }
    expect(cutToFit(text, (end) => end <= 28)).toBe('Reproduced with order 1048')
  })
  it('cuts in a word only where not even the first one fits, and between letters that write no spaces', () => {
    expect(cutToFit(text, (end) => end <= 4)).toBe('Repr')
    expect(cutToFit(text, (end) => end <= 4, true), 'words only').toBe('')
    expect(cutToFit('𝕏𝕏𝕏𝕏', (end) => end <= 5)).toBe('𝕏𝕏')
    expect(wordEnds('返金の日')).toEqual([1, 2, 3])
  })
})
