// @vitest-environment jsdom
// Slice 4 (plan sections 2 and 6; rulings 34 and R38): an image whose
// destination is exactly attachment:at_… is a reference; it becomes a picture
// only when the read's refs list it, and every other image stays the link
// "image: alt (host)". The parity corpus holds this reading to the server's
// (internal/mdref, goldmark).
import { describe, expect, it } from 'vitest'
import corpusFile from '../../../internal/mdref/testdata/corpus.json'
import { refMap, refsOf, renderMarkdown, renderRaw } from './markdown'

const A = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const B = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
const ready = { id: A, ticket: 'PA-9', state: 'ready' as const, width: 1280, height: 800 }

function dom(html: string): HTMLElement {
  const d = document.createElement('div')
  d.innerHTML = html
  return d
}

describe('renderMarkdown (ui_md_attachment_only)', () => {
  it('makes a picture of an attachment its read lists, and shows one it does not as typed', () => {
    const src = `Before ![after](attachment:${A}) and ![other](attachment:${B}).`
    const d = dom(renderMarkdown(src, refMap([ready])))
    const ph = d.querySelectorAll<HTMLElement>('[data-attachment]')
    expect([...ph].map((e) => e.dataset.attachment)).toEqual([A])
    expect(ph[0].dataset.alt).toBe('after')
    expect(d.textContent).toContain(`![other](attachment:${B})`)
    expect(d.querySelectorAll('img')).toHaveLength(0)
  })
  it('shows every attachment image as typed when the read carries no refs', () => {
    const d = dom(renderMarkdown(`![x](attachment:${A})`))
    expect(d.querySelectorAll('[data-attachment]')).toHaveLength(0)
    expect(d.textContent?.trim()).toBe(`![x](attachment:${A})`)
  })
})

describe('renderMarkdown, attachment references', () => {
  it('keeps every other image the link, and an address that only looks like a thumbnail as text', () => {
    const d = dom(renderMarkdown(`![chart](https://cdn.example.org/chart.png) ![t](/v1/tickets/PA-9/attachments/${A}/thumbnail)`, refMap([ready])))
    expect(d.querySelector('a')!.textContent).toBe('image: chart (cdn.example.org)')
    expect(d.querySelectorAll('img, [data-attachment]')).toHaveLength(0)
  })
  it('shows a link or an autolink to an attachment as typed, never as a link or a picture', () => {
    const d = dom(renderMarkdown(`[the log](attachment:${A}) and <attachment:${A}>`, refMap([ready])))
    expect(d.querySelectorAll('a, img, [data-attachment]')).toHaveLength(0)
    expect(d.textContent?.trim()).toBe(`[the log](attachment:${A}) and <attachment:${A}>`)
  })
  it('names a picture that cannot show by its state', () => {
    const d = dom(renderMarkdown(`![x](attachment:${A})`, refMap([{ ...ready, state: 'redacted' }])))
    expect(d.querySelector<HTMLElement>('[data-attachment]')!.dataset.state).toBe('redacted')
  })
  it('keeps no picture in code, whatever the refs list', () => {
    const d = dom(renderRaw(`\`![x](attachment:${A})\`\n\n    ![y](attachment:${A})`, refMap([ready])))
    expect(d.querySelectorAll('[data-attachment]')).toHaveLength(0)
  })
})

interface Case {
  name: string
  markdown: string
  refs: string[]
}
// The server's corpus, read as it is.
const corpus = corpusFile as { cases: Case[] }

describe('refsOf, the parity corpus (ref_parity)', () => {
  it('reads the corpus', () => {
    expect(corpus.cases.length).toBeGreaterThan(40)
  })
  for (const c of corpus.cases) {
    it(c.name, () => {
      expect(refsOf(c.markdown)).toEqual(c.refs)
    })
  }
})
