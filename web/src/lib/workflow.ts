// What the UI reads from a workspace's workflow config (plan section 5): the
// states, the edges a drag highlights, and the typed inputs a
// required_fields_missing refusal asks for.
import type { Config, Field, State, Target, Transition, Violation } from '../api/types'
import { guard } from './guard'
import { SUMMARY_LABELS, SUMMARY_LIMITS, type SummaryField } from './summary'

const allowedFromEdges = guard('ui_allowed_targets', 'a drag highlights every column, not only those the workflow allows')
const exactFields = guard('ui_missing_fields_exact', 'the missing-fields dialog asks for every field of the config, not exactly the missing ones')
const declaredColumnOrder = guard('ui_table_column_order', "a table field's columns show in the stored rows' key order (sorted by the server), not the config's")
const needsFromServer = guard('ui_board_needs_server', "the board's move picker lists every field the target state requires, from the config, even those the ticket has")
const needsWhenCut = guard('ui_needs_when_cut', 'the missing-fields dialog of a refusal cut to its 1.5 KB envelope asks only for the fields it lists, so the user is refused again with the next batch')
const summaryInMove = guard('ui_move_summary_fields', 'a move refused for a required summary field (summary.goal into ready) asks for nothing, so the user cannot make it from the board or the ticket')
const pathNeedsAll = guard('ui_new_ticket_path_needs', "New ticket in a later state asks only for what that state needs, so a move on the way there is refused for its own state's fields")
const oneOfSets = guard('ui_one_of_sets', "the missing-fields dialog asks for every field of a state's required_one_of sets, not one set (done: merged_revision or result_ref)")
const oneOfWhenCut = guard('ui_needs_one_of_when_cut', "the missing-fields dialog of a cut refusal leaves out next_transitions' needs_one_of, so the move is refused again")
const sendFilled = guard('ui_move_sends_filled', 'a move sends every input of its dialog, an empty one too, so a field of the set left empty is refused as a bad revision or reference')
const waysBack = guard('ui_no_way_back', 'the quiet hours’ row says which active states have no move back to ready, by the server’s rule: a person’s move, or one that needs a reason, is none')
const referenceForm = guard('ui_reference_form', 'a reference field takes any text, so a bad one is refused only by the server')

export function states(cfg: Pick<Config, 'workflow'> | undefined): State[] {
  return cfg?.workflow?.states ?? []
}

/**
 * A state's display name (R31): its label, else its key. The one helper the
 * board, the cards, the move dialog, the ticket and the Dashboard name a state
 * by; the key stays what agents and the API use.
 */
export function stateLabel(cfg: Pick<Config, 'workflow'> | undefined, key: string): string {
  return states(cfg).find((s) => s.name === key)?.label || key
}

/**
 * Names the states of a review by their keys, and with project set the
 * project workflow's steps: as proposed, else as stored for one the change
 * removes. steps is the project workflow in force, for a config that writes
 * none. Two states of one workflow with the same name add their keys.
 */
export function reviewLabel(next: Pick<Config, 'workflow' | 'arc_workflow'>, stored: Pick<Config, 'workflow' | 'arc_workflow'>, steps?: Config['workflow']): (key: string, project?: boolean) => string {
  const read = (...from: (Config['workflow'] | undefined)[]) => {
    const names = new Map<string, string>()
    for (const wf of from) for (const s of wf?.states ?? []) if (!names.has(s.name)) names.set(s.name, s.label || s.name)
    const all = [...names.values()]
    return (key: string) => {
      const shown = names.get(key) ?? key
      return all.filter((x) => x === shown).length > 1 ? `${shown} (${key})` : shown
    }
  }
  const tickets = read(next.workflow, stored.workflow)
  const projects = read(next.arc_workflow, stored.arc_workflow, steps)
  return (key, project) => (project ? projects : tickets)(key)
}

/** A state's display name where the ticket's type is not known: the tickets' workflow's, else the projects'. */
export function eitherStateLabel(cfg: { config: Pick<Config, 'workflow'>; arc_workflow_effective?: Config['workflow'] } | undefined, key: string): string {
  const projects = cfg?.arc_workflow_effective
  return stateLabel(projects && !states(cfg.config).some((s) => s.name === key) ? { workflow: projects } : cfg?.config, key)
}

