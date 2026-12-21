import { describe, expect, it } from 'vitest'
import { filterYours, mergeYours, stateName, statusCounts, yoursAs, type ListedTicket } from './yourTickets'

const t = (key: string, category: string, updated_at: number, type = 'task'): ListedTicket => ({ key, title: key, type, state: category === 'active' ? 'in-progress' : category, category, updated_at })

const rows = mergeYours([
  { ws: 'PA', name: 'Project A', filed: [t('PA-1', 'active', 50), t('PA-2', 'done', 40)], assigned: [t('PA-1', 'active', 50), t('PA-3', 'ready', 60, 'bug')] },
  { ws: 'PB', name: 'Project B', filed: [], assigned: [t('PB-1', 'closed', 10)] },
])

describe('Your tickets merges each workspace’s two lists (BAT-244)', () => {
  it('lists a ticket filed and assigned once, latest change first', () => {
    expect(rows.map((r) => r.key)).toEqual(['PA-3', 'PA-1', 'PA-2', 'PB-1'])
    expect(rows.map(yoursAs)).toEqual(['Assigned', 'Filed, assigned', 'Filed', 'Assigned'])
    expect(rows.find((r) => r.key === 'PB-1')?.wsName).toBe('Project B')
  })
  it('counts Not done and Done for the chosen tab, each ticket once', () => {
    expect(statusCounts(rows, 'all')).toEqual({ open: 2, done: 2 })
    expect(statusCounts(rows, 'filed')).toEqual({ open: 1, done: 1 })
    expect(statusCounts(rows, 'assigned')).toEqual({ open: 2, done: 1 })
  })
})

describe('Your tickets’ filters', () => {
  const base = { whose: 'all' as const, status: 'any' as const, states: [], types: [] }
  it('Not done leaves out done and closed; Done keeps only them', () => {
    expect(filterYours(rows, { ...base, status: 'open' }).map((r) => r.key)).toEqual(['PA-3', 'PA-1'])
    expect(filterYours(rows, { ...base, status: 'done' }).map((r) => r.key)).toEqual(['PA-2', 'PB-1'])
  })
  it('Filed and Assigned keep their own', () => {
    expect(filterYours(rows, { ...base, whose: 'filed' }).map((r) => r.key)).toEqual(['PA-1', 'PA-2'])
    expect(filterYours(rows, { ...base, whose: 'assigned' }).map((r) => r.key)).toEqual(['PA-3', 'PA-1', 'PB-1'])
  })
  it('the State and Type menus narrow by category or state, and by type', () => {
    expect(filterYours(rows, { ...base, states: ['c:ready', 'in-progress'] }).map((r) => r.key)).toEqual(['PA-3', 'PA-1'])
    expect(filterYours(rows, { ...base, types: ['bug'] }).map((r) => r.key)).toEqual(['PA-3'])
  })
})

describe('Your tickets names a state as Finished does', () => {
  const cfg = {
    config: { arc_type: 'arc', workflow: { initial: 'backlog', states: [{ name: 'wont-fix', category: 'closed', label: "Won't fix" }, { name: 'qa', category: 'review', label: 'QA review' }, { name: 'in-progress', category: 'active' }], transitions: [] } },
    arc_workflow_effective: { initial: 'idea', states: [{ name: 'to-shape', category: 'ready', label: 'Ready to shape' }], transitions: [] },
  } as unknown as Parameters<typeof stateName>[0]
  it('by its label, mid-sentence, an acronym kept; a project by the project workflow', () => {
    expect(stateName(cfg, 'task', 'wont-fix')).toBe("won't fix")
    expect(stateName(cfg, 'task', 'qa')).toBe('QA review')
    expect(stateName(cfg, 'arc', 'to-shape')).toBe('ready to shape')
  })
  it('by its key in words with no label, or while the config is read', () => {
    expect(stateName(cfg, 'task', 'in-progress')).toBe('in progress')
    expect(stateName(undefined, 'arc', 'to-shape')).toBe('to shape')
  })
})
