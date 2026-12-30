import { describe, expect, it } from 'vitest'
import { applyChange, bothChanged, carryOver, composeSection, sentenceWords, headingLevel, headingOf, headingsOf, partOf, pictureAt, rebase, saveChange, wordMarks, type Base, type SaveIO } from './docEdit'

describe('pictureAt (R361)', () => {
  const text = '## The problem\n\nA guest has no account.\n'
  it('puts a picture asked for above the first heading after its line, and leaves every other caret', () => {
    expect(pictureAt(text, 0)).toBe('## The problem'.length)
    expect(pictureAt(`\n\n${text}`, 1)).toBe('\n\n## The problem'.length)
    expect(pictureAt(text, 3)).toBe(3)
    expect(pictureAt(text, text.length)).toBe(text.length)
    expect(pictureAt('## Only a heading', 0)).toBe('## Only a heading'.length)
    expect(pictureAt('No heading yet.', 0)).toBe(0)
  })
})

describe('headingsOf', () => {
  it('finds each heading outside fenced code, as the server splits the text', () => {
    const text = '## The problem\n\nText.\n\n```md\n## Not a heading\n~~~\n## Still code\n```\n\n### What a guest sees ##\n\n~~~~\n# no\n~~~~\n#nospace\n## Building it\n'
    expect(headingsOf(text)).toEqual(['The problem', 'What a guest sees', 'Building it'])
    expect(headingsOf('A line first\n## One')).toEqual(['One'])
  })
})

const v6: Base = {
  version: 6,
  parts: [
    { id: 'h1', text: '## The problem\n\nA guest has no account.\n\n' },
    { id: 'h2', text: '## What a guest sees\n\nAn email and the card.\n\n' },
    { id: 'h3', text: '## Finding an order later\n\nA guest finds an order as PA-D7 settled.\n' },
  ],
}

const conflict = () => Object.assign(new Error('version_conflict'), { problem: { status: 409, code: 'version_conflict' } })

