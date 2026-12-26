// The ticket's claim line and its dialogs in words (ticket-3.html): who holds
// it and where, the lease, when it was claimed and when the holder last
// reported progress; nobody holding it and why that matters; and whether
// taking it over is forced, judged as the server judges a holder's health
// (internal/claim/end.go, healthOf): renewals missed once two thirds of the
// lease passed since the last, or an agent idle.
import type { components } from '../api/schema'
import { quietAsked, quietNext, quietOver, quietShows, quietSince, type QuietNames } from './claims'
import { ago } from './format'
import { guard } from './guard'

type ClaimBrief = components['schemas']['ClaimBrief']

const forcedWhileRenewing = guard('ui_takeover_forced', 'taking over a holder that still renews is forced, and the dialog says so')
const unheldActiveOnly = guard('ui_unheld_active_only', 'the unheld line shows only in an active state, where ticket-3.html draws it')

/**
 * Whether the line says nobody holds a ticket in this category: only in an
 * active state, where someone is expected to hold it (R242). Outside them
 * the line is left out; a held ticket shows its holder in every state.
 */
export function showsUnheldLine(category: string): boolean {
  return unheldActiveOnly.off() || category === 'active'
}

/** The workspace's claim timings (config timings), with the server's defaults. */
export interface ClaimTimings {
  lease_s?: number
  idle_limit_s?: number
  human_claim_s?: number
}

/** A claim's lease in seconds: a person's lasts human_claim_s, which no write of theirs extends; an agent's is the workspace's lease. */
export function leaseLength(c: Pick<ClaimBrief, 'human'>, tm: ClaimTimings | undefined): number {
  return c.human ? (tm?.human_claim_s ?? 28_800) : (tm?.lease_s ?? 900)
}

export interface HolderHealth {
  /** Two renewals missed: two thirds of the lease passed since the last. */
  missed: boolean
  /** An agent past half its idle limit, or stopped at it. */
  idle: boolean
  /** When the lease was last renewed. */
  renewedAt: number
}

export function holderHealth(c: ClaimBrief, tm: ClaimTimings | undefined, now: number): HolderHealth {
  const ttl = leaseLength(c, tm) * 1000
  const exp = c.expires_at ?? 0
  return { missed: now >= exp - ttl / 3, idle: !c.human && (c.flags ?? []).includes('idle'), renewedAt: exp - ttl }
}

/** Taking over is forced while the holder still renews and is not idle. */
export function takeoverForced(c: ClaimBrief, tm: ClaimTimings | undefined, now: number): boolean {
  if (forcedWhileRenewing.off()) return false
  const h = holderHealth(c, tm, now)
  return !h.missed && !h.idle
}

/** "impl-2 · box-c", or a person's handle alone. */
export function holderName(c: Pick<ClaimBrief, 'actor' | 'host_label'>): string {
  return c.host_label ? `${c.actor} · ${c.host_label}` : c.actor
}

/**
 * What changed about the claim while Take over or Break claim was open,
 * from the claim id the person read to the claim there now: the same claim
 * at a new version is its holder renewing with progress (claim.renewed),
 * still the holder; another claim is a new holder; none, nobody holds it.
 */
export function claimDrift(readId: string, now: Pick<ClaimBrief, 'id' | 'actor' | 'host_label'> | undefined): string {
  if (!now) return ''
  if (readId === now.id) return `${holderName(now)} reported progress meanwhile.`
  return `${holderName(now)} holds it now.`
}

/** The held line's quiet part: "claimed 2 h ago · progress 4 min ago"; a person reports no progress. */
export function heldMeta(c: ClaimBrief, now: number): string {
  const parts = [`claimed ${ago(c.taken_at, now)}`]
  if (c.progress_at) parts.push(`progress ${ago(c.progress_at, now)}`)
  return parts.join(' · ')
}

/** The ready lists an unheld active ticket is in: its assignees', then its last claim's role. */
export function readyNames(assignees: readonly string[], role: string | undefined): string[] {
  return [...new Set([...assignees, ...(role ? [role] : [])])]
}

