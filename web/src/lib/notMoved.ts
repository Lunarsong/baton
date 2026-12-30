// The board's one Not moved line (BAT-163, the owner's choice C): cards
// carry no Not moved badge; the board's head counts the tickets drawn that
// are Not moved, and Show lists each with its reason, naming the agent, and
// the move it needs. The moves are the ones an agent's own Not moved rows
// say (internal/ticket/behindmove.go), by the states' names.
import type { Card, CheckRow, Config } from '../api/types'
import { forwardEdge } from './approvalCall'
import { behindWords } from './behind'
import { stateWords } from './arcPage'
import { spanWords } from './claims'
import { categoryOf, configTargets, stateLabel, states, transitions } from './workflow'

/** One row of the list: the ticket, why it is Not moved, and the move it needs. */
export interface NotMovedRow {
  key: string
  title: string
  why: string
  move: string
}

/**
 * The first state of category cat that a ticket moves into from state, by
 * the workflow's edges in their order, leaving out an edge only a person
 * may take; "" when there is none. The server's MoveInto, as the agent's
 * rows use it.
 */
export function moveInto(cfg: Config | undefined, state: string, cat: string): string {
  for (const e of transitions(cfg)) {
    if (e.guards?.human_only || e.to === state || !(e.from ?? []).includes(state)) continue
    if (categoryOf(cfg, e.to) === cat) return e.to
  }
  return ''
}

/**
 * The done state an approved ticket is closed into from state: the first
 * move there that needs neither a person nor another's review; "" when
 * there is none. The server's ClosingMove, which also judges that the state
 * is one an approval leads into: only its tickets carry approved_unmoved.
 */
export function closingMove(cfg: Config | undefined, state: string): string {
  return (
    transitions(cfg).find((e) => !e.guards?.human_only && !e.guards?.review_by_other && (e.from ?? []).includes(state) && categoryOf(cfg, e.to) === 'done')?.to ?? ''
  )
}

/**
 * Whether a ticket in state was approved and is not closed: a review state
 * that waits for no approval itself and that an approval leads into, the
 * server's StaysApproved. An approval is a move on in the workflow's order
 * that needs another's review, one only a person makes out of a review
 * state, or the forward move out of a state that waits for an approval.
 */
export function staysApproved(cfg: Config | undefined, state: string): boolean {
  const all = states(cfg)
  const at = all.findIndex((x) => x.name === state)
  const waits = (i: number) => !!all[i]?.awaits_human || all[i]?.approvers === 'arcs'
  if (all[at]?.category !== 'review' || waits(at)) return false
  return transitions(cfg).some(
    (e) =>
      e.to === state &&
      (e.from ?? []).some((f) => {
        const i = all.findIndex((x) => x.name === f)
        if (i < 0 || i >= at) return false
        if (e.guards?.review_by_other || (e.guards?.human_only && all[i].category === 'review')) return true
        return waits(i) && forwardEdge(cfg, f, configTargets(cfg, f))?.to === state
      }),
  )
}

/** How many of its items a ticket that was approved still has to do, as its card's to_do says: 0 on any other. A project's items are its steps. */
export function toDoOf(cfg: Config | undefined, t: { type?: string; state: string }, openItems: number | undefined): number {
  return openItems && t.type !== (cfg?.arc_type ?? 'arc') && staysApproved(cfg, t.state) ? openItems : 0
}

/** The hover words of the "1 to do" chip. */
export const toDoTitle = (n: number) => `Approved, with ${n} open ${n === 1 ? 'item' : 'items'} to do before it is closed`

/** The moves that take a ticket in a backlog or ready state into work: into the first active state, after one into a ready state when it has no such move of its own. */
export function movesToWork(cfg: Config | undefined, state: string): string[] {
  const to = moveInto(cfg, state, 'active')
  if (to) return [to]
  const ready = moveInto(cfg, state, 'ready')
  const then = ready ? moveInto(cfg, ready, 'active') : ''
  return then ? [ready, then] : []
}

