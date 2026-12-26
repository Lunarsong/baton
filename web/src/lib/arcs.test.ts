import { describe, expect, it } from 'vitest'
import { agentsWords, approvalOf, arcAbove, arcUp, arcWalk, arcsLevel, arcWorkflowOf, atWorkWords, countsIn, goesWith, heldForWords, looseWords, owesWords, capacityPlaces, everyArcOrder, finishedExceptWords, finishedRecently, finishedWords, focusLanes, hasBuilt, placeOf, placeWords, progressParts, releaseLine, shapeWords, ticketsWords, versionByWords, type ArcInfo, type Focus, type Place } from './arcs'

const NOW = Date.parse('2026-10-19T10:30:00')
const DAY = 86_400_000

const arc = (key: string, category: string, extra: Partial<ArcInfo> = {}): ArcInfo => ({ key, title: key, state: category, category, changedAt: NOW - 60_000, ...extra })

const focus: Focus = {
  workspace: 'PA',
  version: 12,
  capacity: 6,
  places_free: 1,
  now_max: 3,
  loose_at: 2,
  now: [
    { arc: 'PA-10', at_least: 1, agents: 2 },
    { arc: 'PA-20', at_least: 1, at_most: 3, agents: 1 },
  ],
  next: [{ arc: 'PA-50' }],
  paused: [{ arc: 'PA-30', at: 1, except: [], finishing: 1 }],
  release: { name: 'Release 1.4', date: '2026-10-30' },
}

const arcs: ArcInfo[] = [
  arc('PA-10', 'active'),
  arc('PA-20', 'active'),
  arc('PA-50', 'active'),
  arc('PA-30', 'active'),
  arc('PA-38', 'ready', { parent: 'PA-30' }),
  arc('PA-40', 'review', { changedAt: NOW - 3 * DAY }),
  arc('PA-47', 'active', { changedAt: NOW - 2 * DAY }),
  arc('PA-45', 'backlog', { changedAt: NOW - 4 * DAY, createdBy: { handle: 'lead', kind: 'human' } }),
  arc('PA-44', 'backlog', { changedAt: NOW - 31 * DAY, createdBy: { handle: 'lead', kind: 'human' } }),
  arc('PA-58', 'backlog', { createdBy: { handle: 'impl-2', kind: 'agent' } }),
  arc('PA-3', 'done', { changedAt: NOW - 10 * DAY }),
  arc('PA-8', 'closed', { changedAt: NOW - 12 * DAY }),
]

describe('arcsLevel', () => {
  it('reads an admin as edit (BAT-D40), and a member by the membership arcs field', () => {
    expect(arcsLevel('admin', undefined)).toBe('edit')
    expect(arcsLevel('member', 'edit')).toBe('edit')
    expect(arcsLevel('member', 'propose')).toBe('propose')
    expect(arcsLevel('member', undefined)).toBe('none')
    expect(arcsLevel('viewer', undefined)).toBe('none')
  })
})

describe('hasBuilt', () => {
  it('is a project done, or one with a ticket in a state of category done', () => {
    expect(hasBuilt('done', { states: {} })).toBe(true)
    expect(hasBuilt('active', { states: { done: 1, active: 2 } })).toBe(true)
    // A state named done of another category is counted under that category.
    expect(hasBuilt('active', { states: { review: 3, closed: 1 } })).toBe(false)
    expect(hasBuilt('active', undefined)).toBe(true)
  })
})

