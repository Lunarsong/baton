import { describe, expect, it } from 'vitest'
import { fromBoard } from './board'
import { board, card } from './fixtures.test-util'
import { buildLanes, laneClaims } from './lanes'

describe('buildLanes (ui_lane_count_once)', () => {
  const shown = fromBoard(
    board({
      backlog: [card('PA-1', { assignees: ['impl-1', 'lead'], labels: ['checkout'] }), card('PA-2', { assignees: ['lead'] })],
      ready: [card('PA-3')],
    }),
  )

  it('shows one lane holding every column without lanes', () => {
    const l = buildLanes(shown, 'none')
    expect(l.lanes).toHaveLength(1)
    expect(l.lanes[0].cells.backlog).toEqual(['PA-1', 'PA-2'])
    expect(l.totals.backlog).toBe(2)
  })

  it('puts a card in each of its assignees lanes, marked, and counts it once', () => {
    const l = buildLanes(shown, 'assignee')
    expect(l.lanes.map((x) => x.title)).toEqual(['impl-1', 'lead', 'Unassigned'])
    expect(l.lanes[0].cells.backlog).toEqual(['PA-1'])
    expect(l.lanes[1].cells.backlog).toEqual(['PA-1', 'PA-2'])
    expect(l.lanes[2].cells.ready).toEqual(['PA-3'])
    expect(l.multi).toEqual({ 'PA-1': 2 })
    expect(l.totals.backlog).toBe(2)
    expect(l.totals.ready).toBe(1)
  })

  it('lanes by label, with the unlabelled last', () => {
    const l = buildLanes(shown, 'label')
    expect(l.lanes.map((x) => [x.title, x.count])).toEqual([
      ['checkout', 1],
      ['No label', 2],
    ])
    expect(l.multi).toEqual({})
  })
})

describe('lanes by holder and by team (ui_lanes_holder)', () => {
  const held = (actor: string, human = false) => ({ actor, host_label: human ? '' : 'box-b', human, expires_at: 1, lease_s: 900 })
  const shown = fromBoard(
    board({
      ready: [card('PA-1', { assignees: ['impl-2'] })],
      'in-progress': [card('PA-2', { holder: held('lead', true), assignees: ['lead'] }), card('PA-3', { holder: held('impl-1'), assignees: ['impl-1'] }), card('PA-4', { holder: held('rev-1') })],
    }),
  )
  const ctx = { kinds: { 'impl-1': 'agent', 'impl-2': 'agent', 'rev-1': 'agent', lead: 'human' }, roles: { 'impl-1': ['implementer'], 'impl-2': ['implementer'], 'rev-1': ['reviewer'], lead: [] } }

  it("puts each held card in its holder's lane, agents before people, and the rest under Nobody holds", () => {
    const l = buildLanes(shown, 'holder', ctx)
    expect(l.lanes.map((x) => x.title)).toEqual(['impl-1', 'rev-1', 'lead', 'Nobody holds'])
    expect(l.lanes[3].cells.ready).toEqual(['PA-1'])
    expect(laneClaims(shown, l.lanes[0])).toBe(1)
    expect(laneClaims(shown, l.lanes[3])).toBe(0)
  })

  it("puts a card under its holder's role, else its assignees' roles, then No team", () => {
    const l = buildLanes(shown, 'team', ctx)
    expect(l.lanes.map((x) => x.title)).toEqual(['implementer', 'reviewer', 'No team'])
    expect(l.lanes[0].cells.ready).toEqual(['PA-1'])
    expect(l.lanes[0].cells['in-progress']).toEqual(['PA-3'])
    expect(l.lanes[2].cells['in-progress']).toEqual(['PA-2'])
  })
})

describe('lanes by arc', () => {
  const shown = fromBoard(
    board({
      ready: [card('PA-1'), card('PA-2', { arc: 'PA-30', paused: true }), card('PA-3', { arc: 'PA-100' })],
      'in-progress': [card('PA-4', { arc: 'PA-30', paused: true }), card('PA-5', { arc: 'PA-20' })],
    }),
  )

  it("puts each card under its nearest arc, in the focus's order, and the rest under No arc", () => {
    const l = buildLanes(shown, 'arc', { arcs: ['PA-20', 'PA-100', 'PA-30'] })
    expect(l.lanes.map((x) => [x.id, x.title, x.count])).toEqual([
      ['PA-20', 'PA-20', 1],
      ['PA-100', 'PA-100', 1],
      ['PA-30', 'PA-30', 2],
      ['', 'No project', 1],
    ])
    expect([l.lanes[2].cells.ready, l.lanes[2].cells['in-progress']]).toEqual([['PA-2'], ['PA-4']])
    expect(l.multi).toEqual({})
  })

  it('orders an arc the focus does not name after those it does', () => {
    const l = buildLanes(shown, 'arc', { arcs: ['PA-30'] })
    expect(l.lanes.map((x) => x.id)).toEqual(['PA-30', 'PA-100', 'PA-20', ''])
  })
})
