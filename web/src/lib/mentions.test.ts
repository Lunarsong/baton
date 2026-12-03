// @vitest-environment jsdom
// BAT-67: @handle in rendered text, outside code, links and addresses, is
// read as the server reads it (the parity corpus, with internal/mdref's
// Mentions); each mention of a member becomes a slot for the member's name
// and link, and a handle naming no member stays text.
import { describe, expect, it } from 'vitest'
import mentionFile from '../../../internal/mdref/testdata/mentions.json'
import { renderMarkdown } from './markdown'
import { memberHref, mentionHandles, mentionName, mentionParts, mentionQuery, mentionSlots, noteUnknownMentions, OFFER_MAX, offerEdit, offerMembers, unknownMentionNotice } from './mentions'

function dom(markdown: string): HTMLElement {
  const d = document.createElement('div')
  d.innerHTML = renderMarkdown(markdown)
  return d
}

describe('mentionHandles parity', () => {
  const cases = (mentionFile as { cases: { name: string; markdown: string; mentions: string[] }[] }).cases
  it('holds at least fifteen cases', () => expect(cases.length).toBeGreaterThanOrEqual(15))
  for (const c of cases) {
    it(c.name, () => expect(mentionHandles(dom(c.markdown))).toEqual(c.mentions))
  }
})

describe('mentionSlots (ui_mentions)', () => {
  it("makes a slot for each member's mention and leaves the rest as text", () => {
    const d = dom('Ask @impl-2 and @nobody, then `@pat` and @pat.')
    const slots = mentionSlots(d, new Set(['impl-2', 'pat']))
    expect(slots.map((s) => s.handle)).toEqual(['impl-2', 'pat'])
    expect(d.textContent?.trim()).toBe('Ask  and @nobody, then @pat and .')
    expect(d.querySelector('code')?.textContent).toBe('@pat')
    // Run again, as when the members load later: the slots stay, none added.
    expect(mentionSlots(d, new Set(['impl-2', 'pat'])).length).toBe(2)
  })
  it('makes none with no members', () => {
    expect(mentionSlots(dom('Ask @impl-2.'), new Set())).toEqual([])
  })
  it('makes a slot only among the text’s first 20 distinct handles, members or not, as the server counts them (R393)', () => {
    const others = Array.from({ length: 20 }, (_, i) => `@x${i}`).join(' ')
    expect(mentionSlots(dom(`${others} @pat`), new Set(['pat']))).toEqual([])
    expect(mentionSlots(dom(`@pat ${others}`), new Set(['pat'])).map((s) => s.handle)).toEqual(['pat'])
  })
  it('reads a handle whatever its capitals, keeping it as typed, but not in code (R417)', () => {
    const d = dom('Ask @Lead and @IMPL-2, then `@Pat`.')
    const slots = mentionSlots(d, new Set(['lead', 'impl-2', 'pat']))
    expect(slots.map((s) => [s.handle, s.typed])).toEqual([
      ['lead', 'Lead'],
      ['impl-2', 'IMPL-2'],
    ])
    expect(d.querySelector('code')?.textContent).toBe('@Pat')
  })
  it('shows the member’s name, or the handle as typed where their name is their handle (R417)', () => {
    expect(mentionName('Pat Lee', 'pat', 'PAT')).toBe('Pat Lee')
    expect(mentionName('coord-1', 'coord-1', 'Coord-1')).toBe('Coord-1')
    expect(mentionName('coord-1', 'coord-1', 'coord-1')).toBe('coord-1')
    expect(mentionName(undefined, 'lead', 'Lead')).toBe('Lead')
  })
  it("links to the member's row on Team", () => {
    expect(memberHref('PA', 'impl-2')).toBe('/team?ws=PA&open=impl-2')
  })
})

describe('mentionParts (ui_mentions): a plain text, as a document comment shows it (R390)', () => {
  it("splits out each member's mention, whatever its capitals, and leaves the rest as written (R417)", () => {
    expect(mentionParts('Ask @Impl-2 and @nobody, *not* Markdown: @pat.', new Set(['impl-2', 'pat']))).toEqual([
      { text: 'Ask ' },
      { handle: 'impl-2', typed: 'Impl-2' },
      { text: ' and @nobody, *not* Markdown: ' },
      { handle: 'pat', typed: 'pat' },
      { text: '.' },
    ])
  })
  it('keeps the text whole with no members, or none mentioned', () => {
    expect(mentionParts('Ask @impl-2.', new Set())).toEqual([{ text: 'Ask @impl-2.' }])
    expect(mentionParts('mail pat@example.test', new Set(['pat']))).toEqual([{ text: 'mail pat@example.test' }])
    expect(mentionParts('', new Set(['pat']))).toEqual([])
  })
  it('links a member only among the text’s first 20 distinct handles, members or not, as the server counts them (R393)', () => {
    const others = Array.from({ length: 20 }, (_, i) => `@x${i}`).join(' ')
    expect(mentionParts(`${others} @pat`, new Set(['pat']))).toEqual([{ text: `${others} @pat` }])
    expect(mentionParts(`@pat ${others}`, new Set(['pat']))).toEqual([{ handle: 'pat', typed: 'pat' }, { text: ` ${others}` }])
  })
})

