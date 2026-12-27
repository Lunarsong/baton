// The workflow editor's draft (plan section 6; workflow-editor.html): the
// stored config, cloned whole, with only what the person touched changed,
// so a save with no edit sends the config back byte for byte and the
// sections the editor does not show (templates, attachments, fields and the
// rest) pass through untouched. Every function here is pure: it returns a
// new config and never changes the one it is given.
import type { Change, Config, ConfigValidateOut, State, StateEffect, Transition, Violation } from '../api/types'
import { coordinatorMoveWords } from './coordinators'
import { plural } from './format'
import { guard } from './guard'
import { sectionChangeWords } from './limits'
import { listWords } from './rebase'
import type { DiffChange } from './diff'
import { bounded, moveRules, rolesGained, ruleChange, ruleDrops, sectionTexts, sectionWords, seen, stateChange, stateDrops, stateMade, STATE_SETTING, textLines, type Label } from './ruleWords'

const roundtrip = guard('ui_roundtrip', "the editor writes each state back with its defaults filled in, so a save with no edit changes the stored config")
const sharedSplit = guard('ui_shared_rule_split', "splitting one move off a rule several moves share changes the rule for all of them")
const noEmptySet = guard('ui_one_of_no_empty_set', "removing a set's last field leaves the set empty, which the save then refuses")

/** A state's required_one_of limits (R208): at most 4 sets of up to 4 fields. */
export const MAX_SETS = 4
export const MAX_SET_FIELDS = 4

/** The draft's config and the state map its removals have written. */
export interface Draft {
  cfg: Config
  map: Record<string, string>
}

export function draftOf(cfg: Config): Draft {
  const copy = structuredClone(cfg)
  if (roundtrip.off()) {
    for (const s of copy.workflow.states ?? []) {
      s.label ??= s.name
      s.description ??= ''
      s.awaits_human ??= false
      s.required_fields ??= []
    }
  }
  return { cfg: copy, map: {} }
}

/** The draft as config.change and config.validate take it. */
export function sendable(d: Draft): { config: Config; state_map?: Record<string, string> } {
  return Object.keys(d.map).length ? { config: d.cfg, state_map: d.map } : { config: d.cfg }
}

function edit(d: Draft, f: (cfg: Config) => void): Draft {
  const cfg = structuredClone(d.cfg)
  f(cfg)
  return { cfg, map: { ...d.map } }
}

function stateList(cfg: Config): State[] {
  return (cfg.workflow.states ??= [])
}

function edges(cfg: Config): Transition[] {
  return (cfg.workflow.transitions ??= [])
}

/** A key made from a display name: lower case, words joined by "-", unique in the workflow. */
export function keyFromName(name: string, taken: readonly string[]): string {
  const base =
    name
      .toLowerCase()
      .normalize('NFKD')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 40) || 'state'
  let key = base
  for (let n = 2; taken.includes(key); n++) key = `${base}-${n}`
  return key
}

type StatePatch = Partial<Pick<State, 'label' | 'description' | 'category' | 'awaits_human' | 'required_fields' | 'required_one_of'>>

/**
 * Changes a state's members. An empty value removes the member rather than
 * storing it empty, so a member set and cleared again leaves the state as
 * it was read.
 */
export function setState(d: Draft, key: string, patch: StatePatch): Draft {
  return edit(d, (cfg) => {
    const s = stateList(cfg).find((x) => x.name === key)
    if (!s) return
    for (const [k, v] of Object.entries(patch) as [keyof StatePatch, unknown][]) {
      const empty = v === undefined || v === '' || v === false || (Array.isArray(v) && v.length === 0)
      if (empty && k !== 'category') delete s[k]
      else (s as Record<string, unknown>)[k] = v
    }
  })
}

/**
 * A state's field sets (required_one_of, R208): a move into it needs every
 * field of one set. A set left with no field goes, and no set left removes
 * the member.
 */
export function setOneOf(d: Draft, key: string, sets: readonly (readonly string[])[]): Draft {
  const kept = sets.filter((set) => noEmptySet.off() || set.length > 0).map((set) => [...set])
  return setState(d, key, { required_one_of: kept })
}

