// The Config page's cards (R391): one card per group of settings, in the
// order drawn, each with its value in one line. A card's form edits a copy
// of the config it read and changes only its own keys (withCard), so a key
// no card shows is sent back as it was read. A problem the server names by
// its path (labels[4], limits.workspace) is placed on the card and the row
// it names (placeOf); one in a key no card edits shows above the cards.
// Every function is pure.
import type { Config, DecisionKind, Field, Violation } from '../api/types'
import { coordinatorsSummary, type MemberLike } from './coordinators'
import { SEED_KINDS } from './decisions'
import { plural } from './format'
import { projectWords } from './problem'

export type CardId = 'workflow' | 'capacity' | 'labels' | 'types' | 'fields' | 'agents' | 'coordinators' | 'review' | 'decisions' | 'findings' | 'files' | 'names'

/** Approve by review's setting with every list written out (BAT-249). */
export interface AbrSettings {
  on: boolean
  types: string[]
  priorities: string[]
  exclude_labels: string[]
  reviewer_roles: string[]
}

/**
 * A config's Approve by review, its defaults when absent: off, normal and
 * low of the priorities the config declares, security excluded, any
 * reviewer. Present, a list it leaves out is empty, which covers every one.
 */
export function abrSettings(cfg: Pick<Config, 'approve_by_review' | 'priorities'>): AbrSettings {
  const a = cfg.approve_by_review
  if (!a) return { on: false, types: [], priorities: (cfg.priorities ?? []).filter((p) => p === 'normal' || p === 'low'), exclude_labels: ['security'], reviewer_roles: [] }
  return { on: !!a.on, types: a.types ?? [], priorities: a.priorities ?? [], exclude_labels: a.exclude_labels ?? [], reviewer_roles: a.reviewer_roles ?? [] }
}

/** Approve by review's line on its card: "Off: a person approves every ticket", or what it covers. */
export function abrSummary(cfg: Pick<Config, 'approve_by_review' | 'priorities'>): string {
  const a = abrSettings(cfg)
  if (!a.on) return 'Off: a person approves every ticket'
  const types = a.types.length ? a.types.join(', ') : 'every type'
  const pri = a.priorities.length ? `at ${a.priorities.join(', ')}` : 'at every priority'
  const never = a.exclude_labels.length ? `; never with ${a.exclude_labels.join(', ')}` : ''
  const who = a.reviewer_roles.length ? `; reviews by ${a.reviewer_roles.join(', ')}` : ''
  return `On: ${types} ${pri}${never}${who}`
}

/** The cards in the order drawn, each with its name. */
export const CARDS: readonly { id: CardId; name: string }[] = [
  { id: 'workflow', name: 'Workflow' },
  { id: 'capacity', name: 'Capacity' },
  { id: 'labels', name: 'Labels' },
  { id: 'types', name: 'Types and priorities' },
  { id: 'fields', name: 'Fields' },
  { id: 'agents', name: 'Agents and claims' },
  { id: 'coordinators', name: 'Coordinators' },
  { id: 'review', name: 'Approve by review' },
  { id: 'decisions', name: 'Decisions' },
  { id: 'findings', name: 'Findings' },
  { id: 'files', name: 'Files and templates' },
  { id: 'names', name: 'Names' },
]

/** A new workspace's default role for new agents, and what a config naming none reads as. */
export const DEFAULT_ROLE = 'implementer'

/** A workspace's default role for new agents: its config's default_role, DEFAULT_ROLE when it names none; '' with no config read. */
export const defaultRoleOf = (c: { default_role?: string } | null | undefined) => (c ? c.default_role || DEFAULT_ROLE : '')

