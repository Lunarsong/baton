import { describe, expect, it } from 'vitest'
import { citedPictures, IMPORT_PICTURE_BYTES, importPlan, importRefusal, importSections, importTitle, markdownOf, repoPathRefusal, textRefusal } from './docImport'

const TEXT = [
  '# Guest checkout',
  '',
  'Pay with an email address alone.',
  '',
  '## What a guest sees',
  '',
  '![The payment step](images/guest-pay.png "Pay")',
  '',
  '```',
  '## not a heading ![x](images/in-code.png)',
  '```',
  '',
  '## Finding an order later',
  '',
  '![The link](images/order-link.png) and ![a site](https://example.org/a.png) and ![again](images/guest-pay.png)',
].join('\n')

const f = (name: string, size = 10) => ({ name, size })

describe('the Import dialog (docs.html, R359)', () => {
  it('finds the sections from the headings outside code, with the pictures each cites', () => {
    expect(importSections(TEXT)).toEqual([
      { title: 'Guest checkout', pictures: 0 },
      { title: 'What a guest sees', pictures: 1 },
      { title: 'Finding an order later', pictures: 2 },
    ])
    expect(importTitle(TEXT, 'guest-checkout.md')).toBe('Guest checkout')
    expect(importTitle('No heading here.', 'notes.md')).toBe('notes.md')
  })
  it('reads a heading as split.go does: one to six #’s, and a closing run of #’s only after a space', () => {
    // A bare line of seven #'s is no heading, so it is words before the first one.
    expect(importSections('#######\n\n## A part\n')).toEqual([{ title: 'A part', pictures: 0 }])
    expect(textRefusal('#######\n\nWords.\n\n# Title\n')).toBe('The file starts without a heading: every part of a document is under a heading. Put one (# Title) at its top, and choose it again.')
    expect(importSections('## Steps ##\n\n## Done##\n')).toEqual([
      { title: 'Steps', pictures: 0 },
      { title: 'Done##', pictures: 0 },
    ])
  })
  it('cites each relative picture once, not a web address or one in code', () => {
    expect(citedPictures(TEXT)).toEqual(['images/guest-pay.png', 'images/order-link.png'])
  })
  it('sends each cited picture a chosen file matches by its name, under the path the text cites; keeps the rest as links', () => {
    const p = importPlan('guest-checkout.md', TEXT, [f('guest-pay.png'), f('extra.png')])
    expect(p.pictures.map((x) => [x.path, x.file.name])).toEqual([['images/guest-pay.png', 'guest-pay.png']])
    expect(p.missing).toEqual(['images/order-link.png'])
    expect(p.unused).toEqual(['extra.png'])
    expect(p.refusal).toBeUndefined()
  })
  it('refuses more than 100 pictures, one over 25 MB, and more than 25 MB together (R340, R352)', () => {
    const many = Array.from({ length: 101 }, (_, i) => ({ path: `images/p${i}.png`, file: f(`p${i}.png`) }))
    expect(importRefusal(many)).toBe('The file cites 101 pictures you chose, and an import sends 100 at most. Import it with 100 pictures at most, and attach the rest to the document after.')
    expect(importRefusal(many.slice(0, 100))).toBeUndefined()
    expect(importRefusal([{ path: 'images/big.png', file: f('big.png', IMPORT_PICTURE_BYTES + 1) }])).toBe('The picture images/big.png is 26 MB, over the 25 MB limit. Choose a smaller one, or attach it to the document after.')
    const half = IMPORT_PICTURE_BYTES / 2 + 1
    expect(importRefusal([{ path: 'a.png', file: f('a.png', half) }, { path: 'b.png', file: f('b.png', half) }])).toBe('The pictures come to 26 MB together, over the 25 MB an import’s pictures hold. Import the file with smaller pictures, or attach the rest to the document after.'.replace('’', "'"))
    const text = `# Steps\n\n${many.map((m) => `![x](${m.path})\n`).join('\n')}`
    expect(importPlan('a.md', text, many.map((m) => m.file)).refusal).toMatch(/an import sends 100 at most/)
  })
  it('takes the one markdown file among the chosen, and says so when there is none or more than one', () => {
    expect(markdownOf([f('a.png'), f('guest.md')])).toEqual({ file: f('guest.md'), pictures: [f('a.png')] })
    expect(markdownOf([f('a.png')]).refusal).toBe('Choose a markdown file (.md), with the pictures it cites.')
    expect(markdownOf([f('a.md'), f('b.markdown')]).refusal).toBe('You chose 2 markdown files. Choose one at a time, with the pictures it cites.')
  })
  it('refuses, before sending, what the server’s split refuses: words or code before the first heading, no heading, more than 64 sections, over 256 KB (R362)', () => {
    const starts = 'The file starts without a heading: every part of a document is under a heading. Put one (# Title) at its top, and choose it again.'
    expect(textRefusal('Some notes first.\n\n# Title\n\nBody.\n')).toBe(starts)
    expect(textRefusal('```\n# not a heading\n```\n# Title\n')).toBe(starts)
    expect(textRefusal('No heading at all.\n')).toBe(starts)
    expect(importPlan('a.md', 'Notes.\n', []).refusal).toBe(starts)
    expect(textRefusal('\n  \n# Title\n\nBody.\n')).toBeUndefined()
    expect(textRefusal('')).toBeUndefined()
    const sections = (n: number) => Array.from({ length: n }, (_, i) => `## Part ${i + 1}\n\nWords.\n`).join('\n')
    expect(textRefusal(sections(64))).toBeUndefined()
    expect(textRefusal(sections(65))).toBe('The file has 65 sections, over the 64 a document holds. Split it into smaller documents, and import each.')
    expect(textRefusal(`# Big\n\n${'é'.repeat(128 << 10)}`)).toMatch(/^The file is 257 KB, over the 256 KB a version holds\./)
    expect(textRefusal(`# Fits\n\n${'a'.repeat((256 << 10) - 8)}`)).toBeUndefined()
  })
  it('takes a path in the repository from its top and inside it, never with a leading / or “..” (R362)', () => {
    expect(repoPathRefusal('docs/guest.md')).toBeUndefined()
    expect(repoPathRefusal('')).toBeUndefined()
    expect(repoPathRefusal('notes..md')).toBeUndefined()
    expect(repoPathRefusal('/docs/guest.md')).toBe('Give the path from the repository’s top, without a leading /.')
    expect(repoPathRefusal('../outside/notes.md')).toBe('Give a path inside the repository, without “..”.')
    expect(repoPathRefusal('docs/../../notes.md')).toBe('Give a path inside the repository, without “..”.')
  })
})
