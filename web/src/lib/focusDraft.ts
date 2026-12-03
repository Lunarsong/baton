// The Change focus draft (arcs plan section 6; docs/design/arcs/focus-change.html):
// the focus as the page edits it, each move between lanes and within one,
// the body focus.change and focus.validate take, and the moves in words for
// "The changes". An arc in no lane is in Later. A draft is never changed in
// place: each move returns a new draft, or the same one when nothing moves.
import type { components } from '../api/schema'

type S = components['schemas']

export type Lane = 'now' | 'next' | 'paused' | 'later'

/** An arc in Now: the agents kept for it, and the most it takes (0 for no cap). */
export interface DraftNow {
  arc: string
  at_least: number
  at_most: number
}

/** A paused arc and the smaller arcs inside it that keep running. */
export interface DraftPause {
  arc: string
  except: string[]
}

export interface Draft {
  release?: S['FocusRelease']
  now_max: number
  now: DraftNow[]
  /** The loose-work row's place among Now's rows, from 0. */
  loose_at: number
  next: string[]
  paused: DraftPause[]
}

/** The focus as a draft. */
export function draftOf(f: Pick<S['FocusGetOut'], 'release' | 'now_max' | 'now' | 'loose_at' | 'next' | 'paused'>): Draft {
  return {
    release: f.release,
    now_max: f.now_max,
    now: (f.now ?? []).map((r) => ({ arc: r.arc, at_least: r.at_least ?? 0, at_most: r.at_most ?? 0 })),
    loose_at: f.loose_at,
    next: (f.next ?? []).map((p) => p.arc),
    paused: (f.paused ?? []).map((p) => ({ arc: p.arc, except: p.except ?? [] })),
  }
}

/**
 * The focus a focus.change body sets, read as focus.change reads it: the
 * body is the whole focus, so a lane it leaves out is empty, a release it
 * leaves out is gone, Arcs in Now is 3 when absent and the loose row is
 * first. A stored proposal's body drops its empty lanes, so it is never
 * laid over the focus as it is.
 */
export function proposedFocus(b: S['FocusChangeBody']): Pick<S['FocusGetOut'], 'release' | 'now_max' | 'now' | 'loose_at' | 'next' | 'paused'> {
  return { release: b.release, now_max: b.now_max || 3, now: (b.now ?? []) as S['FocusGetOut']['now'], loose_at: b.loose_at ?? 0, next: (b.next ?? []) as S['FocusGetOut']['next'], paused: (b.paused ?? []) as S['FocusGetOut']['paused'] }
}

/** The draft as focus.change and focus.validate take it, at the version it was read at. */
export function bodyOf(d: Draft, expected_version: number): S['FocusChangeBody'] {
  return {
    expected_version,
    release: d.release,
    now_max: d.now_max,
    loose_at: d.loose_at,
    now: d.now.map((r) => ({ arc: r.arc, ...(r.at_least ? { at_least: r.at_least } : {}), ...(r.at_most ? { at_most: r.at_most } : {}) })),
    next: d.next.map((arc) => ({ arc })),
    paused: d.paused.map((p) => ({ arc: p.arc, ...(p.except.length ? { except: p.except } : {}) })),
  }
}

export function laneOf(d: Draft, arc: string): Lane {
  if (d.now.some((r) => r.arc === arc)) return 'now'
  if (d.next.includes(arc)) return 'next'
  if (d.paused.some((p) => p.arc === arc)) return 'paused'
  return 'later'
}

/** The draft without the arc, the loose row keeping its place among Now's rows. */
function without(d: Draft, arc: string): Draft {
  const i = d.now.findIndex((r) => r.arc === arc)
  return {
    ...d,
    now: i < 0 ? d.now : d.now.filter((r) => r.arc !== arc),
    loose_at: i >= 0 && i < d.loose_at ? d.loose_at - 1 : d.loose_at,
    next: d.next.filter((a) => a !== arc),
    paused: d.paused.filter((p) => p.arc !== arc),
  }
}

/**
 * Moves an arc to the end of a lane: into Now above a loose row that is last
 * (the room for one more arc sits there), into Paused with the smaller arcs
 * kept running, or out of the focus into Later.
 */
export function moveTo(d: Draft, arc: string, lane: Lane, except: string[] = []): Draft {
  if (lane !== 'paused' && laneOf(d, arc) === lane) return d
  const o = without(d, arc)
  if (lane === 'now') {
    const loose_at = o.loose_at >= o.now.length ? o.loose_at + 1 : o.loose_at
    return { ...o, now: [...o.now, { arc, at_least: 0, at_most: 0 }], loose_at }
  }
  if (lane === 'next') return { ...o, next: [...o.next, arc] }
  if (lane === 'paused') return { ...o, paused: [...o.paused, { arc, except }] }
  return o
}

