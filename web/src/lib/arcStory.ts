// What happened to a project, as one line for each turn (BAT-82): its Activity draws them between the entries, so that
// somebody back after some days reads there that it was planned, sent back, approved and paused, and which of its
// tickets were opened and finished. The turns come from what the page reads anyway: its history (event.read by its
// key: its own moves, its steps and the versions of the focus that move it) and its tickets' rows.
//
// Left out, since it answers no "what happened": claims, edits of the brief, tickets that move between open states, a
// planner starting its plan, a project's place within Now or Next, and what a project's end does by itself: its steps
// closed, and its leave from the focus.
// Tickets and steps fold by day (MANY and the rules at fold), and a long run between two entries folds too (weave).
import type { components } from '../api/schema'
import type { ArcChild } from './arcPage'
import { plural } from './format'

type S = components['schemas']
type Ev = Pick<S['Event'], 'seq' | 'at' | 'type' | 'data' | 'object'> & { actor?: { handle?: string; kind?: string; host_label?: string } }
interface Done {
  at: number
  seq: number
  by: string
}
/** A step as its events tell it: when it was added, and since when it is done or dropped. */
interface Step {
  id: string
  text: string
  /** None for one added before the part of the history that is read, or in another project. */
  added?: Done
  closed?: Done & { state: string; reason?: unknown }
}
type Kid = Pick<ArcChild, 'key' | 'title' | 'category' | 'createdAt' | 'createdBy' | 'finishedAt' | 'finishedBy' | 'mergedInto'>
/**
 * What the page knows besides: the project's state now, its steps' texts as they stand, by id, cut, that only the last
 * part of its history is read, and since, the reader's last look. A cut story begins with that part's first event.
 */
export interface Known {
  state?: string
  steps?: ReadonlyMap<string, string>
  cut?: boolean
  since?: Look
}
/** The reader's last look at the project: the workspace's sequence then, and when it was. */
export interface Look {
  seq: number
  at: number
}

export type TurnKind = 'move' | 'end' | 'step' | 'opened' | 'finished' | 'closed' | 'paused' | 'back' | 'placed'
/** A turn's words, in order: plain, who did it, or a ticket's key, which links to it. */
export type TurnPart = string | { by: string } | { ticket: string; title: string }
export interface Turn {
  id: string
  at: number
  /** Who did it; none when several did what it stands for. */
  by?: string
  kind: TurnKind
  parts: TurnPart[]
  /** The reason given with it, in its writer's words. */
  said?: string
  /** How many it stands for: the tickets one line opened or finished, or a line's steps. */
  n: number
  /** What the line near the top says of it (arcNews), its hand and a step's number left out: "plan sent back". */
  short?: string
  /** It is later than the reader's last look: no line stands for some before it and some after. */
  fresh?: boolean
}

const FOCUS_CHANGED = 'focus.changed'
/** The types a project's turns are told from, beside its own history's (ticket.*, summary.*). */
export const STORY_TYPES = ['item.added', 'item.updated', FOCUS_CHANGED]

const HOUR = 3_600_000
/** The most ticket keys a line names; the rest are a count. */
const NAMED = 3
/** From how many on, a day's finished tickets are one line; below, each has its title. */
const MANY = 3

const obj = (v: unknown) => (v && typeof v === 'object' ? (v as Record<string, unknown>) : {})
/** Who, by handle alone: a line says what was done, not on which computer. */
const hand = (a?: { handle?: string; kind?: string }) => a?.handle || (a?.kind === 'system' ? 'system' : 'someone')
const bare = (who = '') => who.split(' on ')[0]!
const day = (at: number) => new Date(at).toDateString()
/** An event whose words were redacted carries who did that, when and why, and nothing of what it said. */
const gone = (e: Ev) => typeof obj(e.data).redacted_by === 'string'
const dataOf = (e: Ev) => (gone(e) ? {} : obj(e.data))

type Lane = 'now' | 'next' | 'later' | 'paused'
const LANE: Record<Lane, string> = { now: 'Now', next: 'Next', later: 'Later', paused: 'Paused' }
const laneIn = (place: string): Lane | undefined => /^(now|next|later|paused)\b/.exec(place)?.[1] as Lane | undefined

