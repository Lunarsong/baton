// Formatting shared by every page: relative times, clock times, short ids
// and the identity lines that attribute each change (design 3, I4; plan
// section 6).
import type { Actor } from '../api/types'

const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

/** "just now", "4 min ago", "3 h ago", "2 d ago", then a date. */
export function ago(at: number, now: number): string {
  const d = Math.max(0, now - at)
  if (d < MIN) return 'just now'
  if (d < HOUR) return `${Math.floor(d / MIN)} min ago`
  if (d < DAY) return `${Math.floor(d / HOUR)} h ago`
  if (d < 30 * DAY) return `${Math.floor(d / DAY)} d ago`
  return new Date(at).toISOString().slice(0, 10)
}

/** A card's age, as board.html writes it: "now", "4m", "2h", "3d", else the date (round 1, R1-22). */
export function agoShort(at: number, now: number): string {
  const d = Math.max(0, now - at)
  if (d < MIN) return 'now'
  if (d < HOUR) return `${Math.floor(d / MIN)}m`
  if (d < DAY) return `${Math.floor(d / HOUR)}h`
  if (d < 30 * DAY) return `${Math.floor(d / DAY)}d`
  return new Date(at).toISOString().slice(0, 10)
}

/** agoShort where a line has room for three letters and no date: past 30 days "5w", past a year "1y". */
export function agoTight(at: number, now: number): string {
  const d = now - at
  if (d < 30 * DAY) return agoShort(at, now)
  return d < 365 * DAY ? `${Math.floor(d / DAY / 7)}w` : `${Math.floor(d / DAY / 365)}y`
}

/** "in 12 min", "in 40 s", or "expired". */
export function until(at: number, now: number): string {
  const d = at - now
  if (d <= 0) return 'expired'
  if (d < MIN) return `in ${Math.ceil(d / 1000)} s`
  if (d < HOUR) return `in ${Math.ceil(d / MIN)} min`
  // Hours that round to 24 are a day, so a 1-day expiry reads the same just
  // before and just after its 24th hour (the follow-up's "1 d" and "24 h").
  if (Math.round(d / HOUR) < 24) return `in ${Math.round(d / HOUR)} h`
  return `in ${Math.max(1, Math.round(d / DAY))} d`
}

/**
 * A countdown such as "14:05" (minutes and seconds); "0:00" once past. It
 * rounds down, so a 15-minute code never shows 15:01 when the browser's
 * clock is a little behind the server's.
 */
