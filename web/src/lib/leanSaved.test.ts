import { describe, expect, it } from 'vitest'
import { linksNotIn, choiceOf } from './decisions'
import { leanBarText, leanDraft, leanSame, savedLeaning } from './share'

const draft = { mode: 'option', option: 'B', text: '', delegateTo: '', comment: 'Matches the shop.', reasoning: '', evidence: '' } as const
const leanings = [
  { by: 'ines', option: 'A', line: 'Fewer clicks.', at: 1 },
  { by: 'dee', option: 'B', line: 'Matches the shop.', at: 2 },
  { by: 'omar', other: 'Neither: a link to the shop.', at: 3 },
]

describe('a weigh-in saved (BAT-209)', () => {
  it('reads the person’s saved leaning from the decision’s leanings', () => {
    expect(savedLeaning(leanings, 'dee')).toEqual({ option: 'B', line: 'Matches the shop.' })
    expect(savedLeaning(leanings, 'omar')).toEqual({ other: 'Neither: a link to the shop.' })
    expect(savedLeaning(leanings, 'pat')).toBeUndefined()
    expect(savedLeaning(undefined, 'dee')).toBeUndefined()
  })
  it('says the draft is the saved leaning, so Send waits for a change', () => {
    const saved = savedLeaning(leanings, 'dee')
    expect(leanSame(saved, draft)).toBe(true)
    expect(leanSame(saved, { ...draft, comment: '  Matches the shop. ' })).toBe(true)
    expect(leanSame(saved, { ...draft, comment: 'Matches the brand.' })).toBe(false)
    expect(leanSame(saved, { ...draft, option: 'A' })).toBe(false)
    expect(leanSame(savedLeaning(leanings, 'omar'), { ...draft, mode: 'other', text: 'Neither: a link to the shop.' })).toBe(true)
    expect(leanSame(undefined, draft)).toBe(false)
  })
  it('takes a long Other a card cut at 280 bytes as the words just sent, so Send waits for a change', () => {
    const words = 'Neither: '.padEnd(400, 'é and more words, ')
    // The card's read keeps the first 280 bytes of the saved words.
    const cut = new TextDecoder().decode(new TextEncoder().encode(words).slice(0, 280)).replace(/\uFFFD$/, '')
    const saved = savedLeaning([{ by: 'omar', other: cut }], 'omar')
    const other = (text: string) => ({ ...draft, mode: 'other' as const, text })
    expect(leanSame(saved, other(words), { other: words })).toBe(true)
    expect(leanSame(saved, other(cut))).toBe(true)
    expect(leanSame(saved, other(`${words} And one more.`), { other: words })).toBe(false)
    expect(leanSame(saved, other(words))).toBe(false)
    // Words that were not cut are compared whole.
    expect(leanSame(savedLeaning([{ by: 'omar', other: 'Neither.' }], 'omar'), other('Neither. And more.'), { other: 'Neither. And more.' })).toBe(false)
  })
  it('starts the card at the saved leaning', () => {
    const empty = { ...draft, mode: '', option: '', comment: '' } as const
    expect(leanDraft({ option: 'B', line: 'Matches the shop.' }, empty)).toMatchObject({ mode: 'option', option: 'B', comment: 'Matches the shop.' })
    expect(leanDraft({ other: 'Neither.' }, empty)).toMatchObject({ mode: 'other', text: 'Neither.' })
  })
  it('words the bar: saved, changed and not sent, and a reply that changed nothing', () => {
    const saved = { option: 'B', line: 'Matches the shop.' }
    expect(leanBarText(saved, 'lead', draft, { same: true })).toBe('You lean B. lead sees it with your name; change it until it is answered.')
    expect(leanBarText(saved, 'lead', { ...draft, option: 'A' }, { same: false })).toBe('You lean A, not sent yet; lead still sees B.')
    // The same option with other words: what is not sent yet is the reason.
    expect(leanBarText(saved, 'lead', { ...draft, option: 'B', comment: 'Matches the shop and the app.' }, { same: false })).toBe('You lean B. Your new reason isn’t sent yet; lead still sees the old one.')
    expect(leanBarText({ option: 'B' }, 'lead', { ...draft, option: 'B', comment: 'Matches the shop.' }, { same: false })).toBe('You lean B. Your reason isn’t sent yet; lead sees none.')
    expect(leanBarText(saved, 'lead', { ...draft, option: 'B', comment: ' ' }, { same: false })).toBe('You lean B. You took your reason out, not sent yet; lead still sees it.')
    expect(leanBarText({ other: 'Neither.' }, 'lead', { ...draft, mode: 'other', option: '' }, { same: false })).toBe('You suggest something else. Your new words aren’t sent yet; lead still sees the old ones.')
    expect(leanBarText(saved, 'lead', draft, { same: true, unchanged: true })).toBe('Already sent: you lean B. lead sees it with your name.')
    expect(leanBarText({ other: 'Neither.' }, 'lead', { ...draft, mode: 'other' }, { same: true, unchanged: true })).toBe('Already sent: you suggest something else. lead sees your words with your name.')
  })
})

describe('the page’s head and its links (R466, R467)', () => {
  const d = {
    options: [
      { key: 'A', label: 'In the payment step, under the card' },
      { key: 'B', label: 'In the order summary, beside the discount code' },
    ],
    recommendation: { option: 'A', reason: 'The help pages keep their links.' },
    raised: { by: { handle: 'impl-2' } },
  }
  it('says what you choose between and who recommends which', () => {
    expect(choiceOf(d as never)).toEqual({ options: d.options, by: 'impl-2', rec: 'A' })
    expect(choiceOf({ ...d, recommendation: undefined } as never)).toEqual({ options: d.options, by: 'impl-2', rec: undefined })
    expect(choiceOf({ ...d, options: [d.options[0]] } as never)).toBeUndefined()
  })
  it('lists each link once: a link the context names is not repeated', () => {
    const looks = [
      { kind: 'design', label: 'Checkout mock-up', url: 'https://design.example.org/checkout' },
      { kind: 'page', label: 'The preview', url: 'https://preview.example.org/pay' },
    ]
    expect(linksNotIn(looks as never, 'See [the mock-up](https://design.example.org/checkout) first.')).toEqual([{ look: looks[1], i: 1 }])
    expect(linksNotIn(looks as never, '').map((x) => x.i)).toEqual([0, 1])
    expect(linksNotIn(undefined, 'x')).toEqual([])
    // One with a picture, or that says why to look at it, keeps its tile: the context's link has neither.
    expect(linksNotIn([{ ...looks[0], image: 'attachment:at_1' }] as never, 'See https://design.example.org/checkout first.').map((x) => x.i)).toEqual([0])
    expect(linksNotIn([{ ...looks[0], why: 'The total moves above the button' }] as never, 'See https://design.example.org/checkout first.').map((x) => x.i)).toEqual([0])
    // An address that starts a longer one is not named by it.
    const pr = [{ kind: 'pull_request', label: 'PR 12', url: 'https://git.example.org/shop/pull/12' }]
    expect(linksNotIn(pr as never, 'It follows https://git.example.org/shop/pull/123 closely.').map((x) => x.i)).toEqual([0])
    expect(linksNotIn(pr as never, 'After https://git.example.org/shop/pull/123 and https://git.example.org/shop/pull/12.')).toEqual([])
  })
})
