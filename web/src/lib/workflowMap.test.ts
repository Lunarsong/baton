import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { columnsOf, columnWords } from '../pages/workflow/Map'
import { removeState, setAllowed, draftOf } from './workflowDraft'
import { mapLayout, mapMoves, type Box } from './workflowMap'

const cfg = (): Config =>
  ({
    fields: {},
    labels: [],
    priorities: [],
    types: [],
    workflow: {
      initial: 'backlog',
      states: [
        { name: 'backlog', category: 'backlog' },
        { name: 'doing', category: 'active', label: 'Doing' },
        { name: 'review', category: 'review' },
        { name: 'done', category: 'done' },
      ],
      transitions: [
        { from: ['backlog'], to: 'doing' },
        { from: ['doing'], to: 'review' },
        { from: ['review'], to: 'doing' },
        { from: ['review'], to: 'done', guards: { human_only: true } },
        { from: ['backlog', 'doing'], to: 'done', guards: { human_only: true } },
      ],
    },
  }) as unknown as Config

const boxes: Record<string, Box> = {
  backlog: { l: 0, r: 100, t: 46, b: 134, i: 0 },
  doing: { l: 110, r: 210, t: 46, b: 134, i: 1 },
  review: { l: 220, r: 320, t: 46, b: 134, i: 2 },
  done: { l: 330, r: 430, t: 46, b: 134, i: 3 },
}

describe('the map', () => {
  it('marks the moves a draft adds and the ones it drops', () => {
    const stored = cfg()
    let d = draftOf(stored)
    d = setAllowed(d, 'backlog', 'review', true)
    d = setAllowed(d, 'doing', 'review', false)
    const m = mapMoves(stored, d.cfg)
    expect(m.find((x) => x.from.join() === 'backlog' && x.to === 'review')).toMatchObject({ add: true })
    expect(m.find((x) => x.from.join() === 'doing' && x.to === 'review')).toMatchObject({ gone: true })
    expect(m.find((x) => x.from.join() === 'review' && x.to === 'done')).toMatchObject({ ho: true, add: false })
    expect(m.filter((x) => x.add || x.gone)).toHaveLength(2)
  })

  it('draws a later move above, an earlier one below, and a shared rule as one named rail', () => {
    const stored = cfg()
    const d = mapLayout(boxes, mapMoves(stored, stored), 'review', false, (k) => (k === 'done' ? 'Done' : k))
    // review → doing goes back: it leaves review's bottom and is the selected state's.
    expect(d.paths.some((p) => p.cls.includes('on') && p.d.startsWith('M258,134'))).toBe(true)
    // backlog → doing goes on: it leaves backlog's top.
    expect(d.paths.some((p) => p.d.startsWith('M62,46'))).toBe(true)
    // The shared rule into Done is named at its target, human only, with a lock.
    expect(d.texts.map((t) => t.text)).toEqual(['2 moves into Done · human only'])
    expect(d.locks.length).toBeGreaterThanOrEqual(2)
  })

  it('runs down the sides when the columns are stacked', () => {
    const stacked: Record<string, Box> = Object.fromEntries(Object.entries(boxes).map(([k, b]) => [k, { l: 58, r: 356, t: b.i * 60, b: b.i * 60 + 52, i: b.i }]))
    const d = mapLayout(stacked, mapMoves(cfg(), cfg()), '', true, (k) => k)
    expect(d.texts.map((t) => t.text)).toEqual(['2 into done'])
    expect(d.texts[0].rot).toBe(-90)
  })

  it('keeps a removed state in its place, marked gone, until the save', () => {
    const stored = cfg()
    const d = removeState(draftOf(stored), 'doing', 'review')
    const cols = columnsOf(stored, d.cfg)
    expect(cols.map((c) => `${c.state.name}${c.gone ? '-' : ''}`)).toEqual(['backlog', 'doing-', 'review', 'done'])
    expect(columnWords('Doing', 3, 3, true)).toBe('Doing, 3 tickets, limit 3, waits for a person’s approval')
    expect(columnWords('Done', 0, undefined, false)).toBe('Done, no tickets')
  })
})
