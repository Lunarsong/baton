// Typed entries as the ticket page shows and writes them (design 7.2, 7.3;
// slice 2a plan, sections 2 and 6): the composer's types and their fields,
// what a draft needs before it is sent, the stream with collapsed runs
// grouped, why an entry collapsed, the filter chips, and which of an
// entry's moves the viewer may make.
import type { Confidence, EntryAppendBody, EntryMove, EntryRow, EntryType, EntryView, EvidenceRef, MemberView, WhoCan } from '../api/types'
import { dayClock } from './format'
import { guard } from './guard'
import { AUTOMATIC } from '../ui/picker/types'
import { parseEvidence, verifiedFix, verifiedWithoutEvidence } from './summary'

const groupRuns = guard('ui_collapsed_runs', 'three or more collapsed entries in a row show as separate lines, not as one group')
const movesForViewer = guard('ui_entry_moves_allowed', "an entry's menu offers every move its state allows, also to someone the server would refuse")
const typeFields = guard('ui_entry_type_fields', "an entry is sent with every type's fields, not only its own, and is refused")
const candidatesGuard = guard('ui_entry_move_candidates', "an entry's move form offers entries the server refuses: an older or withdrawn entry as what resolved a finding, a note as what supersedes an open finding, the asker's own reply as the answer")
const answerToMe = guard('ui_answer_to_me', "the composer starts as an answer to any open question: the writer's own, or one that asks someone else")
const replyTarget = guard('ui_reply_target', 'a Reply does not say what it answers: its note is sent without the entry')
const threadAnswers = guard('ui_thread_answers', 'an answered question collapses to a line though its answer is in the timeline, and nothing leads from the question to its answer')

/** An entry body's limit: 16,384 bytes of UTF-8 (slice 2a plan, ruling 10). */
export const ENTRY_BODY_MAX = 16384

/** The types the composer offers, in its order; answer and correction come from Reply and Correct. */
export const COMPOSER_TYPES = ['note', 'status', 'question', 'evidence', 'finding', 'handoff'] as const
export type ComposerType = (typeof COMPOSER_TYPES)[number] | 'answer' | 'correction'

export const TYPE_LABELS: Record<string, string> = {
  note: 'Note',
  status: 'Status',
  question: 'Question',
  evidence: 'Evidence',
  finding: 'Finding',
  handoff: 'Hand-off',
  answer: 'Answer',
  correction: 'Correction',
  decision: 'Decision',
  review: 'Review',
}

export const CONFIDENCES: Confidence[] = ['verified', 'inferred', 'assumed']

/** Everything the composer's inputs hold, for any type. */
export interface EntryDraft {
  type: ComposerType
  body: string
  confidence: Confidence | ''
  /** One evidence reference a line: a web address, an entry id or an attachment id. */
  evidence: string
  evidence_key: string
  addressee: string
  severity: string
  at: string
  stopped_at: string
  /** One next step a line, at most 4. */
  next: string
  branch: string
  head: string
  /** One path in the repository a line. */
  paths: string
  /** The entry a correction corrects or an answer answers. */
  target: string
  /** The entry a note replies to (Reply, BAT-78). It stays while another type is chosen, which sends none. */
  reply: string
}

export function emptyDraft(type: ComposerType, target = '', reply = ''): EntryDraft {
  return { type, body: '', confidence: '', evidence: '', evidence_key: '', addressee: '', severity: '', at: '', stopped_at: '', next: '', branch: '', head: '', paths: '', target, reply }
}

/** Bytes of UTF-8, as the server counts an entry body. */
export function bytes(s: string): number {
  return new TextEncoder().encode(s).length
}

const lines = (s: string) =>
  s
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)

