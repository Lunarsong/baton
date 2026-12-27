// @vitest-environment jsdom
// R195 (2d.md, "How changes are counted"; workflow-editor-phone.html, the
// review): a removed state is one row, its moves listed beneath it and not
// counted again, and a phone's review shows four rows, then "N more
// changes", which shows the rest.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Change, Violation } from '../../api/types'
import { ChangeList, ReviewSheet, splitNotes } from './dialogs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  document.body.innerHTML = ''
})

const names: Record<string, string> = { 'in-progress': 'Doing', 'in-review': 'In review', 'awaiting-approval': 'Awaiting approval', 'wont-fix': 'Won’t fix', 'needs-design': 'Needs design' }
const label = (k: string) => names[k] ?? k

// The drawn draft: 8 changes, In review's removal one of them with its 5 moves beneath.
// The moves drawn in the fold are a person's: one an agent may make never folds.
const people = [{ name: 'guards.human_only', value: 'true' }]
const changes: Change[] = [
  { path: 'states.needs-design', before: '', after: 'needs-design' },
  { path: 'states.in-progress.label', before: 'In progress', after: 'Doing' },
  { path: 'states.in-review', before: 'in-review', after: '', moves: ['awaiting-approval->in-review', 'in-progress->in-review', 'in-review->awaiting-approval', 'in-review->in-progress', 'in-review->wont-fix'] },
  { path: 'moves.in-progress->awaiting-approval', before: '', after: 'in-progress->awaiting-approval' },
  { path: 'moves.awaiting-approval->in-progress', before: '', after: 'awaiting-approval->in-progress', with: people },
  { path: 'moves.backlog->needs-design', before: '', after: 'backlog->needs-design', with: people },
  { path: 'moves.needs-design->ready', before: '', after: 'needs-design->ready', with: people },
  { path: 'moves.approved->done.guards.human_only', before: '', after: 'true' },
]

function render(fold: boolean, notes: Violation[] = []): HTMLUListElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<ChangeList changes={changes} more={0} label={label} effects={[{ state: 'in-review', remapped: 2, remap_to: 'in-progress' }]} fold={fold} notes={notes} />))
  cleanup.push(() => act(() => root.unmount()))
  return host.querySelector<HTMLUListElement>('[data-testid="wf-changes"]')!
}

const rows = (list: HTMLUListElement) => [...list.querySelectorAll(':scope > li')].filter((li) => !li.querySelector('[data-testid="wf-changes-more"]'))

