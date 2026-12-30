// Refusals as people read them: who can, which moves are allowed, who
// changed an object since it was read.
import { ApiError, type ProblemDoc } from '../api/client'
import type { Actor, Target, Violation, WhoCan } from '../api/types'
import { actorShort, credentialName, fieldLabel } from './format'
import { guard } from './guard'
import { oneOfWords } from './workflow'

const conflictNamesActor = guard('ui_conflict_names_actor', 'a version conflict says only that the object changed, not who changed it')
const plainWords = guard('ui_plain_words', 'messages show raw event types, guard ids and operation names instead of words')
const trueCount = guard('ui_true_count', 'a refusal cut to its 1.5 KB envelope is counted by the violations it lists, not every one it counts under omitted')

/** What an event did, as people say it: "moved it", "changed the config". */
const eventVerbs: Record<string, string> = {
  'ticket.created': 'created it',
  'ticket.updated': 'edited it',
  'ticket.transitioned': 'moved it',
  'summary.updated': 'edited the summary',
  'entry.appended': 'added an entry',
  'entry.state_set': 'moved the entry',
  'config.changed': 'changed the config',
  'member.added': 'added the member',
  'member.updated': 'changed the membership',
  'member.removed': 'removed the member',
  'person.created': 'created the account',
  'person.updated': 'changed the account',
  'person.password_changed': 'changed the password',
  'agent.created': 'created the agent',
  'agent.updated': 'changed the agent',
  'connection.added': 'added the connection',
  'connection.updated': "changed the connection's permissions",
  'connection.enrolled': 'enrolled the connection',
  'connection.confirmed': 'confirmed the connection',
  'connection.revoked': 'revoked the connection',
}

export function eventVerb(type: string | undefined): string {
  if (!type) return 'changed it'
  if (plainWords.off()) return type
  return eventVerbs[type] ?? `changed it (${type.replace(/[._]/g, ' ')})`
}

/** A guard the server passed as pending, as people say it. */
const pendingWords: Record<string, string> = {
  requires_summary_edit: 'a summary edit',
  requires_handoff: 'a hand-off',
  review_by_other: 'a review by someone else',
  awaits_human: 'a human approval',
  requires_claim: 'a claim',
  // The ledger's "wip" is the per-person limits slice 3 adds, which count
  // claims; a column's own limit is checked on every move (round 3, R3-20).
  wip: 'per-person WIP limits (not enforced yet)',
  lease: 'the claim on a summary edit',
}

export function pendingText(ids: readonly string[]): string {
  if (plainWords.off()) return ids.join(', ')
  return ids
    .map((id) => (id.startsWith('summary.') ? `the ${id.slice('summary.'.length).replace(/_/g, ' ')} summary` : (pendingWords[id] ?? id.replace(/_/g, ' '))))
    .join(', ')
}