/** Problems to fix before the entry is sent, by input; empty when it may be sent. */
export function checkEntry(d: EntryDraft): Partial<Record<keyof EntryDraft, string>> {
  const out: Partial<Record<keyof EntryDraft, string>> = {}
  if (d.type !== 'handoff' && d.body.trim() === '') out.body = 'Write the entry.'
  const over = bytes(d.body) - ENTRY_BODY_MAX
  if (over > 0) out.body = `${over} bytes over the limit of 16,384 bytes.`
  const ev = parseEvidence(d.evidence)
  if (ev.length > 10) out.evidence = 'At most 10 references.'
  const bad = ev.find((r) => r.url !== undefined && !/^https?:\/\/[!-~]+$/.test(r.url))
  if (bad) out.evidence = `Not a web address, an entry id or an attachment id: ${bad.url}`
  if (verifiedWithoutEvidence(d.confidence, ev.length)) out.evidence = verifiedFix
  switch (d.type) {
    case 'evidence':
      if (!/^[A-Za-z0-9._:-]{1,128}$/.test(d.evidence_key.trim())) out.evidence_key = 'A key of letters, digits and . _ : - (at most 128), such as checkout-runs.'
      break
    case 'question':
      // Automatic leaves whom to ask to the server (BAT-225).
      if (d.addressee !== AUTOMATIC && !/^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$/.test(d.addressee.trim())) out.addressee = 'Choose whom to ask.'
      break
    case 'finding':
      if (d.severity.trim() === '') out.severity = 'Choose a severity.'
      if ([...d.at].length > 200) out.at = 'At most 200 characters.'
      break
    case 'handoff': {
      if (d.stopped_at.trim() === '') out.stopped_at = 'Say where the work stopped.'
      else if ([...d.stopped_at].length > 400) out.stopped_at = 'At most 400 characters.'
      const next = lines(d.next)
      if (next.length > 4) out.next = 'At most 4 next steps.'
      else if (next.some((n) => [...n].length > 150)) out.next = 'Each next step at most 150 characters.'
      if (bytes(JSON.stringify(work(d) ?? {})) > 300) out.paths = 'The branch, head and paths come to more than 300 bytes.'
      break
    }
    case 'answer':
    case 'correction':
      if (!d.target) out.target = 'Choose the entry.'
      break
  }
  return out
}

function work(d: EntryDraft) {
  const w: { branch?: string; head?: string; paths?: string[] } = {}
  if (d.branch.trim()) w.branch = d.branch.trim()
  if (d.head.trim()) w.head = d.head.trim()
  const p = lines(d.paths)
  if (p.length) w.paths = p
  return Object.keys(w).length ? w : undefined
}

/** The entry.append body for a draft: its type's own fields only, under fields. */
export function appendBody(d: EntryDraft): Omit<EntryAppendBody, 'idempotency_key'> {
  const body: Omit<EntryAppendBody, 'idempotency_key'> = { type: d.type as EntryType }
  if (d.body.trim()) body.body = d.body
  if (d.confidence) body.confidence = d.confidence
  const ev: EvidenceRef[] = parseEvidence(d.evidence)
  if (ev.length) body.evidence = ev
  const all = {
    evidence_key: d.evidence_key.trim() || undefined,
    addressee: d.addressee === AUTOMATIC ? undefined : d.addressee.trim() || undefined,
    assign: d.addressee === AUTOMATIC ? ('auto' as const) : undefined,
    severity: d.severity.trim() || undefined,
    at: d.at.trim() || undefined,
    stopped_at: d.stopped_at.trim() || undefined,
    next: lines(d.next).length ? lines(d.next) : undefined,
    work: work(d),
    target: (d.type === 'note' ? !replyTarget.off() && d.reply : d.target) || undefined,
  }
  const own: Record<ComposerType, (keyof typeof all)[]> = {
    note: ['target'],
    status: [],
    evidence: ['evidence_key'],
    question: ['addressee', 'assign'],
    finding: ['severity', 'at'],
    handoff: ['stopped_at', 'next', 'work'],
    answer: ['target'],
    correction: ['target'],
  }
  const keep = typeFields.off() ? (Object.keys(all) as (keyof typeof all)[]) : own[d.type]
  const fields = Object.fromEntries(keep.filter((k) => all[k] !== undefined).map((k) => [k, all[k]]))
  if (Object.keys(fields).length) body.fields = fields
  return body
}

/** Whether a row has collapsed to one line: it carries why. */
export function collapsed(r: EntryRow): boolean {
  return !!r.why
}

export type StreamItem = { kind: 'entry'; row: EntryRow } | { kind: 'run'; rows: EntryRow[]; id: string }