/** Moves the row at from to to, within Now's arcs or Next. */
export function reorder(d: Draft, lane: 'now' | 'next', from: number, to: number): Draft {
  const rows: readonly unknown[] = lane === 'now' ? d.now : d.next
  if (from === to || to < 0 || to >= rows.length) return d
  const move = <T,>(xs: readonly T[]) => {
    const out = [...xs]
    const [x] = out.splice(from, 1)
    out.splice(to, 0, x!)
    return out
  }
  return lane === 'now' ? { ...d, now: move(d.now) } : { ...d, next: move(d.next) }
}

/** Sets an arc's at least and at most in Now. */
export function setLimits(d: Draft, arc: string, limits: { at_least: number; at_most: number }): Draft {
  return { ...d, now: d.now.map((r) => (r.arc === arc ? { ...r, ...limits } : r)) }
}

/**
 * Keeps the smaller arcs a paused arc lets run, at its place in Paused: those
 * it already lists in their order, then those added in the order given, so
 * choices handed back in another order change nothing.
 */
export function setExcept(d: Draft, arc: string, except: string[]): Draft {
  const keep = (was: readonly string[]) => [...was.filter((e) => except.includes(e)), ...except.filter((e) => !was.includes(e))]
  return { ...d, paused: d.paused.map((p) => (p.arc === arc ? { ...p, except: keep(p.except) } : p)) }
}

/** Moves the loose-work row to the place to among Now's rows, from 0. */
export function moveLoose(d: Draft, to: number): Draft {
  const at = Math.max(0, Math.min(to, d.now.length))
  return at === d.loose_at ? d : { ...d, loose_at: at }
}

/** Moves Now's row at from to to, the loose-work row counted among them, as Reorder and Alt+↑ and Alt+↓ do. */
export function moveNow(d: Draft, from: number, to: number): Draft {
  const rows: (DraftNow | null)[] = [...d.now]
  rows.splice(looseAt(d), 0, null)
  if (from === to || from < 0 || to < 0 || from >= rows.length || to >= rows.length) return d
  const [x] = rows.splice(from, 1)
  rows.splice(to, 0, x ?? null)
  return { ...d, now: rows.filter((r): r is DraftNow => r !== null), loose_at: rows.indexOf(null) }
}

/** The loose-work row's place among Now's rows, from 0, as the page draws it. */
export function looseAt(d: Draft): number {
  return Math.max(0, Math.min(d.loose_at, d.now.length))
}

/** Whether two drafts would save the same focus. */
export function sameDraft(a: Draft, b: Draft): boolean {
  return JSON.stringify(bodyOf(a, 0)) === JSON.stringify(bodyOf(b, 0))
}

/** An arc's place as the server compares them (focus.Changes): its lane, its rank there, its limits in Now, and the arc it runs on inside. */
interface Place {
  lane: Lane | 'except'
  rank: number
  at_least?: number
  at_most?: number
  of?: string
}

function placesOf(d: Draft): Map<string, Place> {
  const m = new Map<string, Place>()
  d.now.forEach((r, i) => m.set(r.arc, { lane: 'now', rank: i + 1, at_least: r.at_least, at_most: r.at_most }))
  d.next.forEach((arc, i) => m.set(arc, { lane: 'next', rank: i + 1 }))
  d.paused.forEach((p, i) => m.set(p.arc, { lane: 'paused', rank: i + 1 }))
  d.paused.forEach((p) => p.except.forEach((e, j) => m.set(e, { lane: 'except', rank: j + 1, of: p.arc })))
  return m
}

const samePlace = (a: Place, b: Place) => a.lane === b.lane && a.rank === b.rank && (a.at_least ?? 0) === (b.at_least ?? 0) && (a.at_most ?? 0) === (b.at_most ?? 0) && a.of === b.of

/** An arc's place in words: "Now 2" by its row among Now's rows, the loose row counted; "Next", "Paused", "Runs on" or "Later". */
export function placeWords(d: Draft, arc: string): string {
  const i = d.now.findIndex((r) => r.arc === arc)
  if (i >= 0) return `Now ${i < looseAt(d) ? i + 1 : i + 2}`
  const p = placesOf(d).get(arc)
  return !p ? 'Later' : p.lane === 'next' ? 'Next' : p.lane === 'paused' ? 'Paused' : 'Runs on'
}

