// Claims and leases in words (slice 3 plan, section 6; board-3.html and
// ticket-3.html): who holds a ticket and where, the lease's time left beside
// its ring, and the claim's badges, one word each and never one word for two
// things (R170). Every signal is in words beside its colour or shape.
import type { components } from '../api/schema'
import type { Card, CardHolder } from '../api/types'
import { atDayClock, clock, dayClock, shortDate } from './format'
import { guard } from './guard'

const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

type QuietTicket = components['schemas']['QuietTicket']

const quietAlone = guard('ui_quiet_alone', 'a quiet ticket’s mark is never beside held, stranded or stale: one mark for one fact')
const quietOverGuard = guard('ui_quiet_over', 'a ticket that stays reads stranded once its quiet hours are over, as the server says it from then')
const notRenewingWords = guard('ui_lease_not_renewing', 'a lease whose holder stopped renewing says "not renewing" in words beside its ring')

/** "impl-1 · box-b" for an agent; "lead · web" for a person's claim, taken on the web. */
export function holderWhere(h: Pick<CardHolder, 'actor' | 'host_label' | 'human'>): { actor: string; where: string } {
  return { actor: h.actor, where: h.human ? 'web' : (h.host_label ?? '') }
}

/**
 * An agent's tag beside its name, its responsible humans' agent (R367):
 * "pat’s agent", "pat’s and sam’s agent", "pat’s, sam’s and lee’s agent";
 * "Agent" when none is known.
 */
export function agentTag(humans: readonly string[] | null | undefined): string {
  const h = [...new Set(humans ?? [])].filter(Boolean).map((x) => `${x}’s`)
  if (h.length === 0) return 'Agent'
  return `${h.length < 2 ? h[0] : `${h.slice(0, -1).join(', ')} and ${h[h.length - 1]}`} agent`
}

/** A card's holder line in words, for its hover text: "Held by plan-1 on box-a, pat’s agent". */
export function holderTitle(h: Pick<CardHolder, 'actor' | 'host_label' | 'human' | 'responsible'>): string {
  const { actor, where } = holderWhere(h)
  return `Held by ${actor}${where ? ` on ${where}` : ''}${h.responsible ? `, ${agentTag([h.responsible])}` : ''}`
}

/**
 * A held card's chip in its flag row (BAT-138; the owner's BAT-D81, option
 * C): "held · 15 min" beside the lease's ring, "held by impl-2 · 15 min"
 * when the holder is not an assignee. Its title, also its accessible name,
 * says the rest: "Held by plan-1 on box-a, pat’s agent; lease 15 min left".
 * In a review state, heldIn, the hold is the agent's to end (R482), and the
 * title says only that it holds it there: "…; plan-1 holds it in In review;
 * lease 15 min left".
 */
export function heldChip(
  h: Pick<CardHolder, 'actor' | 'host_label' | 'human' | 'responsible' | 'expires_at' | 'not_renewing'>,
  assignees: readonly string[] | null | undefined,
  now: number,
  heldIn?: string,
): { text: string; title: string; low: boolean } {
  const w = leaseWords(h, now)
  const left = leaseLeft(h.expires_at, now)
  const who = (assignees ?? []).includes(h.actor) ? 'held' : `held by ${h.actor}`
  return {
    text: `${who} · ${w.text}`,
    title: `${holderTitle(h)}${heldIn ? `; ${h.actor} holds it in ${heldIn}` : ''}; lease ${left === 'ending' ? 'ending now' : `${left} left`}${h.not_renewing ? '; renewals have stopped' : ''}`,
    low: w.low,
  }
}

/** A lease's time left: "11 min", "under 1 min", "7 h"; "ending" once past. */
export function leaseLeft(expiresAt: number, now: number): string {
  const d = expiresAt - now
  if (d <= 0) return 'ending'
  if (d < MIN) return 'under 1 min'
  if (d < HOUR) return `${Math.ceil(d / MIN)} min`
  return `${Math.round(d / HOUR)} h`
}

/** How full the ring is, 0 to 100: the time left against the lease's length. */
export function leaseFill(expiresAt: number, leaseS: number, now: number): number {
  if (!(leaseS > 0)) return 0
  const left = Math.max(0, expiresAt - now)
  return Math.max(0, Math.min(100, Math.round((left / (leaseS * 1000)) * 100)))
}

export interface LeaseWords {
  /** Beside the ring: "11 min", or "3 min · not renewing". */
  text: string
  /** The title: "Lease: 3 min left; renewals have stopped". */
  title: string
  /** The warning's tone: renewals have stopped. */
  low: boolean
}

/** The lease in words, as the card and the ticket's line draw it (BAT-D43). */
export function leaseWords(h: Pick<CardHolder, 'expires_at' | 'not_renewing'>, now: number, long = false): LeaseWords {
  const left = leaseLeft(h.expires_at, now)
  const stopped = !!h.not_renewing
  const words = stopped && !notRenewingWords.off()
  // The ticket's line says "13 min left"; the card, "13 min".
  const shown = long && left !== 'ending' ? `${left} left` : left
  return {
    text: words ? `${shown} · not renewing` : shown,
    title: `Lease: ${left === 'ending' ? 'ending now' : `${left} left`}${stopped ? '; renewals have stopped' : ''}`,
    low: stopped,
  }
}

