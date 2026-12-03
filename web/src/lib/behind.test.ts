// Every Not moved code the server can send has words (R292): the board's line and
// The Dashboard's Check row never show a raw code. The list is the server's own,
// internal/api/testdata/behind_codes.json, which TestBehindCodesFixture
// holds to the server's Behind constants.
import { describe, expect, it } from 'vitest'
import codesFile from '../../../internal/api/testdata/behind_codes.json'
import type { CheckRow } from '../api/types'
import { behindWords } from './behind'
import { refusedWords } from './needs'

const codes: string[] = codesFile.codes

describe('Not moved: every code the server declares has words', () => {
  it('reads the server list', () => {
    expect(codes).toContain('claimed_unmoved')
    expect(codes).toContain('items_untouched')
  })

  it.each(codes)('%s has words on the board, the ticket and a Check row', (code) => {
    const w = behindWords(code)
    for (const text of [w.full, w.did, w.clears]) {
      expect(text).not.toContain(code)
      expect(text).not.toContain('_')
    }
    const row: CheckRow = { id: 'e3.14', at: 1_700_000_000_000, source: 'behind', workspace: 'PA', ticket: 'PA-7', actor: 'impl-1', code, what: `Not moved: ${code}`, read: 'ticket.get' }
    const words = refusedWords(row)
    expect(words?.title).not.toContain(code)
    expect(words?.why).not.toContain(code)
  })

  // The server's digest says these two as internal/cli/digest.go does.
  it.each([
    ['claimed_unmoved', 'claimed, unmoved', 'claimed, unmoved: move it, or release it'],
    ['items_untouched', 'items untouched', 'items untouched: settle them, or release it'],
  ])('%s in the server words', (code, full, digest) => {
    const w = behindWords(code)
    expect(w.full).toBe(full)
    expect(`${w.full}: ${w.clears.split('. ')[0].toLowerCase()}`).toBe(digest)
  })
})