/** A column's WIP limit; none removes it. */
export function setWip(d: Draft, key: string, wip: number | undefined): Draft {
  return edit(d, (cfg) => {
    if (wip === undefined || !(wip > 0)) {
      if (cfg.columns?.[key]) {
        delete cfg.columns[key]
        if (!Object.keys(cfg.columns).length) delete cfg.columns
      }
      return
    }
    cfg.columns = { ...(cfg.columns ?? {}), [key]: { ...(cfg.columns?.[key] ?? {}), wip } }
  })
}

export function setInitial(d: Draft, key: string): Draft {
  return edit(d, (cfg) => {
    cfg.workflow.initial = key
  })
}

/** Moves a state from one place in board order to another. */
export function moveState(d: Draft, from: number, to: number): Draft {
  return edit(d, (cfg) => {
    const list = stateList(cfg)
    if (from < 0 || from >= list.length || to < 0 || to >= list.length) return
    const [s] = list.splice(from, 1)
    list.splice(to, 0, s)
  })
}

/** Adds a state after index at, its key made from its name. */
export function addState(d: Draft, name: string, category: string, at: number): { draft: Draft; key: string } {
  const key = keyFromName(name, stateList(d.cfg).map((s) => s.name))
  const draft = edit(d, (cfg) => {
    const s: State = { name: key, category }
    if (name.trim() && name.trim() !== key) s.label = name.trim()
    stateList(cfg).splice(Math.min(at + 1, stateList(cfg).length), 0, s)
  })
  return { draft, key }
}

/**
 * Removes a state and every move into or out of it. A state that holds
 * tickets needs a target in the map (the remove dialog's); its tickets move
 * there when the save commits.
 */
export function removeState(d: Draft, key: string, mapTo?: string): Draft {
  const next = edit(d, (cfg) => {
    cfg.workflow.states = stateList(cfg).filter((s) => s.name !== key)
    cfg.workflow.transitions = edges(cfg)
      .filter((e) => e.to !== key)
      .map((e) => (e.from?.includes(key) ? { ...e, from: e.from.filter((f) => f !== key) } : e))
      .filter((e) => (e.from ?? []).length > 0)
    if (cfg.columns?.[key]) {
      delete cfg.columns[key]
      if (!Object.keys(cfg.columns).length) delete cfg.columns
    }
  })
  if (mapTo) next.map[key] = mapTo
  return next
}

/** The move from → to, and how many moves share its rule. */
export function edgeOf(cfg: Config, from: string, to: string): { edge: Transition; index: number; shared: number } | undefined {
  const list = cfg.workflow.transitions ?? []
  const index = list.findIndex((e) => e.to === to && (e.from ?? []).includes(from))
  if (index < 0) return undefined
  return { edge: list[index], index, shared: (list[index].from ?? []).length }
}

export function allows(cfg: Config, from: string, to: string): boolean {
  return !!edgeOf(cfg, from, to)
}

/** Whether a move is human only. */
export function humanOnly(cfg: Config, from: string, to: string): boolean {
  return !!edgeOf(cfg, from, to)?.edge.guards?.human_only
}

/**
 * Allows or stops a move. A new move has no rules: it joins a ruleless move
 * into the same state when there is one, else it is a move of its own.
 * Stopping a move a rule shares takes only that state out of the rule.
 */
export function setAllowed(d: Draft, from: string, to: string, on: boolean): Draft {
  if (on === allows(d.cfg, from, to)) return d
  return edit(d, (cfg) => {
    const list = edges(cfg)
    if (on) {
      const bare = list.find((e) => e.to === to && !e.label && !hasGuards(e))
      if (bare) bare.from = [...(bare.from ?? []), from]
      else list.push({ from: [from], to })
      return
    }
    cfg.workflow.transitions = list
      .map((e) => (e.to === to && e.from?.includes(from) ? { ...e, from: e.from.filter((f) => f !== from) } : e))
      .filter((e) => (e.from ?? []).length > 0)
  })
}

function hasGuards(e: Transition): boolean {
  return !!e.guards && Object.values(e.guards).some((v) => v !== undefined && v !== false && !(Array.isArray(v) && v.length === 0))
}

/**
 * Splits one move off a rule several moves share, with a copy of the rule,
 * so its rules can change without changing the others' ("Edit all 6, or
 * split this one?").
 */
