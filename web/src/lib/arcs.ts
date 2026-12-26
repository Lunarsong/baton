// The arcs step's reads in words (arcs plan section 6; docs/design/arcs):
// the viewer's arcs level, each arc's place in the focus, the focus's lanes
// as the Arcs page draws them, an arc's tickets by state, its one line of
// facts against the release's date, and Capacity's places. Pure, so the
// pages and their tests share one reading.
import type { components } from '../api/schema'
import type { PlanTally } from './arcPage'
import { ago, plural, shortDate } from './format'

type S = components['schemas']
export type Focus = S['FocusGetOut']
/** An arc's rollup, with last_at: the time of the newest event on it or a direct child (R410). */
export type Rollup = S['ArcRollup']

/**
 * Whether anything of a project is finished, so that its page links to What
 * was built: the project itself, by its state's category, or a ticket under
 * it. A rollup counts by category, never by a state's name, so a workspace
 * may call its done state anything. Not read, it says nothing against it.
 */
export function hasBuilt(category: string | undefined, rollup: Pick<Rollup, 'states'> | undefined): boolean {
  return category === 'done' || !rollup || !!rollup.states?.done
}

/** What changed on an arc and its direct children since the person's marker on it: the count, the keys (newest first, at most 20) and the marker's sequence. */
export type SinceSeen = S['ArcSinceSeen']
/** ticket.get's fields for a person on an arc: since_seen (none for an agent or before a first look) and read_seq, which read_marker.set takes. */
export type ArcLook = Pick<S['TicketGetOut'], 'since_seen' | 'read_seq'>

/** At most one hint beside an arc's state (R410): what changed since the viewer looked, else when it last changed. */
export type ArcHint = { kind: 'changed'; count: number; keys: string[] } | { kind: 'recent'; at: number }

/**
 * The hint (R410): "N changed since you looked" when something did, else
 * "Changed <time> ago" when the arc or a child changed in the last 24 hours
 * (a move, an entry, an edit or a claim: the rollup's last_at), else none,
 * and Quiet says the rest.
 */
export function arcHint(since: SinceSeen | undefined, lastAt: number | undefined, now: number): ArcHint | undefined {
  if (since && since.count > 0) return { kind: 'changed', count: since.count, keys: since.keys ?? [] }
  if (lastAt && now - lastAt < DAY) return { kind: 'recent', at: lastAt }
  return undefined
}

/** "Changed 2 h ago", "Changed just now". */
export function recentWords(at: number, now: number): string {
  return `Changed ${ago(at, now)}`
}

/** When an arc last changed: its own change, or the newest on a direct child (R410's last_at), whichever is later. */
export function lastChangeAt(changedAt: number | undefined, r: Pick<Rollup, 'last_at'> | undefined): number | undefined {
  const at = Math.max(changedAt ?? 0, r?.last_at ?? 0)
  return at || undefined
}

/**
 * The hint's tip, each changed key with its state in words: "PA-6 done ·
 * PA-8 waits on you · PA-9 ready". A key whose state is not read yet stands
 * alone.
 */
export function sinceWords(keys: readonly string[], stateOf: (key: string) => string | undefined, waitsOnMe: (key: string) => boolean): { key: string; words: string }[] {
  return keys.map((key) => ({ key, words: waitsOnMe(key) ? 'waits on you' : (stateOf(key) ?? '').toLowerCase() }))
}

/**
 * An arc's hill in the web's words (R410): uphill waits on answers (a
 * question, a decision or a wait on a person), downhill has only building
 * left. The API and the CLI keep uphill and downhill.
 */
export function hillWords(hill: 'uphill' | 'downhill'): string {
  return hill === 'uphill' ? 'Waiting on answers' : 'Only building left'
}

/** The arc workflow in force, as config.get carries it: the config's, else the default (R36, B2-G8). */
export function arcWorkflowOf(cfg: Pick<S['ConfigGetOut'], 'arc_workflow_effective'>): S['Workflow'] {
  return cfg.arc_workflow_effective
}

