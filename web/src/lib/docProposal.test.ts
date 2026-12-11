import { describe, expect, it } from 'vitest'
import { unchangedWords } from './docHistory'
import { andNumbers, approvalDiff, blockedWords, changesWords, editView, keepEditView, namePictures, namesAdded, proposalLink, proposedDiff, sectionsTouched, sinceWords, splitSections, storedEditView, tokens, wordOps } from './docProposal'

const A = 'A guest finds an order with its number, as PA-D7 settled.'
const B = 'A guest finds an order from the receipt link, as PA-D7 settled.\n\nThe link works for 30 days.'

describe('splitSections', () => {
  it('splits at ATX headings outside fenced code, dropping text before the first', () => {
    const t = 'intro\n## One\n\nFirst.\n\n```\n## not a heading\n```\n### Two ##\nSecond.\n'
    expect(splitSections(t)).toEqual([
      { heading: 'One', level: 2, body: 'First.\n\n```\n## not a heading\n```' },
      { heading: 'Two', level: 3, body: 'Second.' },
    ])
  })
})

describe('the word diff', () => {
  const ops = wordOps(tokens(A), tokens(B))

  it('takes out and puts in whole runs, keeping the common start and end', () => {
    expect(ops.filter((o) => o.kind === 'del').map((o) => o.tok)).toEqual(['with', 'its', 'number,'])
    expect(ops.filter((o) => o.kind === 'ins').map((o) => o.tok)).toEqual(['from', 'the', 'receipt', 'link,', '\n\n', 'The', 'link', 'works', 'for', '30', 'days.'])
  })

  it('past its bound takes the middle out and puts it in whole, as the server does', () => {
    const cut = wordOps(['a', 'x', 'y', 'b'], ['a', 'y', 'x', 'b'], 1)
    expect(cut.map((o) => `${o.kind}:${o.tok}`)).toEqual(['same:a', 'del:x', 'del:y', 'ins:y', 'ins:x', 'same:b'])
  })
})

describe('proposedDiff', () => {
  const current = [
    { id: 'h1', heading: 'The problem', body: 'A shopper stops at sign-up.' },
    { id: 'h2', heading: 'Finding an order later', body: A },
    { id: 'h3', heading: 'What we leave out', body: 'A hidden account per email.' },
  ]

  it('names each section changed, added and removed, in the proposal’s order, one removed with no number; those left alone stay out', () => {
    const d = proposedDiff(current, `## The problem\n\nA shopper stops at sign-up.\n\n## Finding an order later\n\n${B}\n\n## Saved cards\n\nNot for guests.\n`)
    expect(d.changes.map((c) => [c.id, c.n, c.change])).toEqual([
      ['h2', 2, 'changed'],
      ['new-3', 3, 'added'],
      ['h3', undefined, 'removed'],
    ])
    expect(unchangedWords(d.outline, d.changes)).toBe('Section 1 is unchanged.')
  })

  it('a section put elsewhere with its words is moved', () => {
    const d = proposedDiff(current.slice(0, 2), `## Finding an order later\n\n${A}\n\n## The problem\n\nA shopper stops at sign-up.\n`)
    expect(d.changes.map((c) => [c.heading, c.change])).toEqual([['The problem', 'moved']])
  })

  it('names the keys the proposal adds, with the section that first names each', () => {
    expect(namesAdded(current, '## The problem\n\nPA-41 and PA-44, after PA-D9; PA-P14 is no key.\n\n## Building it\n\nPA-44 again, and PA-D7.')).toEqual([
      { name: 'PA-41', n: 1 },
      { name: 'PA-44', n: 1 },
      { name: 'PA-D9', n: 1 },
    ])
  })
})