/** A state's key in words, for a state with no label: "in-progress" reads "In progress". */
export const plainLabel = (state: string) => (state ? state[0].toUpperCase() + state.slice(1).replace(/-/g, ' ') : state)

/** A state's description, as its column's header shows it on hover and focus. */
export function stateDescription(cfg: Config | undefined, key: string): string | undefined {
  return states(cfg).find((s) => s.name === key)?.description || undefined
}

export function transitions(cfg: Config | undefined): Transition[] {
  return cfg?.workflow?.transitions ?? []
}

function fromMatches(t: Transition, state: string): boolean {
  const from = t.from ?? []
  return from.includes(state) || from.includes('*')
}

/** The states a ticket in state may move to, in config order, from the edges. */
export function allowedTargets(cfg: Config | undefined, state: string): string[] {
  const all = states(cfg).map((s) => s.name)
  if (allowedFromEdges.off()) return all.filter((s) => s !== state)
  const to = new Set<string>()
  for (const t of transitions(cfg)) if (fromMatches(t, state) && t.to !== state) to.add(t.to)
  return all.filter((s) => to.has(s))
}

/** An active state that a quiet ticket has no way back from, or one that agents of some roles alone may make. */
export interface NoWayBack {
  /** The active states' keys. */
  from: string[]
  /** The roles whose agents may make the move back; empty when no agent may. */
  roles: string[]
}

/**
 * The active states of the tickets' workflow from which a ticket whose claim
 * ran out does not go back to ready (BAT-D121), by the roles that still may:
 * with no move there that its holder may take itself and that needs no
 * reason, as the server judges it (OwnMoveInto). The states a config's `*`
 * leaves are named one by one there, so `*` is none here.
 */
export function noWayBack(cfg: Pick<Config, 'workflow'> | undefined): NoWayBack[] {
  if (waysBack.off()) return []
  const all = states(cfg)
  const out = new Map<string, NoWayBack>()
  for (const st of all.filter((x) => x.category === 'active')) {
    const back = (cfg?.workflow?.transitions ?? []).filter(
      (t) => (t.from ?? []).includes(st.name) && t.to !== st.name && all.some((x) => x.name === t.to && x.category === 'ready') && !t.guards?.human_only && !t.guards?.requires_reason,
    )
    if (back.some((t) => !t.guards?.allowed_roles?.length)) continue
    const roles = [...new Set(back.flatMap((t) => t.guards?.allowed_roles ?? []))]
    const same = out.get(roles.join())
    if (same) same.from.push(st.name)
    else out.set(roles.join(), { from: [st.name], roles })
  }
  return [...out.values()]
}

/** The edge from one state to another, if the workflow has one. */
export function edge(cfg: Config | undefined, from: string, to: string): Transition | undefined {
  return transitions(cfg).find((t) => t.to === to && fromMatches(t, from))
}

/** Where the edge from one state to another comes in the config's edges; one with none comes last. */
export function edgeOrder(cfg: Config | undefined, from: string, to: string): number {
  const i = transitions(cfg).findIndex((t) => t.to === to && fromMatches(t, from))
  return i < 0 ? Number.MAX_SAFE_INTEGER : i
}

/** A short name for a move: the edge's label, else "Move to <state>". */
export function moveName(cfg: Config | undefined, from: string, to: string): string {
  const e = edge(cfg, from, to)
  const name = stateLabel(cfg, to)
  return e?.label ? `${e.label.charAt(0).toUpperCase()}${e.label.slice(1)} (to ${name})` : `Move to ${name}`
}

/**
 * The moves the config allows from a state, as the board's move picker
 * shows them before the server's next_transitions arrive, in the order of
 * the config's edges, as next_transitions lists them: the first approving
 * edge before the others (slice 2c plan, section 0). A card carries
 * no field values, so the fields a target requires are not listed: the
 * ticket may have them already (the server's list, or its 422, decides).
 * A reason is listed, since an edge that needs one always does.
 */