/** A span of time as a badge says it: "45 min", "2 h 10 min", "3 days". */
export function spanWords(ms: number): string {
  const d = Math.max(0, ms)
  if (d < HOUR) return `${Math.max(1, Math.floor(d / MIN))} min`
  if (d < DAY) {
    const h = Math.floor(d / HOUR)
    const m = Math.floor((d % HOUR) / MIN)
    return m ? `${h} h ${m} min` : `${h} h`
  }
  const days = Math.floor(d / DAY)
  return days === 1 ? '1 day' : `${days} days`
}

/** The names a quiet ticket's words use: the states by their display names, and the viewer. */
export interface QuietNames {
  /** Its state's name: "In progress". */
  state: string
  /** The name of the ready state it goes back to, when it does. */
  backTo?: string
  /** The viewer's handle. */
  me?: string
  /** Whether it is a project's, whose page says so too once its hours are over (quietAsked). */
  project?: boolean
}

/** Whether q's hours are over and it stays: the server says stranded from then, which no event tells an open page. One that goes back has its events. */
export function quietOver(q: Pick<QuietTicket, 'until' | 'back_to'>, now: number): boolean {
  return !quietOverGuard.off() && !q.back_to && now >= q.until
}

/** Whether a project's page still says that q is quiet: until its hours are over, and then while a person is asked to look at it (BAT-281). */
export const quietShows = (q: Pick<QuietTicket, 'until' | 'back_to' | 'asks'> | null | undefined, now: number): boolean => !!q && (!quietOver(q, now) || !!q.asks)

/** "quiet since 14:05", with the day when it is not today: "quiet since Tue 14:05". */
export const quietSince = (q: Pick<QuietTicket, 'since'>, now: number) => `quiet since ${dayClock(q.since, now)}`

/**
 * When q's hours end, after a verb: "at 18:05", "on Tue 14:05"; with the date
 * when that is the weekday it went quiet on, a week before, "on 2 Jan 14:05".
 */
function quietEnds(q: Pick<QuietTicket, 'since' | 'until'>, now: number): string {
  const [a, b] = [new Date(q.since), new Date(q.until)]
  const again = a.getDay() === b.getDay() && a.toDateString() !== b.toDateString() && b.toDateString() !== new Date(now).toDateString()
  return again ? `on ${shortDate(q.until, now).replaceAll(' ', '\u00a0')}\u00a0${clock(q.until)}` : atDayClock(q.until, now)
}

/** What became of a quiet ticket: "impl-1’s claim ran out". */
const quietHow = (q: QuietTicket, names: QuietNames) => `${q.actor === names.me ? 'your' : `${q.actor}’s`} ${q.session_ended ? 'session ended' : 'claim ran out'}`

/** A project's words once its hours are over and a person is asked to look at it: "plan-1’s claim ran out, and nobody has worked on it since; you are asked to look at it" (BAT-281). */
export const quietAsked = (q: QuietTicket, names: QuietNames) => `${quietHow(q, names)}, and nobody has worked on it since; ${q.asks === names.me ? 'you are' : `${q.asks} is`} asked to look at it`

/**
 * What became of a quiet ticket and what happens next (BAT-D121):
 * "impl-1’s claim ran out, and it goes back to Ready at 18:05", or "…, and
 * it stays in In progress; you are asked to look at it at 18:05".
 */
export function quietNext(q: QuietTicket, names: QuietNames, now: number): string {
  const how = quietHow(q, names)
  const then = quietEnds(q, now)
  // Past its time, a tick or two, or while the board holds the card's move for the viewer.
  if (q.back_to) return now < q.until ? `${how}, and it goes back to ${names.backTo ?? q.back_to} ${then}` : `${how}, and its hours are over: it goes back to ${names.backTo ?? q.back_to}`
  const asked = q.asks ? `; ${q.asks === names.me ? 'you are' : `${q.asks} is`} asked to look at it ${then}` : ''
  return `${how}, and it stays in ${names.state}${asked}`
}

export type ClaimBadgeKind = 'idle' | 'unheld' | 'quiet' | 'handed_off' | 'stranded' | 'parked' | 'stale' | 'self_reviewed'

export interface ClaimBadge {
  kind: ClaimBadgeKind
  /** One word, or a word and its detail: "idle holder · 2 h 10 min". */
  text: string
  /** What it means, in a sentence. */
  title: string
  /** The badge's accessible name where its text is a short form: the words in full. */
  label?: string
  /** The warning's tone for a claim that needs a look; else an outline, a name for where it is. */
  tone: 'warning' | 'outline'
}

