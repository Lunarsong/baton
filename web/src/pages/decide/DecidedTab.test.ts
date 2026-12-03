// Decide's Decided tab (ruling R104, built under R121b): its three reads,
// one per state, merged newest first and cut to the tab's length.
import { describe, expect, it } from 'vitest'
import { DECIDED_MAX, newestDecided } from './DecidedTab'

describe('newestDecided', () => {
  it('merges the answered, defaulted and withdrawn reads, newest first', () => {
    const answered = [
      { key: 'PA-D9', raised_at: 900 },
      { key: 'PA-D2', raised_at: 200 },
    ]
    const defaulted = [{ key: 'PA-D5', raised_at: 500 }]
    const withdrawn = [{ key: 'PB-D1', raised_at: 900 }]
    expect(newestDecided([answered, defaulted, withdrawn]).map((r) => r.key)).toEqual(['PB-D1', 'PA-D9', 'PA-D5', 'PA-D2'])
  })

  it('keeps a read not yet answered out, and stops at the tab’s length', () => {
    const many = Array.from({ length: DECIDED_MAX + 5 }, (_, i) => ({ key: `PA-D${i + 1}`, raised_at: i }))
    const out = newestDecided([many, undefined, []])
    expect(out).toHaveLength(DECIDED_MAX)
    expect(out[0].key).toBe(`PA-D${DECIDED_MAX + 5}`)
  })
})
