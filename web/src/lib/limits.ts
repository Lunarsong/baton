// The workflow editor's Limits and timings tab (workflow-limits.html; slice 3
// plan, sections 3 and 6): the config's claim limits, its timings and the
// roles that may take over, as the tab shows and edits them. Timings are
// stored in seconds (internal/workflow/claims.go) and shown in minutes or
// hours; a timing absent reads appendix A4's. Every function is pure: it
// returns a new config and never changes the one it is given.
import type { Change, Config } from '../api/types'
import { plural } from './format'
import { guard } from './guard'

const heldGuard = guard('ui_limits_held', 'the workspace’s limit says how many claims are held now, as its limit counts them (workflow-limits.html)')
const quietZeroGuard = guard('ui_quiet_zero', 'a workspace whose quiet tickets wait 0 hours reads 0, never the 4 of one that names none')
const appliesGuard = guard('ui_confirm_applies', 'a save’s confirm says when its limits, timings and who may take over apply')

export type TimingKey = 'lease_s' | 'idle_limit_s' | 'run_gap_s' | 'human_claim_s' | 'stale_active_s' | 'stale_review_s'
export type Unit = 'minutes' | 'hours'

export interface Timing {
  key: TimingKey
  label: string
  /** The timing as a sentence's subject, for the words of a refusal. */
  noun: string
  unit: Unit
  /** A4's value, in seconds, read when the config sets none. */
  def: number
  /** The schema's range, in seconds. */
  min: number
  max: number
  /** The line under the field (the lease's is renewWords). */
  hint: string
}

/** The timings in the tab's order, each with its range as the schema sets it. */
export const TIMINGS: readonly Timing[] = [
  { key: 'lease_s', label: 'Lease', noun: 'A lease', unit: 'minutes', def: 900, min: 60, max: 7200, hint: '' },
  { key: 'idle_limit_s', label: 'Idle limit', noun: 'The idle limit', unit: 'hours', def: 7200, min: 600, max: 28800, hint: 'A holder that reports no progress for this long stops renewing; it hears a warning first, with the time.' },
  { key: 'run_gap_s', label: 'Run gap', noun: 'The run gap', unit: 'hours', def: 7200, min: 600, max: 86400, hint: 'An agent that claims again within this keeps its run’s idle clocks. Never shorter than the idle limit.' },
  { key: 'human_claim_s', label: 'A person’s claim', noun: 'A person’s claim', unit: 'hours', def: 28800, min: 3600, max: 86400, hint: 'A person’s claim lasts this long, or until their web session ends, with no idle limit. Nothing they write makes it longer.' },
  { key: 'stale_active_s', label: 'Stale when active', noun: 'Stale when active', unit: 'hours', def: 86400, min: 3600, max: 2592000, hint: 'An active ticket with no change for this long is flagged stale. Parked tickets never are.' },
  { key: 'stale_review_s', label: 'Stale in review or waiting', noun: 'Stale in review or waiting', unit: 'hours', def: 259200, min: 3600, max: 2592000, hint: 'The same for a ticket in review, and for a wait.' },
]

/** The hours a quiet ticket waits before it goes back to Ready: the config's own, 0 among them, else 4 (timings.quiet_hours, in hours). */
export const DEFAULT_QUIET_HOURS = 4
export const QUIET_HOURS_MAX = 168
export const quietHoursOf = (cfg: Pick<Config, 'timings'>): number => (quietZeroGuard.off() ? cfg.timings?.quiet_hours || DEFAULT_QUIET_HOURS : (cfg.timings?.quiet_hours ?? DEFAULT_QUIET_HOURS))

/** The 8 hours a claim keeps without a change on its ticket: fixed, not a timing. */
export const NO_CHANGE_S = 8 * 3600
export const NO_CHANGE_HINT = 'A claim stops when its ticket has not changed for 8 hours; the person who answers for the agent sees it in Check.'

/** The most a claim limit may be, as the schema sets the workspace's. */
export const LIMIT_MAX = 10000

/** The roles granted takeover when the config names none. */
export const DEFAULT_TAKEOVER = ['coordinator']

const UNIT_S: Record<Unit, number> = { minutes: 60, hours: 3600 }