/** The keys each card's form writes; a dotted path names a nested key. */
export const CARD_KEYS: Readonly<Record<CardId, readonly string[]>> = {
  workflow: [],
  capacity: ['limits.workspace', 'arc_finished', 'fold_steps'],
  labels: ['labels'],
  types: ['types', 'priorities'],
  fields: ['fields', 'human_only_fields'],
  agents: [
    'default_role',
    'agent_rules',
    'agent_checks',
    'assign_on_claim',
    'agents_may_shape',
    'agents_may_save_docs',
    'flow_checks',
    'claim_moves',
    'release_moves_back',
    'timings.quiet_hours',
    'behind_check_after_h.not_moved',
    'behind_check_after_h.said_done',
    'done_words',
  ],
  coordinators: ['coordinators'],
  review: ['approve_by_review'],
  decisions: ['decision_kinds', 'raise_rules', 'answers_need_web', 'others_may_answer'],
  findings: ['severities', 'grants.finding_decline'],
  files: ['attachments.quota_bytes', 'attachments.unlinted_binaries', 'templates.editors'],
  names: ['arc_type', 'design_type'],
}

/** What a page's hash opens: a card, the JSON, or nothing. #authority opens Decisions. */
export function openOfHash(hash: string): CardId | 'json' | undefined {
  const h = hash.replace(/^#/, '')
  if (h === 'json') return 'json'
  if (h === 'authority') return 'decisions'
  return CARDS.some((c) => c.id === h && c.id !== 'workflow') ? (h as CardId) : undefined
}

type Obj = Record<string, unknown>
const isObj = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v)

function getPath(o: Obj, path: string): unknown {
  let v: unknown = o
  for (const k of path.split('.')) v = isObj(v) ? v[k] : undefined
  return v
}

function setPath(o: Obj, path: string, value: unknown): void {
  const ks = path.split('.')
  const last = ks.pop()!
  let at = o
  const trail: [Obj, string][] = []
  for (const k of ks) {
    if (!isObj(at[k])) {
      if (value === undefined) return
      at[k] = {}
    }
    trail.push([at, k])
    at = at[k] as Obj
  }
  if (value !== undefined) {
    at[last] = structuredClone(value)
    return
  }
  // Nothing to remove leaves the config as read, an empty object too.
  if (!(last in at)) return
  delete at[last]
  // An object the removal left empty goes too, as setLimit leaves none.
  for (let i = trail.length - 1; i >= 0; i--) {
    const [parent, k] = trail[i]
    if (isObj(parent[k]) && Object.keys(parent[k] as Obj).length === 0) delete parent[k]
    else break
  }
}

/**
 * The config to send: the one read, with only the card's keys taken from
 * the card's draft. Every other key, one this page knows or not, stays as
 * it was read.
 */
export function withCard(read: Config, draft: Config, card: CardId): Config {
  const next = structuredClone(read) as unknown as Obj
  for (const path of CARD_KEYS[card]) setPath(next, path, getPath(draft as unknown as Obj, path))
  return next as unknown as Config
}

/** "bug, chore, docs, +1": the first n, then how many more. */
export function listWords(xs: readonly string[], n = 3): string {
  return xs.length > n ? `${xs.slice(0, n).join(', ')}, +${xs.length - n}` : xs.join(', ')
}

const GIB = 1 << 30
const MIB = 1 << 20

/** The files quota in words: "10 GiB", "512 MiB", else bytes. */
export function quotaWords(bytes: number): string {
  if (bytes > 0 && bytes % GIB === 0) return `${bytes / GIB} GiB`
  if (bytes > 0 && bytes % MIB === 0) return `${bytes / MIB} MiB`
  return plural(bytes, 'byte')
}

/** Bytes in the quota's units, as the Files card says them: "9.3 GiB", "10 GiB", "512 MiB", "860 bytes". */
export function binaryWords(n: number): string {
  if (n < 1024) return plural(n, 'byte')
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  let v = n / 1024
  let u = 0
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024
    u++
  }
  return `${v >= 100 ? Math.round(v) : Math.round(v * 10) / 10} ${units[u]}`
}