describe('placeOf', () => {
  const parentOf = (k: string) => arcs.find((a) => a.key === k)?.parent
  it('places an arc in Now by rank, Next, Paused, and a smaller arc with its paused parent', () => {
    expect(placeWords(placeOf(focus, arc('PA-20', 'active'), parentOf))).toBe('Now 2')
    expect(placeWords(placeOf(focus, arc('PA-50', 'active'), parentOf))).toBe('Next')
    expect(placeWords(placeOf(focus, arc('PA-30', 'active'), parentOf))).toBe('Paused · Hold')
    expect(placeWords(placeOf(focus, arc('PA-38', 'ready'), parentOf))).toBe('Paused · with PA-30')
    expect(placeWords(placeOf(focus, arc('PA-40', 'review'), parentOf))).toBe('Later')
    expect(placeWords(placeOf(focus, arc('PA-3', 'done'), parentOf))).toBe('None')
  })
  it('reads an exception of the pause as running inside its parent (BAT-D24)', () => {
    const f = { ...focus, paused: [{ arc: 'PA-30', except: ['PA-38'] }] }
    expect(placeWords(placeOf(f, arc('PA-38', 'ready'), parentOf))).toBe('Running · inside PA-30')
  })
  it('walks up to the first arc the focus lists and stops there, as the claim check does: held only when that arc is the paused one (TestPauseKeepsException; review-46a F4)', () => {
    // PA-30 is paused but for PA-31, and PA-35 inside it is in Next: PA-32 is held with PA-30; PA-33, inside the
    // exception, goes with it in Now, and PA-36, inside PA-35, goes with it in Next (R412).
    const f: Focus = { ...focus, next: [{ arc: 'PA-35' }], paused: [{ arc: 'PA-30', except: ['PA-31'] }] }
    const tree = [arc('PA-30', 'active'), arc('PA-31', 'active', { parent: 'PA-30' }), arc('PA-32', 'active', { parent: 'PA-30' }), arc('PA-33', 'active', { parent: 'PA-31' }), arc('PA-35', 'active', { parent: 'PA-30' }), arc('PA-36', 'active', { parent: 'PA-35' })]
    const up = arcUp(new Map(tree.map((a) => [a.key, a])))
    expect(tree.map((a) => placeWords(placeOf(f, a, up)))).toEqual(['Paused · Hold', 'Running · inside PA-30', 'Paused · with PA-30', 'Now · with PA-31', 'Next', 'Next · with PA-35'])
    expect(tree.map((a) => countsIn(f, a.key, up))).toEqual(['paused', 'now', 'paused', 'now', 'next', 'next'])
  })
  it('reads an arc inside an arc the focus lists in that arc’s lane, naming it, as countsIn and the claim check do: never Later while its tickets are offered (R412)', () => {
    // TestPauseKeepsException's tree (PA-30 paused but for PA-31; PA-32 held; PA-33 inside the exception), PA-39
    // inside the held arc, and with no pause above: PA-12 inside PA-10 in Now, PA-52 inside PA-50 in Next, PA-53 under PA-52.
    const f: Focus = { ...focus, paused: [{ arc: 'PA-30', except: ['PA-31'] }] }
    const tree = [
      arc('PA-30', 'active'),
      arc('PA-31', 'active', { parent: 'PA-30' }),
      arc('PA-32', 'active', { parent: 'PA-30' }),
      arc('PA-33', 'active', { parent: 'PA-31' }),
      arc('PA-39', 'active', { parent: 'PA-32' }),
      arc('PA-10', 'active'),
      arc('PA-12', 'review', { parent: 'PA-10' }),
      arc('PA-50', 'active'),
      arc('PA-52', 'active', { parent: 'PA-50' }),
      arc('PA-53', 'active', { parent: 'PA-52' }),
    ]
    const up = arcUp(new Map(tree.map((a) => [a.key, a])))
    const places = tree.map((a) => placeOf(f, a, up))
    expect(places.map(placeWords)).toEqual(['Paused · Hold', 'Running · inside PA-30', 'Paused · with PA-30', 'Now · with PA-31', 'Paused · with PA-30', 'Now 1', 'Now · with PA-10', 'Next', 'Next · with PA-50', 'Next · with PA-50'])
    expect(places.map(goesWith)).toEqual([undefined, undefined, 'PA-30', 'PA-31', 'PA-30', undefined, 'PA-10', undefined, 'PA-50', 'PA-50'])
    // Each place reads the lane its tickets count in.
    const laneOf = (p: Place) => (p.lane === 'with' ? p.in : p.lane === 'paused' && p.running ? 'now' : p.lane)
    expect(places.map(laneOf)).toEqual(tree.map((a) => countsIn(f, a.key, up)))
  })
  it('reads every open arc as Later before any focus is set', () => {
    expect(placeOf(undefined, arc('PA-10', 'active'), parentOf)).toEqual({ lane: 'later' })
  })
})