/**
 * Where a version of the focus puts the project, and where it was: from its
 * change's line ("PA-7: now #1 (at least 1) to paused #1"), or from the whole
 * focus of a version that changed more than it lists, where was is the place
 * the version before gave it, none in a cut story's first.
 */
function placeIn(data: Record<string, unknown>, key: string, was?: Lane): { from?: Lane; to: Lane } | undefined {
  const line = ((data.changes ?? []) as string[]).find((c) => c.startsWith(`${key}: `))
  if (line) {
    const [from, to] = line.slice(key.length + 2).split(' to ')
    const lanes = { from: laneIn(from ?? ''), to: laneIn(to ?? '') }
    return lanes.from && lanes.to ? { from: lanes.from, to: lanes.to } : undefined
  }
  if (!data.body) return undefined
  const body = obj(data.body)
  const to = (['now', 'next', 'paused'] as const).find((lane) => ((body[lane] ?? []) as { arc?: string }[]).some((x) => x.arc === key))
  return { from: was, to: to ?? 'later' }
}

/** The steps the events tell of. Each has its text as it stands, so that one taken out of the plan is told in no line either. */
function stepsOf(events: readonly Ev[], { steps: texts, cut }: Known): Step[] {
  const steps = new Map<string, Step>()
  for (const e of events) {
    const d = dataOf(e)
    const by = { at: e.at, seq: e.seq, by: hand(e.actor) }
    if (e.type === 'item.added') steps.set(e.object, { id: e.object, text: String(d.text ?? ''), added: by })
    if (e.type !== 'item.updated') continue
    const step = steps.get(e.object) ?? { id: e.object, text: '' }
    if (!steps.has(e.object) && !cut && !texts?.has(e.object)) continue
    steps.set(e.object, step)
    const set = obj(d.set)
    if (typeof set.text === 'string') step.text = set.text
    if (set.state === 'open') delete step.closed
    else if (typeof set.state === 'string') step.closed = { ...by, state: set.state, reason: d.reason }
  }
  return [...steps.values()].map((x) => ({ ...x, text: texts?.get(x.id) ?? x.text }))
}