export function countdown(at: number, now: number): string {
  const s = Math.max(0, Math.floor((at - now) / 1000))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

/** The local clock time, "10:42". */
export function clock(at: number): string {
  const d = new Date(at)
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

/** The local clock time with seconds, "10:41:07". */
export function clockSeconds(at: number): string {
  const d = new Date(at)
  return `${clock(at)}:${String(d.getSeconds()).padStart(2, '0')}`
}

/** A date and time, "2026-10-10 10:42". */
export function dateTime(at: number): string {
  const d = new Date(at)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${clock(at)}`
}

/** A prefixed id as the UI shows it: the prefix and the last four, "s_…7K2F". */
/** A day as ticket.html's Details say it: "6 Oct", with the year when it is not this one ("6 Oct 2025"). */
export function shortDate(at: number, now = Date.now()): string {
  const d = new Date(at)
  const month = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getMonth()]
  return d.getFullYear() === new Date(now).getFullYear() ? `${d.getDate()} ${month}` : `${d.getDate()} ${month} ${d.getFullYear()}`
}

/**
 * A time as its day says it: "13:24" today, "Tue 14:24" within the week,
 * else the day, "22 Oct" (shortDate). Its words join with no-break spaces,
 * so a line never breaks inside it.
 */
export function dayClock(at: number, now: number): string {
  const d = new Date(at)
  if (d.toDateString() === new Date(now).toDateString()) return clock(at)
  if (Math.abs(now - at) < 6 * 86_400_000) return `${['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][d.getDay()]}\u00a0${clock(at)}`
  return shortDate(at, now).replaceAll(' ', '\u00a0')
}

/** dayClock after a verb: "at 13:24" today, else "on Tue 14:24", "on 22 Oct". */
export function atDayClock(at: number, now: number): string {
  return `${new Date(at).toDateString() === new Date(now).toDateString() ? 'at' : 'on'} ${dayClock(at, now)}`
}

export function shortId(id: string | undefined): string {
  if (!id) return ''
  const i = id.indexOf('_')
  if (i < 0 || id.length - i - 1 <= 4) return id
  return `${id.slice(0, i + 1)}…${id.slice(-4)}`
}

/** Who, briefly, as a card says it: "impl-1 on box-b", "lead". */
export function actorShort(a: Actor | undefined): string {
  if (!a || !a.handle) return a?.kind === 'system' ? 'system' : 'someone'
  if (a.host_label) return `${a.handle} on ${a.host_label}`
  return a.handle
}

/**
 * The full identity line for an attributed change:
 *   "impl-1 (implementer) on box-b · session s_…7K2F"
 *   "lead (human, web)"
 *   "lead via token on box-d (reported) · session s_…9Q1A"
 *   "system (seed)"
 * With withSession false, the line leaves the session id out, for facts a
 * person reads, with the whole line kept in a title (audit F23).
 */
export function actorLine(a: Actor | undefined, withSession = true): string {
  if (!a) return 'unknown'
  const who = a.handle || a.kind || 'unknown'
  if (a.kind === 'system') return `${who === 'system' ? 'system' : who} (${a.credential || 'system'})`
  if (a.kind === 'human' && a.credential === 'web_session') return `${who} (human, web)`
  const session = a.session && withSession ? ` · session ${shortId(a.session)}` : ''
  if (a.kind === 'human') {
    if (a.credential === 'personal_token' || a.credential === 'session_token' || a.host_label_reported) {
      const host = a.host_label ? ` on ${a.host_label}${a.host_label_reported ? ' (reported)' : ''}` : ''
      return `${who} via token${host}${session}`
    }
    return `${who} (human${a.credential ? `, ${credentialName(a.credential)}` : ''})${session}`
  }
  const role = a.role ? ` (${a.role})` : ''
  const host = a.host_label ? ` on ${a.host_label}${a.host_label_reported ? ' (reported)' : ''}` : ''
  return `${who}${role}${host}${session}`
}

/** What reported the change, beyond the identity: client, model, harness. */
export function actorDetail(a: Actor | undefined): string {
  if (!a) return ''
  const parts: string[] = []
  if (a.responsible) parts.push(`responsible: ${a.responsible}`)
  if (a.client) parts.push(`client ${a.client}`)
  if (a.model) parts.push(`model ${a.model}`)
  if (a.harness) parts.push(`harness ${a.harness}${a.harness_version ? ` ${a.harness_version}` : ''}`)
  return parts.join(' · ')
}

const credentialNames: Record<string, string> = {
  web_session: 'web',
  session_token: 'session token',
  connection_token: 'connection token',
  personal_token: 'personal token',
  setup_link: 'setup link',
  invitation: 'invitation',
  password_reset: 'reset link',
  enrolment_code: 'enrolment code',
}

export function credentialName(c: string): string {
  return credentialNames[c] ?? c.replace(/_/g, ' ')
}

/** A field or state name for people: "head_revision" stays as it is, but labelled. */
export function fieldLabel(name: string): string {
  // The summary's notes are its Description everywhere (round 1, R1-33).
  if (name === 'summary.notes') return 'Summary description'
  const n = name
    .replace(/^fields\./, '')
    .replace(/_/g, ' ')
    .replace(/\b(wont|dont|cant|isnt|doesnt)\b/g, (w) => contractions[w] ?? w)
  return n.charAt(0).toUpperCase() + n.slice(1)
}

/** Words a field name spells without its apostrophe. */
const contractions: Record<string, string> = { wont: 'won’t', dont: 'don’t', cant: 'can’t', isnt: 'isn’t', doesnt: 'doesn’t' }

/** "1 update", "3 updates". */
export function plural(n: number, one: string, many = one + 's'): string {
  return `${n} ${n === 1 ? one : many}`
}

/**
 * Every limit counter in one sentence (round 1, R1-53): "1,128 of 2,000
 * characters left." or "12 characters over the limit of 300.". A limit the
 * API counts in bytes says bytes, never converted to characters.
 */
export function limitText(left: number, limit: number, unit: 'characters' | 'bytes' = 'characters'): string {
  const n = (x: number) => x.toLocaleString('en')
  return left >= 0 ? `${n(left)} of ${n(limit)} ${unit} left.` : `${n(-left)} ${unit} over the limit of ${n(limit)}.`
}
