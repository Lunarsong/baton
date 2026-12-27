// A person's moves on the arc page (arcs plan section 6, arc-steps-compare.html
// row 3, plan-review.html, arc-checking.html), read from the arc workflow's
// shape and never from its state names: in an approvers state the move on
// (Approve plan in the first, Accept outcome in the second) and Send back…;
// in an open state a move back that needs a reason (Send back to shaping…);
// in a done state the move that reopens it (Reopen…). Each move back is a
// person's, with a reason kept on its event (R188).
import type { components } from '../api/schema'
import type { Violation } from '../api/types'
import type { Place } from './arcs'
import { guard } from './guard'
import { moreLike } from './waitLoops'

const builtGuard = guard('ui_arc_built_call', 'a project being built whose every ticket is closed has no button on its page for the move its Dashboard line asks for')

type S = components['schemas']
type Wf = Pick<S['Workflow'], 'states' | 'transitions'>

// A reopen kept while the focus names its most arcs places nothing: its
// reply warns focus_full, in words that say to place the arc by hand.

/** A move's focus_full words, as the server wrote them ("The focus is full, so PA-51 is not placed; place it by hand."), and how many more several projects' moves at once have; none without one. */
export function focusFullNotice(warnings: readonly Violation[] | null | undefined): string | undefined {
  const full = (warnings ?? []).flatMap((w) => (w.code === 'focus_full' && w.detail ? [w.detail] : []))
  return full.length ? `${full[0]}${moreLike(full.length - 1)}` : undefined
}

/** Shows a move's focus_full words, quietly, beside its news. */
export function noteFocusFull(show: (text: string, tone: 'info') => void, answer: unknown): void {
  const warnings = (answer as { warnings?: unknown } | null | undefined)?.warnings
  const text = Array.isArray(warnings) ? focusFullNotice(warnings as Violation[]) : undefined
  if (text) show(text, 'info')
}

export interface ArcMove {
  to: string
  /** The target's label, as the arc workflow names it. */
  label: string
}

export interface ArcActions {
  /** In an approvers state: which approval it is, the first the plan's and the second the outcome's. */
  approval?: 'plan' | 'outcome'
  approve?: ArcMove
  sendBack?: ArcMove
  /** In an open state that is not an approvers one: a move back to an earlier step, with a reason. */
  back?: ArcMove
  /** In a done state: the move that reopens the arc, with a reason. */
  reopen?: ArcMove
}

export function arcActions(wf: Wf | undefined, state: string): ArcActions {
  const states = wf?.states ?? []
  const at = states.findIndex((x) => x.name === state)
  if (at < 0) return {}
  const cur = states[at]!
  const open = (c: string) => c !== 'done' && c !== 'closed'
  const edges = (wf?.transitions ?? []).filter((e) => (e.from ?? []).includes(state))
  const target = (pick: (to: (typeof states)[number], i: number, reason: boolean) => boolean): ArcMove | undefined => {
    for (const e of edges) {
      const i = states.findIndex((x) => x.name === e.to)
      const to = states[i]
      if (to && pick(to, i, !!e.guards?.requires_reason)) return { to: to.name, label: to.label ?? to.name }
    }
    return undefined
  }
  if (cur.approvers) {
    const nth = states.filter((x, i) => x.approvers && i <= at).length
    return {
      approval: nth === 1 ? 'plan' : 'outcome',
      approve: target((to, i, reason) => i > at && !reason && to.category !== 'closed'),
      sendBack: target((to, i, reason) => i < at && reason && open(to.category)),
    }
  }
  if (cur.category === 'done') return { reopen: target((to, _i, reason) => reason && open(to.category)) }
  if (cur.category === 'closed') return {}
  // A move back from a step past the first approval only: an idea or a shaping arc has no approval to take back.
  const approvedAt = states.findIndex((x) => x.approvers)
  if (approvedAt < 0 || at < approvedAt) return {}
  return { back: target((to, i, reason) => i < at && reason && open(to.category)) }
}

/** Whether the arc's move here is one small action at the end of its line (Send back to shaping…, Reopen…), not a call of its own (bat7 C). */
export function moveOnLine(wf: Wf | undefined, state: string): boolean {
  const { back, reopen } = arcActions(wf, state)
  return !!(back || reopen)
}

