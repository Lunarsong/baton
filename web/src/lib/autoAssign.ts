// Automatic assignment in the web (BAT-225): the board picks an assignee,
// or a question's addressee, from the agents who worked on similar
// tickets. New ticket's Assignees, the Ask dialog's To and the composer's
// Addressed to start at Automatic; the line under each says whom the board
// would pick and why, from assignee.suggest; the ticket says whom it
// picked, or why it picked nobody, from ticket.get's auto_assigned. Every
// line is worded from the server's reason, never guessed.
import { useEffect, useRef, useState } from 'react'
import { api, call } from '../api/client'
import type { components } from '../api/schema'
import type { Config, MemberView } from '../api/types'
import { memberGroups } from '../ui/picker/groups'
import { AUTOMATIC, type AssignedView, type AutomaticState, type PickerGroup, type PickerGroupKind, type PickerValue } from '../ui/picker/types'
import { ago, plural } from './format'

/**
 * New ticket's Assignees: Agents and People. Roles are not offered while
 * the owner decides whether a role may be an assignee (BAT-D38); adding
 * 'roles' here is the whole change on the web's side.
 */
export const NEW_TICKET_KINDS: readonly PickerGroupKind[] = ['agents', 'people']

/** How long the person pauses before the line is asked again, in ms (as the Similar panel waits). */
export const SUGGEST_WAIT = 400

/**
 * The board's eligibility numbers, which AssignedView does not carry: an
 * agent is away with no session started in AWAY_DAYS days (RecentSessionMs
 * in internal/ticket/reach.go), and busy with OPEN_CAP open tickets assigned
 * to it (openCap in internal/assign/rule.go). autoAssign.test.ts reads them
 * from there.
 */
export const AWAY_DAYS = 7
export const OPEN_CAP = 5

/** New ticket's Assignees groups: members who can write. */
export function newTicketGroups(members: readonly MemberView[]): PickerGroup[] {
  return memberGroups(members, { kinds: NEW_TICKET_KINDS, canHold: (m) => m.access !== 'viewer' })
}

/**
 * A state as Automatic's words name it: its label, else its key with a
 * capital and spaces ("ready" reads "Ready", "in-progress" "In progress").
 */