/** The files quota as the field shows it, in GiB; '' when the config sets none (10 GiB). */
export function quotaText(bytes: number | undefined): string {
  if (bytes === undefined) return ''
  return String(Math.round((bytes / GIB) * 1000) / 1000)
}

/** What the quota field holds, in bytes: undefined when empty (the default), NaN when not a number of GiB. */
export function parseQuota(text: string): number | undefined {
  const t = text.trim()
  if (!t) return undefined
  if (!/^\d+(\.\d+)?$/.test(t)) return NaN
  return Math.round(Number(t) * GIB)
}

/** The quota when the config sets none: 10 GiB. */
export const DEFAULT_QUOTA = 10 * GIB

/** The most characters of a workspace's agent rules (R297). */
export const AGENT_RULES_MAX = 2000

/** The rules in agent_rules: its list items, or none. */
function ruleCount(text: string | undefined): number {
  return (text ?? '').split('\n').filter((l) => /^\s*([-*]|\d+\.)\s/.test(l)).length
}

/** What the summaries read besides the config: arcs in Now, from the focus. */
export interface SummaryFacts {
  /** focus.now_max: 3 when unset; undefined until the focus is read. */
  nowMax?: number
  /** The workspace's members, once read: the Coordinators line counts the agents its roles name. */
  members?: readonly MemberLike[]
}

/** A Goes to or Weighs in entry as the Decisions line says it: a role by its label (role:designer is designer). */
function bareRole(x: string): string {
  return x.startsWith('role:') ? x.slice(5) : x
}

/** "lead and designer", "sam, writer and lead", "a, b, c and 2 more". */
function andWords(xs: readonly string[]): string {
  if (xs.length > 4) return `${xs.slice(0, 3).join(', ')} and ${xs.length - 3} more`
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}

/**
 * A decision kind that names who decides it and who weighs in, in the Decisions card's line (BAT-184, option 3):
 * "design: lead and designer decide; sam weighs in". The deciders are its Goes to and its roles; one asked to
 * decide is never asked to weigh in too, as the raise skips them.
 */
function audienceWords(kind: string, deciders: readonly string[], weighs: readonly string[]): string {
  const d = [...new Set(deciders)]
  const w = [...new Set(weighs)].filter((x) => !d.includes(x))
  const parts = [d.length ? `${andWords(d)} ${d.length === 1 ? 'decides' : 'decide'}` : '', w.length ? `${andWords(w)} ${w.length === 1 ? 'weighs in' : 'weigh in'}` : '']
  return `${kind}: ${parts.filter(Boolean).join('; ')}`
}

/**
 * The Decisions card's line, longest first, for the card to show the first its width holds whole (FitLine): each
 * kind with its own audience said whole; then the first said whole and how many more have their own, or the one that
 * has its own named; with none on its own, the leading role groups and how many roles more; then only how many have
 * their own and how many go by role. Each line is shorter than the one before: a step as long or longer is left out.
 */
