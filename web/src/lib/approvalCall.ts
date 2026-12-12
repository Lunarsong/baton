// What waits on the viewer's approval: the moves that approve a ticket and
// who may make them, which the approval call, the review step, and the
// board's drop and pick read (slice 2c plan, sections 0 and 6; ruling 27).
// It reads only what the page already has: the workflow config, the
// ticket's state and its next_transitions (the board reads the config's
// edges instead), and the viewer.
//
// A ticket waits on a person's approval when its state awaits a human
// (awaits_human, where the server adds its approval wait on entry). The
// move that approves is the forward one: out of the state to a later state
// in the workflow's order that is not closed, the edge labelled approve
// first, then a human-only one, then the config's order, whether or not
// it is human-only (a workspace may open Approve to agents). It is the one
// primary, Approve, whoever may make it. Each move back to an earlier state
// (Reject, a send back) is a secondary action that asks a reason, and is
// never the primary. The Basic workflow's close to wont-fix goes to a
// closed state, so it neither approves nor sends back.
//
// The server reads who owes an approval wait from the same edges (ruling
// 29): any person when one names no roles, else the holders of any of
// their roles. A viewer is asked when they may make one of the edges: a
// human, signed in on the web, who may write in the workspace and holds
// one of the edge's roles when it names any. One who may make only the
// others (a reviewer who may reject but not approve) gets them, each with
// its reason, and no Approve.
//
// The floor holds on the server: a human-only move still needs the web
// session, and the page sends it only from the review step's Approve or
// Reject. This only decides what the page offers.
import type { Config, Target } from '../api/types'
import { guard } from './guard'
import { categoryOf, edgeOrder, states } from './workflow'

const awaitsHumanOnly = guard('ui_approval_awaits_human', 'the approval call shows for any human-only move, so every open ticket asks for approval because its close to wont-fix is human-only')
const viewerMay = guard('ui_approval_viewer', 'the approval call shows to a viewer who may not make the move: an agent, a viewer, or a human without its role')
const forwardApprove = guard('ui_approve_forward', "the approval's Approve is the first human-only edge out of the state, so a workflow that opens Approve to agents makes Reject the blue Review and reject, and Approve selected rejects")
const firstEdge = guard('ui_approve_first_edge', "the review step's primary is the first approving edge the viewer may make, so one who may only reject gets Reject as its one primary, sent with no reason and called an approval")

/** Who is looking: a person on the web, or not. */
export interface ApprovalViewer {
  /** A human (agents never see the call: they cannot make a human-only move). */
  human: boolean
  /** Their access in the ticket's workspace. */
  access?: string
  /** Their roles in the ticket's workspace. */
  roles: readonly string[]
}

export interface ApprovalMoves {
  /** The ticket's state, which awaits a human. */
  state: string
  /** The forward move that approves (Approve), whoever may make it. */
  approve: Target
  /** The approving edge again, when the viewer may make it: the one primary action. */
  primary?: Target
  /** The moves back the viewer may make (Reject…, Send back…), each asking a reason. */
  others: Target[]
}

/**
 * The workspace's workflow is not read (slow, or its read failed), so
 * whether a move approves cannot be told: only the config says which states
 * await a human and which edges approve.
 */
export const UNREAD = 'unread'

/** The approval waiting on the viewer: its moves, none, or not known until the workflow is read. */
export type Approval = ApprovalMoves | undefined | typeof UNREAD

/** Whether the ticket's state awaits a human (the config's awaits_human). */
export function awaitsHuman(cfg: Config | undefined, state: string): boolean {
  return !!states(cfg).find((x) => x.name === state)?.awaits_human
}

/** Whether the viewer may make a move: a human who may write, holding one of its roles when it names any. */
function mayMake(t: Target, v: ApprovalViewer): boolean {
  if (!v.human) return false
  if (v.access !== 'admin' && v.access !== 'member') return false
  const roles = t.roles ?? []
  return roles.length === 0 || roles.some((r) => v.roles.includes(r))
}

/**
 * The moves out of state that approve a ticket as the server's
 * ApprovingEdges has them, human-only, to a state that is neither done nor
 * closed, in the config's order; then the forward move (forwardEdge) when
 * it is not among them, as the server's ApprovalOwedBy reads it.
 */
export function approvingEdges(cfg: Config | undefined, state: string, targets: readonly Target[]): Target[] {
  const out = targets.filter((t) => t.human_only && t.to !== state && !['done', 'closed'].includes(categoryOf(cfg, t.to) ?? ''))
  const human = cfg ? [...out].sort((a, b) => edgeOrder(cfg, state, a.to) - edgeOrder(cfg, state, b.to)) : out
  if (forwardApprove.off()) return human
  const fwd = forwardEdge(cfg, state, targets)
  return fwd && !human.includes(fwd) ? [...human, fwd] : human
}

/** Where a state comes in the workflow's order; -1 for one it does not have. */
function placeOf(cfg: Config | undefined, state: string): number {
  return states(cfg).findIndex((x) => x.name === state)
}

/**
 * The move that approves a ticket in state: out of it to a later state in
 * the workflow's order that is not closed, whether or not it is
 * human-only; the edge labelled approve first, then a human-only one, then
 * the config's order. Undefined when no move leads forward.
 */
