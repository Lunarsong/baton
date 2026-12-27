import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { basic } from './fixtures.test-util'
import { addState, changeWords, draftOf, edgeOf, keyFromName, mapTargets, meanwhileWords, moveState, needsConfirm, removeState, savedWords, sendable, setAllowed, setOneOf, setRule, setState, setWip, splitMove, theirChanges } from './workflowDraft'

describe('setOneOf (ui_one_of_no_empty_set; R208)', () => {
  it("stores a state's field sets; a set left empty goes, and no set left removes the member", () => {
    const d = draftOf(basic)
    const done = (x: typeof d) => x.cfg.workflow.states!.find((s) => s.name === 'done')!
    const two = setOneOf(d, 'done', [['merged_revision'], ['result_ref']])
    expect(done(two).required_one_of).toEqual([['merged_revision'], ['result_ref']])
    expect(done(setOneOf(two, 'done', [[], ['result_ref']])).required_one_of).toEqual([['result_ref']])
    expect('required_one_of' in done(setOneOf(two, 'done', [[]]))).toBe(false)
    expect('required_one_of' in done(d)).toBe(false)
    expect(changeWords({ path: 'states.done.required_one_of', before: 'merged_revision, or result_ref', after: 'result_ref' }, (k) => k).text).toBe('done: field sets merged_revision, or result_ref → result_ref')
  })
})

// A stored config with sections the editor does not show: they pass through.
const stored: Config = {
  ...basic,
  templates: { bug: { title: 'Bug', state: 'active' } } as unknown as Config['templates'],
  attachments: { max_bytes: 1024 } as unknown as Config['attachments'],
}

describe('draft (ui_roundtrip)', () => {
  it('a save with no edit sends the stored config byte for byte', () => {
    expect(JSON.stringify(sendable(draftOf(stored)))).toBe(JSON.stringify({ config: stored }))
  })

  it('a member set and cleared again leaves the state as it was read', () => {
    let d = draftOf(stored)
    d = setState(d, 'ready', { label: 'Up next', awaits_human: true })
    d = setState(d, 'ready', { label: '', awaits_human: false })
    d = setWip(setWip(d, 'ready', 3), 'ready', undefined)
    expect(JSON.stringify(d.cfg)).toBe(JSON.stringify(stored))
  })
})

describe('splitMove (ui_shared_rule_split)', () => {
  it("splits one move off a rule several moves share, and the others keep the rule", () => {
    let d = splitMove(draftOf(stored), 'ready', 'wont-fix')
    d = setRule(d, 'ready', 'wont-fix', { guards: { human_only: false } })
    expect(edgeOf(d.cfg, 'ready', 'wont-fix')?.edge.guards?.human_only).toBeUndefined()
    expect(edgeOf(d.cfg, 'backlog', 'wont-fix')?.edge.guards?.human_only).toBe(true)
    expect(edgeOf(d.cfg, 'ready', 'wont-fix')?.shared).toBe(1)
  })
})

describe('the remove dialog offers only allowed targets, never an approving one (R169 F10, R176 B3-G3)', () => {
  it("offers In review's moves that stay open", () => {
    const d = removeState(draftOf(stored), 'in-review')
    expect(mapTargets(stored, d.cfg, 'in-review')).toEqual(['in-progress', 'awaiting-approval'])
  })

  it("never offers Approve's target, nor a done or closed state", () => {
    const d = removeState(draftOf(stored), 'awaiting-approval')
    expect(mapTargets(stored, d.cfg, 'awaiting-approval')).toEqual(['in-review'])
  })

  it("never offers Approve's target when Approve is open to agents, as the server refuses it (R176)", () => {
    const opened = structuredClone(stored)
    for (const e of opened.workflow.transitions ?? []) if (e.label === 'approve') e.guards = { ...(e.guards ?? {}), human_only: false }
    const d = removeState(draftOf(opened), 'awaiting-approval')
    expect(mapTargets(opened, d.cfg, 'awaiting-approval')).toEqual(['in-review'])
  })

  it('removes the state, its moves and its column, and writes the map', () => {
    const d = removeState(setWip(draftOf(stored), 'in-review', 4), 'in-review', 'in-progress')
    expect(d.map).toEqual({ 'in-review': 'in-progress' })
    expect(d.cfg.workflow.states?.some((s) => s.name === 'in-review')).toBe(false)
    expect(d.cfg.workflow.transitions?.some((e) => e.to === 'in-review' || e.from?.includes('in-review'))).toBe(false)
    expect(d.cfg.columns).toEqual(stored.columns)
    expect(sendable(d).state_map).toEqual({ 'in-review': 'in-progress' })
  })
})