export function splitMove(d: Draft, from: string, to: string): Draft {
  const at = edgeOf(d.cfg, from, to)
  if (!at || at.shared < 2) return d
  return edit(d, (cfg) => {
    const list = edges(cfg)
    const e = list[at.index]
    if (sharedSplit.off()) {
      list.push({ ...structuredClone(e), from: [from] })
      return
    }
    list[at.index] = { ...e, from: (e.from ?? []).filter((f) => f !== from) }
    list.splice(at.index + 1, 0, { ...structuredClone(e), from: [from] })
  })
}

/** Changes the rule on the move from → to: for every move that shares it. */
export function setRule(d: Draft, from: string, to: string, patch: Partial<Transition>): Draft {
  const at = edgeOf(d.cfg, from, to)
  if (!at) return d
  return edit(d, (cfg) => {
    const e = edges(cfg)[at.index]
    if ('label' in patch) {
      if (patch.label) e.label = patch.label
      else delete e.label
    }
    if (patch.guards) {
      const g = { ...(e.guards ?? {}), ...patch.guards } as Record<string, unknown>
      for (const k of Object.keys(g)) if (g[k] === undefined || g[k] === false || (Array.isArray(g[k]) && !(g[k] as unknown[]).length)) delete g[k]
      if (Object.keys(g).length) e.guards = g
      else delete e.guards
    }
  })
}

const isTerminal = (category: string | undefined) => category === 'done' || category === 'closed'

/**
 * The states a removed state's tickets may go to (R169 F10, R176 B3-G3):
 * the states it moves to in the stored workflow that the draft keeps, never
 * a done or closed one, since a remove never closes a ticket (R31), and
 * never the target of its Approve, the first approving move in the
 * config's order, since a map moves tickets but never approves one (R64).
 */
export function mapTargets(stored: Config, draft: Config, removed: string): string[] {
  const kept = new Set((draft.workflow.states ?? []).map((s) => s.name))
  const byName = new Map((stored.workflow.states ?? []).map((s) => [s.name, s]))
  // As the server's approves reads it: the edge labelled approve, which may not be human-only, else the first approving edge.
  const approve = (stored.workflow.transitions ?? []).find((e) => e.to !== removed && (e.from ?? []).includes(removed) && /^approve$/i.test(e.label ?? ''))?.to ?? approvingEdges(stored, removed)[0]?.to
  const out: string[] = []
  for (const e of stored.workflow.transitions ?? []) {
    if (!(e.from ?? []).includes(removed) || e.to === removed || !kept.has(e.to) || e.to === approve) continue
    if (isTerminal(byName.get(e.to)?.category) || out.includes(e.to)) continue
    out.push(e.to)
  }
  return out
}

/** The moves that approve a ticket in state: human only, out of it, into a state neither done nor closed. */
export function approvingEdges(cfg: Config, state: string): Transition[] {
  const byName = new Map((cfg.workflow.states ?? []).map((s) => [s.name, s]))
  return (cfg.workflow.transitions ?? []).filter((e) => e.guards?.human_only && e.to !== state && (e.from ?? []).includes(state) && byName.has(e.to) && !isTerminal(byName.get(e.to)?.category))
}

/**
 * A check with every change it can list: when the first answer leaves some
 * out, its list comes from one asked for in full, and its effects and
 * warnings stay the first answer's, which a longer list would push off the
 * page.
 */
export async function everyChange<T extends Pick<ConfigValidateOut, 'changes' | 'changes_more' | 'config_version'>>(ask: (full: boolean) => Promise<T>): Promise<T> {
  const first = await ask(false)
  if (!first.changes_more) return first
  const all = await ask(true).catch(() => first)
  return all.config_version === first.config_version && (all.changes ?? []).length > (first.changes ?? []).length ? { ...first, changes: all.changes, changes_more: all.changes_more } : first
}

const quietPath = /^(arc_workflow\.)?(states\.[^.]+\.(label|description)|states\.order)$/
/** Whether a change is one of words or order alone; a state named "order", added or removed, is not. */
const quiet = (c: Change) => quietPath.test(c.path) && !(parts(c).state && !parts(c).member)