describe('ChangeList (R195)', () => {
  it('lists a removed state as one row, its moves beneath it', () => {
    const list = render(false)
    expect(rows(list)).toHaveLength(8)
    const removal = rows(list)[2]
    expect(removal.textContent).toBe('−Removed: State In review, its 2 tickets to DoingWith its 5 moves: Awaiting approval ⇄ In review, Doing ⇄ In review and In review → Won’t fix')
    expect(list.querySelector('[data-testid="wf-changes-more"]')).toBeNull()
  })

  it('folds a phone’s review past four rows into “4 more changes”, which shows the rest', () => {
    const list = render(true)
    expect(rows(list)).toHaveLength(4)
    const more = list.querySelector<HTMLButtonElement>('[data-testid="wf-changes-more"]')!
    expect(more.textContent).toBe('4 more changes, 3 of them new moves')
    act(() => more.click())
    expect(rows(list)).toHaveLength(8)
    expect(list.querySelector('[data-testid="wf-changes-more"]')).toBeNull()
  })

  it('never folds a rule that is taken away, and counts only what it folds (BAT-298)', () => {
    const drop: Change = { path: 'moves.awaiting-approval->approved.guards.human_only', before: 'true', after: '' }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<ChangeList changes={[...changes, drop]} more={3} label={label} fold />))
    cleanup.push(() => act(() => root.unmount()))
    const list = host.querySelector<HTMLUListElement>('[data-testid="wf-changes"]')!
    expect(rows(list).map((li) => li.textContent).at(-1)).toBe('~Changed: Awaiting approval → approved: drops “Human only”')
    expect(rows(list)).toHaveLength(5)
    expect(list.querySelector('[data-testid="wf-changes-more"]')!.textContent).toBe('7 more changes, 3 of them new moves')
    // Its note stays beside a row that is drawn, whatever its place.
    expect(splitNotes([...changes, drop], [{ code: 'coordinator_move_added', field: drop.path, detail: '' }], true).placed).toHaveLength(1)
  })

  it('never folds a new move that an agent may make (BAT-298)', () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<ChangeList changes={[...changes, { path: 'moves.ready->done', before: '', after: 'ready->done', with: [{ name: 'guards.requires_reason', value: 'true' }] }]} more={0} label={label} fold />))
    cleanup.push(() => act(() => root.unmount()))
    const list = host.querySelector<HTMLUListElement>('[data-testid="wf-changes"]')!
    expect(rows(list)).toHaveLength(5)
    expect(rows(list)[4].textContent).toContain('Allows ready → done')
    expect(list.querySelector('[data-testid="wf-changes-more"]')!.textContent).toBe('4 more changes, 3 of them new moves')
  })

  it('says a text’s change line by line, what the page left out of it not counted (BAT-176, BAT-298)', () => {
    const [before, after] = ['…at a time.\nKeep it short.\nSay "why".\nAsk first.\nRun the…', '…at a time.\nKeep it under a day.\nSay "why".\nAsk first.\nThen go.\nRun the…']
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<ChangeList changes={[{ path: 'agent_rules', before: JSON.stringify(before), after: JSON.stringify(after) }, { path: 'states.in-review.description', before: 'Read it.\nSay so.', after: 'Read it.\nAnswer.' }]} more={0} label={label} />))
    cleanup.push(() => act(() => root.unmount()))
    const [rules, state] = [...host.querySelectorAll<HTMLElement>('[data-testid="wf-changes"] > li')]
    expect(rules.textContent).toMatch(/^~Changed: Agent rules/)
    expect(rules.textContent).not.toMatch(/\\n|\\"/)
    const signs = (li: HTMLElement, sign: string) => [...li.querySelectorAll(`[data-sign="${sign}"]`)].map((e) => e.textContent?.replace(/^.(added|removed): /, ''))
    expect(signs(rules, '-')).toEqual(['Keep it short.'])
    expect(signs(rules, '+')).toEqual(['Keep it under a day.', 'Then go.'])
    expect(rules.textContent).toContain('2 unchanged lines')
    expect(rules.textContent).not.toContain('1 unchanged line')
    expect(state.textContent).toMatch(/^~Changed: In review: description/)
    expect([signs(state, '-'), signs(state, '+')]).toEqual([['Say so.'], ['Answer.']])
    // A whole text says how many lines stay at its ends.
    expect(state.textContent).toContain('1 unchanged line')
  })

  it('draws a long text short until its whole is asked for, both sides of it seen (BAT-298)', () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const [before, after] = ['Say why. '.repeat(60), 'Say when. '.repeat(60)]
    act(() => root.render(<ChangeList changes={[{ path: 'agent_rules', before: JSON.stringify(before), after: JSON.stringify(after) }]} more={0} label={label} />))
    cleanup.push(() => act(() => root.unmount()))
    expect([...host.querySelectorAll('[data-sign]')].map((e) => e.getAttribute('data-sign'))).toEqual(['-', '+'])
    const whole = host.querySelector<HTMLButtonElement>('[data-testid="wf-change-whole"]')!
    const box = whole.parentElement!
    const short = box.className
    act(() => whole.click())
    expect(host.querySelector('[data-testid="wf-change-whole"]')).toBeNull()
    expect(box.className).not.toBe(short)
  })

  it('shows a coordinator_move_added warning beside the move it names, while that row is drawn', () => {
    const warn = (field: string, power: string): Violation => ({ code: 'coordinator_move_added', field, detail: `the new people-only move from "x" to "y" falls under the coordinator power ${power}, on in this config: coordinators make it while that power is on` })
    const doing = warn('moves.in-progress->awaiting-approval', 'review_moves')
    const late = warn('moves.backlog->needs-design', 'other_moves')
    const arc = warn('arc_workflow.moves.building->dropped', 'close')
    const dead = { code: 'dead_end', field: 'states.needs-design', detail: 'Needs design has no move out' }
    const all = [doing, late, arc, dead]
    expect(splitNotes(changes, all)).toEqual({ placed: [doing, late], rest: [arc, dead] })
    // Folded on a phone, a move past the first four rows keeps its warning with the others.
    expect(splitNotes(changes, all, true)).toEqual({ placed: [doing], rest: [late, arc, dead] })
    const list = render(false, [doing, late])
    expect(rows(list)[3].querySelector('[data-testid="wf-change-coord"]')?.textContent).toBe('Coordinators may make this move while Approve and send back is on; it is on.')
    expect(rows(list)[5].querySelector('[data-testid="wf-change-coord"]')?.textContent).toBe('Coordinators may make this move while Other people-only moves is on; it is on.')
    expect(list.querySelectorAll('[data-testid="wf-change-coord"]')).toHaveLength(2)
    // A row that says a coordinator can make the move now takes the warning's place, folded or not (BAT-301).
    const said: Change = { path: 'moves.backlog->needs-design.coordinator_power', before: '', after: 'other_moves', moves: ['backlog->needs-design', 'needs-design->ready'] }
    const steps: Change = { path: 'arc_workflow.moves.building->dropped.coordinator_power', before: '', after: 'close' }
    for (const fold of [false, true]) expect(splitNotes([said, steps, ...changes], [late, arc, dead], fold)).toEqual({ placed: [], rest: [dead] })
    expect(splitNotes([{ ...said, before: 'other_moves', after: '' }, ...changes], [late])).toEqual({ placed: [late], rest: [] })
  })
})