describe('a section in the whole text', () => {
  it('reads a heading line', () => {
    expect([headingLevel('### Sub\n\ntext'), headingLevel('no heading'), headingOf('## Finding an order later ##\n\nx')]).toEqual([3, 2, 'Finding an order later'])
  })

  it('composes a section: the heading line, a blank line, the text', () => {
    expect(composeSection(2, ' Gift cards later ', '\n\nCard only for now.\n\n')).toBe('## Gift cards later\n\nCard only for now.\n')
    expect(composeSection(3, 'Empty', '  \n')).toBe('### Empty\n')
  })

  it('puts an edited section in its place and keeps every other section as read', () => {
    const text = applyChange(v6.parts, { kind: 'edit', id: 'h2', text: '## What a guest sees\n\nAn email alone.\n' })
    expect(text).toBe('## The problem\n\nA guest has no account.\n\n## What a guest sees\n\nAn email alone.\n\n## Finding an order later\n\nA guest finds an order as PA-D7 settled.\n')
  })

  it('adds a section after the one it was asked after, not at the end', () => {
    const text = applyChange(v6.parts, { kind: 'add', after: 'h1', text: '## Gift cards later\n\nCard only.\n' })
    expect(text.indexOf('## Gift cards later')).toBeGreaterThan(text.indexOf('## The problem'))
    expect(text.indexOf('## Gift cards later')).toBeLessThan(text.indexOf('## What a guest sees'))
    expect(text).toContain('A guest has no account.\n\n## Gift cards later\n\nCard only.\n\n## What a guest sees')
  })

  it('adds after the last section with a blank line between', () => {
    expect(applyChange(v6.parts, { kind: 'add', after: 'h3', text: '## Building it\n' })).toMatch(/PA-D7 settled\.\n\n## Building it\n$/)
  })
})

describe('a save refused because someone saved meanwhile', () => {
  const v7other: Base = { version: 7, by: 'pat', parts: [v6.parts[0]!, v6.parts[1]!, { id: 'h3', text: '## Finding an order later\n\nA guest finds an order from the receipt link.\n' }] }
  const mine = { kind: 'edit' as const, id: 'h2', text: '## What a guest sees\n\nAn email alone.\n' }

  it('sends again onto the new version when only another section changed, keeping their change', () => {
    const r = rebase(v6, v7other, mine)
    expect(r.ok).toBe(true)
    if (!r.ok) return
    expect(r.text).toContain('An email alone.')
    expect(r.text).toContain('from the receipt link.')
    expect(r.text).not.toContain('as PA-D7 settled.')
  })

  it('shows theirs when the same section changed, and when they removed it', () => {
    const r = rebase(v6, v7other, { kind: 'edit', id: 'h3', text: '## Finding an order later\n\nMine.\n' })
    expect(r).toEqual({ ok: false, theirs: v7other.parts[2] })
    expect(rebase(v6, { version: 7, parts: v6.parts.slice(0, 2) }, { kind: 'edit', id: 'h3', text: 'x' })).toEqual({ ok: false })
  })

  it('takes a change only in the trailing blank lines as the same section', () => {
    const v7 = { version: 7, parts: [v6.parts[0]!, { id: 'h2', text: '## What a guest sees\n\nAn email and the card.\n' }, v6.parts[2]!] }
    expect(rebase(v6, v7, mine).ok).toBe(true)
  })

  it('puts a new section after its section in the new version, or where it was when that one is gone', () => {
    const add = { kind: 'add' as const, after: 'h2', text: '## Gift cards later\n' }
    const moved: Base = { version: 7, parts: [v6.parts[1]!, v6.parts[0]!, v6.parts[2]!] }
    const r = rebase(v6, moved, add)
    expect(r.ok && r.text.indexOf('## Gift cards later')).toBe(r.ok ? r.text.indexOf('## The problem') - '## Gift cards later\n\n'.length : -1)
    const gone: Base = { version: 7, parts: [v6.parts[0]!, v6.parts[2]!] }
    const g = rebase(v6, gone, add)
    expect(g.ok && g.text).toBe('## The problem\n\nA guest has no account.\n\n## Finding an order later\n\nA guest finds an order as PA-D7 settled.\n\n## Gift cards later\n')
  })

  it('carries an edit of a removed section over as a new section after the one before it', () => {
    const gone: Base = { version: 7, parts: [v6.parts[0]!, v6.parts[2]!] }
    expect(carryOver(v6, gone, { kind: 'edit', id: 'h2', text: 'x' })).toEqual({ kind: 'add', after: 'h1', text: 'x' })
    expect(carryOver(v6, v7other, mine)).toBe(mine)
  })

  it('carries an edit of a removed first section over as the first section, not the last', () => {
    const gone: Base = { version: 7, parts: [v6.parts[1]!, v6.parts[2]!] }
    const c = carryOver(v6, gone, { kind: 'edit', id: 'h1', text: '## The problem\n\nA guest has no account yet.\n' })
    expect(c).toEqual({ kind: 'add', after: null, text: '## The problem\n\nA guest has no account yet.\n' })
    const text = applyChange(gone.parts, c)
    expect(text.startsWith('## The problem\n\nA guest has no account yet.\n\n## What a guest sees')).toBe(true)
    expect(text.endsWith('as PA-D7 settled.\n')).toBe(true)
  })
})

describe('bothChanged', () => {
  const was = 'A guest finds an order as PA-D7 settled. The email names the shop.'
  it('names the sentence both sides changed', () => {
    const theirs = 'A guest finds an order from the link in the receipt email as PA-D7 settled. The email names the shop.'
    const mine = 'A guest opens the order as PA-D7 settled. The email names the shop. The link works for 30 days.'
    expect(bothChanged(was, theirs, mine)).toBe(0)
    expect(sentenceWords(0)).toBe('the first sentence')
    expect(sentenceWords(11)).toBe('sentence 12')
  })
  it('names the second sentence when both changed only it', () => {
    expect(bothChanged(was, 'A guest finds an order as PA-D7 settled. The email names the shop and the order.', 'A guest finds an order as PA-D7 settled. The receipt names the shop.')).toBe(1)
  })
  it('names none when each side changed another sentence, or one added a sentence after', () => {
    expect(bothChanged(was, 'A guest opens an order as PA-D7 settled. The email names the shop.', 'A guest finds an order as PA-D7 settled. The receipt names the shop.')).toBeUndefined()
    expect(bothChanged(was, `${was} It works for 30 days.`, `${was} It ends in a week.`)).toBeUndefined()
  })
  it('reads a stop followed by a small letter, as in "e.g. the", inside one sentence', () => {
    const eg = 'Pick a way in, e.g. the email link. The receipt names the shop.'
    expect(bothChanged(eg, 'Pick a way in, e.g. the text link. The receipt names the shop.', 'Choose a way in, e.g. the email link. The receipt names the shop.')).toBe(0)
    expect(bothChanged(eg, 'Pick a way in, e.g. the email link. The receipt names it.', 'Pick a way in, e.g. the email link. The email names the shop.')).toBe(1)
  })
})

describe('saveChange', () => {
  function io(reads: Base[], refusals: number): SaveIO & { sent: { text: string; expected: number }[] } {
    const sent: { text: string; expected: number }[] = []
    return {
      sent,
      save: async (text, expected) => {
        sent.push({ text, expected })
        if (sent.length <= refusals) throw conflict()
        return { version: expected + 1 }
      },
      read: async () => reads.shift()!,
    }
  }

  it('sends once when nobody saved meanwhile', async () => {
    const x = io([], 0)
    expect(await saveChange(x, v6, { kind: 'edit', id: 'h1', text: '## The problem\n\nNew.\n' })).toEqual({ saved: 7 })
    expect(x.sent.map((s) => s.expected)).toEqual([6])
  })

  it('sends again with the new version, its text carrying the other save', async () => {
    const v7: Base = { version: 7, by: 'pat', parts: [v6.parts[0]!, v6.parts[1]!, { id: 'h3', text: '## Finding an order later\n\nTheirs.\n' }] }
    const x = io([v7], 1)
    expect(await saveChange(x, v6, { kind: 'edit', id: 'h1', text: '## The problem\n\nMine.\n' })).toEqual({ saved: 8 })
    expect(x.sent.map((s) => s.expected)).toEqual([6, 7])
    expect(x.sent[1]!.text).toContain('Theirs.')
    expect(x.sent[1]!.text).toContain('Mine.')
  })

  it('returns the new version and theirs when the same section changed, sending nothing more', async () => {
    const v7: Base = { version: 7, by: 'pat', parts: [{ id: 'h1', text: '## The problem\n\nTheirs.\n\n' }, v6.parts[1]!, v6.parts[2]!] }
    const x = io([v7], 1)
    expect(await saveChange(x, v6, { kind: 'edit', id: 'h1', text: '## The problem\n\nMine.\n' })).toEqual({ refused: v7, theirs: v7.parts[0] })
    expect(x.sent).toHaveLength(1)
  })

  it('throws any other refusal', async () => {
    const x: SaveIO = { save: async () => Promise.reject(Object.assign(new Error('no'), { problem: { status: 422, code: 'doc_invalid' } })), read: async () => v6 }
    await expect(saveChange(x, v6, { kind: 'edit', id: 'h1', text: '## A\n' })).rejects.toThrow('no')
  })
})

describe('wordMarks', () => {
  it('marks the words one side put in and took out', () => {
    expect(wordMarks('A guest finds an order as settled.', 'A guest opens the order as settled.')).toEqual([
      { text: 'A guest ' },
      { text: 'finds', mark: 'del' },
      { text: 'opens', mark: 'ins' },
      { text: ' ' },
      { text: 'an', mark: 'del' },
      { text: 'the', mark: 'ins' },
      { text: ' order as settled.' },
    ])
  })
})

describe('a redacted version, whose sections have no heading lines left', () => {
  it('is saved again under the headings its outline keeps', () => {
    const o = (id: string, level: number, heading: string) => ({ id, level, heading })
    const parts = [partOf(o('h1', 1, 'Refunds'), 'redacted by lead'), partOf(o('h2', 3, 'Limits'), ''), partOf(o('h3', 2, 'Open'), '')]
    expect(applyChange(parts, { kind: 'edit', id: 'h2', text: '### Limits\n\nTwenty.\n' })).toBe('# Refunds\n\nredacted by lead\n\n### Limits\n\nTwenty.\n\n## Open\n')
    expect(partOf(o('h1', 1, 'Refunds'), '# Refunds\n\nAs read.\n')).toEqual({ id: 'h1', text: '# Refunds\n\nAs read.\n' })
  })
})