/**
 * Whether a save asks to be confirmed (R169 F16): only when it moves
 * tickets, removes a state, or changes a move, a rule, a required field or
 * authority. A save of labels, descriptions and the columns' order alone
 * saves after the review with one more click. A save that lowers the
 * human-only floor (floor, config.validate's floor_lowered warnings) always
 * asks (R398), and so does one that lets a coordinator make a move, or
 * stops one (coordinator_power, BAT-301), and one with changes or effects
 * the page did not list (more).
 */
export function needsConfirm(changes: readonly Change[], effects: readonly StateEffect[] | null | undefined, map: Record<string, string>, floor: readonly Violation[], more = 0): boolean {
  if (Object.keys(map).length || floor.length || more) return true
  if ((effects ?? []).some((e) => e.remapped || e.waits_added || e.waits_cancelled || e.fields_missing)) return true
  return changes.some((c) => !quiet(c))
}

/**
 * The moves removed with a state, in words, both ways of one pair joined:
 * "Doing ⇄ In review, In review → Won’t fix".
 */
function removedMoves(state: string, moves: readonly string[], label: (key: string) => string): string {
  const ends = moves.map((k) => k.split('->') as [string, string])
  const other = ([a, b]: [string, string]) => (a === state ? b : a)
  const said = new Set<string>()
  const out: string[] = []
  for (const e of ends) {
    const o = other(e)
    if (said.has(o)) continue
    said.add(o)
    const both = ends.filter((x) => other(x) === o).length > 1 && o !== state
    out.push(both ? `${label(o)} ⇄ ${label(state)}` : `${label(e[0])} → ${label(e[1])}`)
  }
  return listWords(out)
}

/** A change as the review says it; untold marks a move whose rule the check did not send. */
export type SaidChange = Change & { untold?: boolean }

/** Whether a change is one to the project workflow. */
export const ofProjects = (c: Pick<Change, 'path'>) => /^arc_workflow(\.|$)/.test(c.path)

/** A change's path and the state, or the move and its member, it names; at is "arc_workflow." for the project workflow's. */
function parts(c: Pick<Change, 'path'> & Partial<Change>): { at: string; state?: string; move?: [string, string]; member?: string } {
  const at = /^arc_workflow\./.exec(c.path)?.[0] ?? ''
  const rest = c.path.slice(at.length)
  // A state added or removed is named by its value: its key may be "order", or have a dot in it.
  const whole = !c.before !== !c.after && (c.before || c.after)
  if (whole && rest === `states.${whole}` && (c.with?.length || rest === 'states.order')) return { at, state: whole }
  let m = /^states\.([^.]+)(?:\.(\w+))?$/.exec(rest)
  if (m && rest !== 'states.order') return { at, state: m[1], member: m[2] }
  if (whole && rest === `moves.${whole}`) m = /^(.+?)->(.+)$/.exec(whole)
  else m = /^moves\.(.+?)->(.+?)(?:\.(label|coordinator_power|guards\..+))?$/.exec(rest)
  return m ? { at, move: [m[1], m[2]], member: m[3] } : { at }
}

/**
 * A change in words for the review: "In review: display name In review →
 * Check". A state or a move added says what it is made with beneath, in the
 * words of the rule's dialog (lib/ruleWords). A removed state says where its
 * tickets go, from the effects, and lists the moves removed with it beneath,
 * which are not counted again (2d.md, "How changes are counted"): "State In
 * review, its 2 tickets to Doing", "With its 5 moves: …". So does an edit to
 * a rule several moves share: "3 moves that share a rule: adds “Human
 * only”", "On Ready → Won’t fix, …"; the rule may have more moves, which
 * keep it as it was. A project workflow's states are its steps; its rows
 * stand under its name (ofProjects). A change cut to fit the page says so.
 */
export function changeWords(c: SaidChange, names: Label, effects?: readonly StateEffect[]): Row {
  const w = words(c, names, effects)
  const sub = c.cut ? [w.sub, 'Cut short: too long to show whole here, so more of it may differ.'].filter(Boolean).join('\n') : w.sub
  const rows = w.lines?.rows.map((x) => ({ ...x, ...(x.before === undefined ? {} : { before: seen(x.before) }), ...(x.after === undefined ? {} : { after: seen(x.after) }) }))
  return { mark: w.mark, text: seen(w.text), ...(sub ? { sub: seen(sub) } : {}), ...(rows ? { lines: { head: seen(w.lines!.head), rows } } : {}) }
}