describe('the project workflow and what the check’s page did not hold (BAT-298)', () => {
  const draw = (node: ReactNode) => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(node))
    cleanup.push(() => act(() => root.unmount()))
    return host
  }
  const names = (k: string, project?: boolean) => (project ? `${label(k)} step` : label(k))
  const projects: Change[] = [
    { path: 'arc_workflow.moves.idea->ready.guards.human_only', before: 'true', after: '' },
    { path: 'arc_workflow.moves.ready->idea', before: '', after: 'ready->idea' },
  ]
  const rowsOf = (host: HTMLElement, id: string) => [...host.querySelectorAll(`[data-testid="${id}"] > li`)].map((li) => li.textContent)

  it('lists the project workflow’s changes last, under its name, said once', () => {
    const coord: Violation = { code: 'coordinator_move_added', field: 'arc_workflow.moves.ready->idea', detail: 'the new people-only move falls under the coordinator power close_work, on in this config' }
    const host = draw(<ChangeList changes={[...changes.slice(0, 2), ...projects]} more={0} label={names} notes={splitNotes(projects, [coord]).placed} />)
    expect(rowsOf(host, 'wf-changes')).toHaveLength(2)
    expect([...host.querySelectorAll('h4')].map((h) => h.textContent)).toEqual(['Project workflow'])
    expect(rowsOf(host, 'wf-changes-project')[0]).toBe('~Changed: idea step → ready step: drops “Human only”')
    expect(rowsOf(host, 'wf-changes-project')[1]).toContain('Allows ready step → idea stepNo rules of its own')
    expect(host.querySelectorAll('[data-testid="wf-changes-project"] [data-testid="wf-change-coord"]')).toHaveLength(1)
  })

  it('folds past four rows whichever workflow they are of', () => {
    const host = draw(<ChangeList changes={[...changes.slice(0, 3), projects[0], { ...projects[1], with: people }]} more={0} label={names} fold />)
    expect(rowsOf(host, 'wf-changes')).toHaveLength(3)
    expect(rowsOf(host, 'wf-changes-project')).toEqual(['~Changed: idea step → ready step: drops “Human only”', '1 more change, a new move'])
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="wf-changes-more"]')!.click())
    expect(rowsOf(host, 'wf-changes-project')).toHaveLength(2)
  })

  it('says how many effects and warnings are not listed', () => {
    const none = () => undefined
    const host = draw(
      <ReviewSheet wsLabel="Project A" version={7} label={label} changes={changes} changesMore={0} effects={[{ state: 'in-review', remapped: 2, remap_to: 'in-progress' }]} effectsMore={3} violations={[]} warnings={[]} warningsMore={1} confirm busy={false} onSave={none} onClose={none} />,
    )
    expect(rowsOf(host, 'wf-effects').at(-1)).toBe('3 more states are not listed here.')
    expect(rowsOf(host, 'wf-warnings')).toEqual(['1 more warning is not listed here.'])
    expect(host.querySelector('[data-testid="wf-review-sum"]')!.textContent).toContain('8 changes, moves at least 2 tickets')
  })
})