/**
 * A card's claim badges in board-3.html's order: idle holder, unheld,
 * stranded, parked, stale, self-reviewed. Not moved is not among them: the
 * board's head says it in one line (BAT-163). A parked card names what it
 * waits on, so its wait has no second badge. A card handed off and waiting
 * to be picked up says so in unheld's place, in the same outline, until
 * someone takes it (R384, R389): after a day it also counts in the board's
 * Not moved line, and its pill stays the one pill. Stale beside it folds
 * into that pill, whose name and hover text say how long it has been stale
 * (R392); a card stale and not handed off keeps its stale pill. A quiet
 * ticket says since when in unheld's place, in the same outline, and in its
 * name and hover text who was on it and what happens next (BAT-D121); never
 * on a held or stranded card, and stale folds into it the same way. A Not
 * moved card that is quiet has it too: work said to be done, or approved,
 * goes back to a ready state unless somebody moves it on.
 */
export function claimBadges(
  c: Pick<Card, 'claim_flags' | 'idle_since' | 'stale_since' | 'self_reviewed' | 'wait' | 'quiet' | 'holder'>,
  now: number,
  names: QuietNames = { state: 'its state' },
): ClaimBadge[] {
  const flags = new Set(c.claim_flags ?? [])
  if (c.quiet && quietOver(c.quiet, now) && !c.holder) flags.add('stranded')
  const quiet = c.quiet && (quietAlone.off() || !(c.holder || flags.has('stranded'))) ? c.quiet : undefined
  const out: ClaimBadge[] = []
  if (flags.has('idle')) {
    const span = c.idle_since ? spanWords(now - c.idle_since) : ''
    out.push({
      kind: 'idle',
      text: span ? `idle holder · ${span}` : 'idle holder',
      title: `${span ? `No progress for ${span}: past` : 'No progress past'} its idle limit, so its renewals stopped`,
      tone: 'warning',
    })
  }
  const staleSpan = c.stale_since ? spanWords(now - c.stale_since) : ''
  if (flags.has('handed_off')) {
    const stale = flags.has('stale')
    out.push({
      kind: 'handed_off',
      text: 'handed off · waiting',
      label: `handed off · waiting to be picked up${stale ? (staleSpan ? ` · stale · ${staleSpan}` : ' · stale') : ''}`,
      title: `Handed off · waiting to be picked up: released for the next agent. After a day with nobody taking it, it is Not moved too${
        stale ? (staleSpan ? `. Stale for ${staleSpan}: no substantive change past its stale limit` : '. Stale: no substantive change past its stale limit') : ''
      }`,
      tone: 'outline',
    })
  } else if (flags.has('unheld')) {
    out.push({
      kind: 'unheld',
      text: 'unheld',
      title: "Active, with no live claim and no open wait: it is in the ready lists of its assignees and its last claim's role",
      tone: 'outline',
    })
  }
  if (quiet) {
    const words = `${quietSince(quiet, now)}: ${quietNext(quiet, names, now)}${flags.has('stale') ? (staleSpan ? `. Stale for ${staleSpan}` : '. Stale') : ''}`
    out.push({ kind: 'quiet', text: quietSince(quiet, now), label: words, title: words.charAt(0).toUpperCase() + words.slice(1), tone: 'outline' })
  }
  if (flags.has('stranded')) {
    out.push({
      kind: 'stranded',
      text: 'stranded',
      title: "Its last claim ran out or ended with its session, with no hand-off, and its quiet hours are over: a person decides who picks it up",
      tone: 'warning',
    })
  }
  if (flags.has('parked')) {
    const on = c.wait?.target
    out.push({
      kind: 'parked',
      text: on ? `parked on ${on}` : 'parked',
      title: `Released while it waits${on ? ` on ${on}` : ''}; when the wait closes it comes back to the ready list of the role it was parked in, ahead of other ready work`,
      tone: 'outline',
    })
  }
  if (flags.has('stale') && !flags.has('handed_off') && (!quiet || quietAlone.off())) {
    out.push({
      kind: 'stale',
      text: staleSpan ? `stale · ${staleSpan}` : 'stale',
      title: staleSpan ? `No substantive change in ${staleSpan}` : 'No substantive change for a long while',
      tone: 'warning',
    })
  }
  if (c.self_reviewed) {
    out.push({
      kind: 'self_reviewed',
      text: 'self-reviewed',
      title: 'A person who held it and wrote to it passed it in review on the web, confirming they meant to; an agent cannot pass its own work',
      tone: 'warning',
    })
  }
  return out
}

/** "2/3 claims", "2/2 claims · at its limit", or "2 claims" with no limit; counts are strings, "999+" above 999 (R200). */
export function claimsAgainst(claims: string, limit?: string): { text: string; full: boolean } {
  if (!limit) return { text: `${claims} ${claims === '1' ? 'claim' : 'claims'}`, full: false }
  const full = limit !== '0' && (claims === limit || (claims === '999+' && limit === '999+') || Number(claims) >= Number(limit))
  return { text: `${claims}/${limit} claims${full ? ' · at its limit' : ''}`, full }
}