export function decisionsLines(cfg: Config): string[] {
  const kinds = cfg.decision_kinds ?? []
  const held = new Map<string, string[]>()
  const own: string[] = []
  const ownNames: string[] = []
  // A kind's roles, and the roles its answerable_by names (role:x).
  for (const k of kinds) {
    const roles = [...((k as { roles?: string[] | null }).roles ?? []), ...(k.answerable_by ?? []).filter((a) => a.startsWith('role:')).map((a) => a.slice(5))]
    // A kind with Goes to or Weighs in is said on its own: who decides it and who weighs in.
    if (k.goes_to?.length || k.weighs_in?.length) {
      own.push(audienceWords(k.name, [...(k.goes_to ?? []).map(bareRole), ...roles], (k.weighs_in ?? []).map(bareRole)))
      ownNames.push(k.name)
    } else for (const r of new Set(roles)) held.set(r, [...(held.get(r) ?? []), k.name])
  }
  // A kind with its own audience leads the line, and the role groups then say only how many kinds they hold.
  const byRoleKinds = new Set([...held.values()].flat()).size
  const byRole = !own.length ? [...held].map(([r, ks]) => `${r}: ${ks.join(', ')}`) : byRoleKinds ? [`${byRoleKinds} more by role`] : []
  const counted = [...(own.length ? [`${own.length} with ${own.length === 1 ? 'its' : 'their'} own audience`] : []), ...(byRoleKinds ? [`${byRoleKinds} ${own.length ? 'more ' : ''}by role`] : [])]
  const others = cfg.others_may_answer === false ? 'only the one asked answers' : 'others may answer'
  const head = kinds.length ? plural(kinds.length, 'kind') : 'The default kinds'
  const lines = [[head, ...own, ...byRole, others]]
  if (own.length > 1) lines.push([head, own[0], `${own.length - 1} more with ${own.length === 2 ? 'its' : 'their'} own audience`, ...byRole, others])
  if (own.length === 1) lines.push([head, `${ownNames[0]} has its own audience`, ...byRole, others])
  // "owner: reversal, product-direction · 2 more roles": the first role groups, one fewer each step.
  for (let n = byRole.length - 1; !own.length && n > 0; n--) lines.push([head, ...byRole.slice(0, n), `${byRole.length - n} more ${byRole.length - n === 1 ? 'role' : 'roles'}`, others])
  lines.push([head, ...counted, others])
  const out: string[] = []
  for (const l of lines.map((x) => x.join(' · '))) if (!out.length || l.length < out[out.length - 1].length) out.push(l)
  return out
}

/** A card's value in one line; Decisions' is the longest of decisionsLines. */
export function summaryOf(card: CardId, cfg: Config, facts: SummaryFacts = {}): string {
  switch (card) {
    case 'workflow': {
      const wf = cfg.workflow
      const moves = wf?.transitions ?? []
      const review = moves.some((t) => !!t.guards?.review_by_other)
      return `${plural(wf?.states?.length ?? 0, 'state')}, ${plural(moves.length, 'move')}${review ? '; a review needs someone else' : ''}; project workflow: ${cfg.arc_workflow ? 'its own' : 'the default'}`
    }
    case 'capacity': {
      const cap = cfg.limits?.workspace
      const agents = `agents at once: ${cap ? cap : 'no limit'}`
      const up = cfg.arc_finished === 'move_up' ? '; Next’s first moves up when a project finishes' : ''
      if (facts.nowMax === undefined) return agents.charAt(0).toUpperCase() + agents.slice(1) + up
      return `${plural(facts.nowMax || 3, 'project')} in Now; ${agents}${up}`
    }
    case 'labels':
      return cfg.labels?.length ? listWords(cfg.labels) : 'No labels'
    case 'types':
      return `Types: ${(cfg.types ?? []).join(', ') || 'none'} · Priorities: ${(cfg.priorities ?? []).join(', ') || 'none'}`
    case 'fields': {
      // A field only people write has writable_by human; human_only_fields
      // names the ticket attributes only people change.
      const defs = cfg.fields ?? {}
      const names = Object.keys(defs)
      const people = names.filter((n) => defs[n]?.writable_by === 'human').length
      const attrs = (cfg.human_only_fields ?? []).filter((a) => ATTRIBUTES.includes(a))
      const head = names.length ? `${plural(names.length, 'field')}: ${listWords(names, 2)}` : 'No fields'
      return [head, ...(people ? [`${people} only people write`] : []), ...(attrs.length ? [`only people change ${attrs.join(', ')}`] : [])].join('; ')
    }
    case 'agents': {
      const n = ruleCount(cfg.agent_rules)
      const rules = n ? plural(n, 'agent rule') : cfg.agent_rules?.trim() ? 'Agent rules written' : 'No agent rules'
      return `${rules}; checks ${cfg.agent_checks ?? 'warn'}; assign on claim: ${cfg.assign_on_claim === false ? 'off' : 'on'}${cfg.agents_may_shape ? '; agents shape projects' : ''}${cfg.agents_may_save_docs ? '; agents save documents' : ''}`
    }
    case 'coordinators':
      return coordinatorsSummary(cfg, facts.members)
    case 'review':
      return abrSummary(cfg)
    case 'decisions':
      return decisionsLines(cfg)[0]
    case 'findings': {
      const decline = cfg.grants?.finding_decline ?? []
      return `Severities: ${cfg.severities?.length ? listWords(cfg.severities, 4) : 'the default'}; who may decline: ${decline.length ? decline.join(', ') : 'the default'}`
    }
    case 'files': {
      const a = cfg.attachments
      return `Files up to ${quotaWords(a?.quota_bytes ?? DEFAULT_QUOTA)}; ${a?.unlinted_binaries ? 'unlinted files accepted' : 'unlinted files refused'}; ${cfg.templates?.editors === 'admins' ? 'admins' : 'members'} edit templates`
    }
    case 'names':
      return `Projects are “${cfg.arc_type || 'arc'}”, designs “${cfg.design_type || 'design'}”`
  }
}

