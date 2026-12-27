// A move's rules, a state's settings and a config's sections in words: one
// table for the rule's dialog and for every review of a change, so a person
// reads a rule there in the words they set it with (BAT-298). Two values
// that differ never read the same.
import type { components } from '../api/schema'
import { ABSENT } from './absent'
import { isChange, lineChanges, type DiffChange } from './diff'
import { plural } from './format'
import { duration } from './limits'
import { listWords } from './rebase'

type Guards = components['schemas']['Guards']
type NoOpen = components['schemas']['NoOpen']
type Setting = components['schemas']['Setting']

/** Names a state by its key; with project set, a step of the project workflow. */
export type Label = (key: string, project?: boolean) => string

/** The kinds of wait "No open waits" covers when it is ticked. */
export const WAIT_KINDS = ['ticket', 'decision', 'question', 'approval', 'actor', 'role', 'external']

/** Each rule in the dialog's words; the ones that carry a value take it, and from names the state the move leaves. */
export const RULE = {
  human_only: 'Human only',
  allowed_roles: 'Roles that may make it',
  requires_reason: 'A reason, given with the move',
  requires_claim: (project?: boolean) => (project ? 'A claim on the project, for an agent' : 'A claim on the ticket, for an agent'),
  requires_summary_edit: (from: string) => `The summary edited since it entered ${from}`,
  requires_handoff: 'A hand-off written',
  settle_items: 'The mover’s own open items settled',
  review_by_other: 'A review by someone other than who did the work',
  no_open_waits: (kinds: readonly string[] = WAIT_KINDS) => `No open waits${same(kinds, WAIT_KINDS) ? '' : ` of these kinds: ${names(kinds)}`} (a person may move anyway, on the record)`,
  no_open: {
    findings: (severities: readonly string[] = ['blocker', 'major']) => `No open findings: ${names(severities)}`,
    items: (rule: unknown = true) => `Every item done or dropped${rule === 'unverified' ? ', each done one with its evidence' : ''}`,
    questions: 'No open questions',
  },
} satisfies Record<Exclude<keyof Guards, 'no_open'>, unknown> & { no_open: Record<keyof NoOpen, unknown> }

/** Who a review rule asks for, in the words of the dialog's two choices. */
export const REVIEW_BY = { session: 'By another session', other: 'By another person or agent' }

export function same(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b)
}

const lower = (s: string) => s.slice(0, 1).toLowerCase() + s.slice(1)

/** A name as written, in quotes when it would read as something else: "none", a number, two names. */
function name(v: string): string {
  return /^[\p{L}\p{N}…_][\p{L}\p{N}\p{M}…_.:/’+-]*( [\p{L}\p{N}\p{M}…_.:/’+-]+)*$/u.test(v) && !/(^| )(and|none|not set|true|false)( |$)|^\d+$|[.:]( |$)/.test(v) ? v : JSON.stringify(v)
}

const names = (xs: readonly string[]) => listWords(xs.map(name))

/** A text as written, or "none"; one that says "none" itself, or has an arrow as a change has, in quotes. */
export function textWords(v: string | undefined): string {
  if (!v) return 'none'
  return /^(none|".*")$|^[^\n]*→[^\n]*$/s.test(v) ? JSON.stringify(v) : v
}