describe('focusLanes', () => {
  const l = focusLanes(focus, arcs, NOW)
  it('puts the loose-work row at loose_at among Now, and ranks every row', () => {
    expect(l.now.map((r) => (r.kind === 'arc' ? r.arc : 'loose'))).toEqual(['PA-10', 'PA-20', 'loose'])
    expect(l.now.map((r) => r.rank)).toEqual([1, 2, 3])
  })
  it('holds a smaller arc under its paused parent, not in Later', () => {
    expect(l.paused).toEqual([{ arc: 'PA-30', finishing: 1, inside: [{ arc: 'PA-38', running: false }] }])
    expect(l.later).not.toContain('PA-38')
  })
  it('keeps a row under its paused parent for a done or dropped arc the pause still lists as its exception (R409)', () => {
    const f: Focus = { ...focus, paused: [{ arc: 'PA-30', except: ['PA-3', 'PA-8'] }] }
    expect(focusLanes(f, arcs, NOW).paused[0]!.inside).toEqual([
      { arc: 'PA-38', running: false },
      { arc: 'PA-3', running: true, finished: true },
      { arc: 'PA-8', running: true, finished: true },
    ])
  })
  it('lists a done or dropped exception a pause still lists with Done and Dropped in every arc, not after its pause (R409)', () => {
    const f: Focus = { ...focus, paused: [{ arc: 'PA-30', except: ['PA-3', 'PA-8'] }] }
    expect(everyArcOrder(focusLanes(f, arcs, NOW), arcs)).toEqual(['PA-10', 'PA-20', 'PA-50', 'PA-30', 'PA-38', 'PA-40', 'PA-47', 'PA-45', 'PA-58', 'PA-44', 'PA-3', 'PA-8'])
  })
  it('orders Later by review, then shaping, then ideas; agents ideas apart; an idea untouched 30 days folded', () => {
    expect(l.later).toEqual(['PA-40', 'PA-47', 'PA-45'])
    expect(l.agentIdeas).toEqual(['PA-58'])
    expect(l.folded).toEqual(['PA-44'])
  })
  it('lists every arc in the focus order, closed ones last', () => {
    expect(everyArcOrder(l, arcs)).toEqual(['PA-10', 'PA-20', 'PA-50', 'PA-30', 'PA-38', 'PA-40', 'PA-47', 'PA-45', 'PA-58', 'PA-44', 'PA-3', 'PA-8'])
  })
  it('lists an arc inside a Now or Next arc or a pause’s exception with that arc, never in Later or among the pause’s rows; an agent’s idea inside one stays in the quiet list and an idea untouched 30 days folds away (R412)', () => {
    const f: Focus = { ...focus, paused: [{ arc: 'PA-30', except: ['PA-31'] }] }
    const tree = [
      ...arcs,
      arc('PA-31', 'active', { parent: 'PA-30' }),
      arc('PA-33', 'active', { parent: 'PA-31' }),
      arc('PA-12', 'review', { parent: 'PA-10' }),
      arc('PA-14', 'backlog', { parent: 'PA-10', changedAt: NOW - 31 * DAY, createdBy: { handle: 'lead', kind: 'human' } }),
      arc('PA-52', 'active', { parent: 'PA-50' }),
      arc('PA-53', 'backlog', { parent: 'PA-52', createdBy: { handle: 'impl-2', kind: 'agent' } }),
    ]
    const w = focusLanes(f, tree, NOW)
    expect(Object.fromEntries(w.goWith)).toEqual({ 'PA-31': ['PA-33'], 'PA-10': ['PA-12'], 'PA-50': ['PA-52'] })
    expect(w.later).toEqual(['PA-40', 'PA-47', 'PA-45'])
    expect(w.agentIdeas).toEqual(['PA-58', 'PA-53'])
    expect(w.folded).toEqual(['PA-44', 'PA-14'])
    expect(w.paused[0]!.inside).toEqual([
      { arc: 'PA-38', running: false },
      { arc: 'PA-31', running: true },
    ])
    expect(everyArcOrder(w, tree)).toEqual(['PA-10', 'PA-12', 'PA-20', 'PA-50', 'PA-52', 'PA-30', 'PA-38', 'PA-31', 'PA-33', 'PA-40', 'PA-47', 'PA-45', 'PA-58', 'PA-53', 'PA-44', 'PA-14', 'PA-3', 'PA-8'])
  })
  it('reads an empty focus as loose work alone in Now', () => {
    const e = focusLanes({ workspace: 'PA', version: 0, capacity: 0, now_max: 3, loose_at: 0, now: null, next: null, paused: null }, [], NOW)
    expect(e.now).toEqual([{ kind: 'loose', rank: 1 }])
    expect(e.next).toEqual([])
  })
})