/** A person's arcs permission: none, propose only or edit. An admin holds edit (BAT-D40). */
export type ArcsLevel = 'none' | 'propose' | 'edit'

export function arcsLevel(access: string | undefined, arcs: string | undefined): ArcsLevel {
  if (access === 'admin' || arcs === 'edit') return 'edit'
  return arcs === 'propose' ? 'propose' : 'none'
}

/** One arc as the Arcs page reads it: its row from ticket.list, and from ticket.get its rollup, parent and last change. */
export interface ArcInfo {
  key: string
  title: string
  state: string
  category: string
  createdBy?: { handle: string; kind: string }
  parent?: string
  /** The nearest arc above it, past a parent that isn't an arc (arcAbove); the walks up go by it, as the claim check's does. */
  above?: string
  changedAt?: number
  rollup?: Rollup
  /** The first section the viewer would act on it in, from the row's owed_by_me. */
  owedByMe?: string
  /** Which of the arc workflow's approvals its state opens: the first approvers state is the plan's, the second the outcome's. */
  approval?: 'plan' | 'outcome'
  /** The person its plan or outcome waits on, who asked for the plan; absent when it waits on everyone who may approve it. */
  waitsOn?: string
  /** Someone holds the arc itself: a planner shaping it (the row's holder). */
  held?: boolean
  /** A plan waiting on its approval: its tickets and live steps as the arc's page counts them, and the planner who last held the arc. */
  plan?: PlanTally & { by?: string }
  /** A done or dropped arc's entry into its state, and who moved it there (the row's state_entered_at and state_entered_by). */
  finished?: { at: number; by?: string }
  /** What changed on it since the viewer last opened it (ticket.get's since_seen, R410); none before a first look. */
  since?: SinceSeen
}

/** Which approval a state opens, read from the arc workflow's states in order, never from a state's name (R257). */
export function approvalOf(states: readonly { name: string; approvers?: string }[], state: string): ArcInfo['approval'] {
  const i = states.filter((st) => !!st.approvers).findIndex((st) => st.name === state)
  return i === 0 ? 'plan' : i > 0 ? 'outcome' : undefined
}

/** What waits, and on whom: on the viewer, the plan by name when the arc waits for its plan's approval, else plain; on the one who asked for the plan, by name (BAT-245). */
export function owesWords(a: Pick<ArcInfo, 'owedByMe' | 'approval' | 'waitsOn'>): string {
  if (a.owedByMe === 'lean') return 'Weigh in'
  if (!a.owedByMe) return a.approval && a.waitsOn ? `${a.approval === 'plan' ? 'Plan' : 'Outcome'} waits on ${a.waitsOn}` : ''
  return a.owedByMe === 'approve' && a.approval === 'plan' ? 'Plan waits on you' : 'Waits on you'
}

const OPEN = (a: ArcInfo) => a.category !== 'done' && a.category !== 'closed'
const DAY = 86_400_000
/** An idea untouched this long folds away from Later (BAT-D14, R224). */
export const IDEA_FOLD_MS = 30 * DAY

export type Place =
  | { lane: 'now'; rank: number }
  | { lane: 'next'; rank: number }
  | { lane: 'paused'; with?: string; running?: boolean }
  /** No place of its own: it goes with the arc above it the focus lists in Now (a pause's exception too) or Next (R412). */
  | { lane: 'with'; with: string; in: 'now' | 'next' }
  | { lane: 'later' }
  | { lane: 'none' }

/**
 * Where an arc sits: its own place in Now, Next or Paused; else it goes
 * with the first arc above it the focus lists, as the claim check's walk
 * stops there (internal/focus, Listed; R412): held with a paused one unless
 * the pause excepts it (BAT-D24, BAT-D35), or in the lane of one in Now, a
 * pause's exception or Next; else Later. A closed arc has none: it reads as
 * gone (ruling 11).
 */