describe('the confirm follows only a save that touches tickets or rules (R169 F16)', () => {
  const label = { path: 'states.ready.label', before: '', after: 'Up next' }
  it('labels, descriptions and order save with no confirm', () => {
    expect(needsConfirm([label, { path: 'states.ready.description', before: '', after: 'x' }, { path: 'states.order', before: 'a, b', after: 'b, a' }], [], {}, [])).toBe(false)
  })
  it('a required field, a move, a map or an effect on tickets asks first', () => {
    expect(needsConfirm([label, { path: 'states.ready.required_fields', before: '', after: 'summary.goal' }], [], {}, [])).toBe(true)
    expect(needsConfirm([{ path: 'moves.ready->done', before: '', after: 'ready->done' }], [], {}, [])).toBe(true)
    expect(needsConfirm([label], [], { 'in-review': 'in-progress' }, [])).toBe(true)
    expect(needsConfirm([label], [{ state: 'ready', waits_added: 2 }], {}, [])).toBe(true)
  })
  it('a save that lowers the human-only floor asks first, whatever else it changes (R398)', () => {
    const floor = [{ code: 'floor_lowered', field: 'workflow.initial', detail: 'Agents may now make a ticket that starts in approved.' }]
    expect(needsConfirm([label], [], {}, floor)).toBe(true)
    expect(needsConfirm([], [], {}, floor)).toBe(true)
    expect(needsConfirm([label], [], {}, [])).toBe(false)
  })
})

describe('editing the draft', () => {
  it('makes a key from a name, unique in the workflow', () => {
    expect(keyFromName('Needs design', ['backlog'])).toBe('needs-design')
    expect(keyFromName('Ready', ['ready'])).toBe('ready-2')
    expect(keyFromName('  ', [])).toBe('state')
  })

  it('adds a state after the one given, its label kept when it differs from its key', () => {
    const { draft, key } = addState(draftOf(stored), 'Needs design', 'backlog', 0)
    expect(key).toBe('needs-design')
    expect(draft.cfg.workflow.states?.[1]).toEqual({ name: 'needs-design', category: 'backlog', label: 'Needs design' })
  })

  it('reorders, allows and stops moves', () => {
    let d = moveState(draftOf(stored), 3, 2)
    expect(d.cfg.workflow.states?.map((s) => s.name).slice(1, 4)).toEqual(['ready', 'in-review', 'in-progress'])
    d = setAllowed(d, 'backlog', 'in-progress', true)
    // A new move joins the ruleless move into the same state.
    expect(edgeOf(d.cfg, 'backlog', 'in-progress')?.edge).toEqual({ from: ['in-review', 'backlog'], to: 'in-progress' })
    d = setAllowed(d, 'ready', 'wont-fix', false)
    expect(edgeOf(d.cfg, 'ready', 'wont-fix')).toBeUndefined()
    expect(edgeOf(d.cfg, 'backlog', 'wont-fix')?.edge.guards?.human_only).toBe(true)
  })

  it('says each change in words for the review', () => {
    const l = (k: string) => (k === 'in-progress' ? 'Doing' : k)
    expect(changeWords({ path: 'states.in-progress.label', before: '', after: 'Doing' }, l).text).toBe('Doing: display name none → Doing')
    // A description as written: no quotes around it, its line breaks kept, and with line breaks each side starts a line.
    expect(changeWords({ path: 'states.in-progress.description', before: 'Line one.\nLine two.', after: 'Line one.\nSay "ready".' }, l).text).toBe('Doing: description\nLine one.\nLine two.\n→ Line one.\nSay "ready".')
    expect(changeWords({ path: 'states.in-progress.description', before: '', after: 'One.\nTwo.' }, l).text).toBe('Doing: description\nnone\n→ One.\nTwo.')
    expect(changeWords({ path: 'moves.in-progress->awaiting-approval', before: '', after: 'x' }, l)).toEqual({ mark: '+', text: 'Allows Doing → awaiting-approval', sub: 'No rules: anyone who may move tickets can make it.' })
    expect(changeWords({ path: 'states.in-review', before: 'in-review', after: '' }, l)).toEqual({ mark: '−', text: 'State in-review removed' })
    // A removed state with a display name is named by it, as its moves are.
    expect(changeWords({ path: 'states.in-progress', before: 'in-progress', after: '' }, l)).toEqual({ mark: '−', text: 'State Doing removed' })
  })

  it('says a removed state once, where its tickets go, with its moves beneath (R195; 2d.md, “How changes are counted”)', () => {
    const names: Record<string, string> = { 'in-progress': 'Doing', 'in-review': 'In review', 'awaiting-approval': 'Awaiting approval', 'wont-fix': 'Won’t fix' }
    const l = (k: string) => names[k] ?? k
    const moves = ['awaiting-approval->in-review', 'in-progress->in-review', 'in-review->awaiting-approval', 'in-review->in-progress', 'in-review->wont-fix']
    const removal = { path: 'states.in-review', before: 'in-review', after: '', moves }
    expect(changeWords(removal, l, [{ state: 'in-review', remapped: 2, remap_to: 'in-progress' }])).toEqual({
      mark: '−',
      text: 'State In review, its 2 tickets to Doing',
      sub: 'With its 5 moves: Awaiting approval ⇄ In review, Doing ⇄ In review and In review → Won’t fix',
    })
    // A state that holds no ticket is removed, its one move beneath.
    expect(changeWords({ ...removal, moves: ['in-review->wont-fix'] }, l, [])).toEqual({ mark: '−', text: 'State In review removed', sub: 'With its 1 move: In review → Won’t fix' })
  })

  it('says an edit to a rule several moves share once, with its moves beneath (2d.md, “How changes are counted”)', () => {
    const l = (k: string) => ({ backlog: 'Backlog', 'in-progress': 'Doing', 'wont-fix': 'Won’t fix' })[k] ?? k
    const change = { path: 'moves.backlog->wont-fix.guards.allowed_roles', before: '', after: '["lead"]' }
    expect(changeWords({ ...change, moves: ['backlog->wont-fix', 'in-progress->wont-fix'] }, l)).toEqual({
      mark: '~',
      text: '2 moves that share a rule: roles that may make it: any → lead',
      sub: 'On Backlog → Won’t fix and Doing → Won’t fix',
    })
    // A rule that changed on one move names the move.
    expect(changeWords(change, l)).toEqual({ mark: '~', text: 'Backlog → Won’t fix: roles that may make it: any → lead' })
  })
})

