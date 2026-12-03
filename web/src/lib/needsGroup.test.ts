import { describe, expect, it } from 'vitest'
import type { CheckRow, NeedsSection, OwedRow } from '../api/types'
import { arcsByKey, emptyKindsWords, groupApprovalHead, sectionPlace, groupByProject, groupOf, projectLine, startVerb, startWhy, typeLine, type ArcBrief, type NeedsStart } from './needsGroup'

// The readability world (d15c): PA-1 Gift cards in Building, PA-13 an effort
// in it, PA-8 Receipts in Plan review, PA-12 in no project.
const arcs = arcsByKey([
  { key: 'PA-1', title: 'Gift cards', steps: 7, steps_done: 0 },
  { key: 'PA-13', title: 'Gift card refunds', parent: 'PA-1', steps: 5, steps_done: 1 },
  { key: 'PA-8', title: 'Receipts a shopper can check against what they paid', steps: 8, steps_done: 2 },
] satisfies ArcBrief[])

const owed = (o: Partial<OwedRow> & Pick<OwedRow, 'section' | 'kind'>): OwedRow => ({ workspace: 'PA', what: 'w', since: 0, ...o }) as OwedRow
const D1 = owed({ section: 'decide', kind: 'decision', object: 'PA-D1', ticket: 'PA-6', arc: 'PA-1', urgency: 'high' })
const D2 = owed({ section: 'decide', kind: 'decision', object: 'PA-D2', ticket: 'PA-5', arc: 'PA-1' })
const D3 = owed({ section: 'decide', kind: 'decision', object: 'PA-D3', ticket: 'PA-7', arc: 'PA-1' })
const plan = owed({ section: 'approve', kind: 'approval', ticket: 'PA-8', arc: 'PA-8', ticket_type: 'arc', state: 'plan-review' })
const q11 = owed({ section: 'answer', kind: 'question', object: 'e1', ticket: 'PA-11', arc: 'PA-8' })
const q12 = owed({ section: 'answer', kind: 'question', object: 'e2', ticket: 'PA-12' })
const refund = owed({ section: 'decide', kind: 'decision', object: 'PA-D9', ticket: 'PA-14', arc: 'PA-13' })
const steps = { id: 'c1', source: 'steps_without_tickets', at: 1, what: 'w', ticket: 'PA-1', arc: 'PA-1', ticket_type: 'arc' } as CheckRow
const fyi = { id: 'f1', source: 'reply', at: 2, what: 'w', ticket: 'PA-6', arc: 'PA-1', ticket_type: 'task', state: 'in-progress' } as CheckRow

const sections: NeedsSection[] = [
  { section: 'decide', count: 4, more: 0, rows: [D1, D2, D3, refund] },
  { section: 'ratify', count: 0, more: 0, rows: [] },
  { section: 'approve', count: 1, more: 0, rows: [plan] },
  { section: 'answer', count: 2, more: 0, rows: [q12, q11] },
  { section: 'check', count: 1, more: 0, checks: [steps] },
  { section: 'fyi', count: 1, more: 0, checks: [fyi] },
]
const start: NeedsStart = { why: 'urgency', holds: 'PA-6', waiting: 'impl-1', row: D1 }

describe('groupByProject', () => {
  it('orders projects by their first row, the start row drawn once and its project first', () => {
    const g = groupByProject(sections, arcs, start)
    expect(g.projects.map((p) => [p.key, p.title])).toEqual([
      ['PA-1', 'Gift cards'],
      ['PA-8', 'Receipts a shopper can check against what they paid'],
    ])
    expect(g.projects[0].rows.map((r) => r.owed?.object ?? r.check?.id)).toEqual(['PA-D2', 'PA-D3', 'PA-D9', 'c1'])
    expect(g.projects[0].rows.map((r) => r.section)).toEqual(['decide', 'decide', 'decide', 'check'])
    expect(g.projects[1].rows.map((r) => r.section)).toEqual(['approve', 'answer'])
  })
  it("puts an effort's rows under its parent, rows in no project last, and FYI in none", () => {
    const g = groupByProject(sections, arcs)
    expect(g.projects[0].rows.some((r) => r.owed === refund)).toBe(true)
    expect(g.projects.some((p) => p.key === 'PA-13')).toBe(false)
    expect(g.loose.map((r) => r.owed?.ticket)).toEqual(['PA-12'])
    expect(g.projects.flatMap((p) => p.rows).some((r) => r.check === fyi)).toBe(false)
  })
  it("groups a steps row that lost its arc at the byte limit by its ticket, the arc itself", () => {
    const cut = { ...steps, arc: undefined, ticket_type: undefined } as CheckRow
    const effortSteps = { ...cut, id: 'c2', ticket: 'PA-13' } as CheckRow
    const g = groupByProject([{ section: 'check', count: 2, more: 0, checks: [cut, effortSteps] }], arcs)
    expect(g.projects.map((p) => [p.key, p.rows.map((r) => r.check?.id)])).toEqual([['PA-1', ['c1', 'c2']]])
    expect(g.loose).toEqual([])
  })
  it("puts the start's project first though another project's row comes before its own", () => {
    const g = groupByProject([{ section: 'decide', count: 1, more: 0, rows: [D1] }, { section: 'approve', count: 1, more: 0, rows: [plan] }, { section: 'check', count: 1, more: 0, checks: [steps] }], arcs, start)
    expect(g.projects.map((p) => p.key)).toEqual(['PA-1', 'PA-8'])
  })
  it("leads with the start's project even when its row is its project's only one", () => {
    const g = groupByProject([{ section: 'decide', count: 2, more: 0, rows: [q12, D1].map((r) => ({ ...r, section: 'decide' as const })) }], arcs, { ...start, row: { ...D1, section: 'decide' } })
    expect(g.projects).toEqual([])
    expect(g.loose).toHaveLength(1)
  })
})

