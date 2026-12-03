import { describe, expect, it } from 'vitest'
import { hasMarks, headingStarts, headingsOf, mergeWhole, sectionsOf, type Base } from './docEdit'

const v6: Base = {
  version: 6,
  parts: [
    { id: 'h1', text: '## The problem\n\nA guest has no account.\n\n' },
    { id: 'h2', text: '## What a guest sees\n\nAn email and the card.\n\n' },
    { id: 'h3', text: '## Building it\n\nPA-41 builds the form.\n' },
  ],
}
const whole = (b: Base) => b.parts.map((p) => p.text).join('')
const with3 = (text: string): Base => ({ version: 7, by: 'pat', parts: [v6.parts[0]!, v6.parts[1]!, { id: 'h3', text }] })

describe('sectionsOf', () => {
  it('splits at each heading outside fenced code, any text before the first heading first', () => {
    expect(sectionsOf('Intro\n## A\n\n```\n## not\n```\n## B\n')).toEqual(['Intro\n', '## A\n\n```\n## not\n```\n', '## B\n'])
    expect(headingsOf('Intro\n## A\n## B')).toEqual(['A', 'B'])
  })

  it('gives where each heading starts, for the whole text\'s list of sections', () => {
    expect(headingStarts('Intro\n## A\n\n```\n## not\n```\n## B\n')).toEqual([
      { heading: 'A', at: 6 },
      { heading: 'B', at: 27 },
    ])
    expect(headingStarts('')).toEqual([])
  })
})

describe('Carry mine over, the whole text', () => {
  it('keeps the order mine moved sections to, with the text they changed meanwhile', () => {
    const mine = '## Building it\n\nPA-41 builds the form.\n\n## The problem\n\nA guest has no account.\n\n## What a guest sees\n\nAn email and the card.\n'
    const m = mergeWhole(v6, with3('## Building it\n\nPA-41 and PA-42 build it.\n'), mine)
    expect(m.text).toBe(mine.replace('PA-41 builds the form.', 'PA-41 and PA-42 build it.'))
    expect(m).toMatchObject({ changed: [], added: 0, moved: true, both: [] })
  })

  it('puts in both sides changes to different sections, their new section after the one it follows, and drops one they took out', () => {
    const next: Base = { version: 7, by: 'pat', parts: [v6.parts[0]!, v6.parts[1]!, { id: 'h4', text: '## Gift cards later\n\nNot now.\n' }] }
    const m = mergeWhole(v6, next, whole(v6).replace('no account.', 'no account and needs none.'))
    expect(m.text).toBe('## The problem\n\nA guest has no account and needs none.\n\n## What a guest sees\n\nAn email and the card.\n\n## Gift cards later\n\nNot now.\n')
    expect(m).toMatchObject({ changed: [1], added: 0, moved: false, both: [] })
  })

  it('keeps both texts of a section both changed, between marks, and a section mine changed that they took out', () => {
    const m = mergeWhole(v6, with3('## Building it\n\nPA-42 builds it.\n'), whole(v6).replace('PA-41 builds the form.', 'PA-41 builds the form and the link.'))
    expect(m.text.endsWith('## Building it\n\n<<<<<<< Yours\nPA-41 builds the form and the link.\n=======\nPA-42 builds it.\n>>>>>>> Version 7, pat’s\n')).toBe(true)
    expect(m.both).toEqual(['Building it'])
    expect(hasMarks(m.text)).toBe(true)
    const gone: Base = { version: 7, parts: v6.parts.slice(0, 2) }
    const g = mergeWhole(v6, gone, whole(v6).replace('PA-41 builds the form.', 'PA-41 builds it.'))
    expect(g.text.endsWith('## Building it\n\nPA-41 builds it.\n')).toBe(true)
    expect(g.both).toEqual(['Building it'])
    expect(hasMarks(g.text)).toBe(false)
  })

  it('keeps both texts of a section mine renamed that they changed: theirs where it was, mine after it', () => {
    const m = mergeWhole(v6, with3('## Building it\n\nPA-42 builds it.\n'), whole(v6).replace('## Building it', '## Making it'))
    expect(m.text).toBe(whole(v6).replace('## Building it\n\nPA-41 builds the form.\n', '## Building it\n\nPA-42 builds it.\n\n## Making it\n\nPA-41 builds the form.\n'))
    expect(m).toMatchObject({ changed: [3], added: 1, moved: false, both: ['Building it'] })
    expect(hasMarks(m.text)).toBe(false)
  })

  it('takes the same change made on both sides once', () => {
    const t = '## Building it\n\nPA-42 builds it.\n'
    const m = mergeWhole(v6, with3(t), whole(v6).replace('## Building it\n\nPA-41 builds the form.\n', t))
    expect(m.text).toBe(whole(with3(t)))
    expect(m).toMatchObject({ changed: [3], both: [] })
  })
})
