// Team's Connections view (BAT-38, part D of team-permissions.html): a grid
// of connections against the seven permissions, claim beside write
// (team-3.html). A click marks a cell pending; ticked rows narrow what a
// column's top box and Change permissions… act on; one save bar counts
// every pending change, those a filter hides too; a save sends
// connection.update_batch, at most 50 connections at a time. Who may change
// a row is the server's rule for connection.update.
//
// Write includes claim when a session is authorised (R85c), and nothing
// stored is rewritten: a set with write holds claim "by write", which is no
// change of its own. Taking write away leaves claim held, so it stays
// unless it is taken away too; a write given and taken back again leaves
// the row as it was.
import type { ConnectionRow } from '../api/types'
import { ARC_SCOPES, isArcScope, LEVEL_WORDS, levelOf, lost, powersGiven, scopeChange, type ArcsLevel, type Confirmed } from './approvals'
export { ARC_SCOPES, LEVEL_WORDS, levelOf, type ArcsLevel } from './approvals'
import { plural } from './format'
import { guard } from './guard'

const byWriteOn = guard('ui_grid_claim_by_write',
  "a row with write shows claim as a box of its own, so taking write away takes claim away unseen")

/** The grid's columns: the permissions, claim third, beside write (team-3.html). */
export const GRID_SCOPES = ['read', 'write', 'claim', 'attach', 'decide', 'propose', 'provision'] as const

/**
 * The arcs permission's levels for a connection (ARC_SCOPES, at most one
 * held), shown as one column, the grid's eighth, whose cell reads the level
 * in words and opens the levels to choose from.
 */
export const ARCS_LEVELS: readonly ArcsLevel[] = ['none', ...ARC_SCOPES]
const isArc = isArcScope

/** A level's name in the cell (arcs plan, section 4): empty for none; LEVEL_WORDS names it in the choice. */
export const LEVEL_CELL: Record<ArcsLevel, string> = { none: '', arcs_propose: 'Propose', arcs: 'Edit', arcs_approve: 'Edit and approve' }

/** What each level lets an agent do (team-arcs-permission.html, for an agent). */
export const LEVEL_HINTS: Record<ArcsLevel, string> = {
  none: 'Is offered work by the focus and reads it in its digest. Cannot propose a change to it.',
  arcs_propose: 'Proposes a change to the focus as a diff. Someone at edit level approves, changes or denies it; a proposal never applies itself.',
  arcs: 'Changes the focus itself, with nobody’s approval. Each change is a focus version that names the agent. It steers the focus only.',
  arcs_approve: 'Changes the focus, and also approves plans and accepts outcomes. Each approval is recorded with the agent and its session and shown on the project’s page, and a person can still send the plan or the outcome back.',
}

/** A scope as the review and the row's signs name it: an arcs level as the page's chip, "arcs · edit". */
export const scopeName = (s: string) => (isArc(s) ? `projects · ${LEVEL_WORDS[s as ArcsLevel].toLowerCase()}` : s)


const everyWorkspace = guard('ui_change_every_workspace',
  "Team offers a change to a connection when the viewer administers any of its workspaces, though the server requires every one")
const hiddenCounted = guard('ui_grid_hidden_count',
  'the save bar counts only the pending changes on rows the filter shows, so changes on hidden rows are saved unseen')
const tickedOnly = guard('ui_grid_top_box_ticked',
  "a column's top box acts on every row shown while rows are ticked, not on the ticked rows only")
const noneHeldBack = guard('ui_grid_none_held',
  'a connection left with no permission is sent to the server, which refuses it, instead of being held back')
const conflictKept = guard('ui_grid_conflict_kept',
  "a connection changed meanwhile loses the viewer's pending change when the save's results come back")
const conflictRebased = guard('ui_grid_conflict_rebased',
  "a connection changed meanwhile keeps the viewer's whole old set of permissions, so the next save undoes what the other admin changed")