export function placeOf(focus: Focus | undefined, arc: Pick<ArcInfo, 'key' | 'category'>, parentOf: (key: string) => string | undefined): Place {
  if (arc.category === 'done' || arc.category === 'closed') return { lane: 'none' }
  if (!focus) return { lane: 'later' }
  const now = (focus.now ?? []).findIndex((r) => r.arc === arc.key)
  if (now >= 0) return { lane: 'now', rank: now + 1 }
  const next = (focus.next ?? []).findIndex((r) => r.arc === arc.key)
  if (next >= 0) return { lane: 'next', rank: next + 1 }
  if ((focus.paused ?? []).some((p) => p.arc === arc.key)) return { lane: 'paused' }
  const seen = new Set([arc.key])
  for (let up = parentOf(arc.key); up && !seen.has(up); up = parentOf(up)) {
    seen.add(up)
    const p = (focus.paused ?? []).find((r) => r.arc === up)
    if (p) return { lane: 'paused', with: up, running: (p.except ?? []).includes(arc.key) }
    const lane = listedLane(focus, up)
    if (lane === 'now' || lane === 'next') return { lane: 'with', with: up, in: lane }
  }
  return { lane: 'later' }
}

/** The arc a place goes with (R412): the arc above it in Now or Next, or the pause holding it; undefined for an arc with a place of its own, a pause's exception, or Later. */
export function goesWith(p: Place): string | undefined {
  return p.lane === 'with' || (p.lane === 'paused' && !p.running) ? p.with : undefined
}

/** Where the focus lists an arc itself: Now (a pause's exception runs in Now), Next or Paused; undefined when it lists it nowhere. */
export function listedLane(focus: Focus, key: string): 'now' | 'next' | 'paused' | undefined {
  if ((focus.now ?? []).some((r) => r.arc === key)) return 'now'
  if ((focus.next ?? []).some((r) => r.arc === key)) return 'next'
  if ((focus.paused ?? []).some((p) => p.arc === key)) return 'paused'
  if ((focus.paused ?? []).some((p) => (p.except ?? []).includes(key))) return 'now'
  return undefined
}

/**
 * The lane an arc's tickets count in for agents, as the claim check walks
 * it (internal/focus, listed and Where): the arc's own lane, else that of
 * the nearest arc above it the focus lists; Later when none is. Before any
 * focus is saved (version 0) every ticket is loose work in Now.
 */
export function countsIn(focus: Focus, key: string, parentOf: (key: string) => string | undefined): 'now' | 'next' | 'paused' | 'later' {
  if (!focus.version) return 'now'
  const seen = new Set<string>()
  for (let k: string | undefined = key; k && !seen.has(k); k = parentOf(k)) {
    seen.add(k)
    const lane = listedLane(focus, k)
    if (lane) return lane
  }
  return 'later'
}

/**
 * The nearest arc above a ticket whose parent is parent, as the claim
 * check walks it (internal/ticket/arcs.go, Above): the parent when it is an
 * arc, else the first arc past the tickets that aren't arcs; undefined when
 * none is, or after 100 steps, the server's bound (review 44).
 */
export function arcAbove(parent: string | undefined, isArc: (key: string) => boolean, parentOf: (key: string) => string | undefined): string | undefined {
  for (let steps = 0; parent && steps < 100; steps++) {
    if (isArc(parent)) return parent
    parent = parentOf(parent)
  }
  return undefined
}

/**
 * The walk up from an arc that placeOf and the Arcs pages take, as the claim
 * check's does: to its nearest arc above (ArcInfo.above), past a parent that
 * isn't an arc, else to its parent.
 */
export function arcUp(byKey: ReadonlyMap<string, Pick<ArcInfo, 'parent' | 'above'>>): (key: string) => string | undefined {
  return (k) => {
    const a = byKey.get(k)
    return a && (a.above ?? a.parent)
  }
}

/**
 * The walk up from one arc, key, whose parent is parent, that the arc page
 * takes (useArcWalk): arcUp over the arcs listed in byKey, so it goes as
 * Every arc's does; an arc not listed there (the list not read yet, or not
 * needed) steps from key to parent alone.
 */
