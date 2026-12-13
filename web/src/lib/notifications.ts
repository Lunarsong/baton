// The bell's list (R194; bell-3.html views 5 to 7): the person's own
// notifications, read with notification.list, with how many are new. The
// bell carries a dot in the accent's tone while any row is new and never a
// number: the app bar's one count stays the Dashboard's (BAT-D45, BAT-D46).
//
// A row is new past the person's notify marker (internal/needs/notify.go):
// a workspace's by sequence number, at most its head, and the sign-in
// rows' with no workspace, by time and id. A marker never moves back, so
// reading one row of a workspace reads its older rows there too.
import type { components } from '../api/schema'
import { guard } from './guard'

export type Notification = components['schemas']['Notification']
type MarkerBody = components['schemas']['ReadMarkerSetBody']

/** The events whose rows the bell lists, so a page's feed reads it again at once. */
export const NOTIFY_EVENTS: readonly string[] = ['claim.taken_over', 'claim.broken', 'decision.overridden', 'decision.escalated']

const bellDotGuard = guard('ui_bell_dot', 'the bell carries a dot while any notification is new, and none once all are read')

/** The bell's label and tooltip, and the list's heading: "Notifications, 3 new", or "Notifications". */
export function bellLabel(fresh: number | undefined): string {
  return fresh ? `Notifications, ${fresh} new` : 'Notifications'
}

/** Whether the bell shows its dot: while anything is new. It never shows a number. */
export function bellDot(fresh: number | undefined): boolean {
  if (bellDotGuard.off()) return false
  return (fresh ?? 0) > 0
}

export type BellTone = 'danger' | 'warn' | ''

export interface BellRow {
  id: string
  kind: Notification['kind']
  /** Where the person acts: the ticket, the decision or the sign-in activity. A row never acts in place (R92). */
  href: string
  tone: BellTone
  /** What happened and on what: the row's text up to its first ": ". */
  title: string
  /** The rest: the reason given, or the request's question. */
  quote: string
  /** A coordinator's act (BAT-D55 A): the agent's name the title starts with, which the coordinator chip follows. */
  chip?: string
  /** The workspace's key, none for sign-ins. */
  ws: string
  at: number
  fresh: boolean
}

const DECISION_KEY = /\b[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]*\b/

/**
 * A row of no workspace: failed sign-ins and an agent that stopped
 * listening, marked read by time and id under the notify marker with no
 * workspace.
 */
export function spaceless(n: Pick<Notification, 'kind'>): boolean {
  return n.kind === 'sign_in_failed' || n.kind === 'agent_not_listening'
}

/** The workspace a row belongs to: an event row's id is WS:seq, a request's its decision key. */
export function rowSpace(n: Pick<Notification, 'id' | 'kind'>): string {
  if (spaceless(n)) return ''
  if (n.kind === 'item_due') return n.id.split('-')[0] ?? ''
  return n.id.split(':')[0] ?? ''
}

const bellActorGuard = guard('ui_bell_actor', "a row with an actor is worded as bell-3.html words it: who did it, then what, on what")
const bellForcedGuard = guard('ui_bell_forced', "a takeover is forced, in its words and the danger's tone, by the row's forced field, never by the server's text")
const bellAsOfGuard = guard('ui_bell_as_of', "Mark all read marks each workspace with a new row shown to the list's as_of, a due request's too")

/**
 * What happened and on what, as bell-3.html words it, when the row names
 * who did it: "ops took over PA-16 from you, forced", "ops broke your claim
 * on PA-26", "design overrode your answer on PA-D9". A takeover is forced
 * when the row's forced field says so (R233). Else the server's text up to
 * its first ": ".
 */
function bellTitle(n: Notification, head: string, forced: boolean): string {
  const who = n.actor
  if (!who || bellActorGuard.off()) return head
  switch (n.kind) {
    case 'claim_taken_over':
      return n.ticket ? `${who} took over ${n.ticket} from you${forced ? ', forced' : ''}` : head
    case 'claim_broken':
      return n.ticket ? `${who} broke your claim on ${n.ticket}` : head
    case 'answer_overridden': {
      const key = DECISION_KEY.exec(n.text)?.[0]
      return key ? `${who} overrode your answer on ${key}` : head
    }
    default:
      return head
  }
}