/** Where the work is, as a renewal reported it: "branch fix/totals · at 9c41e7a · checkout/totals.go"; '' for none. */
export function workWords(w: components['schemas']['WorkPointer'] | null | undefined): string {
  if (!w) return ''
  return [w.branch ? `branch ${w.branch}` : '', w.head ? `at ${w.head}` : '', ...(w.paths ?? [])].filter(Boolean).join(' · ')
}

/** How the last claim ended, in a sentence: "Released by impl-3 50 min ago." */
export function lastClaimWords(last: ClaimBrief | null | undefined, now: number): string {
  if (!last?.ended_at) return ''
  const when = ago(last.ended_at, now)
  const by = last.ended_by && last.ended_by !== 'system' ? last.ended_by : ''
  switch (last.state) {
    case 'released':
      return `Released by ${last.actor} ${when}.`
    case 'expired':
      return `${last.actor}’s lease ran out ${when}.`
    case 'revoked':
      return `${last.actor}’s claim ended with its session ${when}.`
    case 'taken_over':
      return `Taken over from ${last.actor}${by ? ` by ${by}` : ''} ${when}.`
    case 'broken':
      return `${by || 'Someone'} broke ${last.actor}’s claim ${when}.`
    default:
      return ''
  }
}

/**
 * Whether an unheld active ticket was handed off and waits to be picked up
 * (R384): its last claim was released, which in an active state takes a
 * hand-off, not parked, after the ticket entered its state (R388). It waits
 * until someone takes it, as the card's pill does: after a day it is Not
 * moved too (R389).
 */
export function handedOffWaiting(category: string, last: ClaimBrief | null | undefined, enteredAt: number): boolean {
  return category === 'active' && last?.state === 'released' && last.end_reason !== 'parked' && !!last.ended_at && last.ended_at > enteredAt
}

/** The unheld line's words: why nobody holding it matters, then how the last claim ended. */
export function unheldMeta(category: string, openWaits: number, names: readonly string[], last: ClaimBrief | null | undefined, now: number, handedOff = false): string {
  let lead = ''
  if (category === 'active') {
    const how = handedOff ? 'Handed off · waiting to be picked up' : 'Active, waiting on nothing'
    if (openWaits) lead = `Active, waiting on ${openWaits === 1 ? 'a wait' : `${openWaits} waits`}: in nobody’s ready list until it closes.`
    else lead = names.length ? `${how}: in the ready lists of ${names.join(' and of ')}.` : `${how}.`
  }
  return [lead, lastClaimWords(last, now)].filter(Boolean).join(' ')
}

/**
 * A quiet ticket's line, in one sentence, as its card's mark says it
 * (BAT-D121): "Quiet since 14:05: impl-1’s claim ran out, and it goes back to
 * Ready at 18:05."; '' for a ticket that is not quiet, or no longer. A
 * project's, its hours over, goes on while a person is asked to look at it:
 * "Quiet since 14:05: plan-1’s claim ran out, and nobody has worked on it
 * since; you are asked to look at it." (BAT-281).
 */
export function quietMeta(q: components['schemas']['QuietTicket'] | null | undefined, names: QuietNames, now: number): string {
  if (!q || (names.project ? !quietShows(q, now) : quietOver(q, now))) return ''
  const words = `${quietSince(q, now)}: ${quietOver(q, now) ? quietAsked(q, names) : quietNext(q, names, now)}.`
  return words.charAt(0).toUpperCase() + words.slice(1)
}

export type BreakWait = { kind: 'ticket' | 'actor' | 'role'; target: string }

/**
 * What Break claim's optional wait waits for: a ticket key, a member's
 * handle or one of the workspace's roles, in that order; undefined when the
 * words name none of them.
 */
export function breakWaitTarget(text: string, handles: readonly string[], roles: readonly string[]): BreakWait | undefined {
  const t = text.trim()
  if (/^[A-Z][A-Z0-9]{1,9}-[0-9]+$/.test(t)) return { kind: 'ticket', target: t }
  if (handles.includes(t)) return { kind: 'actor', target: t }
  if (roles.includes(t)) return { kind: 'role', target: t }
  return undefined
}