export function forwardEdge(cfg: Config | undefined, state: string, targets: readonly Target[]): Target | undefined {
  const from = placeOf(cfg, state)
  if (from < 0) return undefined
  const rank = (t: Target) => (/^approve$/i.test((t.label ?? '').trim()) ? 0 : t.human_only ? 1 : 2)
  return targets
    .filter((t) => t.to !== state && placeOf(cfg, t.to) > from && categoryOf(cfg, t.to) !== 'closed')
    .sort((a, b) => rank(a) - rank(b) || edgeOrder(cfg, state, a.to) - edgeOrder(cfg, state, b.to))[0]
}

/** The moves out of state back to an earlier state (Reject, a send back), in the config's order. */
function backEdges(cfg: Config | undefined, state: string, targets: readonly Target[]): Target[] {
  const from = placeOf(cfg, state)
  return targets
    .filter((t) => t.to !== state && placeOf(cfg, t.to) >= 0 && placeOf(cfg, t.to) < from && categoryOf(cfg, t.to) !== 'closed')
    .sort((a, b) => edgeOrder(cfg, state, a.to) - edgeOrder(cfg, state, b.to))
}

/**
 * The approval the viewer is asked for on a ticket in state, from the moves
 * out of it (ticket.get's next_transitions, or the config's), or undefined
 * when nothing waits on them: Approve is the forward move, and the others
 * the moves back the viewer may make. One who may not make Approve gets
 * no primary, never a move back promoted to it.
 */
export function approvalMoves(cfg: Config | undefined, state: string, targets: readonly Target[], v: ApprovalViewer): ApprovalMoves | undefined {
  if (awaitsHumanOnly.off()) {
    const mine = targets.filter((t) => t.human_only && (viewerMay.off() || mayMake(t, v)))
    return mine.length ? { state, approve: mine[0], primary: mine[0], others: mine.slice(1) } : undefined
  }
  if (!awaitsHuman(cfg, state)) return undefined
  const may = (t: Target) => viewerMay.off() || mayMake(t, v)
  let approve: Target | undefined
  let rest: Target[]
  if (forwardApprove.off()) {
    ;[approve, ...rest] = approvingEdges(cfg, state, targets)
  } else {
    approve = forwardEdge(cfg, state, targets)
    rest = backEdges(cfg, state, targets)
  }
  if (!approve) return undefined
  if (firstEdge.off()) {
    const mine = [approve, ...rest].filter(may)
    return mine.length ? { state, approve: mine[0], primary: mine[0], others: mine.slice(1) } : undefined
  }
  const primary = may(approve) ? approve : undefined
  const others = rest.filter(may)
  if (!primary && others.length === 0) return undefined
  return { state, approve, primary, others }
}

/** The moves the viewer may make among them: Approve, when theirs, then the others. */
export function viewerMoves(m: ApprovalMoves): Target[] {
  return m.primary ? [m.primary, ...m.others] : m.others
}

/**
 * Who owes a ticket's approval wait, in words, as the server's owing rule
 * reads the approving edges (ruling 29): "you" for one who may make one of
 * them, else "any person" when one names no roles, else every role of
 * their union, "role owner or approver". A wait row names only the first
 * role, so the Waits block names them from the config.
 */
export function approvalOwedWords(cfg: Config | undefined, state: string, targets: readonly Target[], mine: boolean): string | undefined {
  if (mine) return 'you'
  const edges = approvingEdges(cfg, state, targets)
  if (edges.length === 0) return undefined
  if (edges.some((t) => !(t.roles ?? []).length)) return 'any person'
  const roles = [...new Set(edges.flatMap((t) => t.roles ?? []))]
  return whoApproves({ roles })
}

/** Who may approve, in words, for one who may not: "role owner", "role owner or lead". */
export function whoApproves(approve: Pick<Target, 'roles'>): string {
  const roles = approve.roles ?? []
  if (roles.length === 0) return 'any person who may write here'
  return `role ${roles.length === 1 ? roles[0] : `${roles.slice(0, -1).join(', ')} or ${roles[roles.length - 1]}`}`
}

/** A move's button: "Approve", "Reject"; an unnamed move, "Move to approved". */
export function approvalLabel(t: Pick<Target, 'label' | 'to'>): string {
  return t.label ? `${t.label.charAt(0).toUpperCase()}${t.label.slice(1)}` : `Move to ${t.to}`
}

/**
 * The call's heading: "Waiting for your approval" for an approve move,
 * else the move's own name ("Waiting for you to sign off").
 */
export function approvalHeading(primary: Pick<Target, 'label' | 'to'>): string {
  const l = (primary.label ?? '').trim()
  if (!l || /^approve$/i.test(l)) return 'Waiting for your approval'
  return `Waiting for you to ${l}`
}

/** One quiet line: where each move the viewer may make takes the ticket. "Approve moves it to approved; Reject, to in-review." */
export function approvalWhere(m: ApprovalMoves): string {
  const parts = viewerMoves(m).map((t, i) => (i === 0 ? `${approvalLabel(t)} moves it to ${t.to}` : `${approvalLabel(t)}, to ${t.to}`))
  return `${parts.join('; ')}.`
}

/** What a move from the review step did, from the edge taken: Approve's, another approving edge's, or neither's. */
export function reviewOutcome(m: Pick<ApprovalMoves, 'approve' | 'others'> | undefined, to: string): 'approved' | 'rejected' | 'moved' {
  if (!m) return 'moved'
  if (to === m.approve.to) return 'approved'
  return m.others.some((t) => t.to === to) ? 'rejected' : 'moved'
}
