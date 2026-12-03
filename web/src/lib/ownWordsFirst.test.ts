// A question's own words first (R288): the web's ownWordsFirst on the
// corpus internal/mdref's TestOwnWordsFirst reads through OwnWordsFirst.

import { describe, expect, it } from 'vitest'
import corpusFile from '../../../internal/mdref/testdata/ownfirst.json'
import { ownWordsFirst, plainText } from './markdown'

const corpus = corpusFile as { cases: { name: string; markdown: string; want: string }[] }

describe('ownWordsFirst (R288), on the corpus the server reads too', () => {
  it('holds every case the server holds', () => expect(corpus.cases.length).toBeGreaterThanOrEqual(20))
  for (const c of corpus.cases) it(c.name, () => expect(ownWordsFirst(c.markdown)).toBe(c.want))
  it('stays Markdown: plainText reads the owner’s shape with its question first', () => {
    expect(plainText(ownWordsFirst(corpus.cases[0].markdown))).toMatch(/^Which level should the accounts file start from\? Three levels: the summary row/)
  })
})