/** Where people do what an API operation names, in the web UI. */
const operationWords: [RegExp, string][] = [
  [/\bperson\.create\b/g, 'Server admin'],
  [/\bperson\.update\b/g, 'Server admin'],
  [/\bperson\.reset_link\b/g, 'a reset link from Server admin'],
  [/\bagent\.create\b/g, 'Server admin'],
  [/\bagent\.update\b/g, 'Server admin'],
  [/\bmember\.remove\b/g, 'removing the member'],
  [/\bmember\.add\b/g, 'adding the member'],
  [/\bmember\.update\b/g, 'editing the member'],
  [/\bconnection\.revoke\b/g, 'revoking the connection'],
  [/\bconnection\.reissue_code\b/g, 'Reissue code'],
  [/\bconnection\.add\b/g, 'adding a connection'],
  [/\bconnection\.update\b/g, "editing the connection's permissions"],
  [/\bconnection\.confirm\b/g, 'confirming the connection on your account page'],
  [/\bconnection\.enroll\b/g, 'baton enroll'],
  [/\b(?:connection|person|agent)\.(?:list|get)\b/g, 'Team'],
  [/\btoken\.revoke\b/g, 'revoking the token'],
  [/\btoken\.create\b/g, 'creating a token'],
  [/\bconfig\.validate\b/g, 'checking the config'],
  [/\bconfig\.get\b/g, 'the config page'],
  [/\bmember\.list\b/g, 'Team'],
  [/\bmember\.get\b/g, 'Team'],
  [/\bticket\.get\b/g, "the ticket's page"],
  // workspace_archived's fix names Server admin, then the call beside it.
  [/\s*\(workspace\.restore, POST \/v1\/[^)]*\)/g, ''],
  // What the API path beside an operation says is for API clients.
  [/\s*\((?:GET|POST|PUT|PATCH|DELETE) \/v1\/[^)]*\)/g, ''],
  [/\bviolations lists (\d+) of the (\d+)/g, '$1 of the $2 problems are listed'],
  [/\ballowed lists (\d+) of the (\d+)/g, '$1 of the $2 allowed moves are listed'],
  // A schema refusal of several fields lists them under its words (BAT-101).
  [/\b(?:listed )?in violations(?: and resend)?/g, 'listed here'],
  [/\s+in next_transitions\b/g, ''],
  [/;? ?ask someone named in who_can/gi, ''],
  // A move's recorded confirmation is the dialog's "Move anyway (recorded)".
  [/resend with "confirm_(?:open_waits|wip)": true, which is recorded/g, 'move it anyway, which is recorded'],
  [/\bwho_can\b/g, 'Who can'],
  // A place the focus refuses an arc (focus.PlaceArc): where it was to go, then its fix; TestApproveAndPlaceOneCommand holds both sentences.
  [/\bat now #(\d+)(?: \([^)]*\))? leaves\b/g, 'in Now, at place $1, leaves'],
  [/\bat next #(\d+) leaves\b/g, 'in Next, at place $1, leaves'],
  [/\bMake room with focus\.change, or send the move with another place\b/g, 'Make room in Change focus, or choose another place'],
  [/\bfocus\.change\b/g, 'Change focus'],
]

/** The API's arc as people say it (R457): a project, and a smaller arc an effort. Names such as arc_type, arcs_propose, arc.create and paths stay. */
const projectRules: [RegExp, string][] = [
  [/\bA smaller arc\b/g, 'An effort'],
  [/\ba smaller arc\b/g, 'an effort'],
  [/\bSmaller arc(s?)\b/g, 'Effort$1'],
  [/\bsmaller arc(s?)\b/g, 'effort$1'],
  [/\b([Aa])n arc(s?)\b(?![\w([”"-]|[.:]\w)/g, '$1 project$2'],
  [/(?<![.\w/!$“"-])Arc(s?)\b(?![\w([”"-]|[.:]\w)/g, 'Project$1'],
  [/(?<![.\w/!$“"-])arc(s?)\b(?![\w([”"-]|[.:]\w)/g, 'project$1'],
]

/** A server's text as people read it: an arc is a project, a smaller arc an effort (R457); agents keep the API's arc. */
export function projectWords(text: string | undefined): string {
  if (!text) return ''
  if (plainWords.off()) return text
  let out = text
  for (const [re, words] of projectRules) out = out.replace(re, words)
  return out
}

/**
 * A server's refusal text, written for API clients, as the web UI shows it:
 * operation names become the place in the UI that does them, and an arc a project.
 */
export function uiText(text: string | undefined): string {
  if (!text) return ''
  if (plainWords.off()) return text
  let out = text
  for (const [re, words] of operationWords) out = out.replace(re, words)
  out = projectWords(out)
  out = out.replace(/^[;,]\s*/, '').replace(/\s+([.;,])/g, '$1')
  return out.charAt(0).toUpperCase() + out.slice(1)
}

/** Violations whose detail names a field of the API's, by code, as the page that sets it says it: from their numbers, not from the detail; onIt where that page is the one shown. */
const violationWords: Record<string, (v: Said, onIt: boolean) => string> = {
  too_many_in_now: ({ count, limit }, onIt) => {
    const raise = `or raise “Projects in Now, at most”${onIt ? '' : ' in Change focus'}.`
    return count && limit ? `Now would hold ${count} projects; it takes at most ${limit}. Take ${count - limit} out of Now, ${raise}` : `Now is full. Take a project out of Now, ${raise}`
  },
}

type Said = Partial<Pick<Violation, 'code' | 'detail' | 'count' | 'limit'>>

/** A violation's own words in the web UI, whole with what to do; undefined where the server's do. */
export function ownWords(v: Said, onIt = false): string | undefined {
  return plainWords.off() ? undefined : violationWords[v.code ?? '']?.(v, onIt)
}

/** A violation as people read it: its own words, else the server's as uiText says them; onIt on the page that sets what it names. */
export function violationText(v: Said, onIt = false): string {
  return ownWords(v, onIt) ?? uiText(v.detail)
}

/** Why a session ended, as the sign-in page says it: session_ended's end_reason. */
const endReasons: Record<string, string> = {
  connection_revoked: 'its connection was revoked',
  token_revoked: 'its token was revoked',
  actor_disabled: 'your account was disabled',
  revoked: 'it was revoked',
  unseen: 'it was idle too long',
  expired: 'it reached its time limit',
  ended: 'it was signed out',
}

/** Why the last session ended, as the sign-in page says it. */
export function endedText(p: ProblemDoc | undefined): string {
  if (!p) return ''
  if (p.end_reason === 'someone_else') return 'You’re signed out here: someone else signed in on this browser. Nothing you did here since was sent.'
  const reason = typeof p.end_reason === 'string' ? endReasons[p.end_reason] : undefined
  if (p.code === 'session_ended') return `Your session ended${reason ? ` because ${reason}` : ''}. Sign in again.`
  return 'Sign in to continue.'
}

/**
 * What sign-out sent and heard no reply to, as the sign-in page says it: by
 * key alone, since whoever signs in next may read it.
 */
export function unconfirmedText(keys: readonly string[]): string {
  return keys.length === 0 ? '' : `Signed out. Baton didn’t confirm ${keys.join(', ')}; check ${keys.length > 1 ? 'them' : 'it'} when you sign in again.`
}

/** "A human in a web session with access admin or member: lead." */
export function whoCanText(w: WhoCan | undefined): string {
  if (!w) return ''
  const who = w.kind === 'human' ? 'A human' : w.kind === 'agent' ? 'An agent' : 'Someone'
  const parts = [who]
  if (w.credential) parts.push(`with a ${credentialName(w.credential)}${w.credential === 'web_session' ? ' session' : ''}`)
  if (w.access?.length) parts.push(`and access ${w.access.join(' or ')}`)
  if (w.roles?.length) parts.push(`holding role ${w.roles.join(' or ')}`)
  let s = parts.join(' ')
  if (w.actors?.length) s += `: ${w.actors.join(', ')}`
  return s + '.'
}

/** The allowed moves of a transition_not_allowed refusal. */
export function allowedOf(p: ProblemDoc): Target[] {
  const a = (p as Record<string, unknown>).allowed
  return Array.isArray(a) ? (a as Target[]) : []
}

/** "Ready; Won't fix (human-only; needs won’t fix reason)"; stateName names a state. */
export function allowedText(targets: Target[], stateName: (key: string) => string = (k) => k): string {
  if (targets.length === 0) return 'none'
  return targets
    .map((t) => {
      const notes: string[] = []
      if (t.human_only) notes.push('human-only')
      const needs = (t.needs ?? []).map((n) => (n === 'reason' ? 'a reason' : fieldLabel(n).toLowerCase()))
      if (needs.length) notes.push(`needs ${needs.join(', ')}`)
      const sets = (t.needs_one_of ?? []).filter((set): set is string[] => !!set?.length)
      if (sets.length) notes.push(`needs ${oneOfWords(sets, (p) => fieldLabel(p).toLowerCase())}`)
      if (t.roles?.length) notes.push(`role ${t.roles.join(' or ')}`)
      return notes.length ? `${stateName(t.to)} (${notes.join('; ')})` : stateName(t.to)
    })
    .join('; ')
}

/** Who changed an object since the version sent: the newest event's actor. */
export function conflictActor(p: ProblemDoc): Actor | undefined {
  const ev = p.events_since ?? []
  if (ev.length === 0) return undefined
  const newest = [...ev].sort((a, b) => b.seq - a.seq)[0]
  return newest.actor as Actor
}

/** "PA-7 changed since you loaded it: impl-1 on box-b moved it." */
export function conflictText(what: string, p: ProblemDoc): string {
  const a = conflictActor(p)
  if (!a || conflictNamesActor.off()) return `${what} changed since you loaded it.`
  const ev = [...(p.events_since ?? [])].sort((x, y) => y.seq - x.seq)[0]
  // yours: this very session, which a web session's other tabs share.
  const who = ev?.yours ? 'you, in another tab or an earlier request,' : actorShort(a)
  return `${what} changed since you loaded it: ${who} ${eventVerb(ev?.type)}.`
}

/** The refusal's detail, then its fix, in people's words. The focus's own detail only counts its problems, so they are said after it. */
export function problemText(p: ProblemDoc): string {
  const problems = p.code === 'focus_invalid' ? (p.violations ?? []).map((v) => violationText(v)) : []
  return [uiText(p.detail), ...problems, uiText(p.fix)].filter(Boolean).join(' ')
}

/**
 * Why a request failed, in people's words, for a toast or one line. A 401
 * is a session that is over, whatever the server calls it: what it says is
 * for an API client.
 */
export function failureText(e: unknown): string {
  if (!(e instanceof ApiError)) return e instanceof Error ? e.message : String(e)
  return e.status === 401 ? endedText({ ...e.problem, code: 'session_ended' }) : problemText(e.problem)
}

/** How many entries of a list (violations, allowed) a refusal cut to its envelope left out, counted under omitted. */
export function omittedOf(p: ProblemDoc | undefined, list = 'violations'): number {
  const o = (p as Record<string, unknown> | undefined)?.omitted
  const n = o && typeof o === 'object' ? (o as Record<string, unknown>)[list] : undefined
  return typeof n === 'number' && n > 0 ? n : 0
}

/**
 * How many problems a refusal reports: those it lists and those it left
 * out to fit its 1.5 KB envelope, counted under omitted (slice 1 ruling
 * R14; finding budgets-06).
 */
export function problemCount(p: ProblemDoc | undefined): number {
  const listed = (p?.violations ?? []).length
  return trueCount.off() ? listed : listed + omittedOf(p)
}