/** A line of a text past this many characters is drawn short, with a way to see the whole of it. */
export const LONG_LINE = 240

/** A change's row in words; lines says a changed text line by line instead, under its head. */
type Row = { mark: '+' | '−' | '~'; text: string; sub?: string; lines?: { head: string; rows: DiffChange[] } }

/**
 * Whether a change takes a rule away: a rule of a move dropped, or its
 * roles no longer limited; a state no longer waiting for a person, or
 * removed though it did; a field no longer required. One cut short counts,
 * since what it drops may be past the cut.
 */
export function dropsRule(c: Change): boolean {
  const { state, move, member } = parts(c)
  if (state && !member) return !c.after && !!c.with?.some((x) => x.name === 'awaits_human' || x.name === 'approvers')
  if (state) return stateDrops(member!, c.before ?? '', c.after ?? '')
  return !!move && !!member?.startsWith('guards.') && ruleDrops(member, c.before ?? '', c.after ?? '')
}

/**
 * Whether a folded list may leave a change to its "N more changes": one
 * that lets no agent do more, a name, a description, an order, a rule or a
 * state added, a move taken away; and a move added that is Human only,
 * which the fold's own line counts (newMoves), and a coordinator_power row
 * names when a coordinator can make it. Every other row is drawn
 * whatever its place, a coordinator's moves among them (BAT-301), and so is
 * one this does not know (BAT-298).
 */
export function mayFold(c: Change): boolean {
  const { state, move, member } = parts(c)
  const [before, after] = [c.before ?? '', c.after ?? '']
  if (dropsRule(c)) return false
  if (state && !member || quiet(c)) return true
  if (state) return member === 'awaits_human' || member === 'required_fields' || (['approvers', 'required_one_of', 'wip'].includes(member!) && !before) || (member === 'wip' && +after > 0 && +after < +before)
  if (move && !member) return !after || !!c.with?.some((x) => x.name === 'guards.human_only' && x.value === 'true')
  if (member === 'coordinator_power') return false
  if (move && member === 'label') return !/^\s*approve\s*$/im.test(`${before}\n${after}`)
  return !!move && (member !== 'guards.allowed_roles' || !rolesGained(before, after))
}

/** The moves the changes say a coordinator can make now, each as a coordinator_move_added warning's field names it. */
export const coordinatorMovesSaid = (changes: readonly Change[]): Set<string> =>
  new Set(
    changes.flatMap((c) => {
      const { at, move, member } = parts(c)
      return move && member === 'coordinator_power' && c.after ? (c.moves ?? [move.join('->')]).map((k) => `${at}moves.${k}`) : []
    }),
  )

/** The changes that let a coordinator make a move, in words, which a save's confirm repeats (BAT-301). */
export const coordinatorGains = (changes: readonly Change[], label: Label): string[] =>
  changes.filter((c) => parts(c).member === 'coordinator_power' && c.after).map((c) => {
    const w = changeWords(c, label)
    return `${ofProjects(c) ? 'Project workflow: ' : ''}${w.text}.${w.sub ? ` ${w.sub}.` : ''}`
  })

/** How many of some changes each add a move. */
export const newMoves = (changes: readonly Change[]) => changes.filter((c) => !!parts(c).move && !parts(c).member && !!c.after).length

/** A text's change line by line, its old line over its new one, or the one side there is, when one has a line break or is long. */
const byLine = (head: string, before: string, after: string): Pick<Row, 'lines'> => ((/\n/.test(before + after) || Math.max(before.length, after.length) > LONG_LINE) ? { lines: { head, rows: textLines(before, after) } } : {})