export function arcWalk(byKey: ReadonlyMap<string, Pick<ArcInfo, 'parent' | 'above'>>, key: string, parent: string | undefined): (k: string) => string | undefined {
  const up = arcUp(byKey)
  return (k) => (byKey.has(k) ? up(k) : k === key ? parent : undefined)
}

/** A place in the Every arc table's words: "Now 1", "Next", "Paused · Hold" (Hold, the pause's one way), "Paused · with PA-30", "Now · with PA-26", "Next · with PA-28", "Later", "None". */
export function placeWords(p: Place): string {
  switch (p.lane) {
    case 'now':
      return `Now ${p.rank}`
    case 'next':
      return 'Next'
    case 'with':
      return `${p.in === 'now' ? 'Now' : 'Next'} · with ${p.with}`
    case 'paused':
      return p.with ? (p.running ? `Running · inside ${p.with}` : `Paused · with ${p.with}`) : 'Paused · Hold'
    case 'later':
      return 'Later'
    default:
      return 'None'
  }
}

export type NowEntry = { kind: 'arc'; arc: string; rank: number; atLeast: number; atMost?: number; agents: number } | { kind: 'loose'; rank: number }

export interface PausedEntry {
  arc: string
  finishing: number
  /**
   * The smaller arcs inside it, each held with it or, excepted, running;
   * then each done or dropped arc it still lists as its exception, marked
   * finished: neither held nor kept running, it keeps running true only so
   * a pause's choices keep it in the exceptions until someone removes it.
   */
  inside: { arc: string; running: boolean; finished?: true }[]
}

export interface Lanes {
  now: NowEntry[]
  next: string[]
  paused: PausedEntry[]
  later: string[]
  /** Agents' ideas: a quiet list, never a row of Later (BAT-D14) nor under an arc they go with (R412). */
  agentIdeas: string[]
  /** Ideas untouched for 30 days, folded away from Later and from under an arc they go with (R412); Every arc still lists them. */
  folded: string[]
  /**
   * The open arcs with no place of their own that go with an arc in Now, a
   * pause's exception or Next, by that arc (R412): each listed under it, as
   * the design draws a smaller arc, never in Later or among a pause's rows.
   * An agent's idea or a folded idea among them stays in agentIdeas or folded.
   */
  goWith: Map<string, string[]>
}

const LATER_ORDER: Record<string, number> = { review: 0, active: 1, ready: 2, backlog: 3 }

/**
 * The focus as the Arcs page's lanes: Now by rank with the loose-work row
 * at its place, Next in order, Paused with the smaller arcs inside each
 * (and, after them, a done or dropped arc the pause still lists as its
 * exception, for Done · remove from focus; R409), and Later, every other
 * open arc: one waiting on review first, then shaping, ready and ideas,
 * the newest change first.
 */