/** A row in the bell-3.html frame's words and tones: a claim ended by force in the danger's tone, failed sign-ins in the warning's. */
export function bellRow(n: Notification): BellRow {
  // A coordinator's act names its agent "lead-coord (coordinator)": the
  // chip stands for the words (BAT-D55 A).
  const chip = n.coordinator && n.actor ? n.actor : undefined
  if (chip) n = { ...n, text: n.text.replace(`${chip} (coordinator)`, chip) }
  const cut = n.text.indexOf(': ')
  const head = cut > 0 ? n.text.slice(0, cut) : n.text
  const rest = cut > 0 ? n.text.slice(cut + 2) : ''
  const quoted = n.kind === 'claim_taken_over' || n.kind === 'claim_broken' || n.kind === 'item_due'
  const forced = n.kind === 'claim_taken_over' && (bellForcedGuard.off() ? head.includes('by force') : !!n.forced)
  const ticket = n.ticket ? `/t/${encodeURIComponent(n.ticket)}` : '/'
  let href = ticket
  if (n.kind === 'sign_in_failed') href = '/me#signins'
  else if (n.kind === 'agent_not_listening') href = '/team'
  else if (n.kind === 'item_due') href = `/d/${encodeURIComponent(n.id)}`
  else if (n.kind === 'answer_overridden' || n.kind === 'escalated') {
    const key = DECISION_KEY.exec(n.text)?.[0]
    if (key) href = `/d/${key}`
  }
  const tone: BellTone = n.kind === 'claim_broken' || forced ? 'danger' : spaceless(n) ? 'warn' : ''
  // Failed sign-ins (bell-3.html): the title says what happened, "5 failed
  // sign-ins to your account", and the line under it from where and when,
  // "From an address new to you · 09:12 to 09:40".
  const signin = n.kind === 'sign_in_failed' ? /^(.+?), from (.+? new to you), (.+)$/.exec(n.text) : null
  if (signin) return { id: n.id, kind: n.kind, href, tone, title: signin[1]!, quote: `From ${signin[2]} · ${signin[3]}`, ws: rowSpace(n), at: n.at, fresh: !!n.new }
  const title = bellTitle(n, head, forced)
  return { id: n.id, kind: n.kind, href, tone, title, quote: rest && quoted ? `“${rest}”` : rest, ws: rowSpace(n), at: n.at, fresh: !!n.new, ...(chip && title.startsWith(chip) ? { chip } : {}) }
}

/**
 * The marker that reads one opened row: its workspace's, at its event's
 * sequence number, or the sign-in rows' at its time and id. A request due
 * carries no sequence number, so opening it reads nothing; Mark all read
 * reads it.
 */
export function readOne(n: Notification): MarkerBody | undefined {
  if (!n.new) return undefined
  if (spaceless(n)) return { scope: 'notify', at: n.at, id: n.id }
  if (!n.seq) return undefined
  return { scope: 'notify', workspace: rowSpace(n), seq: n.seq }
}

/**
 * The markers Mark all read sets: each workspace with a new row shown, to
 * the newest sequence number the list showed there (its as_of, a due
 * request's included), never to the workspace's head; and the sign-in
 * rows' to the newest new one. asOf is the list's as the rows shown were
 * read, so a row held behind the pill is not read with them.
 */
export function readAll(rows: readonly Notification[], asOf: Readonly<Record<string, number>> | undefined): MarkerBody[] {
  const seqs = new Map<string, number>()
  let signin: Notification | undefined
  for (const n of rows) {
    if (!n.new) continue
    if (spaceless(n)) {
      if (!signin || n.at > signin.at || (n.at === signin.at && n.id > signin.id)) signin = n
      continue
    }
    const ws = rowSpace(n)
    const seq = bellAsOfGuard.off() ? (n.seq ?? 0) : Math.max(asOf?.[ws] ?? 0, n.seq ?? 0)
    seqs.set(ws, Math.max(seqs.get(ws) ?? 0, seq))
  }
  const out: MarkerBody[] = [...seqs].filter(([, seq]) => seq > 0).map(([workspace, seq]) => ({ scope: 'notify', workspace, seq }))
  if (signin) out.push({ scope: 'notify', at: signin.at, id: signin.id })
  return out
}