/** The project's turns, oldest first. */
export function arcTurns(key: string, wf: Pick<S['Workflow'], 'initial' | 'states' | 'transitions'>, heard: readonly Ev[], kids: readonly Kid[], known: Known = {}): Turn[] {
  const events = [...heard].sort((a, b) => a.seq - b.seq)
  const steps = stepsOf(events, known)
  const start = known.cut ? (events[0]?.at ?? 0) : 0
  const since = known.since
  /** Whether an event, or what a ticket's row tells by its time alone, is later than the look: a day's lines divide there. */
  const later = (x: { at: number; seq?: number }) => !!since && (x.seq === undefined ? x.at > since.at : x.seq > since.seq)
  const states = wf.states ?? []
  const plan = states.find((st) => st.approvers)?.name
  const cat = (st: string) => states.find((x) => x.name === st)?.category
  const label = (st: string) => states.find((x) => x.name === st)?.label || st
  const edge = (from: string, to: string) => (wf.transitions ?? []).find((x) => x.to === to && (x.from ?? []).includes(from))?.guards
  const out: Turn[] = []
  const add = (id: string, at: number, by: string, kind: TurnKind, words: TurnPart[], said?: unknown, short?: string, seq?: number) => {
    const t: Turn = { id, at, by, kind, n: 1, parts: by ? [{ by }, ' ', ...words] : words, short, fresh: later({ at, seq }) }
    if (typeof said === 'string' && said.trim()) t.said = said.trim()
    out.push(t)
    return t
  }

  // The project's own moves, and the focus's. A move that places the project
  // (an approval, a reopen) writes the focus's version right after itself.
  let lane: Lane | undefined = known.cut ? undefined : 'later'
  let sent = 0
  const approvals: { at: number; by: string; turn: Turn }[] = []
  let moved: { seq: number; turn: Turn; tail: string[] } | undefined
  const tails: { turn: Turn; tail: string[] }[] = []
  /** When the project was finished or dropped: that move closes its open steps too, at its own time, which its line tells. */
  const ends = new Set<number>()
  // A move whose words were redacted went from where the one before it led to where the next one began.
  const went = new Map<Ev, { from: string; to: string }>()
  const goes = events.filter((e) => e.type === 'ticket.transitioned')
  goes.forEach((e, i) => {
    const d = dataOf(e)
    const next = goes[i + 1]
    went.set(e, gone(e) ? { from: went.get(goes[i - 1]!)?.to ?? (known.cut ? '' : (wf.initial ?? '')), to: String((next ? dataOf(next).from : known.state) ?? '') } : { from: String(d.from ?? ''), to: String(d.to ?? '') })
  })
  for (const e of events) {
    const d = dataOf(e)
    const by = hand(e.actor)
    const id = `e${e.seq}`
    if (e.type === FOCUS_CHANGED) {
      const p = placeIn(d, key, lane)
      if (!p) continue
      lane = p.to
      if (!p.from || p.from === p.to) continue
      if (ends.has(e.at) || e.actor?.kind === 'system') continue
      if (d.arc === key && moved?.seq === e.seq - 1) moved.tail.push(`put it in ${LANE[p.to]}`)
      else if (p.to === 'paused') add(id, e.at, by, 'paused', ['paused the project'], undefined, 'paused', e.seq)
      else if (p.from === 'paused') add(id, e.at, by, 'back', [`brought the project back into ${LANE[p.to]}`], undefined, 'back', e.seq)
      else add(id, e.at, by, 'placed', [`moved the project from ${LANE[p.from]} to ${LANE[p.to]}`], undefined, `moved to ${LANE[p.to]}`, e.seq)
      continue
    }
    const tell = (words: string, short: string, said?: unknown, kind: TurnKind = 'move') => add(id, e.at, by, kind, [words], said, short, e.seq)
    if (e.type === 'ticket.created') tell('added the project', 'added')
    if (e.type !== 'ticket.transitioned') continue
    const { from, to } = went.get(e)!
    if (cat(to) === 'closed' || cat(to) === 'done') ends.add(e.at)
    let turn: Turn | undefined
    if (to === plan) {
      const n = known.cut && !sent ? 0 : steps.filter((x) => x.added && x.added.seq > sent && x.added.seq < e.seq && !(x.closed?.state === 'dropped' && x.closed.seq < e.seq)).length
      turn = sent ? tell(`sent the plan again${n ? `, with ${plural(n, 'step')} more` : ''}`, 'plan sent again') : tell(`sent the plan for approval${n ? `: ${plural(n, 'step')}` : ''}`, 'plan sent for approval')
      sent = e.seq
    } else if (!to) turn = tell('moved the project', 'moved')
    else if (cat(to) === 'closed') turn = tell('dropped the project', 'dropped', d.reason, 'end')
    else if (from === plan && edge(from, to)?.requires_reason) turn = tell('sent the plan back', 'plan sent back', d.reason)
    else if (from === plan) {
      turn = tell('approved the plan', 'plan approved')
      approvals.push({ at: e.at, by, turn })
    } else if (cat(to) === 'done') turn = tell('accepted the outcome', 'finished, its outcome accepted', undefined, 'end')
    else if (cat(from) === 'done' || cat(from) === 'closed') turn = tell('reopened the project', 'reopened', d.reason)
    else if (from === wf.initial && edge(from, to)?.human_only) turn = tell('asked for a plan', 'plan asked for')
    else if (states.some((st) => st.name === from && st.approvers) && edge(from, to)?.requires_reason) turn = tell('sent the outcome back', 'outcome sent back', d.reason)
    // A planner starting its plan says nothing that the plan does not.
    else if (cat(from) !== 'ready') turn = tell(`moved it to ${label(to)}`, `moved to ${label(to)}`, d.reason)
    moved = turn && { seq: e.seq, turn, tail: [] }
    if (moved) tails.push(moved)
    if (turn && gone(e)) turn.parts.push(' (what it said was redacted)')
  }

  // The plan's steps once it is approved, first or before a cut story begins:
  // "sent the plan" tells those added before it is sent, again too. Those one
  // hand adds, drops or marks done on one day are one line.
  const at0 = went.get(goes[0]!)?.from ?? known.state ?? ''
  const past = !!plan && at0 !== plan && ['active', 'review', 'done'].includes(cat(at0) ?? '') && !(wf.transitions ?? []).some((x) => x.to === plan && (x.from ?? []).includes(at0))
  const during = known.cut && past ? start : approvals[0]?.at
  if (during !== undefined) {
    const from = during
    const one = (what: string, many: (n: number) => string, list: { at: number; seq: number; by: string; id: string; text: string; said?: unknown }[]) => {
      for (const g of groups(list, (x) => `${x.by} ${day(x.at)} ${later(x)}`)) {
        const x = g.at(-1)!
        add(`${what}${g[0]!.id}`, x.at, x.by, 'step', g.length === 1 ? [x.text ? `${what} a step: ${x.text}` : `${what} a step`] : [many(g.length)], g.length === 1 ? x.said : undefined, what, x.seq).n = g.length
      }
    }
    const closed = (state: string) => steps.filter((x) => x.closed?.state === state && x.closed.at > from && !ends.has(x.closed.at)).map((x) => ({ at: x.closed!.at, seq: x.closed!.seq, by: x.closed!.by, id: x.id, text: x.text, said: x.closed!.reason }))
    one('added', (n) => `added ${n} steps`, steps.flatMap((x) => (x.added && x.added.at > from && x.added.seq > sent ? [{ at: x.added.at, seq: x.added.seq, by: x.added.by, id: x.id, text: x.text }] : [])))
    one('finished', (n) => `finished ${n} steps`, closed('done'))
    one('dropped', (n) => `dropped ${n} steps`, closed('dropped'))
  }

  // Its tickets. One filed before the project itself was moved into it: when
  // that was, its row does not say.
  const born = events.find((e) => e.type === 'ticket.created')?.at ?? start
  const opened = kids.filter((k) => (k.createdAt ?? 0) > 0 && k.createdAt! >= born).map((k) => ({ k, at: k.createdAt!, by: bare(k.createdBy) }))
  const first = approvals.flatMap(({ at, by, turn }, i) => {
    const mine = opened.filter((x) => x.by === by && x.at >= at && x.at - at < HOUR && (turn.fresh || !later(x)) && !(approvals[i + 1] && x.at >= approvals[i + 1]!.at))
    if (mine.length > 0) tails.find((x) => x.turn === turn)?.tail.push(`opened ${i === 0 && !known.cut ? 'its first ' : ''}${mine.length === 1 ? (i === 0 && !known.cut ? 'ticket' : 'a ticket') : plural(mine.length, 'ticket')}`)
    return mine
  })
  for (const g of groups(opened.filter((x) => !first.includes(x)), (x) => `${x.by} ${day(x.at)} ${later(x)}`)) {
    const last = g.at(-1)!
    const words: TurnPart[] = g.length === 1 ? ['opened ', link(last.k), `: ${last.k.title}`] : [`opened ${g.length} tickets: `, ...names(g.map((x) => x.k))]
    add(`o${g[0]!.k.key}`, last.at, last.by, 'opened', words).n = g.length
  }
  const ended = (category: string) => kids.filter((k) => k.category === category && (k.finishedAt ?? 0) > 0 && k.finishedAt! >= start).map((k) => ({ k, at: k.finishedAt!, by: bare(k.finishedBy) }))
  for (const [category, kind, one, many] of [['done', 'finished', 'is finished', 'finished'], ['closed', 'closed', 'was closed, not built', 'closed, not built']] as const) {
    for (const g of groups(ended(category), (x) => `${day(x.at)} ${later(x)}`)) {
      const by = g.every((x) => x.by === g[0]!.by) ? g[0]!.by : undefined
      if (g.length < MANY) for (const x of g) Object.assign(add(`c${x.k.key}`, x.at, '', kind, x.k.mergedInto ? [link(x.k), ' was merged into ', { ticket: x.k.mergedInto, title: '' }, `: ${x.k.title}`] : [link(x.k), ` ${one}: ${x.k.title}`]), { by: x.by })
      else Object.assign(add(`c${g[0]!.k.key}`, g.at(-1)!.at, '', kind, [`${g.length} tickets ${many}: `, ...names(g.map((x) => x.k))]), { by, n: g.length })
    }
  }

  // What an approval or a reopen did besides, on its own line.
  for (const { turn, tail } of tails) {
    if (tail.length > 0) turn.parts.push(tail.length === 1 ? ` and ${tail[0]}` : `, ${tail.slice(0, -1).join(', ')} and ${tail.at(-1)}`)
  }
  return out.map((t, i) => [t, i] as const).sort(([a, i], [b, j]) => a.at - b.at || i - j).map(([t]) => t)
}