export function focusLanes(focus: Focus | undefined, arcs: readonly ArcInfo[], now: number): Lanes {
  const byKey = new Map(arcs.map((a) => [a.key, a]))
  const parentOf = arcUp(byKey)
  const rows = focus?.now ?? []
  const loose = Math.max(0, Math.min(focus?.loose_at ?? rows.length, rows.length))
  const nowRows: NowEntry[] = rows.map((r, i) => ({ kind: 'arc', arc: r.arc, rank: i + 1, atLeast: r.at_least, atMost: r.at_most || undefined, agents: r.agents ?? 0 }))
  nowRows.splice(loose, 0, { kind: 'loose', rank: loose + 1 })
  nowRows.forEach((r, i) => (r.rank = i + 1))
  const paused: PausedEntry[] = (focus?.paused ?? []).map((p) => ({ arc: p.arc, finishing: p.finishing ?? 0, inside: [] }))
  const later: ArcInfo[] = []
  const agentIdeas: string[] = []
  const folded: string[] = []
  const withs: [string, ArcInfo][] = []
  for (const a of arcs) {
    if (!OPEN(a)) continue
    const place = placeOf(focus, a, parentOf)
    if (place.lane === 'paused' && place.with) {
      paused.find((p) => p.arc === place.with)?.inside.push({ arc: a.key, running: !!place.running })
      continue
    }
    if (place.lane !== 'with' && place.lane !== 'later') continue
    // An idea stays an idea, inside an arc it goes with too (R412).
    if (a.category === 'backlog' && a.createdBy?.kind === 'agent') {
      agentIdeas.push(a.key)
      continue
    }
    if (a.category === 'backlog' && a.changedAt !== undefined && now - a.changedAt >= IDEA_FOLD_MS) {
      folded.push(a.key)
      continue
    }
    if (place.lane === 'with') withs.push([place.with, a])
    else later.push(a)
  }
  for (const [i, p] of (focus?.paused ?? []).entries()) {
    for (const e of p.except ?? []) {
      const a = byKey.get(e)
      if (a && !OPEN(a)) paused[i]!.inside.push({ arc: e, running: true, finished: true })
    }
  }
  const order = (x: ArcInfo, y: ArcInfo) => (LATER_ORDER[x.category] ?? 9) - (LATER_ORDER[y.category] ?? 9) || (y.changedAt ?? 0) - (x.changedAt ?? 0)
  later.sort(order)
  const goWith = new Map<string, string[]>()
  for (const [w, a] of withs.sort((x, y) => order(x[1], y[1]))) goWith.set(w, [...(goWith.get(w) ?? []), a.key])
  return { now: nowRows, next: (focus?.next ?? []).map((r) => r.arc), paused, later: later.map((a) => a.key), agentIdeas, folded, goWith }
}

/** Every arc in the focus's order: Now, Next, Paused with what is inside, Later, agents' ideas, folded ideas, then Done and Dropped, newest first. */
export function everyArcOrder(l: Lanes, arcs: readonly ArcInfo[]): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  const add = (k: string) => {
    if (!seen.has(k)) seen.add(k), out.push(k)
  }
  // An arc that goes with another follows it (R412).
  const addWith = (k: string) => (add(k), l.goWith.get(k)?.forEach(add))
  for (const r of l.now) if (r.kind === 'arc') addWith(r.arc)
  for (const k of l.next) addWith(k)
  // A done or dropped exception a pause still lists sorts with Done and Dropped.
  for (const p of l.paused) add(p.arc), p.inside.forEach((i) => i.finished || addWith(i.arc))
  l.later.forEach(add)
  l.agentIdeas.forEach(add)
  l.folded.forEach(add)
  const closed = arcs.filter((a) => !OPEN(a)).sort((x, y) => (y.changedAt ?? 0) - (x.changedAt ?? 0))
  // Open arcs the focus lists but the read did not find stay out; arcs the
  // lanes did not place (none should be left) come before the closed ones.
  for (const a of arcs) if (OPEN(a)) add(a.key)
  closed.forEach((a) => add(a.key))
  return out.filter((k) => arcs.some((a) => a.key === k))
}

/**
 * What agents are offered under a done or dropped arc a pause still lists
 * as its exception (R409): the server runs an exception where the pause's
 * exceptions run, in Now, whatever its state (focus.Where), so a ready
 * ticket made or reopened under it is still offered; with none, nothing is.
 * The count is the rollup's offered: its ready or active tickets that no
 * open wait or claim withholds.
 */
export function finishedExceptWords(r: Rollup | undefined): string {
  const offered = r?.offered ?? 0
  return offered > 0 ? `${plural(offered, 'ticket')} still offered` : 'Not offered'
}

/** "Done" or "Dropped" for a done or dropped arc, the word a focus change places it by (R409); undefined for an open arc. */
export const finishedWord = (a: { category?: string } | undefined) => (a?.category === 'done' ? 'Done' : a?.category === 'closed' ? 'Dropped' : undefined)

/**
 * An arc's tickets by state, in words with each state's shape (.arc-progress):
 * never a bar or a percentage. Under a paused arc its ready tickets are held.
 */