// R189 FM-2: the saved-meanwhile alert names who saved, when and in which
// version, and what they changed (workflow-editor.html, 17-meanwhile).
describe('meanwhileWords', () => {
  const label = (k: string) => ({ done: 'Done', 'in-review': 'In review' })[k] ?? k
  const clock = () => '10:42'
  const pat = { who: 'pat', at: 1 }
  it('says who saved, when, in which version, and what changed', () => {
    expect(meanwhileWords({ saves: [pat], version: 13, changes: [{ path: 'states.done.description', before: 'Shipped', after: 'Shipped and checked' }], label, clock })).toEqual({
      who: 'pat saved the workflow while you worked',
      what: ' (version 13, 10:42): Done’s description changed.',
    })
  })
  it('names each person once, you last, and counts what it does not list', () => {
    const changes = ['label', 'wip', 'description', 'category'].map((f) => ({ path: `states.in-review.${f}`, before: 'a', after: 'b' }))
    const w = meanwhileWords({ saves: [pat, { who: 'sam', at: 2 }, pat, { who: 'lead', yours: true, at: 3 }], version: 15, changes, label, clock })
    expect(w.who).toBe('pat, sam and you saved the workflow while you worked')
    expect(w.what).toBe(' (version 15, 10:42): In review’s display name changed; In review’s WIP limit changed; In review’s description changed; and 1 more.')
  })
  it('says a save of your own elsewhere, no change to the workflow, and a change it could not read', () => {
    expect(meanwhileWords({ saves: [{ who: 'lead', yours: true, at: 1 }], version: 4, changes: [], label, clock })).toEqual({
      who: 'You saved the workflow elsewhere while you worked',
      what: ' (version 4, 10:42), with no change to the states, moves or rules.',
    })
    expect(meanwhileWords({ saves: [], version: 4, changes: undefined, label, clock })).toEqual({ who: 'Someone saved the workflow while you worked', what: ' (version 4).' })
  })
})