/** A rank as a word: "1st", "2nd", "3rd", "11th", "22nd". */
const nth = (n: number) => `${n}${n % 100 >= 11 && n % 100 <= 13 ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th')}`

const limitWords = (p: Place) => [p.at_least ? `at least ${p.at_least}` : 'no minimum', p.at_most ? `at most ${p.at_most}` : 'no cap'].join(', ')

/** An arc's limits in Now as they are after a change, only those set: "limits now at least 1 and at most 3", or "no limits now". */
const limitsNow = (p: Place) => {
  const set = [p.at_least ? `at least ${p.at_least}` : '', p.at_most ? `at most ${p.at_most}` : ''].filter(Boolean)
  return set.length ? `limits now ${set.join(' and ')}` : 'no limits now'
}

export interface ChangeRow {
  sign: '-' | '+'
  /** Where: "Now 2", "Paused", "Release", "Arcs in Now". */
  place: string
  /** What: an arc's key, "Loose work", or a value in words. */
  what: string
  /** Whether what is an arc's key. */
  arc?: boolean
  /** After what: "Hold" for a pause, an arc's limits, "inside PA-30". */
  note?: string
}

/**
 * Every change from before to after, one item each, as focus.validate
 * counts them (the server's focus.Changes): the release, Arcs in Now at
 * most and the loose-work row first, then each arc whose lane, rank, limits
 * or holder moved, in after's order, then each arc after drops. Each item is
 * a removed and an added row, as focus-change.html's "The changes" draws
 * them; a release first set has only its added row, one taken away only its
 * removed row; a done or dropped arc that moves only among its pause's
 * exceptions, or whose limits alone change in Now, only an added row that
 * says the move. Ranks show only where the place alone would read the same.
 * An arc finished names "Done" or "Dropped" is placed by that word: listed
 * where the focus still has it, then out of the focus, never running on or
 * in Later (R409).
 */
export function changeItems(before: Draft, after: Draft, releaseWords: (r: S['FocusRelease']) => string, finished: (arc: string) => string | undefined = () => undefined): ChangeRow[][] {
  const out: ChangeRow[][] = []
  const rw = (r: S['FocusRelease'] | undefined) => (r ? releaseWords(r) : undefined)
  const [rb, ra] = [rw(before.release), rw(after.release)]
  if (rb !== ra)
    out.push([...(rb ? [{ sign: '-' as const, place: 'Release', what: rb }] : []), ...(ra ? [{ sign: '+' as const, place: 'Release', what: ra }] : [])])
  if (before.now_max !== after.now_max)
    out.push([
      { sign: '-', place: 'Projects in Now', what: `at most ${before.now_max}` },
      { sign: '+', place: 'Projects in Now', what: `at most ${after.now_max}` },
    ])
  if (before.loose_at !== after.loose_at)
    out.push([
      { sign: '-', place: `Now ${looseAt(before) + 1}`, what: 'Loose work' },
      { sign: '+', place: `Now ${looseAt(after) + 1}`, what: 'Loose work' },
    ])
  const [pb, pa] = [placesOf(before), placesOf(after)]
  const later: Place = { lane: 'later', rank: 0 }
  const row = (sign: '-' | '+', d: Draft, arc: string, p: Place, ranked: boolean, limits: boolean): ChangeRow => {
    const place = placeWords(d, arc) + (ranked && p.lane !== 'now' ? ` ${p.rank}` : '')
    const done = finished(arc)
    if (done) return { sign, place: done, what: arc, arc: true, note: p.lane === 'later' ? 'out of the focus' : p.lane === 'except' ? `listed inside ${p.of}` : `listed in ${place}` }
    const note = p.lane === 'paused' ? 'Hold' : p.lane === 'except' ? `inside ${p.of}` : limits && p.lane === 'now' ? limitWords(p) : undefined
    return { sign, place, what: arc, arc: true, ...(note ? { note } : {}) }
  }
  const item = (arc: string, b: Place, a: Place) => {
    // A done or dropped exception that moves only among its pause's exceptions is one line that says so: its two
    // rows would read the same, as "listed inside" names no rank, and the server counts the move as one change.
    const done = finished(arc)
    if (done && b.lane === 'except' && a.lane === 'except' && b.of === a.of)
      return void out.push([{ sign: '+', place: done, what: arc, arc: true, note: `listed inside ${a.of}, from ${nth(b.rank)} to ${nth(a.rank)}` }])
    // So is one in Now whose limits alone change, saying the limits it has now: its listed note names no limits.
    if (done && b.lane === 'now' && a.lane === 'now' && b.rank === a.rank)
      return void out.push([{ sign: '+', place: done, what: arc, arc: true, note: `listed in ${placeWords(after, arc)}, ${limitsNow(a)}` }])
    const limits = b.lane === 'now' && a.lane === 'now' && ((b.at_least ?? 0) !== (a.at_least ?? 0) || (b.at_most ?? 0) !== (a.at_most ?? 0))
    const ranked = placeWords(before, arc) === placeWords(after, arc) && !limits
    out.push([row('-', before, arc, b, ranked, limits), row('+', after, arc, a, ranked, limits)])
  }
  for (const [arc, a] of pa) {
    const b = pb.get(arc) ?? later
    if (!samePlace(b, a)) item(arc, b, a)
  }
  for (const [arc, b] of pb) if (!pa.has(arc)) item(arc, b, later)
  return out
}

