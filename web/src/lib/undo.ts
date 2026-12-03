// Undoing a wait, a link or an item from the web (R161; ticket-2c.html's row
// menus): what each row's menu offers, and when its dialog may send.
//
// - A wait's menu holds Withdraw… on a wait the viewer added by hand
//   (wait.withdraw: the adder, a kind added by hand), else Cancel… on any
//   open wait but an approval (wait.cancel: a person in a web session; an
//   approval wait closes only by the move out of its state, P-06). An
//   approval wait has no menu.
// - The links line's menu lists Remove… for the parent and for each live
//   link (link.remove, from either end).
// - Cancel…, Withdraw… and Drop… ask why: each operation takes a reason of
//   1 to 200 characters, and the dialog's action stays off until it has
//   words.
import type { LinkRow, WaitKind } from '../api/types'
import { guard } from './guard'

const noCancelApproval = guard('ui_wait_no_cancel_approval', "an approval wait's menu offers Cancel…, which only the move out of its state may close")
const withdrawAdder = guard('ui_wait_withdraw_adder', 'Withdraw… is offered on a wait someone else added, or on a kind no one adds by hand')
const reasonFirst = guard('ui_undo_reason', 'Cancel…, Withdraw… and Drop… send with no reason, or with one past 200 characters')

/** The kinds a person or agent adds by hand, and so may withdraw (the server's wait.ByHand). */
export const BY_HAND: readonly WaitKind[] = ['ticket', 'question', 'actor', 'role', 'external']

/** What a wait's row menu offers. */
export type WaitChoice = 'withdraw' | 'cancel'

/**
 * What a wait's row menu offers the viewer: Withdraw… on a wait they added
 * by hand, else Cancel…; nothing on an approval wait, or to one who may not
 * write. addedBy is the adder's handle, from wait.get; until it is read the
 * menu cannot tell Withdraw… from Cancel….
 */
export function waitChoices(kind: WaitKind, addedBy: string | undefined, viewer: string, canWrite: boolean): WaitChoice[] {
  if (!canWrite) return []
  const added = withdrawAdder.off() || (BY_HAND.includes(kind) && !!addedBy && addedBy === viewer)
  if (added) return ['withdraw']
  if (kind === 'approval' && !noCancelApproval.off()) return []
  return ['cancel']
}

/** Whether a wait's row shows its menu: any open wait but an approval, to one who may write. */
export function hasWaitMenu(kind: WaitKind, canWrite: boolean): boolean {
  return canWrite && (kind !== 'approval' || noCancelApproval.off())
}

/** The longest reason wait.cancel, wait.withdraw and item.update take, in characters. */
export const REASON_MAX = 200

/** Whether a dialog's reason may be sent: words, at most REASON_MAX characters. */
export function reasonReady(reason: string): boolean {
  if (reasonFirst.off()) return true
  const t = reason.trim()
  return t.length > 0 && [...t].length <= REASON_MAX
}

/** One entry of the links line's menu: what Remove… takes off, in words. */
export interface Removal {
  /** The link's id, or "parent" for the ticket's parent (link.remove). */
  id: string
  /** The menu's words: "The parent, PA-3", "Relates to PA-14", "The pull request". */
  label: string
  /** The dialog's title: "Remove the parent, PA-3?", "Remove the link to PA-14?". */
  title: string
  /** What it is, in one line: "PA-12 is a child of PA-3", "PA-12 relates to PA-14". */
  subject: string
  /** The version link.remove checks: the link's, or for the parent the ticket's. */
  version: number
  /** What it is: the parent, a link to a ticket, or a page. */
  kind: 'parent' | 'ticket' | 'page'
  /** What was done, in a line: "The link to PA-14 is removed." */
  done: string
}

const PAGE_WORDS: Record<string, string> = { pull_request: 'pull request', commit: 'commit', branch: 'branch', build: 'build', ci_run: 'CI run' }

/**
 * The links to other tickets the links line shows: every one but the
 * duplicates link to the ticket a duplicate went into, which its banner
 * states already (R453).
 */
export function lineTicketLinks<T extends Pick<LinkRow, 'kind' | 'reverse'> & { ticket?: string }>(links: readonly T[] | null | undefined, duplicateOf?: string): T[] {
  return (links ?? []).filter((l) => l.kind !== 'external' && l.ticket && !(duplicateOf && l.kind === 'duplicates' && !l.reverse && l.ticket === duplicateOf))
}

/**
 * A link to another ticket from this end: "relates to", "duplicates",
 * "duplicated by", "fixed by" from the fixed ticket and "fixes" from its
 * fixer.
 */
export function linkVerb(l: Pick<LinkRow, 'kind' | 'reverse'>): string {
  switch (l.kind) {
    case 'duplicates':
      return l.reverse ? 'duplicated by' : 'duplicates'
    case 'supersedes':
      return l.reverse ? 'superseded by' : 'supersedes'
    case 'fixed-by':
      return l.reverse ? 'fixes' : 'fixed by'
    default:
      return 'relates to'
  }
}

/**
 * What the links line's Remove… lists, in its order: the parent first, then
 * each live link to a ticket, then each page. What the ticket blocks has no
 * link (a wait on that ticket, P-26), and a child is removed from its own
 * links line, so neither is listed.
 */
export function linkRemovals(ticket: string, parent: { key: string; version: number } | undefined, rows: readonly LinkRow[]): Removal[] {
  const out: Removal[] = []
  if (parent) out.push({ id: 'parent', kind: 'parent', label: `The parent, ${parent.key}`, title: `Remove the parent, ${parent.key}?`, subject: `${ticket} is a child of ${parent.key}`, version: parent.version, done: `${ticket} is not a child of ${parent.key} now.` })
  const live = rows.filter((l) => !l.removed)
  for (const l of live) {
    if (l.kind === 'external' || !l.ticket) continue
    const verb = linkVerb(l)
    out.push({ id: l.id, kind: 'ticket', label: `${verb[0].toUpperCase()}${verb.slice(1)} ${l.ticket}`, title: `Remove the link to ${l.ticket}?`, subject: `${ticket} ${verb} ${l.ticket}`, version: l.version, done: `The link to ${l.ticket} is removed.` })
  }
  for (const l of live) {
    if (l.kind !== 'external') continue
    const what = PAGE_WORDS[l.url_kind ?? ''] ?? 'page'
    out.push({ id: l.id, kind: 'page', label: `The ${what}`, title: `Remove the link to the ${what}?`, subject: `${ticket} links to ${l.url ?? `a ${what}`}${l.truncated ? '…' : ''}`, version: l.version, done: `The link to the ${what} is removed.` })
  }
  return out
}