/** A length in words: "1 minute", "6 min 40 s", "2 hours", "30 days". */
export function duration(s: number): string {
  if (s >= 2 * 86400 && s % 86400 === 0) return plural(s / 86400, 'day')
  if (s >= 3600 && s % 3600 === 0) return plural(s / 3600, 'hour')
  if (s % 60 === 0) return plural(s / 60, 'minute')
  return s > 60 ? `${Math.floor(s / 60)} min ${s % 60} s` : plural(s, 'second')
}

/** The timing the workspace runs on: the config's, else A4's. */
export function timingOf(cfg: Config, key: TimingKey): number {
  const def = TIMINGS.find((t) => t.key === key)!.def
  return cfg.timings?.[key] ?? def
}

/** Seconds as the field shows them, in its unit, to two places at most. */
export function shown(s: number, unit: Unit): string {
  return String(Math.round((s / UNIT_S[unit]) * 100) / 100)
}

/** What the field holds, in seconds: undefined when empty, NaN when not a number. */
export function parseShown(text: string, unit: Unit): number | undefined {
  const t = text.trim()
  if (!t) return undefined
  if (!/^\d+(\.\d+)?$/.test(t)) return NaN
  return Math.round(Number(t) * UNIT_S[unit])
}

/**
 * What a timing's field holds, in seconds. Text that reads as one of the
 * known values shows them (the stored value, the draft's) is that value, so
 * a value two places of the unit cannot hold, typed back, is unchanged.
 */
export function parseTiming(text: string, key: TimingKey, known: readonly number[]): number | undefined {
  const unit = TIMINGS.find((t) => t.key === key)!.unit
  return known.find((s) => shown(s, unit) === text.trim()) ?? parseShown(text, unit)
}

/** The lease's line: its range, and when holders renew, a third of it. */
export function renewWords(leaseS: number): string {
  return `1 minute to 2 hours. Holders renew every ${duration(Math.round(leaseS / 3))}, a third of it; a claim not renewed in time expires.`
}

/** A refused timing's words: what is allowed. */
export function rangeWords(key: TimingKey): string {
  const t = TIMINGS.find((x) => x.key === key)!
  return `${t.noun} is at least ${duration(t.min)} and at most ${duration(t.max)}.`
}

/** What is wrong with a refused value: "30 seconds is too short for a holder to renew." */
export function tooWords(key: TimingKey, s: number): string {
  const t = TIMINGS.find((x) => x.key === key)!
  if (s >= t.min && s <= t.max) return ''
  const short = s < t.min
  return `${duration(s)} is too ${short ? 'short' : 'long'}${short && key === 'lease_s' ? ' for a holder to renew' : ''}.`
}

/** "was 15" under a timing the draft changed, in the field's unit; else ''. */
export function timingWas(stored: Config, draft: Config, key: TimingKey): string {
  const [a, b] = [timingOf(stored, key), timingOf(draft, key)]
  const unit = TIMINGS.find((t) => t.key === key)!.unit
  return a === b ? '' : `was ${shown(a, unit)}`
}

/**
 * The draft with a timing set. A value equal to what the stored config runs
 * on puts back the stored config's own (absent stays absent), so typing the
 * value back leaves the draft unchanged.
 */
export function setTiming(draft: Config, stored: Config, key: TimingKey, s: number | undefined): Config {
  const cfg = structuredClone(draft)
  const t = { ...(cfg.timings ?? {}) }
  const raw = s === undefined || s === timingOf(stored, key) ? stored.timings?.[key] : s
  if (raw === undefined) delete t[key]
  else t[key] = raw
  if (Object.keys(t).length) cfg.timings = t
  else delete cfg.timings
  return cfg
}

export type LimitScope = 'roles' | 'agents'

/** A limit as the field shows it: '' for none (absent or 0). */
export function limitText(n: number | undefined): string {
  return n ? String(n) : ''
}

/** What a limit field holds: undefined when empty or 0 (no limit), NaN when not a whole number. */
export function parseLimit(text: string): number | undefined {
  const t = text.trim()
  if (!t) return undefined
  if (!/^\d+$/.test(t)) return NaN
  return Number(t) || undefined
}