describe('editView', () => {
  it('is side by side from 700 pixels and in the text below, unless the person chose', () => {
    expect(editView(undefined, 1280)).toBe('sbs')
    expect(editView(undefined, 700)).toBe('sbs')
    expect(editView(undefined, 699)).toBe('inline')
    expect(editView(undefined, 390)).toBe('inline')
    expect(editView('inline', 1280)).toBe('inline')
    expect(editView('sbs', 390)).toBe('sbs')
  })

  it('keeps the choice in this browser, and reads none when storage is off or holds something else', () => {
    const m = new Map<string, string>()
    const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
    expect(storedEditView(store)).toBeUndefined()
    keepEditView('inline', store)
    expect(storedEditView(store)).toBe('inline')
    m.set('baton.docs.editView', 'wide')
    expect(storedEditView(store)).toBeUndefined()
    const off = {
      getItem: () => {
        throw new Error('off')
      },
      setItem: () => {
        throw new Error('off')
      },
    }
    expect(storedEditView(off)).toBeUndefined()
    expect(() => keepEditView('sbs', off)).not.toThrow()
  })
})

describe('sectionsTouched', () => {
  const of = (...cs: ('changed' | 'renamed' | 'added' | 'moved' | 'removed')[]) => sectionsTouched(cs.map((change) => ({ change })))
  it('says what happens to the sections, the first act naming them', () => {
    expect(of('changed')).toBe('changes 1 section')
    expect(of('changed', 'renamed', 'added', 'removed')).toBe('changes 2 sections, adds 1 and removes 1')
    expect(of('added', 'moved')).toBe('adds 1 section and moves 1')
    expect(of()).toBe('changes no section')
  })
})

describe('proposalLink', () => {
  it('opens a document’s edit on its review, from a row or from the proposal', () => {
    expect(proposalLink({ key: 'PA-P1', operation: 'doc.save', doc: 'PA-12' })).toBe('/w/PA/docs/PA-12?proposal=PA-P1')
    expect(proposalLink({ key: 'PA-P1', operation: 'doc.save', state: 'denied', params: { ws: 'PA', doc: 'PA-12' } })).toBe('/w/PA/docs/PA-12?proposal=PA-P1')
  })

  it('opens a focus change on its page in Projects while it waits, and anything else at /p/KEY', () => {
    expect(proposalLink({ key: 'PA-P1', operation: 'focus.change' })).toBe('/w/PA/arcs/focus?proposal=PA-P1')
    expect(proposalLink({ key: 'PA-P1', operation: 'focus.change', state: 'approved' })).toBe('/p/PA-P1')
    expect(proposalLink({ key: 'PA-P1', operation: 'item.update', state: 'pending', params: { key: 'PA-7' } })).toBe('/p/PA-P1')
  })
})

describe('approvalDiff (R354)', () => {
  const v = [
    { id: 'h1', heading: 'Guest checkout', body: 'Intro.' },
    { id: 'h2', heading: 'Finding an order later', body: A },
    { id: 'h3', heading: 'Building it', body: 'PA-41 builds the form.' },
  ]
  const text = (ss: readonly { heading: string; body: string }[]) => ss.map((x) => `## ${x.heading}\n\n${x.body}\n`).join('\n')
  const rows = (d: ReturnType<typeof approvalDiff>) => d.changes.map((c) => [c.id, c.n, c.heading, c.change])

  it('draws the sections the server names, with their words, and leaves the rest out', () => {
    const d = approvalDiff(v, text([v[0]!, { ...v[1]!, body: B }, v[2]!]), [{ id: 'h2', heading: 'Finding an order later', change: 'changed' }])
    expect(rows(d)).toEqual([['h2', 2, 'Finding an order later', 'changed']])
    expect(d.changes[0]!.texts).toEqual({ before: A, after: B })
    expect(d.outline.map((o) => o.id)).toEqual(['h1', 'h2', 'h3'])
    expect(unchangedWords(d.outline, d.changes)).toBe('Sections 1 and 3 are unchanged.')
  })

  it('reads a renamed section as one, its heading compared with its words', () => {
    const d = approvalDiff(v, text([v[0]!, { ...v[1]!, heading: 'Finding an order' }, v[2]!]), [{ id: 'h2', heading: 'Finding an order', change: 'renamed' }])
    expect(rows(d)).toEqual([['h2', 2, 'Finding an order', 'renamed']])
    expect(d.changes[0]!.texts).toEqual({ before: `Finding an order later\n\n${A}`, after: `Finding an order\n\n${A}` })
  })

  it('reads a moved section where the server places it, and a removed one with no number', () => {
    const d = approvalDiff(v, text([v[1]!, v[0]!]), [
      { id: 'h1', heading: 'Guest checkout', change: 'moved' },
      { id: 'h3', heading: 'Building it', change: 'removed' },
    ])
    expect(rows(d)).toEqual([
      ['h1', 2, 'Guest checkout', 'moved'],
      ['h3', undefined, 'Building it', 'removed'],
    ])
    expect(d.outline.map((o) => o.id)).toEqual(['h2', 'h1'])
  })

  it('takes an added section’s id from the server', () => {
    const d = approvalDiff(v, text([v[0]!, v[1]!, { heading: 'Later', body: 'New.' }, v[2]!]), [{ id: 'h4', heading: 'Later', change: 'added' }])
    expect(rows(d)).toEqual([['h4', 3, 'Later', 'added']])
    expect(d.outline.map((o) => o.id)).toEqual(['h1', 'h2', 'h4', 'h3'])
  })
})