describe('the words', () => {
  it("says a Later arc's shape as Arcs does: ready to shape in To shape with no planner (BAT-153)", () => {
    expect(shapeWords('ready', undefined)).toBe('Ready to shape')
    expect(shapeWords('ready', 'plan-1')).toBe('Being shaped by plan-1')
    expect(shapeWords('review', undefined)).toBe('No tickets yet')
    expect(shapeWords('backlog', undefined)).toBe('Not sent to shape')
  })
  it('counts tickets by state with the blocked beside ready, never a percentage', () => {
    const r = { states: { done: 4, active: 1, review: 1, ready: 5, backlog: 1 }, blocked: [{ key: 'PA-41', owed_by: 'lead' }] }
    expect(progressParts(r).map((p) => `${p.n} ${p.words}`)).toEqual(['4 done', '1 in progress', '1 in review', '5 ready, 1 blocked', '1 in backlog'])
    expect(ticketsWords(r)).toBe('4 of 12 done')
    expect(ticketsWords(undefined)).toBe('None yet')
    expect(ticketsWords(undefined, 7)).toBe('7 planned')
    expect(ticketsWords(r, 7)).toBe('4 of 12 done')
  })
  it('says days left and what is open against the release date', () => {
    expect(releaseLine('2026-10-30', { states: { done: 4, active: 2, ready: 3 } }, NOW)).toBe('11 days left: 5 tickets open.')
    // A decision that waits on the viewer takes the blocked count's place, as arc-building.html draws it.
    const blocked = { states: { done: 2, ready: 5 }, blocked: [{ key: 'PA-22', owed_by: '', decision: 'PA-D3' }] }
    expect(releaseLine('2026-10-30', blocked, NOW)).toBe('11 days left: 5 tickets open, 1 blocked.')
    expect(releaseLine('2026-10-30', blocked, NOW, { key: 'PA-D3', since: NOW - 4 * 86_400_000 })).toMatch(/^11 days left: 5 tickets open; PA-D3 has waited on you since (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2}\.$/)
    expect(releaseLine('2026-10-19', { states: { done: 1 } }, NOW)).toBe('Due today: no ticket open.')
    expect(releaseLine('2026-10-17', { states: { ready: 1 } }, NOW)).toBe('2 days past the date: 1 ticket open.')
    expect(releaseLine(undefined, undefined, NOW)).toBeUndefined()
  })
  it('splits Capacity into at work, finishing and free', () => {
    expect(capacityPlaces(focus)).toEqual({ capacity: 6, work: 4, finishing: 1, free: 1 })
    expect(capacityPlaces(undefined)).toEqual({ capacity: 0, work: 0, finishing: 0, free: 0 })
  })
  it('words a Now row agents column', () => {
    expect(agentsWords({ agents: 2, atLeast: 1 })).toEqual({ n: '2 agents', rule: 'at least 1' })
    expect(agentsWords({ agents: 0, atLeast: 0, atMost: 2 })).toEqual({ n: 'No agent', rule: 'no minimum · at most 2' })
  })
  it('tells the plan approval from the outcome approval by the workflow, never by a state name', () => {
    const states = [{ name: 'draft' }, { name: 'outline-ok', approvers: 'arcs' }, { name: 'making' }, { name: 'plan-review' }, { name: 'sign-off', approvers: 'arcs' }]
    expect(approvalOf(states, 'outline-ok')).toBe('plan')
    expect(approvalOf(states, 'sign-off')).toBe('outcome')
    expect(approvalOf(states, 'plan-review')).toBeUndefined()
    expect(owesWords({ owedByMe: 'approve', approval: 'plan' })).toBe('Plan waits on you')
    expect(owesWords({ owedByMe: 'approve', approval: 'outcome' })).toBe('Waits on you')
    expect(owesWords({ owedByMe: 'approve' })).toBe('Waits on you')
    expect(owesWords({})).toBe('')
    // On the one who asked for the plan, for whoever else reads the list (BAT-245).
    expect(owesWords({ approval: 'plan', waitsOn: 'lead' })).toBe('Plan waits on lead')
    expect(owesWords({ approval: 'outcome', waitsOn: 'lead' })).toBe('Outcome waits on lead')
    expect(owesWords({ owedByMe: 'approve', approval: 'plan', waitsOn: 'lead' })).toBe('Plan waits on you')
    expect(owesWords({ owedByMe: 'lean', approval: 'plan', waitsOn: 'lead' })).toBe('Weigh in')
  })
  it('words a paused arc ready work as held, how long a hold has run, the loose row and who is shaping', () => {
    expect(progressParts({ states: { done: 2, active: 1, ready: 4 } }, true).map((p) => `${p.n} ${p.words}`)).toEqual(['2 done', '1 in progress', '4 ready, held'])
    expect(heldForWords(NOW - 50 * 60_000, NOW)).toBe('50 min')
    expect(heldForWords(NOW - 2 * 3_600_000, NOW)).toBe('2 h')
    expect(heldForWords(NOW - 3 * DAY, NOW)).toBe('3 days')
    expect(heldForWords(NOW - 20_000, NOW)).toBe('under 1 min')
    expect(versionByWords({ by: 'lead', proposal: 'PA-P7', proposer: 'coordinator' })).toBe('coordinator’s proposal PA-P7, approved by lead')
    expect(versionByWords({ by: 'lead' })).toBe('lead')
    expect(looseWords(3)).toEqual({ n: '3', words: 'ready, by their own priority' })
    expect(looseWords(0)).toEqual({ n: '', words: 'None ready now' })
    expect(atWorkWords(4, 1)).toBe('at work, 1 of them shaping')
    expect(atWorkWords(2, 0)).toBe('at work')
  })
  it('reads the arc workflow in force from config.get, never the config alone', () => {
    const own = { initial: 'a', states: [{ name: 'a', category: 'backlog' as const, label: 'A' }], transitions: [] }
    const config = { arc_workflow: { initial: 'b', states: [], transitions: [] } }
    expect(arcWorkflowOf({ arc_workflow_effective: own, config } as never)).toBe(own)
  })
})