/** Where a problem the server names belongs: its card (none for a key no card edits), the key, and a list's row. */
export interface Place {
  card?: CardId
  /** The top key, or limits.workspace and the other dotted keys a card owns. */
  key: string
  /** The row of a list the path names: labels[4] is 4. */
  index?: number
}

const TOP: Readonly<Record<string, CardId>> = {
  workflow: 'workflow',
  columns: 'workflow',
  arc_workflow: 'workflow',
  timings: 'workflow',
  labels: 'labels',
  types: 'types',
  priorities: 'types',
  fields: 'fields',
  human_only_fields: 'fields',
  coordinators: 'coordinators',
  default_role: 'agents',
  agent_rules: 'agents',
  agent_checks: 'agents',
  assign_on_claim: 'agents',
  agents_may_shape: 'agents',
  agents_may_save_docs: 'agents',
  decision_kinds: 'decisions',
  raise_rules: 'decisions',
  answers_need_web: 'decisions',
  others_may_answer: 'decisions',
  severities: 'findings',
  attachments: 'files',
  templates: 'files',
  arc_type: 'names',
  design_type: 'names',
}

/** The card and row a problem's path names. */
export function placeOf(field: string | undefined): Place {
  const f = field ?? ''
  const m = /^([A-Za-z_]+)(?:\[(\d+)\])?/.exec(f)
  const top = m?.[1] ?? ''
  const index = m?.[2] !== undefined ? Number(m[2]) : undefined
  if (top === 'limits') return f.startsWith('limits.workspace') ? { card: 'capacity', key: 'limits.workspace' } : { card: 'workflow', key: 'limits' }
  if (top === 'grants') {
    if (f.startsWith('grants.finding_decline')) {
      const row = /^grants\.finding_decline\[(\d+)\]/.exec(f)?.[1]
      return { card: 'findings', key: 'grants.finding_decline', ...(row !== undefined ? { index: Number(row) } : {}) }
    }
    return f.startsWith('grants.claim_takeover') ? { card: 'workflow', key: 'grants.claim_takeover' } : { key: 'grants' }
  }
  if (f.startsWith('timings.quiet_hours')) return { card: 'agents', key: 'timings.quiet_hours' }
  if (top === 'attachments' || top === 'templates') {
    const key = /^[a-z_]+\.[a-z_]+/.exec(f)?.[0] ?? top
    return { card: 'files', key }
  }
  return { card: TOP[top], key: top, ...(index !== undefined ? { index } : {}) }
}

/**
 * A card's problems, and those in keys its form does not edit (shown above
 * the cards). With the config read and the card's draft, the Fields card
 * also takes a workflow's required field that names a field the draft
 * removes: the removal is what the save was refused for.
 */