describe('sinceWords and blockedWords (R357)', () => {
  const n = (id: string) => ({ h1: 1, h2: 2, h3: 3 })[id]

  it('names each saver, and an approved edit’s approver, with the sections their versions change', () => {
    expect(sinceWords([{ version: 2, saved_by: 'pat', sections: ['h2'] }], n, true)).toBe('pat saved version 2, which changes section 2 only')
    expect(
      sinceWords(
        [
          { version: 3, saved_by: 'plan-1', approved_by: 'lead', sections: ['h3'] },
          { version: 2, saved_by: 'pat', sections: ['h2', 'h9'] },
        ],
        n,
        false,
      ),
    ).toBe('pat saved version 2 and plan-1’s edit, approved by lead, saved version 3, which change sections 2 and 3')
    expect(sinceWords([{ version: 3, saved_by: 'pat', sections: [] }, { version: 2, saved_by: 'pat', sections: null }], n, true)).toBe('pat saved versions 2 and 3')
    expect(sinceWords([{ version: 14, saved_by: 'pat', sections: ['h1'] }], n, true, 3)).toBe('pat saved version 14, after 3 earlier versions, which change section 1 only')
  })

  it('names who saved the version that changed each blocking section', () => {
    expect(blockedWords([{ id: 'h2', heading: 'Finding an order later', version: 2, saved_by: 'lead' }], n)).toBe('lead saved version 2, which changes section 2')
    expect(
      blockedWords(
        [
          { id: 'h2', heading: 'F', version: 3, saved_by: 'plan-1', approved_by: 'lead' },
          { id: 'h3', heading: 'B', version: 3, saved_by: 'plan-1', approved_by: 'lead' },
          { id: 'h7', heading: 'Gone' },
        ],
        n,
      ),
    ).toBe('plan-1’s edit, approved by lead, saved version 3, which changes sections 2 and 3; the saves since changed section “Gone”')
  })
})

describe('words', () => {
  it('counts changes and lists numbers', () => {
    expect([changesWords(1), changesWords(2)]).toEqual(['1 change', '2 changes'])
    expect([andNumbers([3]), andNumbers([3, 5]), andNumbers([1, 2, 4])]).toEqual(['3', '3 and 5', '1, 2 and 4'])
  })
})

describe('namePictures', () => {
  it('names an attachment’s picture in words, and leaves any other image and link', () => {
    expect(namePictures('See ![the *map*](attachment:at_01ABC) and ![](attachment:at_2).')).toBe('See *(picture: the map)* and *(picture)*.')
    expect(namePictures('![chart](https://cdn.example.org/c.png) [log](attachment:at_1)')).toBe('![chart](https://cdn.example.org/c.png) [log](attachment:at_1)')
  })
})