describe('finished recently (R409)', () => {
  const DAY = 86_400_000
  const done = arc('PA-1', 'done', { finished: { at: NOW - 2 * DAY - 60_000, by: 'lead' } })
  const dropped = arc('PA-2', 'closed', { finished: { at: NOW - 3 * 3_600_000, by: 'lead' } })
  const old = arc('PA-3', 'done', { finished: { at: NOW - 14 * DAY, by: 'lead' } })
  const open = arc('PA-4', 'active', { finished: { at: NOW - DAY } })
  it('lists arcs done or dropped in the last 14 days, the newest first; an open arc and an older one are left to Every arc', () => {
    expect(finishedRecently([done, old, open, dropped], NOW).map((a) => a.key)).toEqual(['PA-2', 'PA-1'])
    expect(finishedRecently([arc('PA-5', 'done')], NOW)).toEqual([])
  })
  it('says who accepted or dropped each, and when', () => {
    expect(finishedWords(done, NOW)).toBe('accepted by lead 2 days ago')
    expect(finishedWords(dropped, NOW)).toBe('dropped by lead 3 h ago')
    expect(finishedWords(arc('PA-6', 'done', { finished: { at: NOW - DAY } }), NOW)).toBe('accepted 1 day ago')
  })
})

describe('a done or dropped exception, in words (R409)', () => {
  it('is not offered with no ticket offered under it, a ready one that waits among them', () => {
    expect(finishedExceptWords(undefined)).toBe('Not offered')
    expect(finishedExceptWords({ states: { done: 3, backlog: 1 } })).toBe('Not offered')
    expect(finishedExceptWords({ states: { done: 2, ready: 1 }, blocked_count: 1 })).toBe('Not offered')
  })
  it('says the tickets offered under it are still offered, as the server runs an exception in Now', () => {
    expect(finishedExceptWords({ states: { done: 2, ready: 1 }, offered: 1 })).toBe('1 ticket still offered')
    expect(finishedExceptWords({ states: { ready: 2, active: 1 }, offered: 2 })).toBe('2 tickets still offered')
  })
})