const ENDS = /[.:;,→“”"\n]|^\s|\s$/

/** A name with the page's own words after it, in quotes when it has a mark that would end it there, so it never reads as one of them (BAT-298). */
export const bounded = (v: string) => (ENDS.test(v) ? JSON.stringify(v) : v)

/** The same for a text of sentences: its lines and quotes as written, no quote in it one that would close it. */
const prose = (v: string) => (ENDS.test(v) ? `“${v.replace(/[“”]/g, '"')}”` : v)

/**
 * A text with each character a reader does not see, or that turns the line
 * around (controls, bidirectional marks, zero-width ones, blank letters,
 * Unicode's own line and paragraph breaks),
 * drawn as its code: [U+202E]. The two joiners stay, as in a workspace's
 * name: emoji and some scripts need them.
 */
export const seen = (v: string) => v.replace(/(?![\n\t\u200c\u200d]|\r\n)[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\u115f\u1160\u3164\uffa0\u2800]/gu, (c) => `[U+${c.codePointAt(0)!.toString(16).toUpperCase().padStart(4, '0')}]`)

/** A text's two sides, each as written; with line breaks each side starts a line. */
export function textChange(before: string | undefined, after: string | undefined): string {
  const lines = /\n/.test(`${before ?? ''}${after ?? ''}`)
  return `${lines ? '\n' : ' '}${textWords(before)}${lines ? '\n→ ' : ' → '}${textWords(after)}`
}

/**
 * A text's change line by line, as the kit's Diff draws it. Where the
 * server left out what both sides share at an end ("…"), so do the rows:
 * how many lines that is, they do not know.
 */
export function textLines(before: string, after: string): DiffChange[] {
  const of = (v: string) => (v ? v.split(/\r?\n/) : [])
  const rows = lineChanges(of(before), of(after))
  const from = before.startsWith('…') ? rows.findIndex(isChange) : 0
  const to = before.endsWith('…') ? rows.findLastIndex(isChange) + 1 : rows.length
  return rows.slice(Math.max(from, 0), to || rows.length)
}

/**
 * What changed in a list: "adds triager; takes away lead". Its whole new
 * order is said when the new entries are not simply at its end; "…" stands
 * for entries both sides share.
 */
export function listChange(before: readonly string[], after: readonly string[], none = 'none'): string {
  if (!before.length || !after.length) return `${before.length ? names(before) : none} → ${after.length ? names(after) : none}`
  const adds = after.filter((x) => !before.includes(x))
  const drops = before.filter((x) => !after.includes(x))
  const plain = [...before.filter((x) => after.includes(x)), ...adds]
  return [adds.length ? `adds ${names(adds)}` : '', drops.length ? `takes away ${names(drops)}` : '', same(plain, after) ? '' : `in the order ${after.map(name).join(', ')}`].filter(Boolean).join('; ')
}

/** JSON as the server sends a rule or a section; undefined for none, and for a value cut short. */
function read(v: string | undefined): unknown {
  try {
    return v ? JSON.parse(v) : undefined
  } catch {
    return undefined
  }
}

/** JSON cut short to fit the page, as text: with no escapes in it. */
const asCut = (v: string) => v.replace(/\\n/g, '\n').replace(/\\(["\\])/g, '$1')

/** A section that is a text, both sides, '' for none; undefined where one is not a text, or was cut short. */
export function sectionTexts(before: string, after: string): [string, string] | undefined {
  const [a, b] = [before, after].map((v) => (v ? read(v) : ''))
  return typeof a === 'string' && typeof b === 'string' ? [a, b] : undefined
}

/** A rule's value as the dialog's lines that are ticked for it. */
function lines(guard: string, v: unknown, from: string, project?: boolean): string[] {
  if (v === undefined || v === false) return []
  switch (guard) {
    case 'human_only':
    case 'requires_reason':
    case 'requires_handoff':
    case 'settle_items':
      return [RULE[guard]]
    case 'requires_claim':
      return [RULE.requires_claim(project)]
    case 'requires_summary_edit':
      return [RULE.requires_summary_edit(from)]
    case 'review_by_other':
      return [`${RULE.review_by_other}: ${lower(v === 'session' ? REVIEW_BY.session : REVIEW_BY.other)}`]
    case 'no_open_waits':
      return [RULE.no_open_waits(v as string[])]
    case 'no_open': {
      const no = v as NoOpen
      return [no.findings?.length ? RULE.no_open.findings(no.findings) : '', no.items ? RULE.no_open.items(no.items) : '', no.questions ? RULE.no_open.questions : ''].filter(Boolean)
    }
  }
  return [`${plain(guard)}: ${valueWords(v)}`]
}

/** A move's rule changed, by its member: "adds “Human only”", "roles that may make it: takes away lead". */
export function ruleChange(member: string, before: string, after: string, from: string, project?: boolean): string {
  if (member === 'label') return `label${textChange(before, after)}`
  const guard = member.replace(/^guards\./, '')
  const [a, b] = [read(before), read(after)]
  // Cut short to fit the page: as sent.
  if ((before && a === undefined) || (after && b === undefined)) return `${plain(guard)} ${before || 'none'} → ${after || 'none'}`
  if (guard === 'allowed_roles') return `${lower(RULE.allowed_roles)}: ${listChange((a as string[]) ?? [], (b as string[]) ?? [], 'any')}`
  const [was, is] = [lines(guard, a, from, project), lines(guard, b, from, project)]
  const said = (verb: string, xs: string[]) => (xs.length ? `${verb} ${listWords(xs.map((x) => `“${x}”`))}` : '')
  return [said('adds', is.filter((x) => !was.includes(x))), said('drops', was.filter((x) => !is.includes(x)))].filter(Boolean).join('; ')
}

/** Whether a move's rule changed takes one of the dialog's lines away, or its limit to some roles; one cut short may. */
export function ruleDrops(member: string, before: string, after: string): boolean {
  const guard = member.replace(/^guards\./, '')
  const [a, b] = [read(before), read(after)]
  if ((before && a === undefined) || (after && b === undefined)) return true
  if (guard === 'allowed_roles') return !!(a as string[] | undefined)?.length && !(b as string[] | undefined)?.length
  const is = lines(guard, b, '')
  return lines(guard, a, '').some((x) => !is.includes(x))
}

/** Whether a move limited to some roles may be made by one more, or by any. */
export function rolesGained(before: string, after: string): boolean {
  const [a, b] = [read(before) as string[] | undefined, read(after) as string[] | undefined]
  return !!before && (!b?.length || b.some((x) => !a?.includes(x)))
}

/** What a move is allowed with, beneath its row, in the dialog's two parts; a move with no rule says who may make it. */
export function moveRules(made: readonly Setting[] | null | undefined, from: string, project?: boolean): string {
  const of = (n: string) => made?.find((x) => x.name === n)?.value ?? ''
  const label = of('label') ? `Label: ${bounded(textWords(of('label')))}.` : ''
  const roles = read(of('guards.allowed_roles')) as string[] | undefined
  const who = [...lines('human_only', read(of('guards.human_only')), from), roles?.length ? `${RULE.allowed_roles}: ${names(roles)}` : '']
  const before = (made ?? []).filter((x) => x.name.startsWith('guards.') && !/\.(human_only|allowed_roles)$/.test(x.name)).flatMap((x) => {
    const v = read(x.value)
    return v === undefined ? [`${plain(x.name.slice(7))}: ${x.value}`] : lines(x.name.slice(7), v, from, project)
  })
  const whom = who.filter(Boolean)
  // A move that asks something first and limits no one says so: what it needs is not who may make it.
  if (!whom.length && before.length) whom.push(project ? 'The projects permission decides who makes it' : 'Anyone who may move tickets can make it')
  const said = [whom.join('; '), before.length ? `Before it moves: ${before.join('; ')}` : ''].filter(Boolean)
  if (!said.length) said.push(project ? 'No rules of its own: the projects permission decides who makes it' : 'No rules: anyone who may move tickets can make it')
  return [label, ...said.map((x) => `${x}.`)].filter(Boolean).join(' ')
}

/** A state's setting in words: "display name", "WIP limit". */
export const STATE_SETTING: Record<string, string> = { label: 'display name', description: 'description', category: 'category', awaits_human: 'awaits a human', approve_to: 'Approve', approvers: 'approved by', required_fields: 'required fields', required_one_of: 'field sets', wip: 'WIP limit' }

const approvers = (v: string) => (v === 'arcs' ? 'the projects approvers' : textWords(v))
const fields = (v: string) => (v ? v.split(', ') : [])

/** A state's setting changed: "required fields adds goal". */
export function stateChange(member: string, before: string, after: string, label: (key: string) => string): string {
  const what = STATE_SETTING[member] ?? plain(member)
  if (member === 'awaits_human') return after === 'true' ? 'now awaits a human' : 'no longer awaits a human'
  if (member === 'approve_to') return !after ? `no longer has an Approve, which led to ${label(before)}` : before ? `Approve leads to ${label(after)}, not ${label(before)}` : `now has an Approve, which leads to ${label(after)}`
  if (member === 'approvers') return `${what} ${approvers(before)} → ${approvers(after)}`
  if (member === 'required_fields') return `${what} ${listChange(fields(before), fields(after))}`
  return `${what}${textChange(before, after)}`
}

/** Whether a state's setting changed takes a rule away: it no longer awaits a human, says who approves or requires a field. */
export function stateDrops(member: string, before: string, after: string): boolean {
  if (member === 'awaits_human') return after !== 'true'
  if (member === 'required_fields') return fields(before).some((f) => !fields(after).includes(f))
  return (member === 'approvers' || member === 'required_one_of') && !after
}

/** What a state is added with, beneath its row: its place, then each setting. shown is the name its row has. */
export function stateMade(made: readonly Setting[] | null | undefined, shown: string, key: string, label: (key: string) => string): string | undefined {
  if (!made?.length) return undefined
  return made
    .flatMap(({ name: n, value: v }) => {
      if (n === 'after') return [v ? `After ${label(v)}` : 'First']
      if (n === 'label') return v === shown && v !== key ? [] : [`Display name: ${bounded(v)}`]
      if (n === 'awaits_human') return ['Awaits a human']
      if (n === 'approvers') return [`Approved by ${approvers(v)}`]
      if (n === 'required_fields') return [`Required fields: ${names(fields(v))}`]
      const what = STATE_SETTING[n] ?? plain(n)
      return [`${what[0].toUpperCase()}${what.slice(1)}: ${n === 'required_one_of' ? v : n === 'description' ? prose(v) : bounded(v)}`]
    })
    .map((x) => `${x}.`)
    .join(' ')
}

// The config's other sections, each by its JSON.

/** A member's name in words: "decision kinds". */
const plain = (key: string) => (/^[a-z]+(_[a-z]+)*$/.test(key) ? key.replace(/_/g, ' ') : name(key))

const SECTION: Record<string, string> = { agents_may_shape: 'Agents shape projects', agents_may_save_docs: 'Agents may save changes to documents', answers_need_web: 'Answers need the web', behind_check_after_h: 'Hours before a ticket that did not move gets a Check row', pickup: 'Time an agent has to pick up', arc_type: 'The project type’s name', design_type: 'The document type’s name', arc_finished: 'When a project finishes' }

type Obj = Record<string, unknown>
const isObj = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v)
const named = (v: unknown): v is (Obj & { name: string })[] => Array.isArray(v) && v.length > 0 && v.every((x) => x === '…' || (isObj(x) && typeof x.name === 'string'))
const texts = (v: unknown): v is string[] => Array.isArray(v) && v.every((x) => typeof x === 'string')

/** A value whole: "enum, values: a and b". */
function valueWords(v: unknown): string {
  if (v === undefined) return 'not set'
  if (typeof v === 'string') return name(v)
  if (texts(v)) return v.length ? names(v) : 'none'
  if (Array.isArray(v)) return v.map(valueWords).join(', ')
  if (isObj(v)) return `(${Object.entries(v).map(([k, x]) => `${plain(k)}: ${valueWords(x)}`).join('; ')})`
  return String(v)
}

/** What holds at a path of the config: its value, a length of time in words, or, with none, the default that holds then. */
function holds(path: string, v: unknown): string {
  if (v === undefined) return path in ABSENT ? `${holds(path, ABSENT[path])} (the default)` : 'not set'
  return typeof v === 'number' && /_s$|\.(min_deadline|ratification_stands_after)$/.test(path) ? duration(v) : valueWords(v)
}

function differences(at: string, a: unknown, b: unknown, path: string): string[] {
  if (same(a, b)) return []
  const say = (what: string) => [at ? `${at} ${what}` : what]
  if (named(a) && named(b)) {
    const key = (x: Obj | string) => (typeof x === 'string' ? x : (x.name as string))
    const out = listChange(a.map(key), b.map(key))
    const rows = b.flatMap((y) => {
      const x = a.find((z) => key(z) === key(y))
      if (typeof y === 'string') return []
      return x ? differences([at, name(y.name)].filter(Boolean).join(' '), x, y, path) : [`${name(y.name)}: ${valueWords(y)}`]
    })
    return [...(same(a.map(key), b.map(key)) ? [] : say(out)), ...rows]
  }
  if (texts(a) && texts(b)) return say(listChange(a, b))
  if ((isObj(a) || a === undefined) && (isObj(b) || b === undefined) && (at === '' || path === 'coordinators.powers')) return Object.keys({ ...a, ...b }).sort().flatMap((k) => differences([at, plain(k).replace(/ s$/, '')].filter(Boolean).join(' '), a?.[k], b?.[k], `${path}.${k}`))
  if (isObj(a) && isObj(b)) return Object.keys({ ...a, ...b }).sort().flatMap((k) => differences(`${at} ${plain(k)}`, a[k], b[k], `${path}.${k}`))
  return say(`${holds(path, a)} → ${holds(path, b)}`)
}

/** A section of the config changed: "Labels: adds returns", "Fields: size max 40 → 80". */
export function sectionWords(path: string, before: string, after: string): string {
  const head = SECTION[path] ?? plain(path).replace(/^./, (c) => c.toUpperCase())
  const [a, b] = [read(before), read(after)]
  if ((before && a === undefined) || (after && b === undefined)) return `${head}: ${asCut(before) || 'none'} → ${asCut(after) || 'none'}`
  if ((typeof a === 'string' || a === undefined) && (typeof b === 'string' || b === undefined) && !ABSENT[path]) return `${head}:${textChange(a, b)}`
  const said = differences('', a, b, path)
  return `${head}: ${said.length ? said.join('; ') : `${valueWords(a)} → ${valueWords(b)}`}`
}

/** What a page could not list, said where it is missing: "3 more warnings are not listed here." */
export function unlisted(n: number | undefined, one: string): string | undefined {
  return n ? `${plural(n, one)} ${n === 1 ? 'is' : 'are'} not listed here.` : undefined
}
