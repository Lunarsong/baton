// Server admin's security section and an account's sign-in activity
// (security.html; 3.md's security.html): each security event's kind and
// line, who it was and where an operator acts on it, the times, the
// filters, and an account's sign-in rows and notices.
//
// A security event is a bucket: one code, one credential (or attempted
// handle), one address and one minute, with its count. A refusal is worded
// from the operation it refused and its object ("Tried to move PB-7: only a
// person can do this, in the web UI."), else by its code and rule. A
// failed sign-in names the handle it tried and no credential; a refusal of
// a credential names both.
import type { components } from '../api/schema'
import { clock, plural, shortDate } from './format'
import { guard } from './guard'
import { triedWords } from './needs'

const secTriedGuard = guard('ui_security_tried', 'a refusal row says what was tried and on what, from its operation and object')

const TICKET = /^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$/
const DECISION = /^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]*$/

/** What a refused row tried, from its operation and object: "move PB-7"; undefined without an operation. */
export function secTried(e: Pick<SecurityEvent, 'operation' | 'object'>): string | undefined {
  if (!e.operation || secTriedGuard.off()) return undefined
  const o = e.object ?? ''
  return triedWords({ operation: e.operation, ticket: TICKET.test(o) ? o : undefined, object: DECISION.test(o) ? o : undefined, read: DECISION.test(o) ? 'decision.get' : undefined, workspace: o && !TICKET.test(o) && !DECISION.test(o) ? o : undefined })
}
import type { Notification } from './notifications'

export type SecurityEvent = components['schemas']['SecurityEvent']
export type SignIn = components['schemas']['SignIn']

export type SecKind = 'signin' | 'address' | 'human' | 'revoked' | 'lint' | 'other'

/** The Kind select's choices, as security.html lists them; the other refusals show under Every kind. */
export const SEC_KINDS: readonly { id: SecKind | 'all'; label: string }[] = [
  { id: 'all', label: 'Every kind' },
  { id: 'signin', label: 'Failed sign-ins' },
  { id: 'address', label: 'Used from another address' },
  { id: 'human', label: 'Refused: only a person' },
  { id: 'revoked', label: 'Revoked token used' },
  { id: 'lint', label: 'Lint' },
]

const HOUR = 3600_000
const DAY = 24 * HOUR

/** The When select's choices: rows are kept 90 days. */
export const SEC_WINDOWS: readonly { id: string; label: string; ms: number }[] = [
  { id: 'day', label: 'Last 24 hours', ms: DAY },
  { id: 'week', label: 'Last 7 days', ms: 7 * DAY },
  { id: 'all', label: 'Last 90 days', ms: 90 * DAY },
]

/** What a failed sign-in records for a handle no account has (core.UnknownHandle). */
const UNKNOWN_HANDLE = '(unknown)'

const signinNoticeGuard = guard('ui_signin_notice_new', 'the account keeps its failed sign-ins notice after the bell row was read')

/** A failed or throttled sign-in names the handle it tried and no credential; anything else is a credential's. */
function isSignin(e: SecurityEvent): boolean {
  return !!e.actor && !e.credential
}

/** A row's kind, for the Kind select. */
export function secKind(e: SecurityEvent): SecKind {
  switch (e.code) {
    case 'unauthenticated':
    case 'rate_limited':
      return isSignin(e) ? 'signin' : 'other'
    case 'connection_mismatch':
      return 'address'
    case 'human_only':
    case 'human_only_decision':
      return 'human'
    case 'token_revoked':
    case 'session_ended':
      return 'revoked'
    case 'redaction_lint':
      return 'lint'
    default:
      return 'other'
  }
}

/** Who a row names: a person's account, an agent, or no account. */
export interface SecWho {
  name: string
  kind: 'person' | 'agent' | 'none'
  handle?: string
}

/** Who a row names, an agent when the handle is one of the server's agents. */
export function secWho(e: SecurityEvent, agents: ReadonlySet<string>): SecWho {
  const h = e.actor ?? ''
  if (!h) return { name: 'No account', kind: 'none' }
  if (h === UNKNOWN_HANDLE) return { name: 'A handle no account has', kind: 'none' }
  return agents.has(h) ? { name: h, kind: 'agent', handle: h } : { name: `${h}’s account`, kind: 'person', handle: h }
}