describe('countsIn (where an arc\u2019s tickets count for agents, as the claim check walks it)', () => {
  const up: Record<string, string> = { 'PA-11': 'PA-10', 'PA-12': 'PA-11', 'PA-51': 'PA-50', 'PA-31': 'PA-30', 'PA-61': 'PA-60', 'PA-62': 'PA-61' }
  const parentOf = (k: string) => up[k]
  const f: Focus = { ...focus, paused: [{ arc: 'PA-30', at: 1, except: ['PA-33'], finishing: 0 }] }
  it('is the arc\u2019s own lane when the focus lists it', () => {
    expect(countsIn(f, 'PA-10', parentOf)).toBe('now')
    expect(countsIn(f, 'PA-50', parentOf)).toBe('next')
    expect(countsIn(f, 'PA-30', parentOf)).toBe('paused')
  })
  it('counts a pause\u2019s exception in Now', () => {
    expect(countsIn(f, 'PA-33', parentOf)).toBe('now')
  })
  it('walks up to the nearest arc the focus lists, however far', () => {
    expect(countsIn(f, 'PA-11', parentOf)).toBe('now')
    expect(countsIn(f, 'PA-12', parentOf)).toBe('now')
    expect(countsIn(f, 'PA-51', parentOf)).toBe('next')
    expect(countsIn(f, 'PA-31', parentOf)).toBe('paused')
  })
  it('is Later when nothing up the tree is listed', () => {
    expect(countsIn(f, 'PA-60', parentOf)).toBe('later')
    expect(countsIn(f, 'PA-62', parentOf)).toBe('later')
  })
  it('stops at a listed arc before its parent: an arc in Next under one in Now counts in Next', () => {
    expect(countsIn({ ...f, next: [{ arc: 'PA-11' }] }, 'PA-12', parentOf)).toBe('next')
  })
  it('is Now for everything before any focus is saved (version 0)', () => {
    expect(countsIn({ ...f, version: 0 }, 'PA-60', parentOf)).toBe('now')
  })
  it('stops on a loop in the parent links', () => {
    expect(countsIn(f, 'PA-70', (k) => (k === 'PA-70' ? 'PA-71' : 'PA-70'))).toBe('later')
  })
})

