import { describe, expect, it } from 'vitest'
import { NO_FILTER, filterFrom, withFilter } from './boardFilter'
import { mayReplace, showsView, viewBody, viewGroups, viewParts, viewState, type View } from './views'

const view = (id: string, owner: string, filter: Record<string, unknown>, shared = false): View => ({ id, name: id, owner, shared, version: 1, filter })

describe('saved views (ui_view_changed)', () => {
  it('keeps only the parts in use, and reads them back', () => {
    const state = { filter: { ...NO_FILTER, label: ['ui', 'api'], since: '2026-11-03T17:00:00.000Z' }, lanes: 'holder' }
    const body = viewBody(state)
    expect(body).toEqual({ label: ['api', 'ui'], changed_since: '2026-11-03T17:00:00.000Z', lanes: 'holder' })
    expect(viewBody(viewState(body))).toEqual(body)
    expect(viewState(undefined)).toEqual({ filter: NO_FILTER, lanes: '' })
  })

  it('reads as changed once the filter or the lanes it keeps differ, and not for lanes it does not keep', () => {
    const v = view('Stuck work', 'lead', { label: ['ui'], lanes: 'holder' })
    expect(showsView(v, { filter: { ...NO_FILTER, label: ['ui'] }, lanes: 'holder' })).toBe(true)
    expect(showsView(v, { filter: { ...NO_FILTER, label: ['ui', 'api'] }, lanes: 'holder' })).toBe(false)
    expect(showsView(v, { filter: { ...NO_FILTER, label: ['ui'] }, lanes: 'team' })).toBe(false)
    const noLanes = view('UI', 'lead', { label: ['ui'] })
    expect(showsView(noLanes, { filter: { ...NO_FILTER, label: ['ui'] }, lanes: 'team' })).toBe(true)
  })

  it('lists yours first, then those shared in the workspace by their owners', () => {
    const groups = viewGroups([view('b', 'lead', {}), view('Review queue', 'ops', {}, true), view('private', 'ops', {}), view('a', 'lead', {}, true)], 'lead', 'Project A')
    expect(groups.map((g) => g.heading)).toEqual(['Yours', 'Shared in Project A'])
    expect(groups[0].views.map((v) => [v.view.name, v.note])).toEqual([['a', 'shared'], ['b', '']])
    expect(groups[1].views.map((v) => [v.view.name, v.note])).toEqual([['Review queue', 'by ops']])
  })

  it('lets the owner replace a view, and an admin a shared one', () => {
    expect(mayReplace(view('a', 'lead', {}), 'lead', false)).toBe(true)
    expect(mayReplace(view('a', 'ops', {}, true), 'lead', false)).toBe(false)
    expect(mayReplace(view('a', 'ops', {}, true), 'lead', true)).toBe(true)
  })

  it('names each part kept, and the address carries Changed since', () => {
    const f = filterFrom(withFilter(new URLSearchParams('view=v_1'), { ...NO_FILTER, assignee: ['_none'], waiting: ['role:design'], since: '2026-11-03T17:00:00.000Z' }))
    expect(f.since).toBe('2026-11-03T17:00:00.000Z')
    const parts = viewParts({ filter: f, lanes: '' }, 'Lanes: holder')
    expect(parts.map((p) => p.key)).toEqual(['assignee', 'waiting', 'since', 'lanes'])
    expect(parts[0].words).toBe('Assignee: nobody')
    expect(parts[1].words).toBe('Waiting on: design')
    expect(parts[2].words).toMatch(/^Changed since: /)
  })
})