const giveAfterRead = guard('ui_grid_give_after_read',
  "Give <permission> to others… ticks from the rows read before the save's refetch, so a connection just given it is ticked as lacking it")
const choiceOff = guard('ui_grid_choice_off',
  'the change dialog offers + Add for a permission every ticked row holds and − Remove for one none holds, choices that change nothing')
const reviewWords = guard('ui_grid_review_words',
  "the review says neither how many of its changes are on connections the filter hides nor that a removal ends the connection's live sessions now")
const giveOne = guard('ui_grid_give_one',
  "Give <permission> to others… is offered after a save of several connections, naming the first one's permission as if it were the only change")
const noneWordsOn = guard('ui_grid_none_words',
  'a connection left with no permission is not told how to fix it, and the save bar counts it as a change to save')
const conflictWordsOn = guard('ui_grid_conflict_words',
  "a connection changed meanwhile says only that it was not changed, not that its row shows it as it is now with the viewer's change kept")

/** The most connections one save sends: connection.update_batch's item limit (R46). */
export const SAVE_LIMIT = 50

/** What the viewer is: an operator, and the workspaces they administer. */
export interface Changer {
  operator: boolean
  isAdmin: (ws: string) => boolean
}

/**
 * Whether the viewer may change a connection's permissions: the server's
 * rule for connection.update (an operator, or an admin of every workspace
 * the connection lists). A row cut to its budget does not name every
 * workspace, so it is offered only to an operator; a revoked one to nobody.
 */
export function mayChange(c: ConnectionRow, v: Changer): boolean {
  if (c.revoked_at) return false
  if (v.operator) return true
  const ws = c.workspaces ?? []
  if (ws.length === 0) return false
  if (everyWorkspace.off()) return ws.some((w) => v.isAdmin(w))
  if ((c.workspaces_count ?? 0) > ws.length) return false
  return ws.every((w) => v.isAdmin(w))
}

/** A connection's pending change: the permissions the viewer gives and those taken away. */
export interface Delta {
  added: readonly string[]
  removed: readonly string[]
}

/**
 * Pending changes by connection id. Each is kept as the viewer's changes,
 * never as a whole set, and applied to the row as last read: a connection
 * read anew after another admin changed it shows the viewer's changes on
 * what it holds now, and a change the other admin made too is no longer
 * pending.
 */
export type Pending = Readonly<Record<string, Delta>>

/** A set in the grid's order, the arcs level last: a save sends the set whole, so a scope left out here would be taken away. */
const sorted = (xs: readonly string[]) => [...GRID_SCOPES, ...ARC_SCOPES].filter((s) => xs.includes(s)) as string[]

/** Whether a set's claim comes with its write (R85c). */
export const byWrite = (scopes: readonly string[]) => scopes.includes('write') && !byWriteOn.off()

/** A set as sessions hold it: claim counted when write brings it. */
const held = (scopes: readonly string[]) => sorted(byWrite(scopes) ? [...scopes, 'claim'] : scopes)

/** What a connection holds, claim by write counted. */
export function heldOf(c: ConnectionRow): string[] {
  return held(c.scopes ?? [])
}

/** A connection's permissions with its pending change, claim by write counted. */
export function nextOf(c: ConnectionRow, p: Pending): string[] {
  const d = p[c.id]
  return d ? held([...heldOf(c).filter((s) => !d.removed.includes(s)), ...d.added]) : heldOf(c)
}

/** The change from was to next: claim is no change of its own while next has write. */
function diff(was: readonly string[], next: readonly string[]): { added: string[]; removed: string[] } {
  const implied = byWrite(next)
  return { added: next.filter((s) => !was.includes(s) && !(s === 'claim' && implied)), removed: was.filter((s) => !next.includes(s)) }
}

/** p with c's next permissions set to next, kept as the changes from what it holds, dropped when there are none. */
export function withNext(p: Pending, c: ConnectionRow, next: readonly string[]): Pending {
  const out = { ...p }
  const ch = diff(heldOf(c), held(next))
  if (ch.added.length === 0 && ch.removed.length === 0) delete out[c.id]
  else out[c.id] = ch
  return out
}