const link = (k: Kid): TurnPart => ({ ticket: k.key, title: k.title })

/** The first keys of a line's tickets, then how many more: "PA-8, PA-9, PA-10 and 3 more". */
function names(kids: readonly Kid[]): TurnPart[] {
  const shown = kids.length === NAMED + 1 ? kids : kids.slice(0, NAMED)
  const more = kids.length - shown.length
  return shown.flatMap((k, i) => [i === 0 ? '' : i === shown.length - 1 && more === 0 ? ' and ' : ', ', link(k)]).filter((x) => x !== '').concat(more ? [` and ${more} more`] : [])
}

/** The list by group, each group and the groups in the order of their times. */
function groups<X extends { at: number }>(list: readonly X[], of: (x: X) => string): X[][] {
  const by = new Map<string, X[]>()
  for (const x of [...list].sort((a, b) => a.at - b.at)) {
    const g = by.get(of(x))
    if (g) g.push(x)
    else by.set(of(x), [x])
  }
  return [...by.values()]
}

/** The id of the line above a story that is not read from its beginning. */
export const EARLIER = 'earlier'

/** The most lines that stand between two entries unfolded, and how many of a longer run show: its last. */
export const RUN = 8
export const RUN_SHOWN = 6

/** The id of the mark where what is new to the reader begins. */
export const NEW_MARK = 'new-since'