export function configTargets(cfg: Config | undefined, from: string): Target[] {
  const order = (to: string) => edgeOrder(cfg, from, to)
  return [...allowedTargets(cfg, from)].sort((a, b) => order(a) - order(b)).map((to) => {
    const e = edge(cfg, from, to)
    const needs: string[] = []
    if (needsFromServer.off()) {
      const st = states(cfg).find((x) => x.name === to)
      needs.push(...(st?.required_fields ?? []).filter((f) => !f.startsWith('summary.')).map((f) => `fields.${f}`))
    }
    if (e?.guards?.requires_reason) needs.push('reason')
    const roles = e?.guards?.allowed_roles ?? undefined
    return { to, label: e?.label, human_only: e?.guards?.human_only, roles: roles?.length ? roles : undefined, needs }
  })
}

export function categoryOf(cfg: Pick<Config, 'workflow'> | undefined, state: string): string | undefined {
  return states(cfg).find((s) => s.name === state)?.category
}

/**
 * A move's toast: where the ticket went, then the open questions the move
 * closed with the ticket, or a reopen opened again (R209; the reply's
 * questions). cfg has the workflow the ticket moves by, a project's its own.
 */
export function movedText(cfg: Pick<Config, 'workflow'> | undefined, key: string, to: string, questions?: { count: number } | null): string {
  const moved = `${key} moved to ${stateLabel(cfg, to)}.`
  const n = questions?.count ?? 0
  if (n === 0) return moved
  const cat = categoryOf(cfg, to)
  return cat === 'done' || cat === 'closed'
    ? `${moved} ${n} open ${n === 1 ? 'question' : 'questions'} closed with it.`
    : `${moved} ${n} ${n === 1 ? 'question' : 'questions'} opened again with it.`
}

/** One input the missing-fields dialog shows. */
export interface FieldSpec {
  /** The violation's field: "fields.head_revision", "summary.goal", or "reason". */
  path: string
  /** The ticket field's name ("head_revision"), the summary field's ("goal"), or "reason". */
  name: string
  kind: 'text' | 'revision' | 'table' | 'enum' | 'url' | 'reference' | 'reason' | 'summary'
  max?: number
  columns?: string[]
  values?: string[]
  /** What the refusal said the field must be ("revision: 7 to 40 hex characters"). */
  hint?: string
  humanOnly?: boolean
  /**
   * The target's required_one_of sets this field belongs to, each as the
   * paths it still misses ("fields.merged_revision"): every field of one
   * set is enough. Absent for a field the move needs outright.
   */
  oneOf?: string[][]
}

/** A summary field as a move asks for it: markdown, within its limit (appendix C1). */
export function summarySpec(name: string, hint?: string): FieldSpec | undefined {
  if (!(name in SUMMARY_LIMITS)) return undefined
  return { path: `summary.${name}`, name, kind: 'summary', max: SUMMARY_LIMITS[name as SummaryField], hint }
}

/** "Summary goal": a summary field's label in a move's dialog. */
export function summaryLabel(name: string): string {
  return `Summary ${(SUMMARY_LABELS[name as SummaryField] ?? name).toLowerCase()}`
}

/** The spec of one ticket field, by name. */
export function fieldSpec(cfg: Config | undefined, name: string, hint?: string): FieldSpec {
  if (name === 'reason') return { path: 'reason', name: 'reason', kind: 'reason', max: 200, hint }
  const f: Field | undefined = cfg?.fields?.[name]
  const kind = (['text', 'revision', 'table', 'enum', 'url', 'reference'] as const).find((k) => k === f?.type) ?? 'text'
  return {
    path: `fields.${name}`,
    name,
    kind,
    max: f?.max || undefined,
    columns: f?.columns ?? undefined,
    values: f?.values ?? undefined,
    hint,
    humanOnly: f?.writable_by === 'human',
  }
}

/**
 * The inputs a required_fields_missing refusal asks for: exactly the
 * fields its violations name, typed from the config, each once, in the
 * refusal's order; a summary field (summary.goal into ready, slice 2a) as
 * a summary input, which the move sends as its summary edit.
 */
