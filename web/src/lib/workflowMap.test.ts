import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { columnsOf, columnWords } from '../pages/workflow/Map'
import { removeState, setAllowed, draftOf } from './workflowDraft'
import { mapLayout, mapMoves, type Box, type MapMove } from './workflowMap'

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

describe('the stacked map on a phone', () => {
  // Steps in rows down a lane whose left gutter holds the back moves and the rails.
  const rows = (names: string[], gutter = 58): Record<string, Box> =>
    Object.fromEntries(names.map((k, i) => [k, { l: gutter, r: 356, t: i * 60, b: i * 60 + 52, i }]))
  // Every x a path, lock or label reaches: path points and H runs, a lock's
  // left edge, and a turned label's left edge (11px type, set 3px off its rail).
  const xsOf = (d: ReturnType<typeof mapLayout>) => [
    ...d.paths.flatMap((p) => [...p.d.matchAll(/(-?[\d.]+),/g), ...p.d.matchAll(/H(-?[\d.]+)/g)].map((m) => Number(m[1]))),
    ...d.locks.map((l) => l.x - 9),
    ...d.texts.map((t) => t.x - 11),
  ]
  const railX = (d: ReturnType<typeof mapLayout>) => d.paths.flatMap((p) => [...p.d.matchAll(/^M(-?[\d.]+),[\d.]+ V/g)].map((m) => Number(m[1])))

  it('puts a rail that crosses no back move right beside the steps, past only the back moves it crosses', () => {
    const moves: MapMove[] = [
      { from: ['a', 'b'], to: 'c' },
      { from: ['f'], to: 'd' },
      { from: ['d', 'e'], to: 'f' },
    ]
    const d = mapLayout(rows(['a', 'b', 'c', 'd', 'e', 'f'], 80), moves, '', true, (k) => k)
    // a, b into c spans rows 0 to 2 and crosses nothing; d, e into f spans rows 3 to 5, past f's move back into d.
    expect(railX(d)).toEqual([80 - 8 - 12, 80 - 21 - 12 - 14])
  })

  it('draws a long back move flatter, never wider than the gutter leaves room for the rails', () => {
    const names = ['backlog', 'ready', 'doing', 'review', 'waiting', 'approved', 'done', 'wont', 'duplicate']
    const moves: MapMove[] = [
      { from: ['backlog', 'ready', 'doing', 'review', 'waiting', 'approved'], to: 'wont', ho: true },
      { from: ['done', 'wont'], to: 'ready', ho: true },
      { from: ['duplicate'], to: 'ready' },
      { from: ['approved'], to: 'review', ho: true },
      { from: ['doing'], to: 'ready' },
    ]
    const d = mapLayout(rows(names), moves, '', true, (k) => k)
    expect(Math.min(...xsOf(d))).toBeGreaterThanOrEqual(0)
    // The deepest stays deepest: duplicate's curve reaches further left than approved's, and that further than doing's.
    const reach = (from: string) => Number(d.paths.find((p) => p.d.startsWith(`M58,${names.indexOf(from) * 60 + 20}`))!.d.match(/C(-?[\d.]+),/)![1])
    expect(reach('duplicate')).toBeLessThan(reach('approved'))
    expect(reach('approved')).toBeLessThan(reach('doing'))
    // With no rails the gutter is narrower, and a long back move and its lock still fit in it.
    const bare = mapLayout(rows(names, 34), [{ from: ['duplicate'], to: 'ready', ho: true }], '', true, (k) => k)
    expect(Math.min(...xsOf(bare))).toBeGreaterThanOrEqual(0)
  })

  it('draws a long move forward flatter, never wider than the right gutter, the longer still wider', () => {
    const names = ['backlog', 'ready', 'doing', 'review', 'waiting', 'approved', 'done', 'wont', 'duplicate']
    const moves: MapMove[] = [{ from: ['ready'], to: 'done', ho: true }, { from: ['backlog'], to: 'duplicate' }, { from: ['backlog'], to: 'ready' }]
    // The lane is 390 wide: 34 right of the steps' right edge, 356.
    const d = mapLayout(rows(names), moves, '', true, (k) => k, 390)
    const xs = [...d.paths.flatMap((p) => [...p.d.matchAll(/(-?[\d.]+),/g)].map((m) => Number(m[1]))), ...d.locks.map((l) => l.x + 9)]
    expect(Math.max(...xs)).toBeLessThanOrEqual(390)
    const reach = (from: string, to: string) =>
      Number(d.paths.find((p) => p.d.startsWith(`M356,${names.indexOf(from) * 60 + 32}`) && p.d.endsWith(`,${names.indexOf(to) * 60 + 20}`))!.d.match(/C(-?[\d.]+),/)![1])
    expect(reach('backlog', 'duplicate')).toBeGreaterThan(reach('ready', 'done'))
    expect(reach('ready', 'done')).toBeGreaterThan(reach('backlog', 'ready'))
  })
})
