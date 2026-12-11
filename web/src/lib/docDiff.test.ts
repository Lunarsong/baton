// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { diffCount, docDiff, hasWideTable, type Block } from './docDiff'

// A block as a short line: its side's sign, its tag, and its words with those taken out as [-x-] and those put in as {+x+}.
const sign = { both: '', before: '-', after: '+' } as const
function say(b: Block): string {
  const words = (x: Block): string =>
    x.type === 'group'
      ? x.children.map(say).join(x.tag === 'tr' ? ' | ' : ' / ')
      : x.runs.map((r) => `${r.space ? ' ' : ''}${r.kind === 'del' && x.side === 'both' ? `[-` : r.kind === 'ins' && x.side === 'both' ? `{+` : ''}${r.pieces.map((p) => p.text).join('')}${x.side !== 'both' || r.kind === 'same' ? '' : r.kind === 'del' ? '-]' : '+}'}`).join('')
  const bare = b.side === 'both' && ['td', 'th', 'tr', 'text', 'thead', 'tbody', 'line'].includes(b.tag)
  return bare ? words(b) : `${sign[b.side]}${b.tag}(${words(b)})`
}
const diff = (a: string, b: string) => docDiff(a, b).map(say)

const table = (head: string[], ...rows: string[][]) => [head, head.map(() => '---'), ...rows].map((r) => `| ${r.join(' | ')} |`).join('\n')

describe('a paragraph', () => {
  it('keeps its words, with those taken out and those put in marked', () => {
    expect(diff('A guest pays with a card.', 'A guest pays with a link.')).toEqual(['p(A guest pays with a [-card.-] {+link.+})'])
  })

  it('marks a word whose formatting alone changed, and keeps each word’s own', () => {
    const [p] = docDiff('Pay in full.', 'Pay **in** full.')
    expect(say(p!)).toBe('p(Pay [-in-] {+in+} full.)')
    const ins = p!.type === 'leaf' ? p!.runs.find((r) => r.kind === 'ins')! : undefined
    expect(ins!.pieces[0]!.wraps.map((w) => w.tag)).toEqual(['strong'])
  })

  it('one that shares too little is taken out whole and the new one put in whole', () => {
    expect(diff('Old words here.', 'Nothing like that at all.')).toEqual(['-p(Old words here.)', '+p(Nothing like that at all.)'])
  })

  it('never shows the markdown it is written in', () => {
    const a = `Pay **now**, see [the rules](https://example.com).\n\n${table(['Case', 'Where'], ['Tax', 'till'])}\n\n\`\`\`\ntotal = 1\n\`\`\``
    const b = `Pay *later*, see [the rules](https://example.com).\n\n${table(['Case', 'Where'], ['Tax', 'email'])}\n\n\`\`\`\ntotal = 2\n\`\`\``
    const said = diff(a, b).join('\n')
    for (const raw of ['**', '*later', '```', '|---', '---', '](']) expect(said).not.toContain(raw)
  })
})

it('a list’s first number, a column’s alignment or code drawn as a diagram is a change, its words the same', () => {
  expect(diff('1. a\n2. b', '3. a\n4. b')).toEqual(['-ol(-li(a) / -li(b))', '+ol(+li(a) / +li(b))'])
  expect(diffCount(docDiff(table(['a', 'b'], ['1', '2']), '| a | b |\n|:--|--:|\n| 1 | 2 |'))).toBe(4)
  expect(diff('```mermaid\ngraph TD\n```', '```text\ngraph TD\n```')).toEqual(['-pre(-line(graph TD))', '+pre(+line(graph TD))'])
})

it('another picture under the same words is a change', () => {
  const a = 'See ![Till](attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y) here.'
  const [p] = docDiff(a, a.replace('9Y)', '9Z)'))
  expect(say(p!)).toBe('p(See [-[picture: Till]-] {+[picture: Till]+} here.)')
  expect(diffCount(docDiff(a, a))).toBe(0)
})

describe('a list and a code block', () => {
  it('an item put in is marked whole, the rest kept', () => {
    expect(diff('1. Read.\n2. Send.', '1. Read.\n2. Round each line.\n3. Send.')).toEqual(['ol(li(Read.) / +li(Round each line.) / li(Send.))'])
  })

  it('code is compared by line, its spaces as typed', () => {
    expect(diff('```\na = 1\nb = 2\n```', '```\na = 1\nb = 3\n```')).toEqual(['pre(a = 1 / b = [-2-]{+3+})'])
  })
})

describe('a table', () => {
  const v1 = table(['Case', 'Where', 'Rounds'], ['Tax', 'each line', 'up'], ['Gift card', 'never', 'no'])

  it('a cell’s words, a row and a column put in', () => {
    expect(diff(v1, table(['Case', 'Where', 'Rounds', 'Who'], ['Tax', 'each line', 'down', 'till'], ['Refund', 'each line', 'up', 'shop'], ['Gift card', 'never', 'no', 'none']))).toEqual([
      'table(Case | Where | Rounds | +th(Who) / Tax | each line | [-up-]{+down+} | +td(till) / +tr(+td(Refund) | +td(each line) | +td(up) | +td(shop)) / Gift card | never | no | +td(none))',
    ])
  })

  it('a column whose heading alone changed is the same column, renamed', () => {
    expect(diff(v1, v1.replace('Where', 'Place'))).toEqual(['table(Case | [-Where-]{+Place+} | Rounds / Tax | each line | up / Gift card | never | no)'])
  })

  it('a column that moved is taken out where it was and put in where it is', () => {
    expect(diff(v1, table(['Case', 'Rounds', 'Where'], ['Tax', 'up', 'each line'], ['Gift card', 'no', 'never']))).toEqual([
      'table(Case | -th(Where) | Rounds | +th(Where) / Tax | -td(each line) | up | +td(each line) / Gift card | -td(never) | no | +td(never))',
    ])
  })

  it('renamed, added and moved at once: where nothing tells which column is which, the two tables show whole', () => {
    const v2 = table(['Case', 'Rounds', 'Place', 'Who'], ['Tax', 'up', 'on the receipt', 'till'], ['Gift card', 'no', 'nowhere', 'none'])
    const blocks = docDiff(v1, v2)
    expect(blocks.map((b) => [b.side, b.tag])).toEqual([
      ['before', 'table'],
      ['after', 'table'],
    ])
    // Each side whole: every cell of its own, none of the other's.
    expect(say(blocks[0]!)).toContain('-tr(-td(Tax) | -td(each line) | -td(up))')
    expect(say(blocks[1]!)).toContain('+tr(+td(Tax) | +td(up) | +td(on the receipt) | +td(till))')
  })

  it('renamed, added and moved at once, the cells telling each column: one table, every cell under its own heading', () => {
    const a = table(['Case', 'Where', 'Rounds', 'Note'], ['Tax', 'each line', 'up', 'x'], ['Gift card', 'never', 'no', 'y'])
    const b = table(['Note', 'Case', 'Place', 'Rounds', 'Who'], ['x', 'Tax', 'each line', 'up', 'till'], ['y', 'Gift card', 'never', 'no', 'none'])
    expect(diff(a, b)).toEqual([
      'table(+th(Note) | Case | [-Where-]{+Place+} | Rounds | -th(Note) | +th(Who) / +td(x) | Tax | each line | up | -td(x) | +td(till) / +td(y) | Gift card | never | no | -td(y) | +td(none))',
    ])
  })

  it('a heading twice tells no column, so a change there shows both whole', () => {
    expect(docDiff(table(['Case', 'Note', 'Note'], ['Tax', 'a', 'b']), table(['Case', 'Note'], ['Tax', 'b'])).map((b) => b.side)).toEqual(['before', 'after'])
  })

  it('a column counts once, and more than three columns are too wide for half the page', () => {
    const wider = docDiff(v1, table(['Case', 'Where', 'Rounds', 'Who'], ['Tax', 'each line', 'up', 'till'], ['Gift card', 'never', 'no', 'none']))
    expect(diffCount(wider)).toBe(1)
    expect(hasWideTable(wider)).toBe(true)
    expect(hasWideTable(docDiff(v1, v1))).toBe(false)
  })
})
