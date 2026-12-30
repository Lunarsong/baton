// The hand-off as one command (slice 2d plan, section 6; ticket-2d.html):
// the writer's open items settled first, then the hand-off, the summary
// edit and the move, sent as one handoff.write, all or nothing.

import type { Config, HandoffWriteBody, ItemRow, ItemSettleEntry, Target } from '../api/types'
import { guard } from './guard'
import { checkInput, emptyInput, fieldSpec, moveExtra, summarySpec, type FieldInput, type FieldSpec } from './workflow'

/** An item's choice in the hand-off: Keep, Done, Drop or Move (F3). */
export type SettleTo = ItemSettleEntry['to']

export interface SettleChoice {
  to?: SettleTo
  /** Why, to drop or move it. */
  reason: string
  /** The ticket a moved item goes to. */
  ticket: string
}

/** What the hand-off adds to its own fields: the items, the summary and the move. */
export interface HandoffPlan {
  settle: Record<string, SettleChoice>
  summaryOn: boolean
  status: string
  nextStep: string
  moveOn: boolean
  to: string
  moveReason: string
  /** The move's field inputs, by their path ("fields.head_revision"). */
  fields: Record<string, FieldInput>
  /** The claim's fate as the writer picked it; unpicked, afterChoice's default applies. */
  after?: After
}

/** The writer's claim after the hand-off: kept, released, or parked on the ticket's open wait. */
export type After = 'keep' | 'release' | 'park'

export const emptyPlan = (to = ''): HandoffPlan => ({ settle: {}, summaryOn: false, status: '', nextStep: '', moveOn: to !== '', to, moveReason: '', fields: {} })

/** Whether the plan holds words of the writer's own, beyond what is picked. */
export const planTyped = (p: HandoffPlan) => [p.status, p.nextStep, p.moveReason, ...Object.values(p.settle).map((c) => c.reason)].some((t) => !!t?.trim())

/**
 * The ticket fields and summary fields a move to `to` still needs, as
 * next_transitions lists them for this ticket, typed as the move dialog
 * types them; none when no move is chosen. While Also edit the summary is
 * ticked, its own status and next step stand for those two (R189).
 */
export function moveFields(cfg: Config | undefined, targets: readonly Pick<Target, 'to' | 'needs'>[], to: string, summaryOn = false): FieldSpec[] {
  const target = to ? targets.find((x) => x.to === to) : undefined
  const out: FieldSpec[] = []
  for (const n of target?.needs ?? []) {
    if (n.startsWith('fields.')) out.push(fieldSpec(cfg, n.slice('fields.'.length)))
    else if (n.startsWith('summary.') && !(summaryOn && (n === 'summary.status' || n === 'summary.next_step'))) {
      const sp = summarySpec(n.slice('summary.'.length))
      if (sp) out.push(sp)
    }
  }
  return out
}

/**
 * Whether an item is the writer's own, as ticket.Mine reads it: owned by
 * the writer's handle, or by a role the writer holds.
 */
export function isMine(owner: string | undefined, handle: string, roles: readonly string[]): boolean {
  if (!owner) return false
  if (owner === handle) return true
  const role = owner.startsWith('role:') ? owner.slice(5) : undefined
  return role !== undefined && roles.includes(role)
}

/** The ticket's open items: the writer's own, which the hand-off settles, and everyone else's, shown as information. */
export function partitionItems(items: readonly ItemRow[], handle: string, roles: readonly string[]): { mine: ItemRow[]; others: ItemRow[] } {
  const open = items.filter((i) => i.state === 'open')
  return { mine: open.filter((i) => isMine(i.owner, handle, roles)), others: open.filter((i) => !isMine(i.owner, handle, roles)) }
}

/** The settle list: each of the writer's items given a choice, in the order shown. */
export function settleList(mine: readonly Pick<ItemRow, 'id'>[], plan: HandoffPlan): ItemSettleEntry[] {
  const out: ItemSettleEntry[] = []
  for (const it of mine) {
    const c = plan.settle[it.id]
    if (!c?.to) continue
    const e: ItemSettleEntry = { id: it.id, to: c.to }
    if ((c.to === 'dropped' || c.to === 'moved') && c.reason.trim()) e.reason = c.reason.trim()
    if (c.to === 'moved' && c.ticket.trim()) e.ticket = c.ticket.trim().toUpperCase()
    out.push(e)
  }
  return out
}

export interface HandoffFieldsIn {
  stopped_at: string
  next: string[]
  work?: HandoffWriteBody['work']
  body?: string
}

/**
 * handoff.write's body: the hand-off's own fields, the settle list, the
 * summary edit with the summary's version, and the move with the ticket's
 * and the fields it needs.
 */