/** next without scope; write taken away takes claim with it only when the connection did not hold claim. */
function without(c: ConnectionRow, next: readonly string[], scope: string): string[] {
  const keepClaim = heldOf(c).includes('claim') || !byWrite(next)
  return next.filter((s) => s !== scope && (scope !== 'write' || s !== 'claim' || keepClaim))
}

/** One click on a cell: the permission given or taken away; a second click puts it back. */
export function toggleCell(p: Pending, c: ConnectionRow, scope: string): Pending {
  const next = nextOf(c, p)
  return withNext(p, c, next.includes(scope) ? without(c, next, scope) : [...next, scope])
}

/** A cell: whether it is ticked, its pending sign ('+' given, '−' taken away, '' as held), and whether it is claim by write, no control. */
export function cellOf(c: ConnectionRow, p: Pending, scope: string): { on: boolean; sign: '' | '+' | '−'; byWrite: boolean } {
  const next = nextOf(c, p)
  const implied = scope === 'claim' && byWrite(next)
  const was = heldOf(c).includes(scope)
  const on = next.includes(scope)
  return { on, sign: implied || on === was ? '' : on ? '+' : '−', byWrite: implied }
}

/** p with c's arcs level set to level: the one arcs scope it holds swapped, the rest kept. */
export function withLevel(p: Pending, c: ConnectionRow, level: ArcsLevel): Pending {
  const next = nextOf(c, p).filter((s) => !isArc(s))
  return withNext(p, c, level === 'none' ? next : [...next, level])
}

/** The Arcs cell: the level with its pending change, its sign '+' for a higher level, '−' for a lower one, '' as held. */
export function levelCellOf(c: ConnectionRow, p: Pending): { level: ArcsLevel; was: ArcsLevel; sign: '' | '+' | '−' } {
  const level = levelOf(nextOf(c, p))
  const was = levelOf(heldOf(c))
  const up = ARCS_LEVELS.indexOf(level) - ARCS_LEVELS.indexOf(was)
  return { level, was, sign: up > 0 ? '+' : up < 0 ? '−' : '' }
}

/** How many changes a delta is: a new arcs level is one change, though it adds one scope and takes another away. */
export function changeCount(d: { added: readonly string[]; removed: readonly string[] }): number {
  const other = [...d.added, ...d.removed].filter((s) => !isArc(s)).length
  return other + (d.added.some(isArc) || d.removed.some(isArc) ? 1 : 0)
}

/** The rows claim's top box acts on: those without write, pending changes counted; the rest hold it by write. */
export function claimRows(rows: readonly ConnectionRow[], p: Pending): ConnectionRow[] {
  return rows.filter((c) => !byWrite(nextOf(c, p)))
}

/** What a save sends for a connection: claim by write is not stored unless it was (nothing stored is rewritten). */
export function stored(c: ConnectionRow, next: readonly string[]): string[] {
  return byWrite(next) && !(c.scopes ?? []).includes('claim') ? next.filter((s) => s !== 'claim') : [...next]
}

/**
 * The rows a column's top box acts on: the ticked rows when any are
 * ticked, else every row shown; only those the viewer may change.
 */
export function topBoxRows(shown: readonly ConnectionRow[], all: readonly ConnectionRow[], ticked: ReadonlySet<string>, may: (c: ConnectionRow) => boolean): ConnectionRow[] {
  const rows = ticked.size > 0 && !tickedOnly.off() ? all.filter((c) => ticked.has(c.id)) : shown
  return rows.filter(may)
}

/** A top box's state over its rows: every one holds the permission, none, or some. */
export function columnState(rows: readonly ConnectionRow[], p: Pending, scope: string): 'all' | 'none' | 'some' {
  const n = rows.filter((c) => nextOf(c, p).includes(scope)).length
  return n === 0 ? 'none' : n === rows.length ? 'all' : 'some'
}