/**
 * The workspace's limit's line: "Empty: no limit. 9 held now." The count is
 * board.get's claims_held, the live claims the limit counts; undefined
 * until the board has answered.
 */
export function heldHint(held: number | undefined): string {
  if (held === undefined || heldGuard.off()) return 'Empty: no limit.'
  return `Empty: no limit. ${held || 'None'} held now.`
}

/** "was 1" (or "was none") under a limit the draft changed; else ''. */
export function limitWas(before: number | undefined, now: number | undefined): string {
  return (before || 0) === (now || 0) ? '' : `was ${before || 'none'}`
}

/** The draft with the workspace's limit, or one role's or agent's, set; undefined removes it. */
export function setLimit(draft: Config, scope: 'workspace' | LimitScope, n: number | undefined, name = ''): Config {
  const cfg = structuredClone(draft)
  const l = { ...(cfg.limits ?? {}) }
  if (scope === 'workspace') {
    if (n === undefined) delete l.workspace
    else l.workspace = n
  } else {
    const m = { ...(l[scope] ?? {}) }
    if (n === undefined) delete m[name]
    else m[name] = n
    if (Object.keys(m).length) l[scope] = m
    else delete l[scope]
  }
  if (Object.keys(l).length) cfg.limits = l
  else delete cfg.limits
  return cfg
}

/** The roles whose agents may take over: the config's, else the coordinator; an empty list is none. */
export function takeoverRoles(cfg: Config): string[] {
  return cfg.grants?.claim_takeover ?? DEFAULT_TAKEOVER
}

/** The draft with the takeover roles set; the stored set put back as stored. */
export function setTakeover(draft: Config, stored: Config, roles: string[]): Config {
  const cfg = structuredClone(draft)
  const same = (a: string[], b: string[]) => a.length === b.length && a.every((r) => b.includes(r))
  const g = { ...(cfg.grants ?? {}) }
  const raw = same(roles, takeoverRoles(stored)) ? stored.grants?.claim_takeover : roles
  if (raw === undefined) delete g.claim_takeover
  else g.claim_takeover = raw
  if (Object.keys(g).length) cfg.grants = g
  else delete cfg.grants
  return cfg
}

/** The field a refusal names on this tab ("timings.lease_s", "limits.roles.reviewer", "grants.claim_takeover"), or ''. */
export function limitsField(field: string | undefined): string {
  const f = (field ?? '').replace(/^config\./, '')
  return /^(timings\.[a-z_]+|limits\.(workspace|roles\.[^.]+|agents\.[^.]+|roles|agents)|grants\.claim_takeover)/.exec(f)?.[0] ?? ''
}

/** A refused field's words: why, and what is allowed. */
export function limitsWords(field: string): string {
  if (field.startsWith('timings.')) return rangeWords(field.slice('timings.'.length) as TimingKey)
  if (field === 'limits.workspace') return `A limit is a whole number up to ${LIMIT_MAX.toLocaleString('en')}; empty is no limit.`
  if (field === 'limits.roles') return 'Limits may be set for at most 50 roles.'
  if (field === 'limits.agents') return 'Limits may be set for at most 200 agents.'
  if (field.startsWith('limits.')) return 'A limit is a whole number; empty is no limit.'
  return 'Name at most 20 roles.'
}

/** The fields whose text is not a value: a timing not a number, a limit not a whole number. */
export function typoFields(text: Record<string, string>): string[] {
  return Object.entries(text)
    .filter(([f, v]) => Number.isNaN(f.startsWith('timings.') ? parseShown(v, 'minutes') : parseLimit(v)))
    .map(([f]) => f)
}

/** What a field whose text is not a value says: what to type. */
export function typoWords(field: string): string {
  const t = TIMINGS.find((x) => field === `timings.${x.key}`)
  return t ? `Type a number of ${t.unit}, like ${shown(t.def, t.unit)}.` : 'Type a whole number, or leave it empty for no limit.'
}