describe('a parent that isn’t an arc is walked past, as the claim check walks (ticket/arcs.go, Above; review 44, N2)', () => {
  // PA-70, PA-71 and PA-80 are tasks: PA-71 under PA-70 under the arc PA-30.
  const tasks: Record<string, string | undefined> = { 'PA-70': 'PA-30', 'PA-71': 'PA-70', 'PA-80': undefined }
  const isArc = (k: string) => !(k in tasks)
  it('arcAbove is the parent when it is an arc, else the first arc past the tickets that aren’t; none when none is', () => {
    expect(arcAbove('PA-30', isArc, (k) => tasks[k])).toBe('PA-30')
    expect(arcAbove('PA-71', isArc, (k) => tasks[k])).toBe('PA-30')
    expect(arcAbove('PA-80', isArc, (k) => tasks[k])).toBeUndefined()
    expect(arcAbove(undefined, isArc, (k) => tasks[k])).toBeUndefined()
    expect(arcAbove('PA-90', () => false, () => 'PA-90')).toBeUndefined()
  })
  it('an arc under a task under a paused arc is held inside that pause on the Arcs page, and its tickets count in Paused', () => {
    const under = arc('PA-72', 'active', { parent: 'PA-71', above: 'PA-30' })
    expect(focusLanes(focus, [arc('PA-30', 'active'), under], NOW).paused[0]!.inside).toEqual([{ arc: 'PA-72', running: false }])
    expect(countsIn(focus, 'PA-72', (k) => (k === 'PA-72' ? under.above : undefined))).toBe('paused')
  })
  it('arcUp walks from an arc to its nearest arc above, past a task, so placeOf (Every arc, the holders line, New arc’s Inside) finds the pause above (review c43)', () => {
    const byKey = new Map([arc('PA-30', 'active'), arc('PA-72', 'active', { parent: 'PA-71', above: 'PA-30' }), arc('PA-73', 'backlog', { parent: 'PA-72', above: 'PA-72' })].map((a) => [a.key, a]))
    const up = arcUp(byKey)
    expect([up('PA-72'), up('PA-73'), up('PA-30'), up('PA-71')]).toEqual(['PA-30', 'PA-72', undefined, undefined])
    expect(placeOf(focus, byKey.get('PA-72')!, up)).toEqual({ lane: 'paused', with: 'PA-30', running: false })
    expect(placeOf(focus, byKey.get('PA-73')!, up)).toEqual({ lane: 'paused', with: 'PA-30', running: false })
    // An arc read without above goes by its parent.
    expect(arcUp(new Map([['PA-74', { parent: 'PA-30' }]]))('PA-74')).toBe('PA-30')
  })
  it('arcWalk: the arc page walks as Every arc does once the arcs list is read, past a task to the pause above; before, from the arc to its parent alone (review-46a F3)', () => {
    const under = arc('PA-72', 'active', { parent: 'PA-71', above: 'PA-30' })
    const read = arcWalk(new Map([arc('PA-30', 'active'), under].map((a) => [a.key, a])), 'PA-72', 'PA-71')
    expect([read('PA-72'), read('PA-30'), read('PA-71')]).toEqual(['PA-30', undefined, undefined])
    expect(placeWords(placeOf(focus, under, read))).toBe('Paused · with PA-30')
    expect(countsIn(focus, 'PA-72', read)).toBe('paused')
    const unread = arcWalk(new Map(), 'PA-72', 'PA-71')
    expect([unread('PA-72'), unread('PA-71')]).toEqual(['PA-71', undefined])
    expect(placeWords(placeOf(focus, under, unread))).toBe('Later')
  })
})