export function progressParts(r: Rollup | undefined, held = false): { category: string; n: number; words: string }[] {
  const st = r?.states ?? {}
  const blocked = (r?.blocked?.length ?? 0) + (r?.blocked_count ?? 0)
  const parts: { category: string; n: number; words: string }[] = []
  const add = (category: string, words: string) => {
    const n = st[category] ?? 0
    if (n > 0) parts.push({ category, n, words })
  }
  add('done', 'done')
  add('active', 'in progress')
  add('review', 'in review')
  const ready = st.ready ?? 0
  if (ready > 0) parts.push({ category: 'ready', n: ready, words: ['ready', blocked > 0 ? `${blocked} blocked` : '', held ? 'held' : ''].filter(Boolean).join(', ') })
  add('backlog', 'in backlog')
  return parts
}

/** How long a claim has been held, from its start (ClaimBrief.taken_at): "50 min", "2 h", "3 days". */
export function heldForWords(takenAt: number, now: number): string {
  const d = Math.max(0, now - takenAt)
  if (d < 60_000) return 'under 1 min'
  if (d < 3_600_000) return `${Math.floor(d / 60_000)} min`
  if (d < DAY) return `${Math.floor(d / 3_600_000)} h`
  return plural(Math.floor(d / DAY), 'day')
}

/** Who wrote a focus version: its writer, or the proposal it approved and who proposed it. */
export function versionByWords(x: Pick<S['FocusVersion'], 'by' | 'proposal' | 'proposer'>): string {
  return x.proposal ? `${x.proposer ?? 'someone'}’s proposal ${x.proposal}, approved by ${x.by}` : x.by
}

/** The loose-work row's count of ready tickets with no arc. */
export function looseWords(ready: number): { n: string; words: string } {
  return ready > 0 ? { n: String(ready), words: 'ready, by their own priority' } : { n: '', words: 'None ready now' }
}

/** Capacity's at-work words, with how many of them are planners shaping an arc. */
export function atWorkWords(work: number, shaping: number): string {
  const n = Math.min(work, shaping)
  return n > 0 ? `at work, ${n} of them shaping` : 'at work'
}

/** A Later row's shape cell on Change focus, when it offers no Shape this: who shapes the arc, or what it waits for, in the words Arcs uses (BAT-153). */
export function shapeWords(category: string | undefined, shaper: string | undefined): string {
  if (shaper) return `Being shaped by ${shaper}`
  if (category === 'review') return 'No tickets yet'
  if (category === 'ready') return 'Ready to shape'
  return 'Not sent to shape'
}

/** Its children's count, open and done: "4 of 9 done"; with none, its waiting plan's items ("7 planned"), or "None yet". */
export function ticketsWords(r: Rollup | undefined, planned?: number): string {
  const st = r?.states ?? {}
  const all = Object.entries(st).reduce((n, [c, v]) => (c === 'closed' ? n : n + v), 0)
  if (all === 0) return planned ? `${planned} planned` : 'None yet'
  return `${st.done ?? 0} of ${all} done`
}

/**
 * The arc's one line of facts against the release's date (q17): days left
 * and what is open, in words only: no forecast, no percentage, no "at risk".
 */
export function releaseLine(date: string | undefined, r: Rollup | undefined, now: number, waiting?: { key: string; since: number; anyone?: boolean }): string | undefined {
  if (!date) return undefined
  const due = Date.parse(`${date}T00:00:00`)
  if (Number.isNaN(due)) return undefined
  const st = r?.states ?? {}
  const open = Object.entries(st).reduce((n, [c, v]) => (c === 'done' || c === 'closed' ? n : n + v), 0)
  const blocked = (r?.blocked?.length ?? 0) + (r?.blocked_count ?? 0)
  // Calendar days from today to the date, as a person counts them.
  const today = new Date(now)
  today.setHours(0, 0, 0, 0)
  const left = Math.round((due - today.getTime()) / DAY)
  const when = left > 1 ? `${left} days left` : left === 1 ? '1 day left' : left === 0 ? 'Due today' : `${plural(-left, 'day')} past the date`
  // A decision that waits on the viewer, or on anyone here, says how long it has, as arc-building.html draws it.
  const held = waiting ? `; ${waiting.key} has waited ${waiting.anyone ? 'for anyone here' : 'on you'} since ${dayDate(waiting.since, now)}` : blocked > 0 ? `, ${blocked} blocked` : ''
  const what = open === 0 ? 'no ticket open' : `${plural(open, 'ticket')} open${held}`
  return `${when}: ${what}.`
}