/** The move a ticket in state needs for one Not moved reason, in a few words, as a person reads it. */
export function notMovedMove(cfg: Config | undefined, state: string, code: string | undefined, toDo = 0): string {
  const names = (m: string[]) => m.map((k) => stateLabel(cfg, k)).join(', then ')
  switch (code) {
    case 'working_unmoved':
    case 'claimed_unmoved': {
      const m = movesToWork(cfg, state)
      const move = m.length ? `Move it to ${names(m)}` : 'Move it on'
      return code === 'claimed_unmoved' ? `${move}, or release it` : move
    }
    case 'items_settled_unmoved': {
      const to = (staysApproved(cfg, state) && closingMove(cfg, state)) || moveInto(cfg, state, 'review')
      return to ? `Move it to ${names([to])}` : 'Move it on, or reopen an item if work is left'
    }
    case 'handoff_unmoved':
      return 'Pick it up, or ask a person who should'
    case 'items_untouched':
      return 'Settle its items, or release it'
    case 'approved_unmoved': {
      const to = closingMove(cfg, state)
      if (toDo > 0) return `Do what is left on it${to ? `, then move it to ${names([to])}` : ''}`
      return to ? `Move it to ${names([to])}` : 'Close it'
    }
  }
  return 'Move it on'
}

/** Why a ticket is Not moved, naming the agent behind its newest reason (R386) and, for work, the state it is still in (R381). */
export function notMovedWhy(code: string | undefined, by: string | undefined, state: string, toDo = 0): string {
  const who = by || 'an agent'
  switch (code) {
    case 'working_unmoved':
      return `${who} worked on this but hasn't moved it out of ${state}`
    case 'handoff_unmoved':
      return by ? `${by} handed it off a day ago and nobody picked it up` : 'handed off a day ago and nobody picked it up'
  }
  return `${who} ${behindWords(code, toDo).did}`
}

/** The Not moved tickets among keys, in their order, each with its words. */
export function notMovedRows(keys: Iterable<string>, cards: Record<string, Card>, stateOf: (key: string) => string, cfg: Config | undefined): NotMovedRow[] {
  const out: NotMovedRow[] = []
  for (const key of keys) {
    const c = cards[key]
    if (!c?.behind) continue
    const state = stateOf(key)
    out.push({ key, title: c.title, why: notMovedWhy(c.behind, c.behind_by, stateLabel(cfg, state), c.to_do), move: notMovedMove(cfg, state, c.behind, c.to_do) })
  }
  return out
}

/** Why a Check group's ticket is in it (R403), after its state: "handed off a day ago". */
export function groupMemberWhy(r: CheckRow): string {
  if (r.source === 'stale') return r.span_s ? `not changed in ${spanWords(r.span_s * 1000)}` : 'not changed'
  switch (r.code) {
    case 'handoff_unmoved':
      return 'handed off a day ago'
    case 'working_unmoved':
      return 'worked on, not moved for a day'
    case 'items_settled_unmoved':
      return 'items settled, not moved for a day'
    case 'claimed_unmoved':
      return 'held, not moved'
    case 'items_untouched':
      return 'held, items untouched'
    case 'approved_unmoved':
      return r.to_do ? `approved, still ${r.to_do} to do` : 'approved, not closed for a day'
  }
  return 'not moved'
}

/** A Check group's tickets (R403), as the board's list has them: each its key, title, why and the move it needs, with its state in words ("In progress"). */
export function notMovedOf(rows: readonly CheckRow[], cfg: Config | undefined): (NotMovedRow & { state: string })[] {
  return rows.flatMap((r) => (r.ticket ? [{ key: r.ticket, title: r.title ?? '', why: groupMemberWhy(r), move: notMovedMove(cfg, r.state ?? '', r.code, r.to_do), state: stateWords(stateLabel(cfg, r.state ?? '')) }] : []))
}

/** The line's words: "7 tickets haven't moved", on a phone "7 haven't moved". */
export function notMovedWords(n: number, phone: boolean): string {
  const verb = n === 1 ? "hasn't" : "haven't"
  return phone ? `${n} ${verb} moved` : `${n} ${n === 1 ? 'ticket' : 'tickets'} ${verb} moved`
}