/** The move a project being built is ready for once its every ticket is closed (builtMove), and who may make it. */
export interface BuiltMove extends ArcMove {
  /** It goes past the acceptance: the workflow has no review state after this one, so the move finishes the project. */
  done: boolean
  /** Only a person at the projects permission's edit level makes it. */
  edit: boolean
  /** The roles it is kept to, any one of them; none for everyone who can write. */
  roles: string[]
}

/** What a project's page reads that says it is ready to move on: its tickets by category (ticket.get's rollup), and its open steps with no ticket. */
export interface BuiltRead {
  states: Record<string, number> | null | undefined
  none: number | undefined
}

/**
 * The move of a project whose every ticket is closed while it is being built
 * (BAT-283), held or not: into a review state (Checking in the seed), else
 * into a done one, an edge anyone may take before a person's.
 * It follows the server's rules for the Dashboard's line (buildingStates,
 * closedTickets and closedMove in internal/ticket), whose rollup counts the
 * same tickets: with none, with one open, or with an open step that has none
 * the page offers no move, and neither while any of these is unread.
 */
export function builtMove(wf: Wf | undefined, state: string, read: BuiltRead): BuiltMove | undefined {
  const states = wf?.states ?? []
  const at = states.findIndex((x) => x.name === state)
  const approvedAt = states.findIndex((x) => x.approvers)
  if (builtGuard.off() || states[at]?.category !== 'active' || approvedAt < 0 || at <= approvedAt) return undefined
  const kids = Object.entries(read.states ?? {}).filter(([, n]) => n > 0)
  if (!kids.length || kids.some(([c]) => c !== 'done' && c !== 'closed') || read.none !== 0) return undefined
  const edges = (wf?.transitions ?? []).filter((e) => e.to !== state && (e.from ?? []).includes(state))
  for (const category of ['review', 'done']) {
    const into = edges.filter((e) => states.find((x) => x.name === e.to)?.category === category)
    const e = into.find((x) => !x.guards?.human_only) ?? into[0]
    if (!e) continue
    const label = states.find((x) => x.name === e.to)?.label ?? e.to
    return { to: e.to, label, done: category === 'done', edit: !!e.guards?.human_only, roles: e.guards?.allowed_roles ?? [] }
  }
  return undefined
}

/** What a built project's move does, for one who may make it, and to the claim of holder, someone else who holds the project; or who may, for one who may not. */
export function builtWords(m: BuiltMove, may: boolean, holder?: string): string {
  const then = m.done ? '; nobody is asked to accept the outcome first' : ', where its outcome is accepted or sent back'
  if (may) return `Move it to ${m.label}${then}.${holder ? ` This ends ${holder}’s claim.` : ''}`
  const who = m.edit ? 'A person at the projects permission’s edit level' : 'Anyone who can write here'
  return `${who}${m.roles.length ? ` with the role ${m.roles.join(' or ')}` : ''} moves it to ${m.label}${then}.`
}

// An idea's two moves (R347), found by their shape, never by order or name
// (R233): each is a person's move out of state.
function humanMove(wf: Wf | undefined, state: string, pick: (category: string, reason: boolean) => boolean): ArcMove | undefined {
  const states = wf?.states ?? []
  for (const e of wf?.transitions ?? []) {
    if (!(e.from ?? []).includes(state) || !e.guards?.human_only) continue
    const to = states.find((x) => x.name === e.to)
    if (to && pick(to.category, !!e.guards.requires_reason)) return { to: to.name, label: to.label ?? to.name }
  }
  return undefined
}

/** Shape this: the move with no reason to a state still open, which hands the idea to a planner. */
export function shapeMove(wf: Wf | undefined, state: string): ArcMove | undefined {
  return humanMove(wf, state, (c, reason) => !reason && c !== 'done' && c !== 'closed')
}

/** Drop…: the move that asks why, to a closed state. */
export function dropMove(wf: Wf | undefined, state: string): ArcMove | undefined {
  return humanMove(wf, state, (c, reason) => reason && c === 'closed')
}

/**
 * Drop… in a project's ⋯ menu, in every state the server lets a person drop
 * it from: the move ticket.get's next_transitions lists to a state the arc
 * workflow closes, a person's (human_only), needing only a reason, and open
 * to the viewer's roles. None below the projects permission's edit level.
 */