describe('Start here', () => {
  const now = 10 * 86_400_000
  it("says the server's reason first, then what else stands out", () => {
    expect(startWhy(start, now)).toEqual(['high urgency', 'blocks PA-6', 'impl-1 waits on it'])
    expect(startWhy({ why: 'overdue', row: { ...D2, overdue: true, due_at: now - 2 * 86_400_000 - 5 } }, now)).toEqual(['overdue 2 days'])
    expect(startWhy({ why: 'holds', holds: 'PA-5', row: { ...D2, overdue: true, due_at: now - 3 * 3_600_000, urgency: 'urgent' } }, now)).toEqual(['blocks PA-5', 'overdue 3 hours', 'urgent'])
  })
  it("names its one button by the section's verb and the key", () => {
    expect(startVerb(D1)).toBe('Decide PA-D1')
    expect(startVerb(q11)).toBe('Answer PA-11')
  })
})

describe('the quiet tail', () => {
  it('names the empty kinds in one sentence, then leads into FYI', () => {
    expect(emptyKindsWords(['ratify', 'unblock', 'review'], true)).toBe('Nothing to ratify, unblock or review; news since you last looked:')
    expect(emptyKindsWords(['ratify'], false)).toBe('Nothing to ratify.')
    expect(emptyKindsWords([], true)).toBe('News since you last looked:')
    expect(emptyKindsWords([], false)).toBe('')
  })
})

describe("a row's lines", () => {
  it('names the project over the title, and an effort with it; a project row names nothing', () => {
    expect(projectLine(D2, arcs)).toEqual({ project: 'Gift cards', effort: undefined })
    expect(projectLine(refund, arcs)).toEqual({ project: 'Gift cards', effort: 'Gift card refunds' })
    expect(projectLine(plan, arcs)).toBeUndefined()
    expect(projectLine({ arc: 'PA-13', ticket: 'PA-13' }, arcs)).toEqual({ project: 'Gift cards' })
    expect(projectLine(q12, arcs)).toBeUndefined()
  })
  it("leads the state line with the type's word: steps for a project or an effort, the state for a ticket", () => {
    expect(typeLine(plan, arcs)).toEqual({ word: 'Project', steps: { done: 2, total: 8 } })
    expect(typeLine({ ticket: 'PA-13', ticket_type: 'arc' }, arcs)).toEqual({ word: 'Effort', steps: { done: 1, total: 5 } })
    expect(typeLine(fyi, arcs, (s) => s.toUpperCase())).toEqual({ word: 'Task', state: 'IN-PROGRESS' })
    expect(typeLine(D1, arcs)).toBeUndefined()
  })
  it('reads the saved grouping, kind unless project', () => {
    expect([groupOf(undefined), groupOf('kind'), groupOf('project'), groupOf('goal')]).toEqual(['kind', 'kind', 'project', 'kind'])
  })
})

describe("a section's place", () => {
  const sec = (o: Partial<NeedsSection> & Pick<NeedsSection, 'section'>): NeedsSection => ({ count: 0, more: 0, ...o })
  it('keeps a section with rows in the main part, and an unread one', () => {
    expect(sectionPlace(sections[0], {})).toBe('main')
    expect(sectionPlace(sec({ section: 'ratify' }), { unread: true })).toBe('main')
  })
  it("names a plain empty kind in the tail's line, and moves one that carries more to the tail", () => {
    expect(sectionPlace(sections[1], {})).toBe('line')
    expect(sectionPlace(sec({ section: 'approve', others: 2 }), {})).toBe('tail')
    expect(sectionPlace(sec({ section: 'answer', asked: [q11] }), {})).toBe('tail')
    expect(sectionPlace(sec({ section: 'answer' }), { askedUnread: true })).toBe('tail')
  })
  it('keeps a section just emptied by Acknowledge as its own line in the tail, where it says what was done', () => {
    expect(sectionPlace(sec({ section: 'check' }), { kept: true })).toBe('tail')
    expect(sectionPlace(sec({ section: 'check', count: 1, checks: [steps] }), { kept: true })).toBe('main')
  })
  it('keeps a filtered section whose others wait in the main part', () => {
    expect(sectionPlace(sec({ section: 'decide', count: 3 }), { filtered: true })).toBe('main')
  })
  it("draws Start here's row once: a section left with no other row is not named empty", () => {
    expect(sectionPlace(sec({ section: 'decide', count: 1, rows: [D1] }), { start: D1 })).toBe('none')
    expect(sectionPlace(sec({ section: 'decide', count: 2, rows: [D1, D2] }), { start: D1 })).toBe('main')
    expect(sectionPlace(sec({ section: 'decide', count: 6, more: 1, rows: [D2] }), { start: D1 })).toBe('main')
    expect(sectionPlace(sec({ section: 'decide', count: 1, more: 1, rows: [] }), { start: D1 })).toBe('none')
  })
})

describe("an approval in its project's group", () => {
  it('names neither the project nor its key: its plan and its steps, or its outcome', () => {
    expect(groupApprovalHead('plan-review', 8)).toBe('Its plan: 8 steps, waiting for your approval')
    expect(groupApprovalHead('plan-review', 1)).toBe('Its plan: 1 step, waiting for your approval')
    expect(groupApprovalHead('plan-review', 0)).toBe('Its plan, waiting for your approval')
    expect(groupApprovalHead('checking', 8)).toBe('Its outcome, waiting for you to accept it')
    expect(groupApprovalHead(undefined, 8)).toBe('Waiting for your approval')
  })
})