/** A top box clicked: the permission taken from every row when all hold it, else given to every row. */
export function applyColumn(p: Pending, rows: readonly ConnectionRow[], scope: string): Pending {
  const give = columnState(rows, p, scope) !== 'all'
  let out = p
  for (const c of rows) {
    const next = nextOf(c, out)
    out = withNext(out, c, give ? [...new Set([...next, scope])] : without(c, next, scope))
  }
  return out
}

/** Change permissions…'s choice for one permission. */
export type Choice = 'keep' | 'add' | 'remove'

/** How many of the rows hold each permission, pending changes counted. */
export function holdCounts(rows: readonly ConnectionRow[], p: Pending): Record<string, number> {
  const out: Record<string, number> = {}
  for (const s of GRID_SCOPES) out[s] = rows.filter((c) => nextOf(c, p).includes(s)).length
  return out
}

/**
 * The dialog's count beside a permission, for k of n rows holding it: "all 3
 * hold it", "none holds it", "1 of 3 holds it", "2 of 3 hold it"; for one
 * row, "holds it" or "does not hold it"; for two, "both hold it".
 */
export function heldWords(k: number, n: number): string {
  if (n === 1) return k ? 'holds it' : 'does not hold it'
  if (k === 0) return 'none holds it'
  if (k === n) return n === 2 ? 'both hold it' : `all ${n} hold it`
  return `${k} of ${n} ${k === 1 ? 'holds' : 'hold'} it`
}

/** Words in a list: "a", "a and b", "a, b and c". */
export function andList(words: readonly string[]): string {
  return words.length < 2 ? (words[0] ?? '') : `${words.slice(0, -1).join(', ')} and ${words[words.length - 1]}`
}

/** How many cells the dialog's choices would change on the rows. */
export function choiceCount(rows: readonly ConnectionRow[], p: Pending, choices: Readonly<Record<string, Choice>>): number {
  let n = 0
  for (const c of rows) {
    const next = nextOf(c, p)
    for (const s of GRID_SCOPES) {
      if ((choices[s] === 'add' && !next.includes(s)) || (choices[s] === 'remove' && next.includes(s))) n++
    }
  }
  return n
}

/** The dialog applied: it saves nothing, only marks the rows' cells pending. */
export function applyChoices(p: Pending, rows: readonly ConnectionRow[], choices: Readonly<Record<string, Choice>>): Pending {
  let out = p
  for (const c of rows) {
    let next = nextOf(c, out)
    for (const s of GRID_SCOPES) if (choices[s] === 'remove') next = without(c, next, s)
    for (const s of GRID_SCOPES) if (choices[s] === 'add' && !next.includes(s)) next.push(s)
    out = withNext(out, c, next)
  }
  return out
}

/** One connection's pending change, as the review lists it. */
export interface Change {
  row: ConnectionRow
  next: string[]
  added: string[]
  removed: string[]
  powers: string[]
  hidden: boolean
}

/** What the save bar counts: every pending change, those on hidden rows too, and the connections left with none. */
export interface Tally {
  changes: number
  connections: number
  hiddenChanges: number
  hiddenRows: ConnectionRow[]
  none: ConnectionRow[]
  list: Change[]
}

/** The pending changes over every row read, with which a filter hides. */
export function tally(all: readonly ConnectionRow[], shown: ReadonlySet<string>, p: Pending): Tally {
  const t: Tally = { changes: 0, connections: 0, hiddenChanges: 0, hiddenRows: [], none: [], list: [] }
  for (const row of all) {
    if (!p[row.id]) continue
    const hidden = !shown.has(row.id)
    if (hidden && hiddenCounted.off()) continue
    const now = nextOf(row, p)
    const d = diff(heldOf(row), now)
    if (d.added.length === 0 && d.removed.length === 0) continue
    const ch = { ...d, next: stored(row, now), powers: scopeChange(row.scopes ?? [], stored(row, now)).powers }
    const n = changeCount(ch)
    t.changes += n
    t.connections++
    if (hidden) {
      t.hiddenChanges += n
      t.hiddenRows.push(row)
    }
    if (ch.next.length === 0) t.none.push(row)
    t.list.push({ row, next: ch.next, added: ch.added, removed: ch.removed, powers: ch.powers, hidden })
  }
  return t
}