/** Where a row opens: the operator's own sign-in activity, a person's account on Server admin, an agent on Team; a row with no account opens nothing. */
export function secHref(who: SecWho, me: string): string | undefined {
  if (!who.handle) return undefined
  if (who.kind === 'agent') return `/team?q=${encodeURIComponent(who.handle)}`
  return who.handle === me ? '/me#signins' : `/admin?q=${encodeURIComponent(who.handle)}`
}

/**
 * What happened, in words: a refusal of an operation says what was tried
 * and on what, then why ("Tried to move PB-7: only a person can do this,
 * in the web UI."); else by the row's code and rule.
 */
export function secWhat(e: SecurityEvent, who: SecWho): string {
  const said = codeWhat(e, who)
  const tried = isSignin(e) ? undefined : secTried(e)
  if (!tried) return said
  if (said.startsWith('Refused: ')) return `Tried to ${tried}: ${said.slice('Refused: '.length)}`
  if (e.code === 'connection_mismatch') return `Tried to ${tried} from another address, so it was refused. Revoke its connection on Team if that was not ${who.handle ?? 'them'}.`
  return `Tried to ${tried}. ${said}`
}

/** What happened, by the row's code and rule. */
function codeWhat(e: SecurityEvent, who: SecWho): string {
  const them = who.handle ?? 'them'
  switch (e.code) {
    case 'unauthenticated':
      if (!isSignin(e)) return 'Refused: no valid credential.'
      return e.actor === UNKNOWN_HANDLE ? 'Failed sign-in: no account has that handle.' : 'Failed sign-in: wrong password.'
    case 'rate_limited':
      return isSignin(e) ? 'Sign-in held back by the back-off, before the password was checked.' : 'Refused by a rate limit.'
    case 'connection_mismatch':
      return `Its connection was used from another address, so it was refused. Revoke it on Team if that was not ${them}.`
    case 'human_only':
      return 'Refused: only a person can do this, in the web UI.'
    case 'human_only_decision':
      return 'Refused: only a person can answer this decision.'
    case 'token_revoked':
      return 'Used its token after it was revoked.'
    case 'session_ended':
      return 'Used its session token after the session ended.'
    case 'redaction_lint':
      return `Lint refused a write: rule ${e.rule || 'unnamed'}.`
    case 'access_required':
      return 'Refused: it needs more access than it has.'
    case 'scope_missing':
      return 'Refused: its connection lacks the power for this.'
    case 'role_not_held':
      return 'Refused: it does not hold the role this needs.'
    case 'not_addressee':
      return 'Refused: answered a decision addressed to someone else.'
    case 'self_answer':
      return 'Refused: answered its own decision.'
    case 'enrolment_denied':
      return 'Asked again after its enrolment was denied.'
    case 'confirmation_required':
      return 'Refused: an approval without its code or ticks.'
    case 'not_narrowing':
      return 'Refused: an approval that widened what was asked.'
    case 'proposal_mismatch':
      return 'Refused: an approval of a body other than the one proposed.'
    case 'grant_exceeded':
      return 'Refused: used a grant beyond its ceiling.'
    case 'csrf_failed':
      return 'Refused: a write sent from another site’s page.'
    case 'validation_failed':
      return e.rule === 'path_escaped' ? 'Refused: a path with a %-escape.' : 'Refused: a request the API could not take.'
    default:
      return `Refused: ${e.code}.`
  }
}

/** A row's time as security.html says it: "09:12" today, "Yesterday 17:02", "Mon 08:39" this week, else "6 Oct 08:39". */
export function secWhen(at: number, now: number): string {
  const day = dayWords(at, now)
  return day === 'today' ? clock(at) : `${day.charAt(0).toUpperCase()}${day.slice(1)} ${clock(at)}`
}

/** The day of a time: "today", "yesterday", a weekday within the week, else the date. */
export function dayWords(at: number, now: number): string {
  const start = (t: number) => {
    const d = new Date(t)
    d.setHours(0, 0, 0, 0)
    return d.getTime()
  }
  const days = Math.round((start(now) - start(at)) / DAY)
  if (days <= 0) return 'today'
  if (days === 1) return 'yesterday'
  if (days < 7) return ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][new Date(at).getDay()]!
  return shortDate(at, now)
}