export type Woven<I, M> = { kind: 'new' } | { kind: 'item'; item: I } | { kind: 'move'; move: M; after: boolean } | { kind: 'more'; id: string; n: number; open: boolean }

/**
 * The entries with the moves between them, each before the first entry later
 * than it; after says that another move stands right above. A run of more
 * than RUN moves shows its last RUN_SHOWN under one line that opens the rest.
 * The line a cut story begins with (EARLIER) stands above it, and is none of them.
 * With news, the mark (kind new) stands right before the first that is new to the reader; a run divides there.
 */
export function weave<I, M extends { id: string; at: number }>(items: readonly I[], atOf: (it: I) => number, moves: readonly M[], opened: (id: string) => boolean, news?: { item: (it: I) => boolean; move: (m: M) => boolean }): Woven<I, M>[] {
  const out: Woven<I, M>[] = []
  let i = 0
  let marked = !news
  const mark = () => {
    marked = true
    out.push({ kind: 'new' })
  }
  const until = (at: number) => {
    const run: M[] = []
    while (i < moves.length && moves[i]!.at < at) run.push(moves[i++]!)
    if (run[0]?.id === EARLIER) out.push({ kind: 'move', move: run.shift()!, after: false })
    const first = marked ? -1 : run.findIndex((m) => news!.move(m))
    if (first < 0) return fold(run)
    fold(run.slice(0, first))
    mark()
    fold(run.slice(first))
  }
  const fold = (run: M[]) => {
    if (run.length === 0) return
    const long = run.length > RUN
    const id = `more-${run[0]!.id}`
    const open = opened(id)
    if (long) out.push({ kind: 'more', id, n: run.length - RUN_SHOWN, open })
    ;(long && !open ? run.slice(-RUN_SHOWN) : run).forEach((move, j) => out.push({ kind: 'move', move, after: j > 0 || long }))
  }
  for (const it of items) {
    until(atOf(it))
    if (!marked && news!.item(it)) mark()
    out.push({ kind: 'item', item: it })
  }
  until(Infinity)
  return out
}

/** A long reason cut at a word, for a line on a wide page and four on a phone; undefined when it stands whole, as one does that a cut would hardly shorten. */
export function cutSaid(said: string, most = 120): string | undefined {
  const flat = said.replace(/\s+/g, ' ')
  if (flat.length <= most + 20) return undefined
  const cut = flat.slice(0, most)
  const at = cut.lastIndexOf(' ')
  return `${(at > most / 2 ? cut.slice(0, at) : cut).replace(/[\s,;:.]+$/, '')}…`
}