export function handoffBody(
  f: HandoffFieldsIn,
  mine: readonly Pick<ItemRow, 'id'>[],
  plan: HandoffPlan,
  versions: { ticket: number; summary: number },
  fieldSpecs: readonly FieldSpec[] = [],
  after: After = 'keep',
): Omit<HandoffWriteBody, 'idempotency_key'> {
  const b: Omit<HandoffWriteBody, 'idempotency_key'> = { stopped_at: f.stopped_at.trim() }
  // Park releases too (handoff.write's park), so it is sent alone.
  if (after === 'release') b.release = true
  if (after === 'park') b.park = true
  if (f.next.length) b.next = f.next
  if (f.work) b.work = f.work
  if (f.body?.trim()) b.body = f.body
  const settle = settleList(mine, plan)
  if (settle.length) b.settle = settle
  if (plan.summaryOn) {
    b.summary = { expected_version: versions.summary }
    if (plan.status.trim()) b.summary.status = plan.status
    if (plan.nextStep.trim()) b.summary.next_step = plan.nextStep
  }
  if (plan.moveOn && plan.to) {
    b.transition = { to: plan.to, expected_version: versions.ticket }
    if (plan.moveReason.trim()) b.transition.reason = plan.moveReason.trim()
    const extra = moveExtra(fieldSpecs, plan.fields)
    if (fieldSpecs.some((sp) => sp.kind !== 'summary')) b.transition.fields = extra.fields
    // A move's summary needs go in the hand-off's summary edit, which the
    // move carries; the edit's own status and next step stand.
    const needed = Object.entries(extra.summary)
    if (needed.length) {
      const sum: Record<string, unknown> = (b.summary ??= { expected_version: versions.summary })
      for (const [k, v] of needed) if (sum[k] === undefined) sum[k] = v
    }
  }
  return b
}

/**
 * The plan's problems before it is sent, by place: an item's id, summary,
 * move, or a move's field by its path. An item moves only to another
 * ticket of this workspace (`self`, the ticket handed off); whether that
 * ticket is open is the server's to say. `moveNeeds` is the chosen move's
 * needs: while Also edit the summary is ticked, its status and next step
 * stand for the move's.
 */
export function checkPlan(mine: readonly Pick<ItemRow, 'id'>[], plan: HandoffPlan, moveNeedsReason: boolean, fieldSpecs: readonly FieldSpec[] = [], self = '', moveNeeds: readonly string[] = []): Record<string, string> {
  const out: Record<string, string> = {}
  const ws = self.slice(0, self.lastIndexOf('-'))
  for (const it of mine) {
    const c = plan.settle[it.id]
    if (!c?.to) continue
    const key = c.ticket.trim().toUpperCase()
    if (c.to === 'moved' && !/^[A-Z][A-Z0-9]*-\d+$/.test(key)) out[it.id] = 'Name the ticket it moves to, such as PA-9.'
    else if (c.to === 'moved' && ws && key.slice(0, key.lastIndexOf('-')) !== ws) out[it.id] = `${key} is not a ticket of this workspace. Choose one of ${ws}.`
    else if (c.to === 'moved' && key === self) out[it.id] = `An item moves to another ticket. Choose one other than ${self}.`
    else if ((c.to === 'dropped' || c.to === 'moved') && !c.reason.trim()) out[it.id] = c.to === 'dropped' ? 'Say why it is dropped.' : 'Say why it moves.'
    else if ([...c.reason].length > 200) out[it.id] = 'At most 200 characters.'
  }
  if (plan.summaryOn) {
    if (!plan.status.trim() && !plan.nextStep.trim()) out.summary = 'Write the status or the next step, or untick Also edit the summary.'
    else if ([...plan.status].length > 600) out.summary = 'The status takes at most 600 characters.'
    else if ([...plan.nextStep].length > 300) out.summary = 'The next step takes at most 300 characters.'
    else if (plan.moveOn && plan.to && moveNeeds.includes('summary.status') && !plan.status.trim()) out.summary = 'The move needs the status. Write it here.'
    else if (plan.moveOn && plan.to && moveNeeds.includes('summary.next_step') && !plan.nextStep.trim()) out.summary = 'The move needs the next step. Write it here.'
  }
  if (plan.moveOn) {
    if (!plan.to) out.move = 'Choose where it moves, or untick Also move to….'
    else if (moveNeedsReason && !plan.moveReason.trim()) out.move = 'This move needs a reason.'
    if (plan.to)
      for (const sp of fieldSpecs) {
        const problem = checkInput(sp, plan.fields[sp.path] ?? emptyInput(sp))
        if (problem) out[sp.path] = problem
      }
  }
  return out
}

/** The settle row a refusal names: settle[i] is the i-th entry sent. */
export function settleIndex(field: string | undefined): number | undefined {
  const m = /^settle\[(\d+)\]/.exec(field ?? '')
  return m ? Number(m[1]) : undefined
}

function andList(xs: readonly string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}

const parkNeedsWait = guard('ui_park_needs_wait', 'the composer offers Park only while the ticket has an open wait, and picks it then')

/**
 * What happens to the writer's claim after the hand-off (ticket-3.html's
 * composer views): nothing unless the writer holds the claim; a pick
 * stands while it is allowed; else Park while the ticket has an open
 * wait, Release when it waits on nothing. Park needs an open wait
 * (park_needs_wait), so it is off without one.
 */