export function missingFields(cfg: Config | undefined, violations: Violation[] | null | undefined): FieldSpec[] {
  if (exactFields.off()) return Object.keys(cfg?.fields ?? {}).map((n) => fieldSpec(cfg, n))
  const out: FieldSpec[] = []
  const seen = new Set<string>()
  for (const v of violations ?? []) {
    if (v.code !== 'required_fields_missing' || !v.field) continue
    if (v.field.startsWith('summary.')) {
      const sp = summaryInMove.off() ? undefined : summarySpec(v.field.slice('summary.'.length), v.type || v.detail)
      if (sp && !seen.has(sp.path)) {
        seen.add(sp.path)
        out.push(sp)
      }
      continue
    }
    let name: string
    if (v.field === 'reason') name = 'reason'
    else if (v.field.startsWith('fields.')) name = v.field.slice('fields.'.length)
    else continue
    if (seen.has(name)) continue
    seen.add(name)
    const sp = fieldSpec(cfg, name, v.type || v.detail)
    const sets = (v.one_of ?? []).filter((set): set is string[] => !!set?.length)
    if (sets.length && !oneOfSets.off()) sp.oneOf = sets
    out.push(sp)
  }
  return out
}

/**
 * Every field a move to `to` still needs, from ticket.get's
 * next_transitions, for a refusal cut to its 1.5 KB envelope that lists
 * only the fields that fit (slice 1 ruling R14; finding budgets-07): each
 * need ("fields.x" or "reason") typed from the config, with the refusal's
 * hint where it listed the field. Undefined when next_transitions has no
 * such move; with the guard off, only the fields the refusal listed.
 */
export function needsFromNext(
  cfg: Config | undefined,
  next: Target[] | null | undefined,
  to: string,
  violations: Violation[] | null | undefined,
): FieldSpec[] | undefined {
  if (needsWhenCut.off()) return missingFields(cfg, violations)
  const target = (next ?? []).find((t) => t.to === to)
  if (!target) return undefined
  const listed = new Map(missingFields(cfg, violations).map((sp) => [sp.path, sp]))
  const out: FieldSpec[] = []
  for (const n of target.needs ?? []) {
    if (n.startsWith('summary.')) {
      const sp = listed.get(n) ?? summarySpec(n.slice('summary.'.length))
      if (sp) out.push(sp)
      continue
    }
    if (n !== 'reason' && !n.startsWith('fields.')) continue
    out.push(listed.get(n) ?? fieldSpec(cfg, n === 'reason' ? 'reason' : n.slice('fields.'.length)))
  }
  // The target's required_one_of sets the ticket fills none of: each field
  // once, carrying the sets, as a refusal's one_of carries them.
  const sets = (target.needs_one_of ?? []).filter((set): set is string[] => !!set?.length)
  if (sets.length && !oneOfWhenCut.off()) {
    for (const n of sets.flat()) {
      if (!n.startsWith('fields.') || out.some((sp) => sp.path === n)) continue
      const sp = listed.get(n) ?? fieldSpec(cfg, n.slice('fields.'.length))
      out.push(oneOfSets.off() ? sp : { ...sp, oneOf: sets })
    }
  }
  return out
}

/**
 * What a move sends from its dialog's inputs: ticket fields, a reason, and
 * a summary edit. A ticket field left empty is not sent: of a state's field
 * sets one is filled, and an empty revision or reference would be refused.
 */
export function moveExtra(specs: readonly FieldSpec[], values: Record<string, FieldInput>): { fields: Record<string, unknown>; reason?: string; summary: Record<string, string> } {
  const fields: Record<string, unknown> = {}
  const summary: Record<string, string> = {}
  let reason: string | undefined
  for (const sp of specs) {
    const v = inputValue(sp, values[sp.path] ?? emptyInput(sp))
    if (sp.kind === 'reason') reason = v as string
    else if (sp.kind === 'summary') summary[sp.name] = v as string
    else if (sendFilled.off() || !emptyValue(v)) fields[sp.name] = v
  }
  return { fields, reason, summary }
}

/** An input's value holds nothing: no text, or no rows. */
function emptyValue(v: unknown): boolean {
  return v === '' || (Array.isArray(v) && v.length === 0)
}

/** "Merged revision, or Result ref": a field's sets, each set's fields joined by "and". */
export function oneOfWords(sets: readonly (readonly string[])[], name: (path: string) => string): string {
  return sets.map((set) => set.map(name).join(' and ')).join(', or ')
}

/**
 * The dialog's inputs in its order: the fields a move needs outright, then
 * each group of field sets, every set's inputs, "or" drawn between sets.
 */