function words(c: SaidChange, names: Label, effects?: readonly StateEffect[]): Row {
  const mark = !c.before ? '+' : !c.after ? '−' : '~'
  const [before, after] = [c.before ?? '', c.after ?? '']
  const { at, state, move, member } = parts(c)
  const project = !!at
  const label = (key: string) => bounded(names(key, project))
  const State = project ? 'Step' : 'State'
  const row = (text: string, sub?: string): Row => (sub ? { mark, text, sub } : { mark, text })
  if (state && !member) {
    if (mark === '+') return row(`${State} ${label(state)} added (key ${state})`, stateMade(c.with, names(state, project), state, label))
    const fx = project ? undefined : effects?.find((e) => e.state === state && e.remapped && e.remap_to)
    const moves = c.moves ?? []
    return row(fx ? `State ${label(state)}, its ${plural(fx.remapped!, 'ticket')} to ${label(fx.remap_to!)}` : `${State} ${label(state)} removed`, moves.length ? `With its ${plural(moves.length, 'move')}: ${removedMoves(state, moves, label)}` : undefined)
  }
  if (state) return { mark: '~', text: `${label(state)}: ${stateChange(member!, before, after, label)}`, ...(member === 'description' ? byLine(`${label(state)}: description`, before, after) : {}) }
  if (c.path === `${at}states.order`) return { mark: '~', text: `${project ? 'Step' : 'Column'} order: ${after.split(', ').map(label).join(', ')}` }
  if (c.path === 'workflow.initial') return { mark: '~', text: `New tickets start in ${label(after)}, not ${label(before)}` }
  if (c.path === 'arc_workflow.initial') return { mark: '~', text: `New projects start in ${label(after)}, not ${label(before)}` }
  if (c.path === 'arc_workflow') return { mark: '~', text: after === 'own' ? 'Kept as the workspace’s own: it no longer follows Baton’s default' : 'Back to Baton’s default, which the workspace follows from now on' }
  if (move && !member) return row(`${mark === '−' ? 'Stops allowing' : 'Allows'} ${label(move[0])} → ${label(move[1])}`, mark === '+' && !c.untold ? moveRules(c.with, label(move[0]), project) : undefined)
  if (move) {
    const on = (c.moves ?? []).map((k) => k.split('->').map(label).join(' → '))
    if (member === 'coordinator_power') return { mark: '~', ...coordinatorMoveWords(before, after, on.length ? on : [move.map(label).join(' → ')]) }
    const said = ruleChange(member!, before, after, on.length > 1 ? `the ${State.toLowerCase()} it leaves` : label(move[0]), project)
    return on.length > 1 ? { mark: '~', text: `${on.length} moves that share a rule: ${said}`, sub: `On ${listWords(on)}` } : { mark: '~', text: `${label(move[0])} → ${label(move[1])}: ${said}` }
  }
  const rules = c.path === 'agent_rules' ? sectionTexts(before, after) : undefined
  return { mark: '~', text: (c.cut ? undefined : sectionChangeWords(c.path, before, after)) ?? sectionWords(c.path, before, after), ...(rules ? byLine('Agent rules', ...rules) : {}) }
}

/**
 * Whether two configs say the same: their JSON with each object's keys in
 * one order (a config's meaning never rests on key order, and a field
 * cleared and set again adds its key back last).
 */
export function sameConfig(a: Config, b: Config): boolean {
  const sorted = (_: string, v: unknown) => (v && typeof v === 'object' && !Array.isArray(v) ? Object.fromEntries(Object.entries(v).sort(([x], [y]) => (x < y ? -1 : x > y ? 1 : 0))) : v)
  return JSON.stringify(a, sorted) === JSON.stringify(b, sorted)
}

/**
 * What another session saved, from config.validate's changes of the
 * version the draft was read at against the one stored, before and after
 * swapped, and counted as the review counts (2d.md, "How changes are
 * counted"): a state they added is its addition, then each move added with
 * it as a change of its own; a move removed with a state they removed is
 * listed in that state's moves, under the first of its ends in the list,
 * and is not a change of its own; an edit to a rule several moves share
 * keeps its moves. A move added with a state is untold: the check names it
 * without its rule.
 */
export function theirChanges(changes: readonly Change[]): SaidChange[] {
  const swapped: SaidChange[] = changes.flatMap((c) => {
    const { moves, ...rest } = c
    const back = { ...rest, before: c.after, after: c.before }
    const { at, move } = parts(c)
    if (moves && move) return [{ ...back, moves }]
    return [back, ...(moves ?? []).map((k) => ({ path: `${at}moves.${k}`, before: '', after: k, untold: true }))]
  })
  // A state they removed, by key: where its change is in the list.
  const gone = new Map<string, number>()
  swapped.forEach((c, i) => {
    const { at, state, member } = parts(c)
    if (state && !member && !c.after) gone.set(at + state, i)
  })
  const out: SaidChange[] = []
  for (const c of swapped) {
    const { at, move, member } = parts(c)
    const i = move && !member && !c.after ? Math.min(gone.get(at + move[0]) ?? Infinity, gone.get(at + move[1]) ?? Infinity) : Infinity
    if (i === Infinity) out.push(c)
    else swapped[i].moves = [...(swapped[i].moves ?? []), c.before]
  }
  return out
}