/** The stream, in its order, with each run of three or more collapsed entries as one group. */
export function groupStream(rows: readonly EntryRow[], isCollapsed: (r: EntryRow) => boolean = collapsed): StreamItem[] {
  const out: StreamItem[] = []
  let run: EntryRow[] = []
  const flush = () => {
    if (run.length >= 3 && !groupRuns.off()) out.push({ kind: 'run', rows: run, id: `run:${run[0].id}` })
    else for (const row of run) out.push({ kind: 'entry', row })
    run = []
  }
  for (const r of rows) {
    if (isCollapsed(r)) run.push(r)
    else {
      flush()
      out.push({ kind: 'entry', row: r })
    }
  }
  flush()
  return out
}

/** "3 superseded, 1 withdrawn": a group's reasons, counted. */
export function runText(rows: readonly EntryRow[]): string {
  const n = new Map<string, number>()
  for (const r of rows) {
    const k = whyWord(r.why?.reason)
    n.set(k, (n.get(k) ?? 0) + 1)
  }
  return [...n.entries()].map(([k, v]) => `${v} ${k}`).join(', ')
}

function whyWord(reason: string | undefined): string {
  switch (reason) {
    case 'closed':
      return 'closed with the ticket'
    case 'before_handoff':
      return 'before the last hand-off'
    case 'aged':
      return 'older than 14 days'
    case 'reply':
      return 'replies to a closed question'
    default:
      return reason ?? 'collapsed'
  }
}

/** Why an entry collapsed, in words; the entry that collapsed it is linked beside. stateName names a ticket's state. */
export function whyText(r: Pick<EntryRow, 'why'>, now = Date.now(), stateName: (key: string) => string = (k) => k): string {
  const w = r.why
  if (!w) return ''
  const by = w.actor ? ` by ${w.actor}` : ''
  switch (w.reason) {
    case 'superseded':
      return w.by ? 'superseded by' : `superseded${by}`
    case 'corrected':
      return 'corrected by'
    case 'answered':
      return w.by ? 'answered by' : `answered${by}`
    case 'closed':
      // A question closed with its ticket (R209): who moved the ticket,
      // to which state, and when.
      return `${w.actor ? `closed with the ticket when ${w.actor} moved it${w.state ? ` to ${stateName(w.state)}` : ''}` : 'closed with the ticket'} · ${dayClock(w.at, now)}`
    case 'resolved':
      return `resolved${by}`
    case 'declined':
      return `declined${by}`
    case 'withdrawn':
      return `withdrawn${by}`
    case 'reply':
      return 'a reply to a question already closed'
    case 'before_handoff':
      return 'older than the last hand-off'
    case 'aged':
      return 'older than 14 days'
    case 'overridden':
      return w.by ? 'overridden by' : `overridden${by}`
    case 'reclassified':
      return `reclassified${by}: its answer is out of force`
    default:
      return String(w.reason)
  }
}

/**
 * An answered question's line (replies-mark.html): the entry that answered
 * it by its author, type and time ("impl-2’s note of 13:24"), when the
 * stream holds it, and who marked it and when ("marked by lead, 14:22"),
 * unless that is the entry's own author; each time with its day when not
 * today ("Tue 14:22", "22 Oct"), as dayClock says it.
 */
export function answeredBy(r: Pick<EntryRow, 'why'>, by: Pick<EntryRow, 'author' | 'type' | 'created_at'> | undefined, now = Date.now()): { name?: string; marked?: string } {
  const w = r.why
  if (w?.reason !== 'answered') return {}
  return {
    name: by ? `${by.author}’s ${(TYPE_LABELS[by.type] ?? by.type).toLowerCase()} of ${dayClock(by.created_at, now)}` : undefined,
    marked: w.actor && w.actor !== by?.author ? `marked by ${w.actor}, ${dayClock(w.at, now)}` : undefined,
  }
}

/**
 * The questions the stream's entries answered, by the answering entry's id:
 * each answered question names what answered it (a note marked as its
 * answer, or an answer), so that entry's head reads "answers lead’s
 * question of 13:20".
 */
export function answeredQuestions(rows: readonly EntryRow[]): Map<string, EntryRow> {
  const m = new Map<string, EntryRow>()
  for (const q of rows) if (q.type === 'question' && q.why?.reason === 'answered' && q.why.by) m.set(q.why.by, q)
  return m
}