export function stateName(cfg: Config | undefined, key: string): string {
  const label = cfg?.workflow?.states?.find((st) => st.name === key)?.label
  if (label) return label
  const words = key.replace(/[-_]+/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/** The workflow's first state in the ready category: where Automatic files a ticket. */
export function readyState(cfg: Config | undefined): string | undefined {
  return cfg?.workflow?.states?.find((st) => st.category === 'ready')?.name
}

/**
 * Whether ticket.create may carry assign auto for a ticket made in state:
 * the server files an auto ticket in its first ready state, so only that
 * state (or any, in a workflow with none) can be asked for with it.
 */
export function autoFilesIn(cfg: Config | undefined, state: string): boolean {
  const ready = readyState(cfg)
  return !ready || state === ready
}

/** ticket.create's assignee fields for the picker's value, made in state. */
export function createAssign(value: readonly PickerValue[], cfg: Config | undefined, state: string): { assign?: 'auto'; assignees: string[] } {
  if (value.includes(AUTOMATIC)) return autoFilesIn(cfg, state) ? { assign: 'auto', assignees: [] } : { assignees: [] }
  return { assignees: [...value] }
}


/** "worked on 3 similar tickets", the count the server gives. */
export function workedOn(v: Pick<AssignedView, 'n'>): string {
  return `worked on ${plural(v.n, 'similar ticket')}`
}

/**
 * Why the board picked nobody, in words from its reason and detail, with
 * no capital and no stop: "no agent has worked on a ticket like this yet".
 * type is the ticket's type ("bug"), for an agent whose role may not start it.
 */
export function noFitWhy(v: AssignedView, type: string): string {
  const who = v.best || 'the agent who worked on similar tickets'
  switch (v.reason) {
    case 'no_history':
      return 'no agent has worked on a ticket like this yet'
    case 'not_sure':
      return v.best ? `the board is not sure (best match ${v.best}, ${plural(v.n, 'similar ticket')})` : 'the board is not sure'
    case 'no_agent':
      if (v.detail === 'role') return `the agents who worked on similar tickets may not start ${type ? `a ${type}` : 'this type'}`
      if (v.detail === 'disabled') return `${who}, who worked on similar tickets, is disabled`
      if (v.detail === 'away') return `${who}, who worked on similar tickets, has not started a session in ${AWAY_DAYS} days`
      return 'none of the agents who worked on similar tickets can take it'
    case 'busy':
      if (v.detail === 'claims') return `${who} is at its claim limit`
      if (v.detail === 'open') return `${who} has ${OPEN_CAP} or more open tickets`
      return `${who} has too much open work`
    case 'human_only':
      return "an admin has made assignees a person's choice"
    default:
      return 'the board picked nobody'
  }
}

/** What happens instead when nobody is picked: who may take the ticket, and when. */
function insteadWords(v: AssignedView, inReady: boolean, ready: string): string {
  if (v.reason === 'human_only') return ''
  return ` Any agent whose role may start it can take it ${inReady ? `now it is in ${ready}` : `once it is in ${ready}`}.`
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** The ticket's line, from auto_assigned: whom, and why. */
export type TicketLine = { sure: true; to: string; why: string; tickets: string[] } | { sure: false; words: string }

/**
 * The ticket's automatic line: "Assigned automatically to impl-2 · worked
 * on 3 similar tickets" (its keys are links), or "Not assigned: …" with
 * what happens instead. inReady: the ticket is in its ready state now.
 */
export function ticketLine(v: AssignedView, o: { type: string; inReady: boolean; ready: string; request?: AssignRequest; viewer?: string; creator?: string }): TicketLine {
  if (v.sure && v.to) return { sure: true, to: v.to, why: workedOn(v), tickets: v.tickets ?? [] }
  const unasked = o.request ? unaskedWords(o.request, o.viewer, o.creator, v.reason === 'human_only') : ''
  return { sure: false, words: `Not assigned: ${noFitWhy(v, o.type)}.${insteadWords(v, o.inReady, o.ready)}${unasked ? ` ${unasked}` : ''}` }
}

/**
 * assign_request on a ticket (step 2): the question asking the
 * assign.unsure_to role to assign it, or why none was asked.
 */
export type AssignRequest = components['schemas']['AssignRequestView']

/** The role a request goes to, as words: role:coordinator reads "coordinator". */
export function roleName(to: string | undefined): string {
  return (to || 'role:coordinator').replace(/^role:/, '')
}

/** The members the server would ask for to: those who can write (not viewers, not disabled) holding its role. */
export function roleHolders(members: readonly MemberView[], to: string | undefined): MemberView[] {
  const label = roleName(to)
  return members.filter((m) => m.access !== 'viewer' && !m.disabled && (m.roles ?? []).includes(label))
}

/** Why nobody was asked to assign the ticket, as a sentence; empty for a request that was asked. saidWhy: the line already says an admin made assignees a person's choice. */
function unaskedWords(r: AssignRequest, viewer?: string, creator?: string, saidWhy = false): string {
  const role = roleName(r.to)
  switch (r.unasked) {
    case 'none':
      return 'Nobody was asked to assign it: this workspace asks nobody when the board is not sure.'
    case 'no_holder':
      return `Nobody was asked to assign it: nobody here holds the ${role} role.`
    case 'human_only':
      return `Nobody was asked to assign it: ${saidWhy ? '' : "an admin has made assignees a person's choice, and "}only agents hold the ${role} role.`
    case 'self':
      return `${creator && creator !== viewer ? `${creator} holds` : 'You hold'} the ${role} role, so nobody else was asked.`
    default:
      return ''
  }
}

/** A holder's sessions as the viewer may read them, from connection.list. */
export interface HolderSession {
  live: boolean
  /** When its connection was last used: sent to admins and operators only. */
  lastUsed?: number
}

/**
 * The sessions of each holder whose connections the viewer may list: live
 * when any has a live session. A holder with no row listed is left out,
 * as unknown: a member lists only the connections it answers for.
 */
export function holderSessions(holders: readonly string[], rows: readonly { agent: string; live_sessions: number; last_used_at?: number }[] | undefined): Record<string, HolderSession> {
  const out: Record<string, HolderSession> = {}
  for (const c of rows ?? []) {
    if (!holders.includes(c.agent)) continue
    const h = (out[c.agent] ??= { live: false })
    if (c.live_sessions > 0) h.live = true
    if (c.last_used_at && (h.lastUsed === undefined || c.last_used_at > h.lastUsed)) h.lastUsed = c.last_used_at
  }
  return out
}

/** The ticket's line while a request was asked: its bold head, then its words; answer: link its answer after them. */
export interface RequestLine {
  state: 'open' | 'assigned' | 'other'
  head: string
  words: string
}

/**
 * The ticket's line once the board asked the unsure_to role (step 2):
 * "Not sure who fits (best match impl-1, 1 similar ticket) · Waiting for
 * the coordinator to assign it · plan-1"; while the server says its
 * holders are away (holders_away: every one an agent with no live
 * session), "plan-1 assigns it when it next starts a session", an admin
 * also reading when it was last used; then "Assigned to impl-1 by plan-1". v is auto_assigned,
 * gone once someone is assigned; holders, the role's holders by handle;
 * sessions, theirs where the viewer may read them; assignees, the
 * ticket's now: "Assigned to impl-1 by plan-1" only while impl-1 is one.
 */
export function requestLine(r: AssignRequest, v: AssignedView | undefined, o: { type: string; holders: readonly string[]; admin: boolean; now: number; assignees: readonly string[]; sessions?: Record<string, HolderSession> }): RequestLine {
  const named = /^assigned to (.+) by \S+$/.exec(r.reason ?? '')?.[1].split(', ') ?? []
  const current = o.assignees.length ? `Assigned to ${o.assignees.join(', ')}` : ''
  if (r.state === 'withdrawn' && r.reason) {
    if (named.length && named.every((h) => o.assignees.includes(h))) return { state: 'assigned', head: cap(r.reason), words: '' }
    return { state: current ? 'assigned' : 'other', head: current || 'Not assigned', words: ` · first ${r.reason}` }
  }
  const role = roleName(r.to)
  const why = !v ? '' : v.reason === 'human_only' ? ` ${noFitWhy(v, o.type)}` : v.reason === 'not_sure' && v.best ? ` (best match ${v.best}, ${plural(v.n, 'similar ticket')})` : ` (${noFitWhy(v, o.type)})`
  const head = v?.reason === 'human_only' ? 'Not assigned:' : 'Not sure who fits'
  // Answered, closed or superseded: the ticket's assignees now, where it has any.
  if (r.state && r.state !== 'open') {
    const end = r.state === 'answered' ? `The ${role} answered` : `The request to the ${role} was ${r.state}`
    return current ? { state: 'assigned', head: current, words: ` · ${end}` } : { state: 'other', head, words: `${why} · ${end}` }
  }
  const waiting = `${why} · Waiting for the ${role} to assign it`
  if (o.holders.length === 0) return { state: 'open', head, words: waiting }
  // Away as the server reads it for every viewer (holders_away); when it
  // was last used, from the sessions only an admin may read.
  if (!r.holders_away) return { state: 'open', head, words: `${waiting} · ${o.holders.join(', ')}` }
  const last = Math.max(0, ...o.holders.map((h) => o.sessions?.[h]?.lastUsed ?? 0))
  const when = o.admin && last > 0 ? ` · last used ${ago(last, o.now)}` : ''
  const who = o.holders.length === 1 ? `${o.holders[0]} assigns it when it next starts a session` : `the first of ${o.holders.join(', ')} to start a session assigns it`
  return { state: 'open', head, words: `${waiting} · ${who}${when}` }
}

/**
 * The link after a settled request's line: its answer where the stream
 * holds it, else the request itself, which the stream reaches in its older
 * pages (its answer, if any, follows it there). None while open.
 */
export function requestLink(r: AssignRequest, line: Pick<RequestLine, 'state'>, answer: string | undefined): { entry: string; label: string; aria?: string } | undefined {
  if (line.state === 'open' || !r.entry) return undefined
  if (answer) return { entry: answer, label: 'its answer', aria: `the ${roleName(r.to)}'s answer` }
  return { entry: r.entry, label: 'the request' }
}

/** A line's words with a non-breaking space before each " · ", so no line of a narrow screen starts with the separator. */
export function keepSeparators(words: string): string {
  return words.replace(/ · /g, '\u00a0· ')
}

/**
 * The admin's line under the no-fit line where nobody holds the unsure_to
 * role: the server asked nobody for want of a holder, and none holds it
 * now. Its words end at the link to Team.
 */
export function coordinatorHint(r: AssignRequest | undefined, o: { admin: boolean; members: readonly MemberView[] }): string | undefined {
  if (!o.admin || r?.unasked !== 'no_holder' || roleHolders(o.members, r.to).length > 0) return undefined
  return `Give an agent the ${roleName(r.to)} role to have it decide when the board is not sure:`
}

/** Whether a question is the board's request to assign the ticket: its fields say so, or the ticket's request names it. */
export function askedAutomatically(id: string, fields: { assign_request?: boolean } | undefined, requestEntry: string | undefined): boolean {
  return !!fields?.assign_request || (!!requestEntry && id === requestEntry)
}

const UNSURE: readonly AssignedView['reason'][] = ['not_sure', 'busy', 'no_agent', 'no_history']

/**
 * Whether Create would ask the unsure_to role, as the server decides it:
 * the board unsure, the setting not none, a holder who can write, and
 * one who could set the assignee other than the creator alone. Under
 * human_only_fields naming assignees only people could, and an agent
 * creator never counts. The role's holders it would ask, other than the
 * creator; undefined for nobody.
 */
export function wouldAsk(v: AssignedView | undefined, o: { cfg: Config | undefined; members: readonly MemberView[]; viewer: string | undefined }): { to: string; holders: string[] } | undefined {
  if (!v || v.sure || !UNSURE.includes(v.reason)) return undefined
  const to = o.cfg?.assign?.unsure_to || 'role:coordinator'
  if (to === 'none') return undefined
  const holders = roleHolders(o.members, to)
  const humanOnly = (o.cfg?.human_only_fields ?? []).includes('assignees')
  const able = humanOnly ? holders.filter((m) => m.kind === 'human') : holders
  const self = holders.find((m) => m.handle === o.viewer)
  const selfAble = !!self && (!humanOnly || self.kind === 'human')
  if (able.length === 0 || (selfAble && able.length === 1)) return undefined
  return { to, holders: holders.filter((m) => m.handle !== o.viewer).map((m) => m.handle) }
}

/** New ticket's line under Automatic, and its state for the picker. */
export interface AutoLine {
  line: string
  state: AutomaticState
  /** The line's words with the handle it names and the keys it cites marked, where it names a pick (AutoLineWords bolds and links them). */
  parts?: LinePart[]
}

/** A piece of a line: words, the handle picked, or a ticket key. */
export type LinePart = string | { who: string } | { key: string }

const keyParts = (keys?: readonly string[] | null): LinePart[] => (keys ?? []).flatMap((k, i) => (i ? [', ', { key: k }] : [{ key: k }]))

/** A line from its parts: its words are the parts in order. */
function lineOf(parts: LinePart[], state: AutomaticState): AutoLine {
  return { line: parts.map((p) => (typeof p === 'string' ? p : 'who' in p ? p.who : p.key)).join(''), state, parts }
}

/**
 * New ticket's line under Automatic before Create: whom the board would
 * pick and why, or why it would pick nobody. v undefined: no answer yet.
 * filesIn: whether the chosen state is the one Automatic files in.
 */
export function newTicketLine(v: AssignedView | undefined, o: { type: string; state: string; ready: string; filesIn: boolean; ask?: { to: string; holders: readonly string[] } }): AutoLine {
  if (!o.filesIn) return { line: `Automatic files a ticket in ${o.ready}. In ${o.state}, the board picks nobody: choose ${o.ready}, or name its assignees.`, state: 'none' }
  if (!v) return { line: 'Automatic: the board picks from the agents who worked on similar tickets, once it has your title.', state: 'pending' }
  if (v.sure && v.to) return lineOf(['Automatic: ', { who: v.to }, ` · ${workedOn(v)}: `, ...keyParts(v.tickets), '.'], 'sure')
  const then = o.ask ? ` The ${roleName(o.ask.to)}, ${o.ask.holders.join(', ')}, will be asked to assign it.` : insteadWords(v, false, o.ready)
  return { line: `Automatic: nobody yet. ${cap(noFitWhy(v, o.type))}.${then}`, state: v.reason === 'not_sure' ? 'unsure' : 'none' }
}

/** Why an on_ticket pick asks that member: the claim, the summary or the one assignee (the server's order). */
export interface OnTicket {
  holder?: string
  summaryBy?: string
  assignees: readonly string[]
}

function onTicketWhy(to: string, t: OnTicket | undefined): string {
  if (t?.holder === to) return `${to} holds this ticket's claim`
  if (t?.summaryBy === to) return `${to} last wrote this ticket's summary`
  if (t && t.assignees.length === 1 && t.assignees[0] === to) return `${to} is this ticket's only assignee`
  return `${to} works on this ticket`
}

/**
 * The line under a question's To while Automatic is chosen: "Goes to
 * impl-2: impl-2 holds this ticket's claim" (or last wrote its summary, or
 * is its only assignee, as the server's rule takes them), "Goes to impl-2: it worked on 3 similar
 * tickets: PA-7, PA-9", or, with no fit, who answers instead. block: the
 * asker waits on the answer, so with no fit the server asks any person.
 */
export function questionLine(v: AssignedView | undefined, o: { block: boolean; ticket?: OnTicket; worksOn?: string }): AutoLine {
  // Before the answer: who works the ticket by the same rule the server applies first.
  if (!v && o.worksOn) return lineOf(['Goes to ', { who: o.worksOn }, `: ${onTicketWhy(o.worksOn, o.ticket)}.`], 'pending')
  if (!v) return { line: 'Automatic: the board picks who answers, from who works on the ticket or worked on similar ones.', state: 'pending' }
  if (v.to && v.reason === 'on_ticket') return lineOf(['Goes to ', { who: v.to }, `: ${onTicketWhy(v.to, o.ticket)}.`], 'sure')
  if (v.to && v.sure) return lineOf(['Goes to ', { who: v.to }, `: it ${workedOn(v)}: `, ...keyParts(v.tickets), '.'], 'sure')
  return o.block
    ? { line: 'No agent fits: any person here may answer, and the ticket waits for one.', state: 'none' }
    : { line: 'No agent fits yet: a person on this ticket answers.', state: 'none' }
}

/** A question's fields for To: assign auto with no addressee, or the addressee chosen. */
export function questionTo(to: PickerValue, block: boolean): { addressee?: string; assign?: 'auto'; block?: boolean } {
  if (to === AUTOMATIC) return block ? { assign: 'auto', block: true } : { assign: 'auto' }
  return { addressee: to }
}

/**
 * Whom a question went to, from the reply when Automatic chose: the
 * addressee the server resolved, or undefined when it asked nobody.
 */
export function askedWhom(to: PickerValue, assigned: AssignedView | undefined): string | undefined {
  return to === AUTOMATIC ? assigned?.to || undefined : to
}

/** The toast after an Automatic question that the board addressed to nobody: who answers instead. */
export const ASKED_NOBODY = 'Asked. No agent fits yet: a person on the ticket answers. Its answer shows on the Dashboard, under You asked.'

/**
 * The toast after Create with assign auto, from the reply (never the
 * preview): where it was filed and whom the board assigned, or why not.
 * notReady is the server's auto_not_ready warning, when it filed elsewhere.
 */
export function createdWords(key: string, v: AssignedView | undefined, o: { ready: string; type: string; notReady?: string }): string {
  if (o.notReady) return `${key} created. ${o.notReady}`
  const head = `${key} created in ${o.ready}`
  if (v?.sure && v.to) return `${head} and assigned automatically to ${v.to}.`
  return v ? `${head}. Not assigned: ${noFitWhy(v, o.type)}.` : `${head}.`
}

export type SuggestBody = components['schemas']['AssigneeSuggestBody']
/** assignee.suggest's reply: the pick and, for a new ticket's draft, where the create files it. */
export type Suggested = components['schemas']['AssigneeSuggestOut']
export type AutoFiling = components['schemas']['AutoFiling']

/**
 * New ticket's State hint while Automatic files the ticket in ready: where
 * the server's own check (assignee.suggest's files_in) says the create
 * files it, and what keeps it out of ready; before that answer, ready only
 * where it may go.
 */
export function autoStateHint(cfg: Config | undefined, filing: AutoFiling | undefined | null, ready: string): string {
  const name = stateName(cfg, ready)
  if (!filing) return `Automatic files it in ${name} if it may move there, where agents see it.`
  if (filing.state === ready) return `Automatic files it in ${name}, where agents see it.`
  const why = (filing.why ?? '').replace(/^[a-z_]+: /, '').replace(/\.$/, '')
  return `Automatic files it in ${stateName(cfg, filing.state)}${why ? `: ${why}` : ''}. Agents see it once it is in ${name}.`
}

/**
 * assignee.suggest for a body, asked SUGGEST_WAIT after its last change
 * while on; a failed ask keeps the last answer. undefined until one comes.
 */
export function useSuggest(ws: string, body: SuggestBody, on: boolean): Suggested | undefined {
  return useSuggestDraft(ws, body, on).view
}

/**
 * useSuggest's answer, and whether it is for the body as it is now: false
 * while the next ask waits or after it failed, when the answer is an
 * older draft's.
 */
export function useSuggestDraft(ws: string, body: SuggestBody, on: boolean): { view: Suggested | undefined; current: boolean } {
  const [answer, setAnswer] = useState<{ for: string; view: Suggested }>()
  const asked = useRef(0)
  const key = JSON.stringify(body)
  useEffect(() => {
    const n = ++asked.current
    if (!on || !ws) return
    const t = setTimeout(() => {
      call(() => api.POST('/v1/workspaces/{ws}/assignee/suggest', { params: { path: { ws } }, body: JSON.parse(key) as SuggestBody })).then(
        (r) => {
          if (n === asked.current) setAnswer({ for: `${ws} ${key}`, view: r })
        },
        () => {},
      )
    }, SUGGEST_WAIT)
    return () => clearTimeout(t)
  }, [ws, key, on])
  return on ? { view: answer?.view, current: answer?.for === `${ws} ${key}` } : { view: undefined, current: false }
}