export function splitProblems(violations: readonly Violation[], card: CardId, edit?: { read: Config; draft: Config }): { mine: Violation[]; elsewhere: Violation[] } {
  const mine: Violation[] = []
  const elsewhere: Violation[] = []
  for (const v of violations) {
    let ours = placeOf(v.field).card === card
    if (!ours && card === 'fields' && edit) {
      const ref = requiredRef(v.field, edit.read)
      ours = !!ref && !!edit.read.fields?.[ref.name] && !edit.draft.fields?.[ref.name]
    }
    ;(ours ? mine : elsewhere).push(v)
  }
  return { mine, elsewhere }
}

/** The field types a definition takes. */
export const FIELD_TYPES = ['text', 'revision', 'table', 'enum', 'url', 'reference'] as const
/** A text field's limit when it gives none, and the largest it may give. */
export const TEXT_MAX = 4000
export const TEXT_MAX_LIMIT = 16384
/** The ticket attributes human_only_fields names, besides fields. */
export const ATTRIBUTES: readonly string[] = ['title', 'type', 'priority', 'labels', 'assignees']
/** The finding severities of a config that names none, most severe first. */
export const DEFAULT_SEVERITIES: readonly string[] = ['blocker', 'major', 'minor', 'nit']

/** The key a type takes besides its type: a text's max, an enum's values, a table's columns. */
const TYPE_KEY: Readonly<Record<string, 'max' | 'values' | 'columns'>> = { text: 'max', enum: 'values', table: 'columns' }

/**
 * A field given another type: the limits the new type does not take go;
 * the one it takes comes back from the definition as read, when that had
 * this type. Every other key stays.
 */
export function retype(cur: Field, type: string, read?: Field): Field {
  const next: Obj = { ...cur, type }
  const k = TYPE_KEY[type]
  for (const x of ['max', 'values', 'columns']) if (x !== k) delete next[x]
  if (k && next[k] === undefined && read?.type === type && read[k] !== undefined) next[k] = structuredClone(read[k])
  return next as Field
}

/** JSON with each object's keys in order, so a definition rebuilt reads as the same. */
function stable(v: unknown): string {
  return JSON.stringify(v, (_k, x: unknown) => (isObj(x) ? Object.fromEntries(Object.keys(x).sort().map((k) => [k, x[k]])) : x))
}

/** The changes between two sets of field definitions: one for each field added, removed or changed. */
export function fieldChanges(before: Record<string, unknown> | null | undefined, after: Record<string, unknown> | null | undefined): number {
  const a = before ?? {}
  const b = after ?? {}
  return [...new Set([...Object.keys(a), ...Object.keys(b)])].filter((n) => stable(a[n]) !== stable(b[n])).length
}

/** A path that names a field a workflow's state requires: the field, the state as the page names it, and whether it is the arc workflow's. */
function requiredRef(path: string | undefined, read: Config): { name: string; state: string; arc: boolean } | undefined {
  const m = /^(arc_workflow|workflow)\.states\[(\d+)\]\.(?:required_fields\[(\d+)\]|required_one_of\[(\d+)\]\[(\d+)\])$/.exec(path ?? '')
  if (!m) return undefined
  const st = (m[1] === 'arc_workflow' ? read.arc_workflow : read.workflow)?.states?.[Number(m[2])]
  const name = m[3] !== undefined ? st?.required_fields?.[Number(m[3])] : st?.required_one_of?.[Number(m[4])]?.[Number(m[5])]
  return st && name ? { name, state: st.label || st.name, arc: m[1] === 'arc_workflow' } : undefined
}

/** “a”, “a” and “b”, or “a”, “b”, and “c”. */
function quoted(xs: readonly string[]): string {
  const q = xs.map((x) => `“${x}”`)
  return q.length < 3 ? q.join(' and ') : `${q.slice(0, -1).join(', ')}, and ${q[q.length - 1]}`
}

