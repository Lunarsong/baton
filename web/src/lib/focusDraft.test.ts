import { describe, expect, it } from 'vitest'
import { bodyOf, changeItems, draftOf, laneOf, moveLoose, moveNow, moveTo, proposalHead, reorder, sameDraft, setExcept, setLimits, type Draft } from './focusDraft'

const rel = (r: { name: string; date?: string }) => `${r.name}, due ${r.date}`
const flat = (items: ReturnType<typeof changeItems>) => items.map((rows) => rows.map((r) => `${r.sign} ${r.place} ${r.what}${r.note ? ` · ${r.note}` : ''}`).join(' / '))

const focus = {
  workspace: 'PA',
  version: 11,
  capacity: 6,
  now_max: 3,
  loose_at: 3,
  release: { name: 'Release 1.4', date: '2026-10-30' },
  now: [
    { arc: 'PA-30', at_least: 1 },
    { arc: 'PA-10', at_least: 1, at_most: 2 },
    { arc: 'PA-20', at_least: 0 },
  ],
  next: [{ arc: 'PA-50' }],
  paused: [],
}

describe('the Change focus draft', () => {
  it('reads the focus as a draft and writes it back as focus.change takes it', () => {
    const d = draftOf(focus)
    expect(d.now).toEqual([
      { arc: 'PA-30', at_least: 1, at_most: 0 },
      { arc: 'PA-10', at_least: 1, at_most: 2 },
      { arc: 'PA-20', at_least: 0, at_most: 0 },
    ])
    expect(laneOf(d, 'PA-50')).toBe('next')
    expect(laneOf(d, 'PA-99')).toBe('later')
    expect(bodyOf(d, 11)).toEqual({
      expected_version: 11,
      release: { name: 'Release 1.4', date: '2026-10-30' },
      now_max: 3,
      loose_at: 3,
      now: [{ arc: 'PA-30', at_least: 1 }, { arc: 'PA-10', at_least: 1, at_most: 2 }, { arc: 'PA-20' }],
      next: [{ arc: 'PA-50' }],
      paused: [],
    })
  })

  it('pauses an arc out of Now with the smaller arcs kept running, and keeps the loose row last', () => {
    const d = moveTo(draftOf(focus), 'PA-30', 'paused', ['PA-38'])
    expect(d.now.map((r) => r.arc)).toEqual(['PA-10', 'PA-20'])
    expect(d.loose_at).toBe(2)
    expect(d.paused).toEqual([{ arc: 'PA-30', except: ['PA-38'] }])
    const back = moveTo(d, 'PA-45', 'now')
    expect(back.now.map((r) => r.arc)).toEqual(['PA-10', 'PA-20', 'PA-45'])
    expect(back.loose_at).toBe(3)
    expect(laneOf(moveTo(back, 'PA-45', 'later'), 'PA-45')).toBe('later')
  })

  it('ranks within a lane, sets at least and at most, and says each move as the page draws it', () => {
    const before = draftOf(focus)
    let d = reorder(before, 'now', 1, 0)
    d = setLimits(d, 'PA-20', { at_least: 1, at_most: 0 })
    expect(d.now.map((r) => r.arc)).toEqual(['PA-10', 'PA-30', 'PA-20'])
    expect(d.now[2]).toEqual({ arc: 'PA-20', at_least: 1, at_most: 0 })
    d = moveTo(d, 'PA-30', 'paused')
    // One item per change as focus.validate counts them (focus.Changes): the
    // loose row, then each arc in the draft's order, as "The changes" lists them.
    expect(flat(changeItems(before, d, rel))).toEqual([
      '- Now 4 Loose work / + Now 3 Loose work',
      '- Now 2 PA-10 / + Now 1 PA-10',
      '- Now 3 PA-20 · no minimum, no cap / + Now 2 PA-20 · at least 1, no cap',
      '- Now 1 PA-30 / + Paused PA-30 · Hold',
    ])
    expect(changeItems(before, before, rel)).toEqual([])
    expect(sameDraft(before, draftOf(focus))).toBe(true)
  })

  it('counts the release, at most, a limit, a rank in Next, a smaller arc let run and an arc dropped, each once', () => {
    const before = draftOf({ ...focus, release: undefined, next: [{ arc: 'PA-50' }, { arc: 'PA-51' }], paused: [{ arc: 'PA-40', except: [] }] })
    let d: Draft = { ...before, release: { name: 'Release 1.4', date: '2026-10-30' }, now_max: 4 }
    d = setLimits(d, 'PA-10', { at_least: 2, at_most: 2 })
    d = reorder(d, 'next', 1, 0)
    d = setExcept(d, 'PA-40', ['PA-41'])
    d = moveTo(d, 'PA-20', 'later')
    expect(flat(changeItems(before, d, rel))).toEqual([
      '+ Release Release 1.4, due 2026-10-30',
      '- Projects in Now at most 3 / + Projects in Now at most 4',
      '- Now 4 Loose work / + Now 3 Loose work',
      '- Now 2 PA-10 · at least 1, at most 2 / + Now 2 PA-10 · at least 2, at most 2',
      '- Next 2 PA-51 / + Next 1 PA-51',
      '- Next 1 PA-50 / + Next 2 PA-50',
      '- Later PA-41 / + Runs on PA-41 · inside PA-40',
      '- Now 3 PA-20 / + Later PA-20',
    ])
    // Now's rows move with the loose row among them: up past it, and it past an arc.
    expect(moveNow(before, 2, 3).now.map((r) => r.arc)).toEqual(['PA-30', 'PA-10', 'PA-20'])
    expect(moveNow(before, 2, 3).loose_at).toBe(2)
    expect(moveNow(before, 3, 0)).toMatchObject({ loose_at: 0 })
    expect(moveNow(before, 0, 1).now.map((r) => r.arc)).toEqual(['PA-10', 'PA-30', 'PA-20'])
    expect(moveNow(before, 0, 9)).toBe(before)
    // The loose row moves on its own; a release taken away has only its removed row.
    expect(flat(changeItems(d, moveLoose({ ...d, release: undefined }, 0), rel))).toEqual(['- Release Release 1.4, due 2026-10-30', '- Now 3 Loose work / + Now 1 Loose work'])
  })

  it('places a done or dropped arc by that word: listed inside its pause, then out of the focus, never running on or in Later (R409)', () => {
    const before = moveTo(draftOf(focus), 'PA-30', 'paused', ['PA-38', 'PA-17'])
    const after = setExcept(before, 'PA-30', ['PA-38'])
    const finished = (k: string) => (k === 'PA-17' ? 'Dropped' : undefined)
    expect(flat(changeItems(before, after, rel, finished))).toEqual(['- Dropped PA-17 · listed inside PA-30 / + Dropped PA-17 · out of the focus'])
    expect(flat(changeItems(after, moveTo(after, 'PA-17', 'next'), rel, finished))).toEqual(['- Dropped PA-17 · out of the focus / + Dropped PA-17 · listed in Next'])
    expect(flat(changeItems(before, after, rel))).toEqual(['- Runs on PA-17 · inside PA-30 / + Later PA-17'])
  })

  // Review 41d's N10: a closed exception whose rank alone changes, as when an
  // open one listed before it leaves, is one line that says what moved, so the
  // list never shows a change that reads as none and counts as focus.Changes
  // does (one line per arc). A closed arc in Next keeps the two rows every
  // rank move has, as each names its rank.
  it('says a done or dropped exception’s rank move in one line, and counts it once', () => {
    const before = moveTo(draftOf(focus), 'PA-30', 'paused', ['PA-26', 'PA-17'])
    const after = setExcept(before, 'PA-30', ['PA-17'])
    const finished = (k: string) => (k === 'PA-17' ? 'Dropped' : undefined)
    const items = changeItems(before, after, rel, finished)
    expect(flat(items)).toEqual(['+ Dropped PA-17 · listed inside PA-30, from 2nd to 1st', '- Runs on PA-26 · inside PA-30 / + Later PA-26'])
    expect(proposalHead(items.slice(0, 1), () => 'Gift cards')).toBe('Gift cards listed inside PA-30, from 2nd to 1st')
    // An open exception's rank move keeps its two rows, each with its rank.
    expect(flat(changeItems(before, after, rel))).toEqual(['- Runs on 2 PA-17 · inside PA-30 / + Runs on 1 PA-17 · inside PA-30', '- Runs on PA-26 · inside PA-30 / + Later PA-26'])
    const next = draftOf({ ...focus, next: [{ arc: 'PA-50' }, { arc: 'PA-17' }] })
    expect(flat(changeItems(next, reorder(next, 'next', 1, 0), rel, finished))).toEqual(['- Dropped PA-17 · listed in Next 2 / + Dropped PA-17 · listed in Next 1', '- Next 1 PA-50 / + Next 2 PA-50'])
    // So is a closed arc in Now whose limits alone change (review 42b).
    const now = draftOf({ ...focus, now: [...focus.now, { arc: 'PA-17', at_least: 0 }] })
    const limited = changeItems(now, setLimits(now, 'PA-17', { at_least: 1, at_most: 0 }), rel, finished)
    // It names only the limits set now (review 42b N6).
    expect(flat(limited)).toEqual(['+ Dropped PA-17 · listed in Now 5, limits now at least 1'])
    expect(proposalHead(limited, () => 'Gift cards')).toBe('Gift cards listed in Now 5, limits now at least 1')
    expect(flat(changeItems(now, setLimits(now, 'PA-17', { at_least: 2, at_most: 3 }), rel, finished))).toEqual(['+ Dropped PA-17 · listed in Now 5, limits now at least 2 and at most 3'])
    const one = setLimits(now, 'PA-17', { at_least: 1, at_most: 0 })
    expect(flat(changeItems(one, now, rel, finished))).toEqual(['+ Dropped PA-17 · listed in Now 5, no limits now'])
    // A closed exception listed inside another pause keeps its two rows, each naming its pause.
    const two = moveTo(moveTo(draftOf(focus), 'PA-30', 'paused', ['PA-17']), 'PA-10', 'paused', [])
    expect(flat(changeItems(two, setExcept(setExcept(two, 'PA-30', []), 'PA-10', ['PA-17']), rel, finished))).toEqual(['- Dropped PA-17 · listed inside PA-30 / + Dropped PA-17 · listed inside PA-10'])
  })

  // hotfix-batch-41d's Fold 2 Found: the pause dialog hands its choices back
  // open first, in the arcs' order, then closed; the exceptions the pause
  // already lists keep their order, and only those added go at the end.
  it('keeps a pause’s exceptions in their order whatever order the choices come in; one added goes at the end', () => {
    const before = moveTo(draftOf(focus), 'PA-30', 'paused', ['PA-17', 'PA-38'])
    const kept = setExcept(before, 'PA-30', ['PA-38', 'PA-17'])
    expect(kept.paused.find((p) => p.arc === 'PA-30')?.except).toEqual(['PA-17', 'PA-38'])
    expect(sameDraft(before, kept)).toBe(true)
    expect(changeItems(before, kept, rel)).toEqual([])
    expect(setExcept(before, 'PA-30', ['PA-41', 'PA-38']).paused.find((p) => p.arc === 'PA-30')?.except).toEqual(['PA-38', 'PA-41'])
  })

  it('leaves a draft unchanged by a move to where the arc already is', () => {
    const d: Draft = draftOf(focus)
    expect(moveTo(d, 'PA-50', 'next')).toBe(d)
    expect(reorder(d, 'now', 0, 0)).toBe(d)
  })
})