describe('mentionOffer (ui_mention_offer)', () => {
  const members = [
    { handle: 'impl-2', display_name: 'Build agent' },
    { handle: 'lead', display_name: 'Robin Park' },
    { handle: 'pat', display_name: 'Pat Lee' },
    { handle: 'patch-bot', display_name: 'Patch bot' },
  ]
  it('reads the mention being typed where mdref reads one', () => {
    expect(mentionQuery('Ask @pa', 7)).toEqual({ at: 4, end: 7, partial: 'pa' })
    expect(mentionQuery('@', 1)).toEqual({ at: 0, end: 1, partial: '' })
    expect(mentionQuery('(@Pa', 4)).toEqual({ at: 1, end: 4, partial: 'Pa' })
    // The caret inside a word: the word runs on to its end.
    expect(mentionQuery('Ask @pat now', 7)).toEqual({ at: 4, end: 8, partial: 'pa' })
    // An address, a path, two ats, or a space after the handle: none.
    for (const [text, caret] of [['pat@ex', 6], ['a/@p', 4], ['@@p', 3], ['@pat ', 5], ['no at', 5]] as const) {
      expect(mentionQuery(text, caret)).toBeUndefined()
    }
  })
  it('offers the members whose handle, then a word of whose name, starts with it', () => {
    expect(offerMembers(members, 'pat').map((m) => m.handle)).toEqual(['pat', 'patch-bot'])
    expect(offerMembers(members, 'pa').map((m) => m.handle)).toEqual(['pat', 'patch-bot', 'lead'])
    expect(offerMembers(members, 'Pa').map((m) => m.handle)).toEqual(['pat', 'patch-bot', 'lead'])
    expect(offerMembers(members, 'park').map((m) => m.handle)).toEqual(['lead'])
    expect(offerMembers(members, '').length).toBe(4)
    expect(offerMembers(members, 'zz')).toEqual([])
    const many = Array.from({ length: 12 }, (_, i) => ({ handle: `a${i}`, display_name: `A ${i}` }))
    expect(offerMembers(many, 'a').length).toBe(OFFER_MAX)
  })
  it('writes "@handle " over what was typed, the caret after the space', () => {
    const text = 'Ask @pa'
    expect(offerEdit(text, mentionQuery(text, 7)!, 'pat')).toEqual({ from: 4, to: 7, insert: '@pat ', start: 9, end: 9 })
    // A space already there is kept, and the caret goes past it.
    const mid = 'Ask @pa now'
    expect(offerEdit(mid, mentionQuery(mid, 7)!, 'pat')).toEqual({ from: 4, to: 7, insert: '@pat', start: 9, end: 9 })
  })
})

// R399: one quiet notice after a save whose answer names a handle that is
// no member, from the server's unknown_mention, whatever wrote it.
describe('the unknown-handle notice', () => {
  const unknown = (field: string, detail: string) => ({ code: 'unknown_mention', field, detail })
  it('names one handle, or several once each, from every unknown_mention', () => {
    expect(unknownMentionNotice([unknown('body', '@ghost names no member of PA, so no one was told; the entry is kept and the handle stays text.')])).toBe(
      '@ghost is not a member here, so nobody was told.',
    )
    expect(
      unknownMentionNotice([
        unknown('summary.notes', '@ghost, @nobody-here name no member of PA, so no one was told; the summary is kept and the handles stay text. member.list (GET /v1/workspaces/PA/members) lists the members.'),
        unknown('body', '@ghost names no member of PA, so no one was told; the entry is kept and the handle stays text.'),
        unknown('summary.goal', '@j.doe names no member of PA, so no one was told.'),
      ]),
    ).toBe('@ghost, @nobody-here and @j.doe are not members here, so nobody was told.')
  })
  it('says nothing without unknown_mention', () => {
    expect(unknownMentionNotice(undefined)).toBeUndefined()
    expect(unknownMentionNotice([])).toBeUndefined()
    expect(unknownMentionNotice([{ code: 'ask_as_question', field: 'notes', detail: '@pat is asked here; ask with question.raise.' }])).toBeUndefined()
  })
  it('shows it as a quiet toast, once per save, from any answer', () => {
    const shown: [string, string][] = []
    const show = (text: string, tone: 'info') => void shown.push([text, tone])
    noteUnknownMentions(show, { entry: { id: 'e1' }, warnings: [unknown('body', '@ghost names no member of PA.')] })
    noteUnknownMentions(show, { entry: { id: 'e2' } })
    noteUnknownMentions(show, undefined)
    noteUnknownMentions(show, { warnings: null })
    expect(shown).toEqual([['@ghost is not a member here, so nobody was told.', 'info']])
  })
})