export function dialogParts(specs: readonly FieldSpec[]): { plain: FieldSpec[]; groups: { key: string; sets: FieldSpec[][] }[] } {
  const plain = specs.filter((sp) => !sp.oneOf)
  const groups: { key: string; sets: FieldSpec[][] }[] = []
  for (const sp of specs) {
    if (!sp.oneOf) continue
    const key = JSON.stringify(sp.oneOf)
    if (groups.some((g) => g.key === key)) continue
    const sets = sp.oneOf.map((set) => set.flatMap((p) => specs.filter((x) => x.path === p && x.oneOf && JSON.stringify(x.oneOf) === key))).filter((set) => set.length > 0)
    groups.push({ key, sets })
  }
  return { plain, groups }
}

/**
 * Each input's message, by path, "" when it may be sent. A field the move
 * needs outright is checked as checkInput checks it. A field of a group of
 * sets is checked only when filled; when no set of its group is filled and
 * sound, an empty one names the sets.
 */
export function checkInputs(specs: readonly FieldSpec[], values: Record<string, FieldInput>, name: (path: string) => string): Record<string, string> {
  const out: Record<string, string> = {}
  const value = (sp: FieldSpec) => values[sp.path] ?? emptyInput(sp)
  const empty = (sp: FieldSpec) => emptyValue(inputValue(sp, value(sp)))
  const sound = (p: string) => specs.some((sp) => sp.path === p && !empty(sp) && checkInput(sp, value(sp)) === '')
  for (const sp of specs) {
    if (!sp.oneOf || !empty(sp)) {
      out[sp.path] = checkInput(sp, value(sp))
      continue
    }
    const met = sp.oneOf.some((set) => set.every(sound))
    out[sp.path] = met ? '' : `One set is enough: ${oneOfWords(sp.oneOf, name)}.`
  }
  return out
}

/** A table field's rows as the inputs hold them. */
export type TableRows = Record<string, string>[]

/** A field's input value, as the dialog and forms hold it. */
export type FieldInput = string | TableRows

/** An empty input for a spec. */
export function emptyInput(spec: FieldSpec): FieldInput {
  if (spec.kind === 'table') return [Object.fromEntries((spec.columns ?? []).map((c) => [c, '']))]
  return ''
}

/** Whether an input holds words of a person's own: not a value picked from a list. */
export function holdsWords(spec: FieldSpec, v: FieldInput | undefined): boolean {
  if (!v || spec.kind === 'enum') return false
  return typeof v === 'string' ? v.trim() !== '' : v.some((r) => Object.values(r).some((c) => c.trim() !== ''))
}

/**
 * Checks an input before it is sent; the server checks again. Returns a
 * message, or "" when the value may be sent.
 */
export function checkInput(spec: FieldSpec, v: FieldInput): string {
  if (spec.kind === 'table') {
    const rows = (v as TableRows).filter((r) => Object.values(r).some((c) => c.trim() !== ''))
    if (rows.length === 0) return 'Fill in at least one row.'
    if (rows.length > 50) return 'At most 50 rows.'
    return ''
  }
  const s = (v as string).trim()
  if (s === '') return 'Required.'
  if (spec.max && [...s].length > spec.max) return `At most ${spec.max} characters.`
  if (spec.kind === 'revision' && !/^[0-9a-fA-F]{7,40}$/.test(s)) return '7 to 40 hexadecimal characters.'
  if (spec.kind === 'url' && !/^https?:\/\/\S+$/i.test(s)) return 'An http or https URL.'
  if (spec.kind === 'reference' && !referenceForm.off()) return referenceProblem(s)
  if (spec.kind === 'enum' && spec.values && !spec.values.includes(s)) return `One of ${spec.values.join(', ')}.`
  return ''
}

/**
 * A reference's form, as the server checks it (R208): an http or https
 * address of at most 2,000 characters, or a tag name of at most 100
 * letters, digits, . _ - and /, which a revision and an entry or
 * attachment id (e_…, at_…) also are. "" when it is one.
 */
export function referenceProblem(s: string): string {
  if (/^https?:\/\//i.test(s)) {
    let host = ''
    try {
      host = new URL(s).hostname
    } catch {
      host = ''
    }
    if (!host || /\s/.test(s)) return 'An http or https address with a host.'
    return [...s].length > 2000 ? 'An address of at most 2,000 characters.' : ''
  }
  if (!/^[A-Za-z0-9._/-]+$/.test(s)) return 'A revision, an http or https address, an entry or attachment id (e_…, at_…), or a tag name of letters, digits, . _ - /.'
  return s.length > 100 ? 'A tag name of at most 100 characters.' : ''
}

