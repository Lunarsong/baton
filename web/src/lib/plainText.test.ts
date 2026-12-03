// An entry's words on one line, as plain text (R283): the marks go, the
// words stay, read as the ticket's own renderer reads the Markdown.
import { describe, expect, it } from 'vitest'
import { plainText } from './markdown'

const ID = 'at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y'

describe('plainText (R283)', () => {
  it('keeps a fenced block’s words and drops its fence lines', () => {
    expect(plainText('```\nThree levels: the summary row.\n```\n\nWhich level?')).toBe('Three levels: the summary row. Which level?')
    expect(plainText('~~~ts\nconst a = 1\nconst b = 2\n~~~')).toBe('const a = 1 const b = 2')
    expect(plainText('Before:\n\n    indented code\n\nafter.')).toBe('Before: indented code after.')
  })
  it('reads a text cut inside a fenced block as its words', () => {
    expect(plainText('```\nThree levels: the summary row for each month, the line per')).toBe('Three levels: the summary row for each month, the line per')
    expect(plainText('Here:\n\n```sql\nselect * from orders where')).toBe('Here: select * from orders where')
  })
  it('drops quote, heading and list marks at a line’s start', () => {
    expect(plainText('> The bank’s totals differ.\n> By 4.20.')).toBe('The bank’s totals differ. By 4.20.')
    expect(plainText('## Refunds\n\nWhich file?')).toBe('Refunds Which file?')
    expect(plainText('- one\n- two\n\n1. three\n2) four')).toBe('one two three four')
    expect(plainText('- [ ] export\n- [x] check')).toBe('[ ] export [x] check')
  })
  it('drops emphasis marks around words and keeps a word’s own underscores and asterisks', () => {
    expect(plainText('**Start** from the _line_ level, *now*, ~~not~~ __later__.')).toBe('Start from the line level, now, not later.')
    expect(plainText('Set may_approve and snake_case_name; the product is a*b.')).toBe('Set may_approve and snake_case_name; the product is a*b.')
    expect(plainText('Is `may_approve` on, and **may_approve** too?')).toBe('Is may_approve on, and may_approve too?')
  })
  it('keeps a code span’s words as typed', () => {
    expect(plainText('Run `make **all**` then `a_b`.')).toBe('Run make **all** then a_b.')
    expect(plainText('A `![x](y)` stays.')).toBe('A ![x](y) stays.')
  })
  it('says a link’s words, and a host-marked path as typed', () => {
    expect(plainText('See [the export](https://example.com/x) and https://example.com/y.')).toBe('See the export and https://example.com/y.')
    expect(plainText(String.raw`Run [D:\captures\run-3](host:win-1).`)).toBe(String.raw`Run D:\captures\run-3.`)
    expect(plainText('Cut in [the export](https://exa', { cut: true })).toBe('Cut in the export')
    expect(plainText('Not cut: [the export](https://exa')).toBe('Not cut: [the export](https://exa')
  })
  it('says "(picture)" for a picture, whole or cut by the row’s budget (R286)', () => {
    expect(plainText(`Is this the logo? ![logo](attachment:${ID}) Or ![b](https://example.com/b.png)`)).toBe('Is this the logo? (picture) Or (picture)')
    for (const cut of [`![logo](attachment:${ID.slice(0, 9)}`, '![logo](attach', '![logo]', '![lo']) expect(plainText(`Is this the logo? ${cut}`, { cut: true })).toBe('Is this the logo? (picture)')
    // Words that were not cut keep their marks (N1).
    expect(plainText('Wow![ really')).toBe('Wow![ really')
    expect(plainText('Is this the logo? ![lo')).toBe('Is this the logo? ![lo')
  })
  it('drops the opener of emphasis or a code span whose close the cut took, in the last run of words (R286)', () => {
    expect(plainText('We must **decide by Friday whether the line per…', { cut: true })).toBe('We must decide by Friday whether the line per…')
    expect(plainText('Should the export run `baton export --level summary --…', { cut: true })).toBe('Should the export run baton export --level summary --…')
    for (const [words, plain] of [['Start ~~the old plan', 'Start the old plan'], ['Then _the new one', 'Then the new one'], ['Then ___the new one', 'Then the new one'], ['Run ``make all', 'Run make all']]) expect(plainText(words, { cut: true })).toBe(plain)
    // A mark closed later, a mark inside a word, a lone mark between spaces stay.
    expect(plainText('Totals * 2, and a*b; *x* and `y`, then *args and **kw', { cut: true })).toBe('Totals * 2, and a*b; x and y, then *args and kw')
    // A cut link's words lose their opener too; an earlier run keeps its marks.
    expect(plainText('See [**the export](https://exa', { cut: true })).toBe('See the export')
    expect(plainText('Use **x `code` and **more', { cut: true })).toBe('Use **x code and more')
  })
  it('keeps every mark of words that were not cut (R286)', () => {
    for (const words of ['Pass *args and **kwargs', 'Use the *args form', 'We must **decide by', 'Run `make all', 'Old ~~plan']) expect(plainText(words)).toBe(words)
  })
  it('keeps what is not Markdown, and makes one line', () => {
    expect(plainText('Totals: 4 < 5 & 6 > 5.\nNext line\t here.')).toBe('Totals: 4 < 5 & 6 > 5. Next line here.')
    expect(plainText('| a | b |\n|---|---|\n| 1 | 2 |')).toBe('a b 1 2')
    expect(plainText('')).toBe('')
  })
  it('with lines, keeps a table row’s cells on one line (R286)', () => {
    expect(plainText('| **a** | b |\n|---|---|\n| 1 | 2 |', { lines: true })).toBe('a b\n1 2')
  })
  it('reads a backslash escape as its mark, and an entity as its character', () => {
    expect(plainText(String.raw`\*not emphasis\* and \_kept\_`)).toBe('*not emphasis* and _kept_')
    expect(plainText('4 &amp; 5 &lt; 6 &copy;')).toBe('4 & 5 < 6 ©')
  })
})