/** A save of the workflow by someone else while the draft was open: config.changed in the refusal's events_since. */
export type SavedMeanwhile = { who: string; yours?: boolean; at: number }

/**
 * The saved-meanwhile alert (workflow-editor.html, "a version saved
 * meanwhile"): who saved, when and in which version, and what they changed,
 * from the version the draft was read at to the one stored ("pat saved the
 * workflow while you worked", " (version 13, 10:42): Done’s description
 * changed."). changes is undefined when what changed could not be read.
 */
export function meanwhileWords(o: { saves: readonly SavedMeanwhile[]; version: number; changes: readonly SaidChange[] | undefined; label: Label; clock: (at: number) => string }): { who: string; what: string } {
  const others = [...new Set(o.saves.filter((s) => !s.yours).map((s) => s.who))]
  const yours = o.saves.some((s) => s.yours)
  const names = [...others, ...(yours ? ['you'] : [])]
  const who =
    others.length > 0
      ? `${names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : names[0]} saved the workflow while you worked`
      : yours
        ? 'You saved the workflow elsewhere while you worked'
        : 'Someone saved the workflow while you worked'
  const last = o.saves.reduce((t, s) => Math.max(t, s.at), 0)
  const when = ` (version ${o.version}${last ? `, ${o.clock(last)}` : ''})`
  if (!o.changes) return { who, what: `${when}.` }
  if (o.changes.length === 0) return { who, what: `${when}, with no change to the states, moves or rules.` }
  const said = o.changes.slice(0, 3).map((c) => {
    const { at, state, member } = parts(c)
    const where = ofProjects(c) ? 'in the project workflow: ' : ''
    if (state && member) return `${where}${o.label(state, !!at)}’s ${STATE_SETTING[member] ?? member} changed`
    // A removed state's moves, beneath it in the review, are in its clause here, and a new move's rule; what a new state is made with is not.
    const w = changeWords(state && c.after ? { ...c, with: undefined } : c, o.label)
    if (where) w.text = where + w.text
    return w.sub ? `${w.text}, ${w.sub[0].toLowerCase()}${w.sub.slice(1).replace(/\.$/, '')}` : w.text
  })
  const more = o.changes.length > 3 ? `; and ${o.changes.length - 3} more` : ''
  return { who, what: `${when}: ${said.join('; ')}${more}.` }
}

/**
 * The save's toast (workflow-editor.html, "the confirm, and a workflow
 * saved meanwhile"): "Saved: version 14, on top of pat’s. PA-9 and PA-10
 * are in Doing." The tickets come from the review's effects, the rows the
 * confirm restated, by the state each went to; moved is the save's own
 * count (config.change's remapped), and when the review's count differs
 * from it, the toast says only how many moved.
 */
export function savedWords(o: { version: number; onTopOf?: string; effects: readonly StateEffect[]; moved: number; label: (key: string) => string }): string {
  const head = `Saved: version ${o.version}${o.onTopOf ? `, on top of ${o.onTopOf}` : ''}.`
  if (!o.moved) return head
  const moves = o.effects.filter((e) => e.remapped && e.remap_to)
  if (moves.reduce((a, e) => a + (e.remapped ?? 0), 0) !== o.moved) return `${head} ${plural(o.moved, 'ticket')} moved.`
  const to = new Map<string, { keys: string[]; n: number }>()
  for (const e of moves) {
    const g = to.get(e.remap_to!) ?? { keys: [], n: 0 }
    g.keys.push(...(e.tickets ?? []))
    g.n += e.remapped!
    to.set(e.remap_to!, g)
  }
  const parts = [...to].map(([k, g]) => {
    const more = g.n - g.keys.length
    const which = g.keys.length ? listWords([...g.keys, ...(more > 0 ? [`${more} more`] : [])]) : plural(g.n, 'ticket')
    return `${which} ${g.n === 1 ? 'is' : 'are'} in ${o.label(k)}`
  })
  return `${head} ${parts.join('; ')}.`
}