export function dropTarget(wf: Wf | undefined, targets: readonly S['Target'][] | null | undefined, viewer: { edit: boolean; roles: readonly string[] }): ArcMove | undefined {
  if (!viewer.edit) return undefined
  for (const tg of targets ?? []) {
    const to = wf?.states?.find((x) => x.name === tg.to)
    const needs = tg.needs ?? []
    const roles = tg.roles ?? []
    if (to?.category !== 'closed' || !tg.human_only || needs.length !== 1 || needs[0] !== 'reason' || (tg.needs_one_of ?? []).length > 0) continue
    if (roles.length > 0 && !roles.some((r) => viewer.roles.includes(r))) continue
    return { to: to.name, label: to.label ?? to.name }
  }
  return undefined
}

/**
 * The move picker's (M) targets on a project: a drop (a move into a state
 * the arc workflow closes) is listed only as Drop… in the ⋯ menu offers it,
 * drop, whose dialog asks why; every other move as next_transitions lists it.
 */
export function arcPickTargets(wf: Wf | undefined, targets: readonly S['Target'][], drop: ArcMove | undefined): S['Target'][] {
  return targets.filter((tg) => wf?.states?.find((x) => x.name === tg.to)?.category !== 'closed' || tg.to === drop?.to)
}

/**
 * The approve dialog's place line, for the place Then put it in chose
 * (plan-review.html's PLACE), in the chip's words: Now after the arc last in
 * Now, or Now alone while Now is empty, never a rank (R372). Before any
 * focus is saved (version 0) the claim check refuses nothing, so an arc
 * left in Later has its tickets offered as any others (review 44). An arc
 * left with the arc it goes with (goesWith, R412) stays with that arc.
 */
export function placeLine(choice: 'leave' | 'next' | 'now', leave: string, nowLast: string | undefined, version: number | undefined, withArc?: string): string {
  const v = version !== undefined ? `, as focus version ${version + 1}` : ''
  if (choice === 'now') return `It goes into Now${nowLast ? ` after ${nowLast}` : ''}${v}. Agents are offered its tickets once they exist.`
  if (choice === 'next') return `It goes into Next${v}. Its tickets wait for a place in Now.`
  if (withArc) return `It stays with ${withArc}.`
  if (leave === 'Later' && version === 0) return 'It stays in Later. Until a focus is saved, agents are offered its tickets as any others.'
  return leave === 'Later' ? 'It stays in Later. Its tickets wait until you rank it in Now.' : `It stays in ${leave}.`
}

/**
 * Then put it in's choice before a person picks one (R411): an arc whose
 * tickets no lane offers goes into Now while Now has room (fewer arcs than
 * Arcs in Now, 3 when the focus leaves it at 0), else into Next, so
 * approving it is the last step; an arc that is placed, or offered with an
 * arc above it, stays where it is.
 */
export function firstPlace(unplaced: boolean, inNow: number, nowMax: number): 'leave' | 'next' | 'now' {
  if (!unplaced) return 'leave'
  return inNow < (nowMax || 3) ? 'now' : 'next'
}

/**
 * Then put it in's choice, as its panel and the approve call both read it:
 * the person's pick, else the first place. A pick of the lane somebody has put
 * the arc in since falls back to the first place, which leaves it at its rank
 * there. So does a Now picked before Now filled (Next for an arc in no lane),
 * since a full Now's chip can't be picked and an approval into it is refused
 * (review 44).
 */
export function placeChoice(picked: 'leave' | 'next' | 'now' | undefined, first: 'leave' | 'next' | 'now', nowFull: boolean, lane?: Place['lane']): 'leave' | 'next' | 'now' {
  return picked === lane || (picked === 'now' && nowFull) ? first : (picked ?? first)
}

/** The line under "Approve the plan?" in the phone's pinned approval (plan-review-phone.html): what approving makes, then where the arc sits. */
export function approveFootLine(tickets: string, choice: 'leave' | 'next' | 'now', leave: string, nowLast: string | undefined): string {
  const place = choice === 'now' ? `Now${nowLast ? ` after ${nowLast}` : ''}` : choice === 'next' ? 'Next' : leave
  return `${tickets}, then ${place} · asks you to confirm`
}