/** The stream's filters (slice 2a plan, section 6): the chips. */
export interface EntryFilters {
  types: string[]
  state: 'all' | 'current' | 'collapsed' | 'open' | 'resolved' | 'declined' | 'withdrawn' | 'superseded' | 'answered' | 'closed'
  author_kind: '' | 'human' | 'agent'
  confidence: '' | Confidence
}

export const NO_FILTERS: EntryFilters = { types: [], state: 'all', author_kind: '', confidence: '' }

export function filtersOn(f: EntryFilters): number {
  return (f.types.length ? 1 : 0) + (f.state !== 'all' ? 1 : 0) + (f.author_kind ? 1 : 0) + (f.confidence ? 1 : 0)
}

/** entry.list's query for the filters. The stream shows collapsed entries too, so its default is all. */
export function filterQuery(f: EntryFilters, cursor?: string) {
  return {
    type: f.types.length ? (f.types as EntryType[]) : undefined,
    state: f.state,
    author_kind: f.author_kind || undefined,
    confidence: f.confidence || undefined,
    cursor,
    limit: 20,
  }
}

/** The viewer, as an entry's who_can is matched against. */
export interface Viewer {
  handle: string
  access?: string
  roles: readonly string[]
}

/**
 * Whether the viewer, a human in a web session, may make a move, by its
 * who_can (entry.get's moves): a union of the actors it names, the
 * roles it names, and a class of caller given by kind and access together
 * (resolve: access admin, member or agent; decline and supersede: any
 * human, besides the author; withdraw and accepting an answer: the author
 * alone). The server decides; this only keeps the menu to what it would
 * accept.
 */
export function mayMake(w: WhoCan | undefined, me: Viewer): boolean {
  if (movesForViewer.off() || !w) return true
  if ((w.actors ?? []).includes(me.handle)) return true
  if ((w.roles ?? []).some((r) => me.roles.includes(r))) return true
  const kind = !w.kind || w.kind === 'human'
  const access = !w.access?.length || (!!me.access && w.access.includes(me.access))
  return !!(w.kind || w.access?.length) && kind && access
}

/** The entry a move names, as the move form offers it: by id, type, state, sequence number and author. */
export type Candidate = Pick<EntryRow, 'id' | 'type' | 'state' | 'seq' | 'author' | 'target'>

/** Whether r is the viewer's own note that replies to an entry other than question: it answers that entry, so nothing offers it to mark question answered (BAT-78). */
export function aimedElsewhere(r: Candidate, question: string, viewer: string): boolean {
  return r.type === 'note' && r.author === viewer && !!r.target && r.target !== question
}

/**
 * The entries a move may name, of the rows loaded (the review of slice
 * 2a): a resolution, an entry newer than the finding that was not
 * withdrawn; a superseder, any newer entry, but for an open finding or
 * question only a newer one of its type that was not withdrawn (a
 * restatement); what answered a question, any entry written since it, of
 * any type, by anyone but its asker, that was not withdrawn (R209 item 2,
 * D60 B). The server decides; this keeps the form to what it accepts.
 */
export function moveCandidates(to: EntryMove['to'], e: Candidate, rows: readonly Candidate[]): Candidate[] {
  const newer = rows.filter((r) => r.id !== e.id && r.seq > e.seq)
  if (candidatesGuard.off()) return to === 'superseded' ? newer : rows.filter((r) => r.id !== e.id)
  switch (to) {
    case 'resolved':
      return newer.filter((r) => r.state !== 'withdrawn')
    case 'superseded':
      return e.state === 'open' ? newer.filter((r) => r.type === e.type && r.state !== 'withdrawn') : newer
    case 'answered':
      return newer.filter((r) => r.author !== e.author && r.state !== 'withdrawn')
  }
  return []
}

/**
 * The open questions an entry may mark answered from its own menu ("This
 * answers…", replies-mark.html view 4): each asked before it, by someone
 * other than its author, when the viewer is the question's asker or the one
 * it asks (its addressee, a holder of its role, or any human; the web's
 * viewer is a person), or anyone who writes here when it names no one. A
 * withdrawn entry answers none, and the viewer's own note that replies to
 * another entry only that one. The server decides.
 */
export function questionsAnswered(e: Candidate, questions: readonly EntryRow[], viewer: Viewer): EntryRow[] {
  if (e.state === 'withdrawn') return []
  const asked = asks(viewer)
  return questions.filter((q) => q.type === 'question' && q.state === 'open' && q.seq < e.seq && !aimedElsewhere(e, q.id, viewer.handle) && q.author !== e.author && (q.author === viewer.handle || (q.addressee ? asked(q.addressee) : !!viewer.access && viewer.access !== 'viewer')))
}

