import { describe, expect, it } from 'vitest'
import { lookCounts, lookWhere, lookWords, optionLook } from './looks'

describe('lookWhere (ui_looks_host; R127, ruling 33)', () => {
  it('shows the host parsed from the address, never the one the label names', () => {
    const w = lookWhere({ url: 'http://127.0.0.1:8765/mock/gift-card.html', label: 'Gift card field on previews.example.org' })
    expect(w).toEqual({ host: '127.0.0.1:8765', kind: 'loopback', note: 'only on the computer that runs it' })
    expect(lookWhere({ url: 'https://previews.example.org/checkout', label: 'The checkout on a phone' })?.host).toBe('previews.example.org')
    // User information before the host is never taken for it.
    expect(lookWhere({ url: 'https://127.0.0.1:8765@other.example.org/a', label: 'A mock-up' })?.host).toBe('other.example.org')
  })
})

describe('lookCounts and lookWords', () => {
  it('counts a decision’s looks by kind for Links, and a row’s one count', () => {
    expect(lookCounts([{ kind: 'design' }, { kind: 'pull_request' }, { kind: 'design' }])).toBe('2 mock-ups, 1 pull request')
    expect(lookCounts([{ kind: 'page' }])).toBe('1 page')
    expect(lookCounts([])).toBe('')
    // A row's count names the card's heading, Links (R467).
    expect(lookWords(1)).toBe('1 link')
    expect(lookWords(3)).toBe('3 links')
  })
})

describe('optionLook', () => {
  const looks = [
    { url: 'http://127.0.0.1:8765/mock.html#top', label: 'Three layouts', kind: 'design' as const },
    { url: 'https://git.example.org/shop/pulls/52', label: 'The field behind a flag', kind: 'pull_request' as const },
  ]
  it('names the decision’s look by number, with the option’s fragment', () => {
    expect(optionLook({ look: { n: 1, fragment: '#a' } }, looks)).toEqual({ look: looks[0], href: 'http://127.0.0.1:8765/mock.html#a' })
    expect(optionLook({ look: { n: 2 } }, looks)?.href).toBe('https://git.example.org/shop/pulls/52')
    expect(optionLook({ look: { n: 3 } }, looks)).toBeUndefined()
    expect(optionLook({}, looks)).toBeUndefined()
  })
})