/** A release's date in words: "due Fri 30 Oct". */
export function dueWords(date: string | undefined, now: number): string {
  if (!date) return ''
  const d = new Date(`${date}T12:00:00`)
  if (Number.isNaN(d.getTime())) return ''
  return `due ${dayDate(d.getTime(), now)}`
}

/** A day as the arc pages write it: "Mon 12 Oct", with the year when it is not this one. */
export function dayDate(at: number, now: number): string {
  return `${['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][new Date(at).getDay()]} ${shortDate(at, now)}`
}

/** Capacity's places: at work, finishing (holders under a paused arc), free. Capacity 0 is no limit. */
export function capacityPlaces(f: Focus | undefined): { capacity: number; work: number; finishing: number; free: number } {
  const capacity = f?.capacity ?? 0
  const finishing = (f?.paused ?? []).reduce((n, p) => n + (p.finishing ?? 0), 0)
  const free = Math.max(0, f?.places_free ?? capacity)
  const held = Math.max(0, capacity - free)
  return { capacity, work: Math.max(0, held - finishing), finishing: Math.min(finishing, held), free }
}

/** The agents column of a Now row: "2 agents" or "No agent", then "at least 1" or "no minimum", and "at most 3". */
export function agentsWords(e: { agents: number; atLeast: number; atMost?: number }): { n: string; rule: string } {
  const n = e.agents > 0 ? plural(e.agents, 'agent') : 'No agent'
  const rule = [e.atLeast > 0 ? `at least ${e.atLeast}` : 'no minimum', e.atMost ? `at most ${e.atMost}` : ''].filter(Boolean).join(' · ')
  return { n, rule }
}

/** When something last changed: minutes and hours ago today, else the date. */
export function changedWords(at: number | undefined, now: number): string {
  if (!at) return ''
  return now - at < DAY ? ago(at, now) : shortDate(at, now)
}

/** Days quiet, for the Quiet badge, from the rollup's last_at (the arc's or a direct child's newest event, as quiet reads them): "Quiet 2 days", or "Quiet" under a day. */
export function quietWords(at: number | undefined, now: number): string {
  if (!at) return 'Quiet'
  const days = Math.floor((now - at) / DAY)
  return days >= 1 ? `Quiet ${plural(days, 'day')}` : 'Quiet'
}

/** How far back the Arcs page's Finished recently looks (R409). */
export const FINISHED_RECENTLY_MS = 14 * DAY

/** Arcs done or dropped in the last 14 days, the newest first (R409); Every arc's Done and Dropped list the rest. */
export function finishedRecently(arcs: readonly ArcInfo[], now: number): ArcInfo[] {
  return arcs.filter((a) => !OPEN(a) && a.finished && now - a.finished.at < FINISHED_RECENTLY_MS).sort((x, y) => y.finished!.at - x.finished!.at)
}

/** Who finished an arc, and when: "accepted by lead 2 days ago", "dropped by lead 3 h ago". */
export function finishedWords(a: Pick<ArcInfo, 'category' | 'finished'>, now: number): string {
  const verb = a.category === 'closed' ? 'dropped' : 'accepted'
  if (!a.finished) return verb
  const days = Math.floor((now - a.finished.at) / DAY)
  return `${verb}${a.finished.by ? ` by ${a.finished.by}` : ''} ${days >= 1 ? `${plural(days, 'day')} ago` : ago(a.finished.at, now)}`
}