/** The rows of a kind within a window, newest first as the list sends them. */
export function secFilter(events: readonly SecurityEvent[], kind: SecKind | 'all', windowMs: number, now: number): SecurityEvent[] {
  return events.filter((e) => e.minute >= now - windowMs && (kind === 'all' || secKind(e) === kind))
}

/** The tools' count: "6 rows · 21 events". */
export function secShown(events: readonly SecurityEvent[]): string {
  return `${plural(events.length, 'row')} · ${plural(
    events.reduce((n, e) => n + e.count, 0),
    'event',
  )}`
}

/** An account's sign-in activity shows the last 30 days. */
export const SIGNIN_DAYS = 30

/** One row of the sign-in activity. */
export interface SignInLine {
  tone: 'warn' | 'ok' | 'fail'
  title: string
  address?: string
  /** The words after the address: "new to you · today 09:12 to 09:14". */
  meta: string
}

/** A row's span: "today 09:12", or "today 09:12 to 09:14" when its attempts spread over minutes. */
export function spanWords(minute: number, at: number, now: number): string {
  const from = clock(minute)
  const to = clock(at)
  return `${dayWords(minute, now)} ${from}${to !== from ? ` to ${to}` : ''}`
}

/** A sign-in row in security.html's words: a failure from an address new to the account in the warning's tone. */
export function signInLine(r: SignIn, now: number): SignInLine {
  const span = spanWords(r.minute, r.at, now)
  if (r.result === 'signed_in') return { tone: 'ok', title: r.count > 1 ? `Signed in ${r.count} times` : 'Signed in', address: r.address, meta: span }
  const where = r.new ? 'new to you' : 'used before'
  if (r.result === 'throttled') return { tone: 'fail', title: `${plural(r.count, 'sign-in')} held back`, address: r.address, meta: `${where} · ${span}` }
  return { tone: r.new ? 'warn' : 'fail', title: plural(r.count, 'failed sign-in'), address: r.address, meta: `${where} · ${span}` }
}

/** The last 30 days of an account's sign-in rows. */
export function recentSignIns(rows: readonly SignIn[], now: number): SignIn[] {
  return rows.filter((r) => r.at >= now - SIGNIN_DAYS * DAY)
}

/** The newest unread failed sign-ins row of the bell, if any. */
export function unreadSigninRow(rows: readonly Notification[] | undefined): Notification | undefined {
  return (rows ?? []).filter((n) => n.kind === 'sign_in_failed' && n.new).sort((a, b) => b.at - a.at)[0]
}

/** The account's notice: the burst the bell's unread row names, from the failed sign-ins new to the account in the hour up to it. */
export interface SignInNotice {
  count: number
  addresses: string[]
  span: string
}

export function signInNotice(row: Notification | undefined, rows: readonly SignIn[], now: number): SignInNotice | undefined {
  if (!row || (!row.new && !signinNoticeGuard.off())) return undefined
  const burst = rows.filter((r) => r.result === 'failed' && r.new && r.at <= row.at && r.at > row.at - HOUR).sort((a, b) => a.minute - b.minute)
  if (!burst.length) {
    const count = Number(/^(\d+) failed/.exec(row.text)?.[1] ?? 0)
    return count ? { count, addresses: [], span: dayWords(row.at, now) === 'today' ? `today at ${clock(row.at)}` : `${dayWords(row.at, now)} ${clock(row.at)}` } : undefined
  }
  return {
    count: burst.reduce((n, r) => n + r.count, 0),
    addresses: [...new Set(burst.map((r) => r.address ?? '').filter(Boolean))],
    span: spanWords(burst[0]!.minute, burst[burst.length - 1]!.at, now),
  }
}

/** The next sign-in's banner: "5 failed sign-ins to your account while you were away, from an address new to you." */
export function signInBanner(row: Notification): { lead: string; rest: string } {
  const count = /^(\d+) failed/.exec(row.text)?.[1]
  const many = /from addresses/.test(row.text)
  return {
    lead: count ? `${count} failed sign-ins to your account` : 'Failed sign-ins to your account',
    rest: ` while you were away, from ${many ? 'addresses' : 'an address'} new to you.`,
  }
}