/** One item of connection.update_batch. */
export interface UpdateItem {
  handle: string
  id: string
  expected_version: number
  scopes: string[]
  confirm?: Confirmed[]
}

/**
 * What a save sends: the first SAVE_LIMIT connections with a pending
 * change, each its next permissions whole at its version as read, with
 * the powers it adds to confirm; a connection left with none is held back.
 */
export function updatesOf(t: Tally): UpdateItem[] {
  const out: UpdateItem[] = []
  for (const ch of t.list) {
    if (ch.next.length === 0 && !noneHeldBack.off()) continue
    if (out.length === SAVE_LIMIT) break
    const item: UpdateItem = { handle: ch.row.agent, id: ch.row.id, expected_version: ch.row.version, scopes: ch.next }
    // connection.update confirms each power a save adds; an arcs level given is one (arcs results, 0f14f796).
    const confirm = powersGiven(ch.next, ch.row.scopes ?? [])
    if (confirm) item.confirm = confirm
    out.push(item)
  }
  return out
}

/** One item's result, as connection.update_batch answers it. */
export interface ItemResult {
  key: string
  status: number
  ack?: { sessions_ended?: number }
  problem?: { code?: string; detail?: string } | unknown
}

/**
 * The pending changes after a save: those saved go; one refused stays
 * pending as the viewer's changes, so a connection changed meanwhile (409
 * version_conflict), read anew, shows them on what it holds now and is
 * offered again alone, at its new version. rows are the rows the save read.
 */
export function afterSave(p: Pending, results: readonly ItemResult[], rows: readonly ConnectionRow[]): Pending {
  const out = { ...p }
  for (const r of results) {
    if (r.status < 300 || conflictKept.off()) delete out[r.key]
    else if (conflictRebased.off() && out[r.key]) {
      const row = rows.find((c) => c.id === r.key)
      const next = row ? nextOf(row, p) : []
      out[r.key] = { added: next, removed: GRID_SCOPES.filter((s) => !next.includes(s)) }
    }
  }
  return out
}

/** The ids whose item was refused as changed meanwhile. */
export function conflicted(results: readonly ItemResult[]): string[] {
  return results.filter((r) => r.status === 409).map((r) => r.key)
}

/** C's way in: the connections lacking a permission, to tick, among those the viewer may change. */
export function lacking(all: readonly ConnectionRow[], scope: string, may: (c: ConnectionRow) => boolean): string[] {
  return all.filter((c) => may(c) && !(c.scopes ?? []).includes(scope)).map((c) => c.id)
}

/**
 * C's way in after a save: the connections to tick, or undefined while the
 * rows read after the save's refetch are still to come (read is false), so
 * a connection the save just gave the permission is not ticked as lacking it.
 */
export function givingTicks(all: readonly ConnectionRow[], scope: string, may: (c: ConnectionRow) => boolean, read: boolean): string[] | undefined {
  if (!read && !giveAfterRead.off()) return undefined
  return lacking(all, scope, may)
}

/** The change dialog's choices with nothing to do: + Add when every row holds the permission (k of n), − Remove when none does. */
export function choicesOff(k: number, n: number): Record<Choice, boolean> {
  if (choiceOff.off()) return { keep: false, add: false, remove: false }
  return { keep: false, add: k === n, remove: k === 0 }
}

