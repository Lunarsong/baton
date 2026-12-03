// The find step's words and rows for a person (R425): which of ticket.similar's
// rows are shown (a dismissed pair leaves; one judged distinct stays, marked
// with who said so: R439), their band at the workspace's thresholds, their
// whys in words, the kind of a row that is no ticket (R414), the phone's one
// line, and the draft New ticket asks with.
import { describe, expect, it } from 'vitest'
import { bandOf, distinctWords, draftText, kindWord, lineWords, shownRows, whyWords, type SimilarRow } from './similar'

const row = (key: string, score: number, more: Partial<SimilarRow> = {}): SimilarRow => ({ key, title: `Title of ${key}`, state: 'ready', type: 'task', kind: 'ticket', score, ...more })

describe('bandOf', () => {
  it('is strong at the strong threshold, possible at the possible one, and nothing below', () => {
    expect([bandOf(70), bandOf(69), bandOf(40), bandOf(39)]).toEqual(['strong', 'possible', 'possible', undefined])
  })
  it('reads the workspace’s own thresholds', () => {
    expect([bandOf(80, { strong: 85, possible: 60 }), bandOf(59, { strong: 85, possible: 60 }), bandOf(85, { strong: 85, possible: 60 })]).toEqual(['possible', undefined, 'strong'])
  })
})

describe('shownRows', () => {
  it('keeps possible and stronger rows in order, drops a dismissed pair, keeps one judged distinct, and stops at the limit', () => {
    const rows = [row('PA-4', 91), row('PA-3', 55, { judged: 'dismissed, lead' }), row('PA-2', 45), row('PA-8', 30), row('PA-9', 41, { judged: 'distinct, impl-2' })]
    expect(shownRows(rows).map((r) => [r.key, r.band])).toEqual([
      ['PA-4', 'strong'],
      ['PA-2', 'possible'],
      ['PA-9', 'possible'],
    ])
    expect(shownRows([row('PA-1', 90), row('PA-2', 80), row('PA-3', 70)], undefined, 2).map((r) => r.key)).toEqual(['PA-1', 'PA-2'])
    expect(shownRows(null)).toEqual([])
  })
})

describe('distinctWords', () => {
  it('says who judged a pair distinct, and nothing for a pair not judged so', () => {
    expect(distinctWords('distinct, impl-2')).toBe('Not a duplicate, said impl-2')
    expect(distinctWords('dismissed, lead')).toBeUndefined()
    expect(distinctWords(undefined)).toBeUndefined()
  })
})

describe('whyWords', () => {
  it('says each reason in words, a lone file as the same file', () => {
    expect(whyWords(['same error fingerprint', 'test TestCheckoutTotals', 'path checkout/totals.go'])).toBe('Same error · test TestCheckoutTotals · checkout/totals.go')
    expect(whyWords(['words gift, card, total'])).toBe('Same words: gift, card, total')
    expect(whyWords(['path checkout/totals.go'])).toBe('Same file: checkout/totals.go')
    expect(whyWords(['directory checkout/', 'label billing'])).toBe('Same folder: checkout/ · label billing')
    expect(whyWords(['commit 4f2a9c1'])).toBe('Commit 4f2a9c1')
    expect(whyWords(undefined)).toBe('')
  })
})

describe('kindWord', () => {
  it('marks an arc, as people call it a project (R457), and a design document, never a ticket', () => {
    expect([kindWord('arc'), kindWord('design'), kindWord('ticket')]).toEqual(['Project', 'Design document', undefined])
  })
})

describe('lineWords', () => {
  it('counts the rows and the strong ones, naming a lone strong match', () => {
    const b = (key: string, band: 'strong' | 'possible') => ({ ...row(key, band === 'strong' ? 90 : 50), band })
    expect(lineWords([b('PA-4', 'strong'), b('PA-5', 'strong'), b('PA-3', 'possible')])).toBe('3 similar tickets · 2 strong matches')
    expect(lineWords([b('PA-4', 'strong'), b('PA-3', 'possible')])).toBe('2 similar tickets · PA-4 matches strongly')
    expect(lineWords([b('PA-3', 'possible')])).toBe('1 similar ticket')
  })
})

describe('draftText', () => {
  it('joins the title, goal and description, and cuts to 4 KB on a character', () => {
    expect(draftText(' Gift card total ', '', ' Wrong after a discount ')).toBe('Gift card total\n\nWrong after a discount')
    const long = draftText('Ünïcödé '.repeat(400), '', '')
    expect(new TextEncoder().encode(long).length).toBeLessThanOrEqual(4096)
    expect(long.endsWith('�')).toBe(false)
    expect(long.length).toBeGreaterThan(400)
  })
})