/**
 * What a change leaves as it is, as focus-proposal.html's foot says it: the
 * parts of the focus that read the same before and after, compared field by
 * field, never from a proposal's words (R233). Capacity is the config's, so
 * a focus change always leaves it.
 */
export function staysAsItIs(before: Draft, after: Draft): string {
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b)
  const placed = (d: Draft) => [...d.now.map((r) => r.arc), ...d.next, ...d.paused.map((p) => p.arc)].sort()
  const parts: string[] = []
  if ((before.release?.name ?? '') === (after.release?.name ?? '')) parts.push('the release')
  if ((before.release?.date ?? '') === (after.release?.date ?? '')) parts.push('its date')
  if (same(before.now.map((r) => r.arc), after.now.map((r) => r.arc)) && before.loose_at === after.loose_at) parts.push('the rank')
  if (same(before.next, after.next)) parts.push('Next')
  if (same(before.paused, after.paused)) parts.push('Paused')
  if (same(placed(before), placed(after))) parts.push('Later')
  if (before.now_max === after.now_max && same(before.now.map((r) => [r.arc, r.at_most]), after.now.map((r) => [r.arc, r.at_most]))) parts.push('the caps')
  parts.push('Capacity')
  const list = parts.length === 1 ? parts[0] : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`
  return `${list[0].toUpperCase()}${list.slice(1)} ${parts.length === 1 ? 'stays' : 'stay'} as ${parts.length === 1 ? 'it is' : 'they are'}.`
}

/** A place in the focus kept on one line with its number ("to Now 2"), so a wrap never leaves the number alone (B-N3). */
export function keepPlace(text: string): string {
  return text.replace(/\b(Now|Next) (\d+)/g, '$1 $2')
}

/**
 * A proposal's title from its one change, as focus-proposal.html heads it
 * ("At least 2 agents on Gift cards at checkout", "Gift cards at checkout to
 * Now 2"), else the count of its changes.
 */
export function proposalHead(items: ChangeRow[][], title: (arc: string) => string | undefined): string {
  if (items.length !== 1) return items.length ? `${items.length} changes to the focus` : 'No change to the focus'
  const add = items[0].find((r) => r.sign === '+')
  const del = items[0].find((r) => r.sign === '-')
  const row = add ?? del!
  const name = row.arc ? (title(row.what) ?? row.what) : row.what
  // A done or dropped arc is placed by its note: listed where the focus has it, or out of the focus (R409).
  if (add?.arc && /^(listed in|out of the focus)/.test(add.note ?? '')) return `${name} ${add.note}`
  if (add && del && add.arc && add.place === del.place && add.note && /^at least|^no minimum/.test(add.note)) {
    const n = /^at least (\d+)/.exec(add.note)?.[1]
    return n ? `At least ${n} ${n === '1' ? 'agent' : 'agents'} on ${name}` : `No minimum on ${name}`
  }
  if (!add) return `${name} out of ${del!.place}`
  return row.arc ? `${name} to ${add.place}` : `${add.place}: ${name}`
}

/**
 * Whether the person signed in proposed it from the web (R262): its
 * proposer reads it and may withdraw it while it is open, in place of
 * Approve and Deny. An agent's proposal is never a person's own.
 */
export function ownProposal(by: { kind?: string; handle?: string } | undefined, handle: string | undefined): boolean {
  return !!by && by.kind === 'human' && !!handle && by.handle === handle
}

/**
 * The proposals a person may approve, from proposal.list: the list also
 * holds the caller's own web focus proposals, which they read and
 * withdraw but never approve (Approve, the Dashboard and the Arcs banner).
 */
export function othersProposals<P extends { proposer?: string }>(list: readonly P[] | null | undefined, handle: string | undefined): P[] {
  return (list ?? []).filter((p) => !handle || p.proposer !== handle)
}