/** The review's lead: its changes, those on connections the filter hides counted apart. */
export function reviewLead(sent: readonly Change[]): string {
  const n = sent.reduce((k, ch) => k + ch.added.length + ch.removed.length, 0)
  const hidden = sent.filter((ch) => ch.hidden)
  const h = hidden.reduce((k, ch) => k + ch.added.length + ch.removed.length, 0)
  const of = h > 0 && !reviewWords.off() ? `, ${h} of them on ${hidden.length === 1 ? 'a connection' : 'connections'} the filter hides` : ''
  return `${plural(n, 'change')}${of}. Each connection changes as shown; the rest of its permissions stay as they are.`
}

/** A review line's warning: what a removal does to the connection's live sessions, now. Empty when nothing is taken away. */
export function endsWords(ch: Change): string {
  const gone = lost(ch)
  if (gone.length === 0 || reviewWords.off()) return ''
  const n = ch.row.live_sessions ?? 0
  return n
    ? `Taking ${andList(gone)} away ends its ${plural(n, 'live session')} now. ${ch.row.agent} starts a new one there with ${andList(ch.next)}.`
    : `Taking ${andList(gone)} away ends any live session it has now.`
}

/** When what the changes add works: at once, in the sessions there are, but for a connection that loses a permission too, whose sessions end. Empty when nothing added works at once. */
export function atOnceWords(list: Change[]): string {
  const gains = list.filter((ch) => ch.added.length > 0)
  const now = gains.filter((ch) => lost(ch).length === 0)
  if (now.length === 0) return ''
  return now.length === gains.length
    ? 'What is added works at once, in the session each agent is in.'
    : 'What is added works at once, in the session each agent is in. A connection that loses a permission too has what is added from its next session.'
}

/** A review line's claim, when write is taken away from a connection that held claim: Keeps claim or Loses claim. */
export function claimWords(ch: Change): { lead: string; rest: string } | undefined {
  if (!ch.removed.includes('write') || !heldOf(ch.row).includes('claim')) return undefined
  return ch.next.includes('claim')
    ? { lead: 'Keeps claim', rest: `its box stayed ticked, so ${ch.row.agent} can still claim tickets.` }
    : { lead: 'Loses claim', rest: `you unticked it with write, so ${ch.row.agent} can no longer claim tickets.` }
}

/**
 * C's way in after a save: the change that offers Give <permission> to
 * others…, only when the save sent one connection, it changed and it gained
 * a permission, as after Edit permissions; the toast names any live session
 * it ended. Undefined otherwise.
 */
export function giveOffer(sent: readonly Change[], results: readonly ItemResult[]): Change | undefined {
  const done = results.filter((x) => x.status < 300)
  const one = giveOne.off() ? done.length > 0 : sent.length === 1 && done.length === 1
  const ch = one ? sent.find((c) => c.row.id === done[0].key) : undefined
  return ch && ch.added.length > 0 ? ch : undefined
}

/** D27: a connection left with no permission, named, and how to fix it. */
export function noneWords(who: string): string {
  if (noneWordsOn.off()) return `${who} would keep no permission.`
  return `${who} would keep no permission. Tick one, or disconnect it from its agent’s row on People and agents.`
}

/** The save bar's count: every pending change, and the connections left with none to fix first. */
export function saveWords(t: Tally): string {
  const fix = noneWordsOn.off() ? 0 : t.none.length
  return fix > 0 ? `${plural(t.changes, 'change')}, ${fix} to fix first` : `${plural(t.changes, 'change')} on ${plural(t.connections, 'connection')}`
}

/** A refusal's words as a sentence: ended with a full stop unless they end themselves. */
export function sentence(words: string): string {
  return words.replace(/([^.?!…])$/, '$1.')
}

/** D29: a refused connection's words; why is undefined when it changed meanwhile. signs are its pending changes ("+ attach"). */
export function conflictWords(why: string | undefined, signs: string): string {
  if (conflictWordsOn.off()) return `Not changed: ${why ?? 'version_conflict'}.`
  return `${why === undefined ? 'Changed since you read it: its row shows it as it is now.' : `Not changed: ${sentence(why)}`} Your change, ${signs}, is kept.`
}