/** Whether a question's addressee asks the viewer, a person: by handle, any human, or a role the viewer holds. */
function asks(viewer: Pick<Viewer, 'handle' | 'roles'>): (to: string | undefined) => boolean {
  return (to) => !!to && (to === viewer.handle || to === 'any_human' || (to.startsWith('role:') && viewer.roles.includes(to.slice(5))))
}

/**
 * The open questions to the writer, oldest first: those that ask the
 * writer (questionsAnswered's rule), never the writer's own. The composer
 * starts as an answer to the first (R209 item 1). The server decides.
 */
export function questionsToMe(questions: readonly EntryRow[], viewer: Pick<Viewer, 'handle' | 'roles'>): EntryRow[] {
  const open = questions.filter((q) => q.type === 'question' && q.state === 'open')
  const asked = asks(viewer)
  return (answerToMe.off() ? open : open.filter((q) => q.author !== viewer.handle && asked(q.addressee))).sort((a, b) => a.seq - b.seq)
}

/** How long a list row may cut a handle to, where it says truncated (entry.list). */
const ROW_HANDLE = 20

/** An entry's writer by their whole handle; undefined while only a row that may have cut it is read. */
export function writerOf(r: Pick<EntryRow, 'author' | 'truncated'>, whole?: Pick<EntryView, 'created'>): string | undefined {
  return whole?.created?.by?.handle ?? (r.truncated && r.author.length >= ROW_HANDLE ? undefined : r.author)
}

/**
 * Whether an entry offers Reply, a note that names its writer (BAT-78): one
 * by somebody else whom a mention tells, a member whose account is in use,
 * so never the server's own entry. An open question has the Reply that
 * answers it; a withdrawn entry has none.
 */
export function repliesTo(r: Pick<EntryRow, 'type' | 'state' | 'author_kind'>, writer: string | undefined, viewer: string | undefined, members: readonly MemberView[] = []): boolean {
  if (!writer || writer === viewer || r.state === 'withdrawn' || (r.type === 'question' && r.state === 'open')) return false
  return members.some((m) => m.handle === writer && m.kind === r.author_kind && !m.disabled)
}

/** Who may make a move, in words: "Only rev-1.", "Any human or rev-1.", "Anyone with access admin, member or agent." */
export function moveWhoText(w: WhoCan | undefined): string {
  if (!w) return ''
  const list = (xs: readonly string[]) => (xs.length <= 1 ? xs.join('') : `${xs.slice(0, -1).join(', ')} or ${xs[xs.length - 1]}`)
  const parts: string[] = []
  if (w.kind === 'human') parts.push(w.access?.length ? `a human with access ${list(w.access)}` : 'any human')
  else if (w.kind === 'agent') parts.push('an agent')
  else if (w.access?.length) parts.push(`anyone with access ${list(w.access)}`)
  if (w.roles?.length) parts.push(`role ${list(w.roles)}`)
  const named = w.actors ?? []
  if (parts.length === 0) return named.length ? `Only ${list(named)}.` : ''
  const s = [...parts, ...named].join(' or ')
  return `${s.charAt(0).toUpperCase()}${s.slice(1)}.`
}

export const MOVE_LABELS: Record<EntryMove['to'], string> = {
  resolved: 'Resolve',
  declined: 'Decline',
  withdrawn: 'Withdraw',
  superseded: 'Supersede',
  answered: 'Mark answered',
  open: 'Reopen',
}

/** An entry's label: "F3 finding", "question to lead", "evidence checkout-runs". */
export function entryTitle(r: Pick<EntryRow, 'type' | 'number' | 'severity' | 'addressee' | 'evidence_key'>): string {
  switch (r.type) {
    case 'finding':
      return [r.number, r.severity, 'finding'].filter(Boolean).join(' ')
    case 'question':
      return r.addressee ? `question to ${r.addressee === 'any_human' ? 'any human' : r.addressee}` : 'question'
    case 'evidence':
      return r.evidence_key ? `evidence ${r.evidence_key}` : 'evidence'
    case 'handoff':
      return 'hand-off'
    default:
      return r.type
  }
}