/**
 * The Fields card's problems: on a field's row (fields.<name>, or a
 * workflow's required field the save would leave undefined, worded with
 * the states that require it), on the attributes (human_only_fields), or
 * on the card. A field's name may hold a dot: the longest name read or
 * drafted that starts the path is the one meant.
 */
export function fieldProblems(mine: readonly Violation[], read: Config, draft: Config = read): { byField: Map<string, string[]>; attrs: string[]; card: string[] } {
  const byField = new Map<string, string[]>()
  const attrs: string[] = []
  const card: string[] = []
  const names = [...new Set([...Object.keys(read.fields ?? {}), ...Object.keys(draft.fields ?? {})])].sort((a, b) => b.length - a.length)
  const where = new Map<string, { ticket: string[]; arc: string[] }>()
  const put = (name: string, words: string) => byField.set(name, [...(byField.get(name) ?? []), words])
  for (const v of mine) {
    const f = v.field ?? ''
    const ref = requiredRef(f, read)
    if (ref) {
      const w = where.get(ref.name) ?? { ticket: [], arc: [] }
      const list = ref.arc ? w.arc : w.ticket
      if (!list.includes(ref.state)) list.push(ref.state)
      where.set(ref.name, w)
    } else if (f.startsWith('fields.')) {
      const rest = f.slice('fields.'.length)
      put(names.find((n) => rest === n || rest.startsWith(`${n}.`)) ?? rest.split('.')[0], sentence(projectWords(v.detail) || v.code))
    } else if (f.startsWith('human_only_fields')) attrs.push(sentence(projectWords(v.detail) || v.code))
    else card.push(sentence(projectWords(v.detail) || v.code))
  }
  for (const [name, w] of where) {
    const parts = [
      ...(w.ticket.length ? [`the state${w.ticket.length > 1 ? 's' : ''} ${quoted(w.ticket)}`] : []),
      ...(w.arc.length ? [`the project state${w.arc.length > 1 ? 's' : ''} ${quoted(w.arc)}`] : []),
    ]
    const many = w.ticket.length + w.arc.length > 1
    put(name, `Required in ${parts.join(', and in ')}. Take it out of ${many ? 'their' : 'its'} required fields in the workflow editor first.`)
  }
  return { byField, attrs, card }
}

/** A card's problems by key and row: "labels" -> row 4 -> its words; a problem with no row under -1. */
export function problemsByRow(violations: readonly Violation[]): Map<string, Map<number, string[]>> {
  const out = new Map<string, Map<number, string[]>>()
  for (const v of violations) {
    const p = placeOf(v.field)
    const rows = out.get(p.key) ?? new Map<number, string[]>()
    const i = p.index ?? -1
    rows.set(i, [...(rows.get(i) ?? []), sentence(projectWords(v.detail) || v.code)])
    out.set(p.key, rows)
  }
  return out
}

/** A problem's words as a sentence: first letter up, a full stop. */
export function sentence(text: string): string {
  const t = text.trim()
  if (!t) return t
  const s = t.charAt(0).toUpperCase() + t.slice(1)
  return /[.!?]$/.test(s) ? s : `${s}.`
}

/**
 * The changes between two lists of decision kinds, by name: one for each
 * kind added, removed or changed. A list that is absent is the seed, as
 * the server reads it.
 */
export function kindChanges(before: readonly DecisionKind[] | null | undefined, after: readonly DecisionKind[] | null | undefined): number {
  const byName = (ks: readonly DecisionKind[] | null | undefined) => Object.fromEntries((ks?.length ? ks : SEED_KINDS).map((k) => [k.name, k]))
  return fieldChanges(byName(before), byName(after))
}

/**
 * The Decisions card's problems: on a kind's row (decision_kinds[i] by the
 * list the save sent, or decision_kinds whole by the kind its words
 * quote, when that kind is a row); on the raise rules; on a switch by its
 * key; else on the card.
 */