export function afterChoice(picked: After | undefined, holds: boolean, openWaits: number): { after: After; parkOff: boolean } {
  const parkOff = !parkNeedsWait.off() && openWaits === 0
  if (!holds) return { after: 'keep', parkOff }
  if (picked && !(picked === 'park' && parkOff)) return { after: picked, parkOff }
  return { after: openWaits > 0 && !parkNeedsWait.off() ? 'park' : 'release', parkOff }
}

export interface AfterIn {
  after: After
  /** The state's name, as the board shows it. */
  state: string
  openWaits: number
  /** The first open wait's kind and target. */
  wait?: { kind: string; target: string }
  assignees: readonly string[]
  /** The claim's acting role. */
  role?: string
}

const WAIT_DONE: Record<string, string> = { decision: 'is answered', question: 'is answered', approval: 'is approved', ticket: 'is done' }

/**
 * Who picks the ticket up after the hand-off, by the claim's fate, in the
 * ready list's order (ruling 20): work a session holds, then parked work
 * coming back to its role, then other ready work. Words after "Who picks
 * it up:".
 */
export function afterLine(a: AfterIn): string {
  if (a.after === 'keep') return 'you. You still hold it after this, so it is in nobody else’s ready list.'
  const keyed = a.openWaits === 1 && a.wait && WAIT_DONE[a.wait.kind] ? a.wait : undefined
  const on = a.openWaits > 1 ? `its ${a.openWaits} open waits` : keyed ? keyed.target : 'its open wait'
  const when = a.openWaits > 1 ? 'they close' : keyed ? `${keyed.target} ${WAIT_DONE[keyed.kind]}` : 'it closes'
  if (a.after === 'park') {
    if (a.role)
      return `${a.role}, the role you park it in. It stays in ${a.state}, parked on ${on}. When ${when} it comes back to ${a.role}’s ready list, after the work each session holds and ahead of other ready work, so you or any agent acting as ${a.role} can claim it; until then it is in nobody’s.`
    return `you, who park it. It stays in ${a.state}, parked on ${on}. When ${when} it comes back to your ready list, ahead of other ready work; until then it is in nobody’s.`
  }
  if (a.openWaits > 0) return `nobody holds it after this. It is in ${a.state} and waits on ${on}, so it is in no ready list until ${when.replace(/^it closes$/, 'that closes')}.`
  const who = [...a.assignees, a.role ? `any agent acting as ${a.role}` : ''].filter(Boolean)
  if (!who.length) return `nobody holds it after this. It is in ${a.state} with no assignee and no role to find it by, so it is in no ready list; anyone allowed may claim it.`
  return `nobody holds it after this. It is in ${a.state} and waits on nothing, so ${andList(who)} ${who.length === 1 ? 'finds' : 'find'} it in their ready list, after the work they hold and parked work coming back to them.`
}

export interface ReadyIn {
  /** The ticket's state's category. */
  category: string
  openWaits: number
  /** The assignees, each with whether it is an agent. */
  assignees: readonly { handle: string; agent: boolean }[]
  /** The role the hand-off was written in, if any. */
  role?: string
  /** The workspace's name. */
  workspace: string
}

/**
 * Who picks the ticket up after its newest hand-off, as ticket.ReadyMine
 * lists it (internal/ticket/ready.go): in an active state with no open
 * wait, its assignees and every agent acting in the hand-off's role; in a
 * ready state with no open wait, its assignees, or, unassigned, an agent
 * whose role may start it. A ticket with an open wait is in no ready list
 * (R180). Other states have no line.
 */
export function readyLine(r: ReadyIn): string | undefined {
  if (r.category !== 'active' && r.category !== 'ready') return undefined
  if (r.openWaits > 0) {
    const n = r.openWaits === 1 ? 'an open wait' : `${r.openWaits} open waits`
    return `Nobody yet. It waits on ${n}, and a ticket that waits is in no agent’s ready list; once ${r.openWaits === 1 ? 'it closes' : 'they close'}, it is listed again.`
  }
  const names = r.assignees.map((a) => a.handle)
  const people = r.assignees.filter((a) => !a.agent).map((a) => a.handle)
  const board = people.length ? `, and ${andList(people)} ${people.length === 1 ? 'sees' : 'see'} it on the board as theirs` : ''
  if (r.category === 'active') {
    const who = [names.length ? `${andList(names)}, assigned` : '', r.role ? `any agent acting as ${r.role} in ${r.workspace}, the hand-off’s role` : ''].filter(Boolean)
    if (!who.length) return `Nobody: it has no assignee and the hand-off names no role, so it is in no agent’s ready list. Assign it, or hand off in a role.`
    return `${who.join(', and ')}. It is active and waits on nothing, so the agents find it in their ready list now and in their next session’s digest${board}.`
  }
  if (names.length) return `${andList(names)}, assigned. It is ready and waits on nothing, so it is in their ready list now and in their next session’s digest${board}.`
  return `Any agent in ${r.workspace} whose role may start it. It is ready, unassigned and waits on nothing, so it is in those agents’ ready list now and in their next session’s digest.`
}