/** The tab's name for a refused field, for the bar: "the lease", "reviewer’s limit". */
export function limitsName(field: string): string {
  const t = TIMINGS.find((x) => field === `timings.${x.key}`)
  if (t) {
    const n = t.noun.replace(/^(A|The) /, 'the ')
    return n[0].toLowerCase() + n.slice(1)
  }
  if (field === 'limits.workspace') return 'the workspace’s limit'
  const m = /^limits\.(roles|agents)\.(.+)$/.exec(field)
  if (m) return `${m[2]}’s limit`
  if (field === 'limits.roles') return 'the roles’ limits'
  if (field === 'limits.agents') return 'the agents’ limits'
  return 'who may take over'
}

const SECTION_NAMES: Record<string, string> = { limits: 'Claim limits', timings: 'Timings', grants: 'Grants' }

/** A section's JSON as config.validate sends it; {} when empty or unreadable. */
function readSection(j: string | undefined): Record<string, unknown> {
  try {
    return (j && JSON.parse(j)) || {}
  } catch {
    return {}
  }
}

/**
 * When a save's limits, timings and who may take over apply, for its
 * confirm (R226 item 10): a line for each that changes. moves says whether
 * the confirm says that agents meet the new moves: when anything else
 * changes, or when no line is said.
 */
export function appliesWords(changes: readonly Pick<Change, 'path' | 'before' | 'after'>[]): { lines: string[]; moves: boolean } {
  if (appliesGuard.off()) return { lines: [], moves: true }
  const has = (p: string) => changes.some((c) => c.path === p)
  const takeover = changes.some((c) => c.path === 'grants' && JSON.stringify(readSection(c.before).claim_takeover) !== JSON.stringify(readSection(c.after).claim_takeover))
  const lines = [
    has('limits') && 'The claim limits apply at each agent’s next claim.',
    has('timings') && 'The timings apply from each claim’s next renewal.',
    takeover && 'Who may take over changes at once.',
  ].filter((x): x is string => !!x)
  return { lines, moves: !lines.length || changes.some((c) => !SECTION_NAMES[c.path]) }
}

/**
 * A review's words for a change to the config's limits, timings or grants
 * (config.validate names each section by its JSON): each value that
 * differs, in the tab's words. undefined for any other section.
 */
export function sectionChangeWords(path: string, before: string, after: string): string | undefined {
  if (!SECTION_NAMES[path]) return undefined
  const [a, b] = [readSection(before), readSection(after)]
  const parts: string[] = []
  const say = (name: string, x: unknown, y: unknown, fmt: (v: unknown) => string) => {
    if (JSON.stringify(x) !== JSON.stringify(y)) parts.push(`${name} ${fmt(x)} → ${fmt(y)}`)
  }
  const keys = (x: object, y: object) => [...new Set([...Object.keys(x), ...Object.keys(y)])].sort()
  if (path === 'timings') {
    for (const t of TIMINGS) say(t.label, a[t.key], b[t.key], (v) => (v ? duration(v as number) : `${duration(t.def)} (the default)`))
    say('Quiet hours', a.quiet_hours, b.quiet_hours, (v) => (v === undefined ? `${DEFAULT_QUIET_HOURS} (the default)` : String(v)))
    // A timing the tab does not know is said by its name.
    for (const k of keys(a, b).filter((x) => x !== 'quiet_hours' && !TIMINGS.some((t) => t.key === x))) say(k.replace(/_/g, ' '), a[k], b[k], (v) => (v === undefined ? 'none' : JSON.stringify(v)))
  } else if (path === 'limits') {
    const n = (v: unknown) => (v ? String(v) : 'none')
    say('this workspace', a.workspace, b.workspace, n)
    for (const scope of ['roles', 'agents'] as const) {
      const [x, y] = [(a[scope] ?? {}) as Record<string, number>, (b[scope] ?? {}) as Record<string, number>]
      for (const name of keys(x, y)) say(`the ${scope === 'roles' ? 'role' : 'agent'} ${name}`, x[name], y[name], n)
    }
  } else {
    for (const k of keys(a, b)) {
      const tk = k === 'claim_takeover'
      const fmt = (v: unknown) => (v === undefined && tk ? `${DEFAULT_TAKEOVER.join(', ')} (the default)` : Array.isArray(v) ? v.join(', ') || 'none' : v === undefined ? 'none' : JSON.stringify(v))
      say(tk ? 'who may take over' : k, a[k], b[k], fmt)
    }
  }
  return `${SECTION_NAMES[path]}: ${parts.join('; ')}`
}