/** An entry by its label and time, as dayClock says it: "the note of 13:24", "the hand-off of Tue 14:24". */
export function entryName(r: Pick<EntryRow, 'type' | 'number' | 'severity' | 'addressee' | 'evidence_key' | 'created_at'>, now: number): string {
  return `the ${entryTitle(r)} of ${dayClock(r.created_at, now)}`
}

/** A piece of evidence by its key and time, as ticket.html's link names it: "email-snapshots of 11:40"; any other entry as entryName says it. */
export function evidenceName(r: Pick<EntryRow, 'type' | 'number' | 'severity' | 'addressee' | 'evidence_key' | 'created_at'>, now: number): string {
  return r.type === 'evidence' && r.evidence_key ? `${r.evidence_key} of ${dayClock(r.created_at, now)}` : entryName(r, now)
}

/** The states an entry type's stream filter offers. */
export const STATE_CHOICES: { value: EntryFilters['state']; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'current', label: 'Current' },
  { value: 'collapsed', label: 'Collapsed' },
  { value: 'open', label: 'Open' },
  { value: 'resolved', label: 'Resolved' },
  { value: 'declined', label: 'Declined' },
  { value: 'answered', label: 'Answered' },
  { value: 'closed', label: 'Closed with the ticket' },
  { value: 'withdrawn', label: 'Withdrawn' },
  { value: 'superseded', label: 'Superseded' },
]

/**
 * The activity's chips (the owner's report F3; ticket.html's Show): All, then
 * the four kinds a person looks for, each with what it shows. Questions
 * shows their answers too, threaded under them; a status, a hand-off, a
 * correction or a decision's entry shows under All.
 */
export const ACTIVITY_CHIPS: { id: string; label: string; types: EntryType[] }[] = [
  { id: 'all', label: 'All', types: [] },
  { id: 'note', label: 'Notes', types: ['note'] },
  { id: 'question', label: 'Questions', types: ['question', 'answer'] },
  { id: 'finding', label: 'Findings', types: ['finding'] },
  { id: 'evidence', label: 'Evidence', types: ['evidence'] },
]

/** The chip a filter's types make, or '' when they match none (a type chosen elsewhere, such as a status). */
export function chipOf(types: readonly string[]): string {
  const key = [...types].sort().join(',')
  return ACTIVITY_CHIPS.find((c) => [...c.types].sort().join(',') === key)?.id ?? ''
}

/**
 * The stream as the timeline draws it (R121b): oldest first, so the newest
 * entry sits by the composer at the end, and each entry, an answer too, an
 * item of its own at its time. rows come as entry.list returns them,
 * newest first. replies holds, for each question, its answers the stream
 * has loaded, oldest first, which the question's "1 answer" leads to; a
 * question with an answer loaded is drawn whole, not as a collapsed line.
 */
export function timeline(rows: readonly EntryRow[]): { rows: EntryRow[]; replies: Map<string, EntryRow[]> } {
  const asc = [...rows].reverse()
  const replies = new Map<string, EntryRow[]>()
  if (threadAnswers.off()) return { rows: asc, replies }
  const questions = new Set(asc.filter((r) => r.type === 'question').map((r) => r.id))
  for (const r of asc) {
    if (r.type === 'answer' && r.target && questions.has(r.target)) replies.set(r.target, [...(replies.get(r.target) ?? []), r])
  }
  return { rows: asc, replies }
}

/** The answer a question's "1 answer" leads to: the one that closed it, when loaded, else the first. */
export function answerShown(q: Pick<EntryRow, 'why'>, answers: readonly EntryRow[]): EntryRow | undefined {
  return answers.find((a) => q.why?.reason === 'answered' && a.id === q.why.by) ?? answers[0]
}

/**
 * Whether the timeline draws a row as a collapsed line: it collapsed, and
 * is not a question with an answer in the timeline, nor an answer that
 * waits on the viewer (waiting, R277), which is drawn whole while it waits.
 */
export function drawnCollapsed(r: EntryRow, replies: ReadonlyMap<string, readonly EntryRow[]>, waiting?: ReadonlySet<string>): boolean {
  return collapsed(r) && !(r.type === 'question' && (replies.get(r.id)?.length ?? 0) > 0) && !waiting?.has(r.id)
}