/** The value a field input sends: trimmed text, or the non-empty table rows. */
export function inputValue(spec: FieldSpec, v: FieldInput): unknown {
  if (spec.kind === 'table') return (v as TableRows).filter((r) => Object.values(r).some((c) => c.trim() !== ''))
  return (v as string).trim()
}

/** A field's stored value as text, for the ticket page. */
export function valueText(v: unknown): string {
  if (v === null || v === undefined) return ''
  if (typeof v === 'string') return v
  if (typeof v === 'number' || typeof v === 'boolean') return String(v)
  return JSON.stringify(v)
}

/**
 * The columns to show for a table field's stored rows: the config's
 * columns, in the config's order, then any other key the rows hold. The
 * server stores rows as canonical JSON, whose keys are sorted, so the
 * rows' own key order is not the config's.
 */
export function tableColumns(declared: readonly string[] | null | undefined, rows: readonly unknown[]): string[] {
  const keys = [...new Set(rows.flatMap((r) => (r && typeof r === 'object' ? Object.keys(r as object) : [])))]
  if (declaredColumnOrder.off()) return keys
  const cols = [...(declared ?? [])]
  for (const k of keys) if (!cols.includes(k)) cols.push(k)
  return cols
}

/** Whether a state is finished: its category is done or closed. */
export function isFinished(cfg: Pick<Config, 'workflow'> | undefined, state: string): boolean {
  const c = categoryOf(cfg, state)
  return c === 'done' || c === 'closed'
}

/**
 * The states a new ticket can be made in (R121b): the first state, and
 * every open state the workflow reaches from it through open states only,
 * in config order. A finished state is never one.
 */
export function startStates(cfg: Config | undefined): string[] {
  const initial = cfg?.workflow?.initial
  if (!initial) return []
  return states(cfg)
    .map((x) => x.name)
    .filter((st) => st === initial || (!isFinished(cfg, st) && pathTo(cfg, st) !== undefined))
}

/**
 * The moves a new ticket makes from the first state to `to`: the shortest
 * way through open states, each edge taken in config order. [] for the
 * first state itself; undefined when the workflow has no such way.
 */
export function pathTo(cfg: Config | undefined, to: string): string[] | undefined {
  const initial = cfg?.workflow?.initial
  if (!initial) return undefined
  if (to === initial) return []
  const prev = new Map<string, string>([[initial, '']])
  const queue = [initial]
  while (queue.length) {
    const at = queue.shift()!
    for (const next of allowedTargets(cfg, at)) {
      if (prev.has(next) || isFinished(cfg, next)) continue
      prev.set(next, at)
      if (next === to) {
        const out: string[] = []
        for (let st = to; st !== initial; st = prev.get(st)!) out.unshift(st)
        return out
      }
      queue.push(next)
    }
  }
  return undefined
}

/** What a new ticket needs to be made in a state: its fields, whether a goal, and whether a reason. */
export interface StartNeeds {
  /** Ticket fields, by name, in the order the states ask for them. */
  fields: string[]
  /** A summary field a state on the way requires (goal, into ready). */
  summary: string[]
  /** An edge on the way asks for a reason. */
  reason: boolean
}

/**
 * Everything the moves to `to` need, gathered from every state on the way
 * and the first state itself, so the form asks once and every move then
 * goes through (R121b, R94). With the guard off, only the target's own.
 */
export function startNeeds(cfg: Config | undefined, to: string): StartNeeds {
  const initial = cfg?.workflow?.initial ?? ''
  const path = pathTo(cfg, to) ?? []
  const walk = pathNeedsAll.off() ? [to] : [initial, ...path]
  const fields: string[] = []
  const summary: string[] = []
  for (const st of walk) {
    for (const f of states(cfg).find((x) => x.name === st)?.required_fields ?? []) {
      if (f.startsWith('summary.')) {
        const name = f.slice('summary.'.length)
        if (!summary.includes(name)) summary.push(name)
      } else if (!fields.includes(f)) fields.push(f)
    }
  }
  let reason = false
  let from = initial
  for (const st of path) {
    if (edge(cfg, from, st)?.guards?.requires_reason) reason = true
    from = st
  }
  return { fields, summary, reason }
}