// The saved-meanwhile alert counts what they changed as the review counts
// a draft (2d.md, "How changes are counted"; R196). config.validate checks
// the draft's base against the version stored, so what they changed is
// its changes the other way round.
describe('theirChanges, what another session saved (R196)', () => {
  const label = (k: string) => ({ triage: 'Triage', backlog: 'Backlog', done: 'Done', qa: 'QA' })[k] ?? k
  const clock = () => '10:42'
  const pat = { who: 'pat', at: 1 }
  it('a state they added is one change, and each move added with it a change of its own', () => {
    const theirs = theirChanges([
      { path: 'states.triage', before: 'triage', after: '', moves: ['backlog->triage', 'triage->backlog'] },
      { path: 'states.done.description', before: 'Shipped and checked', after: 'Shipped' },
    ])
    expect(theirs).toEqual([
      { path: 'states.triage', before: '', after: 'triage' },
      { path: 'moves.backlog->triage', before: '', after: 'backlog->triage', untold: true },
      { path: 'moves.triage->backlog', before: '', after: 'triage->backlog', untold: true },
      { path: 'states.done.description', before: 'Shipped', after: 'Shipped and checked' },
    ])
    expect(meanwhileWords({ saves: [pat], version: 13, changes: theirs, label, clock }).what).toBe(
      ' (version 13, 10:42): State Triage added (key triage); Allows Backlog → Triage; Allows Triage → Backlog; and 1 more.',
    )
  })
  it('a state they removed is one change, the moves removed with it said in its clause and not counted again', () => {
    const theirs = theirChanges([
      { path: 'states.triage', before: '', after: 'triage' },
      { path: 'states.done.description', before: 'Shipped and checked', after: 'Shipped' },
      { path: 'moves.backlog->triage', before: '', after: 'backlog->triage' },
      { path: 'moves.triage->backlog', before: '', after: 'triage->backlog' },
      { path: 'moves.triage->done', before: '', after: 'triage->done' },
    ])
    expect(theirs).toEqual([
      { path: 'states.triage', before: 'triage', after: '', moves: ['backlog->triage', 'triage->backlog', 'triage->done'] },
      { path: 'states.done.description', before: 'Shipped', after: 'Shipped and checked' },
    ])
    expect(meanwhileWords({ saves: [pat], version: 13, changes: theirs, label, clock }).what).toBe(
      ' (version 13, 10:42): State Triage removed, with its 3 moves: Backlog ⇄ Triage and Triage → Done; Done’s description changed.',
    )
  })
  it('a move between two states they removed is listed once, under the first; a move they stopped alone stays a change', () => {
    expect(
      theirChanges([
        { path: 'states.triage', before: '', after: 'triage' },
        { path: 'states.qa', before: '', after: 'qa' },
        { path: 'moves.backlog->done', before: '', after: 'backlog->done' },
        { path: 'moves.qa->triage', before: '', after: 'qa->triage' },
        { path: 'moves.qa->done', before: '', after: 'qa->done' },
      ]),
    ).toEqual([
      { path: 'states.triage', before: 'triage', after: '', moves: ['qa->triage'] },
      { path: 'states.qa', before: 'qa', after: '', moves: ['qa->done'] },
      { path: 'moves.backlog->done', before: 'backlog->done', after: '' },
    ])
  })
  it('an edit to a rule several moves share is one change, the other way round, with its moves', () => {
    const moves = ['backlog->done', 'triage->done']
    const theirs = theirChanges([{ path: 'moves.backlog->done.guards.human_only', before: 'true', after: '', moves }])
    expect(theirs).toEqual([{ path: 'moves.backlog->done.guards.human_only', before: '', after: 'true', moves }])
    expect(meanwhileWords({ saves: [pat], version: 13, changes: theirs, label, clock }).what).toBe(
      ' (version 13, 10:42): 2 moves that share a rule: adds “Human only”, on Backlog → Done and Triage → Done.',
    )
  })
})

describe('savedWords, the save’s toast (workflow-editor.html; R191)', () => {
  const label = (k: string) => ({ 'in-progress': 'Doing', done: 'Done' })[k] ?? k
  it('names the version, whose save it is on top of, and the tickets the save moved, as drawn', () => {
    const effects = [{ state: 'in-review', remapped: 2, remap_to: 'in-progress', tickets: ['PA-9', 'PA-10'] }]
    expect(savedWords({ version: 14, onTopOf: 'pat’s', effects, moved: 2, label })).toBe('Saved: version 14, on top of pat’s. PA-9 and PA-10 are in Doing.')
    expect(savedWords({ version: 5, effects: [{ state: 'qa', remapped: 1, remap_to: 'in-progress', tickets: ['PA-3'] }], moved: 1, label })).toBe('Saved: version 5. PA-3 is in Doing.')
    // No ticket moved: the version alone, whatever else the effects say.
    expect(savedWords({ version: 5, effects: [{ state: 'qa', waits_added: 2, tickets: ['PA-3', 'PA-4'] }], moved: 0, label })).toBe('Saved: version 5.')
  })
  it('lists by the state the tickets went to, and counts those the review did not name', () => {
    const keys = Array.from({ length: 20 }, (_, i) => `PA-${i + 1}`)
    const effects = [
      { state: 'qa', remapped: 23, remap_to: 'in-progress', tickets: keys },
      { state: 'blocked', remapped: 1, remap_to: 'done', tickets: ['PA-40'] },
      { state: 'review', remapped: 1, remap_to: 'in-progress', tickets: ['PA-41'] },
    ]
    expect(savedWords({ version: 7, effects, moved: 25, label })).toBe(`Saved: version 7. ${keys.join(', ')}, PA-41 and 3 more are in Doing; PA-40 is in Done.`)
  })
  it('says only how many moved when the save moved other tickets than the review listed', () => {
    const effects = [{ state: 'in-review', remapped: 2, remap_to: 'in-progress', tickets: ['PA-9', 'PA-10'] }]
    expect(savedWords({ version: 14, effects, moved: 3, label })).toBe('Saved: version 14. 3 tickets moved.')
  })
})