export function kindProblems(mine: readonly Violation[], read: Config, draft: Config = read): { byKind: Map<string, string[]>; raise: string[]; keys: Map<string, string[]>; card: string[] } {
  const byKind = new Map<string, string[]>()
  const keys = new Map<string, string[]>()
  const raise: string[] = []
  const card: string[] = []
  const sent = draft.decision_kinds ?? read.decision_kinds ?? []
  const rows = new Set([...(read.decision_kinds?.length ? read.decision_kinds : SEED_KINDS), ...sent].map((k) => k.name))
  const put = (m: Map<string, string[]>, k: string, words: string) => m.set(k, [...(m.get(k) ?? []), words])
  for (const v of mine) {
    const f = v.field ?? ''
    const words = sentence(projectWords(v.detail) || v.code)
    const at = /^decision_kinds\[(\d+)\]/.exec(f)
    const quotedKind = /the kind "([^"]+)"/.exec(v.detail ?? '')?.[1]
    if (at && sent[Number(at[1])]) put(byKind, sent[Number(at[1])].name, words)
    else if (f === 'decision_kinds' && quotedKind && rows.has(quotedKind)) put(byKind, quotedKind, words)
    else if (f.startsWith('raise_rules')) raise.push(words)
    else if (f === 'answers_need_web' || f === 'others_may_answer') put(keys, f, words)
    else card.push(words)
  }
  return { byKind, raise, keys, card }
}

/** config.validate's warning that a change lowers the human-only floor (R398). */
export const FLOOR_LOWERED = 'floor_lowered'

/** The floor_lowered warnings of a config.validate answer. */
export const floorOf = (warnings: readonly Violation[] | null | undefined): Violation[] => (warnings ?? []).filter((w) => w.code === FLOOR_LOWERED)

/** The floor lowerings no proposal makes, by path: the server's personOnly (internal/proposal/floor.go). */
const PERSON_ONLY = ['similar.agents_may_merge', 'agents_may_shape', 'approve_by_review', 'coordinators']

/** The floor confirm's last line: whether an agent could propose what the save lowers (R444). */
export function floorNote(asked: readonly Violation[]): string {
  const personOnly = asked.some((v) => PERSON_ONLY.some((p) => v.field === p || v.field?.startsWith(`${p}.`)))
  return personOnly
    ? 'A person may still make this change; an agent could not propose it.'
    : 'A person may still make this change. An agent may propose it only on its own, with a reason, for an admin to approve.'
}

/** config.validate's warning that agents_may_shape is on and the arc workflow has no move from idea to to-shape. */
export const SHAPE_MOVE_MISSING = 'shape_move_missing'

/** The shape_move_missing warnings of a config.validate answer. */
export const shapeOf = (warnings: readonly Violation[] | null | undefined): Violation[] => (warnings ?? []).filter((w) => w.code === SHAPE_MOVE_MISSING)

/**
 * The floor_lowered warnings by the row each names: the name after prefix
 * (decision_kinds., fields., moves.), the longest of names that is the
 * rest or starts it before a dot, so a name may hold one; the others
 * under rest.
 */
export function floorByRow(floor: readonly Violation[], prefix: string, names: readonly string[]): { byRow: Map<string, string[]>; rest: Violation[] } {
  const byRow = new Map<string, string[]>()
  const rest: Violation[] = []
  const longest = [...names].sort((a, b) => b.length - a.length)
  for (const v of floor) {
    const f = v.field ?? ''
    const tail = f.startsWith(prefix) ? f.slice(prefix.length) : undefined
    const name = tail === undefined ? undefined : longest.find((n) => tail === n || tail.startsWith(`${n}.`))
    if (name === undefined) rest.push(v)
    else byRow.set(name, [...(byRow.get(name) ?? []), v.detail ?? v.code])
  }
  return { byRow, rest }
}
