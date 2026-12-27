// The Progress page's reading (BAT-66): what a workspace finished, one of
// the reader's days at a time. The server knows no time zone, so the
// browser names each day by its bounds; progress.get answers that day, and
// says when the newest ticket done before it was, so a day with nothing is
// never asked for twice. Pure but for readOn, which follows a page's cursor.
import type { components } from '../api/schema'
import { plural } from './format'
import { leavingSignal, readFor } from './longRead'

type S = components['schemas']
export type ProgressPage = S['ProgressGetOut']
export type ProgressRow = S['ProgressRow']
export type ProgressProject = S['ProgressProject']

/** How many rows a day shows before Show more, and how many titles a list of technical tickets does. */
export const DAY_ROWS = 6
export const TITLES = 10
/** The first load, and each Earlier, stops at this many days with something finished, or this many rows. */
export const LOAD_DAYS = 3
export const LOAD_ROWS = 12
/** The most rows progress.get takes in one limit. */
const LIMIT = 50

/** The reader's calendar: the date an instant falls on, and the instant a date starts (d may run past its month). */
export interface Calendar {
  date: (at: number) => [y: number, m: number, d: number]
  start: (y: number, m: number, d: number) => number
}

/** This browser's own calendar. */
export const here: Calendar = {
  date: (at) => {
    const t = new Date(at)
    return [t.getFullYear(), t.getMonth(), t.getDate()]
  },
  start: (y, m, d) => new Date(y, m, d).getTime(),
}

/** When the day that holds an instant starts. */
export function dayStart(at: number, cal = here): number {
  return cal.start(...cal.date(at))
}

/** A day's bounds as progress.get takes them: to the next date's start, so a day the clocks change on is 23 or 25 hours. */
export function dayBounds(start: number, cal = here): { from: string; until: string } {
  const [y, m, d] = cal.date(start)
  return { from: new Date(start).toISOString(), until: new Date(cal.start(y, m, d + 1)).toISOString() }
}

/** "Wed 23 Dec", with its year once that is not this one. */
export function dayName(start: number, now: number): string {
  const t = new Date(start)
  const words = `${t.toLocaleDateString('en', { weekday: 'short' })} ${t.getDate()} ${t.toLocaleDateString('en', { month: 'short' })}`
  return t.getFullYear() === new Date(now).getFullYear() ? words : `${words} ${t.getFullYear()}`
}

/** What one day's read says of the days before it. */
export interface DayRead {
  total: number
  /** The rows it shows before Show more. */
  rows: number
  /** When the newest ticket done before the day was done. */
  earlier?: number
}

/**
 * The days to show, today first: each day's read names the next one that
 * holds something, until the loads asked for have their days or their rows.
 * A day read once stays: neither a ticket finished since, which fills the
 * loads sooner, nor a new day not read yet, as at midnight, takes it away.
 * reading: one of days is not read yet. next: the day Earlier starts at.
 */
export function daysShown(today: number, reads: ReadonlyMap<number, DayRead>, loads: number, cal = here): { days: number[]; reading: boolean; next?: number } {
  const days = [today]
  const read = [...reads.keys()].sort((a, b) => b - a)
  let reading = false
  let full = 0
  let rows = 0
  for (;;) {
    const at = days[days.length - 1]!
    const r = reads.get(at)
    if (!r) reading = true
    if (r?.total) full++
    rows += r?.rows ?? 0
    const next = !r ? read.find((d) => d < at) : r.earlier === undefined ? undefined : dayStart(r.earlier, cal)
    if (next === undefined || next >= at) return { days, reading }
    const more = read.some((d) => d <= next)
    if (!more && (full >= loads * LOAD_DAYS || rows >= loads * LOAD_ROWS)) return { days, reading, next }
    days.push(next)
  }
}

/**
 * The days a finished or reopened ticket changes, of those on screen: the
 * day it was finished on, or, for a day not shown, the one after it, whose
 * read names the day before. A reopen says no day: the one that shows the
 * ticket, else every one shown, as a technical ticket is only counted.
 */
export function daysToReread(shown: readonly number[], move: { key?: string; at: number; into: boolean; out: boolean }, holds: (day: number, key: string) => boolean, cal = here): number[] {
  const out = new Set<number>()
  if (move.into) {
    const day = dayStart(move.at, cal)
    const near = shown.includes(day) ? day : shown.filter((d) => d > day).sort((a, b) => a - b)[0]
    if (near !== undefined) out.add(near)
  }
  if (move.out) {
    const held = shown.filter((d) => move.key !== undefined && holds(d, move.key))
    for (const d of held.length ? held : shown) out.add(d)
  }
  return [...out]
}

/** The states that finish a ticket, by the workflows a workspace's tickets and projects move by. */
export function doneStates(...workflows: ({ states?: readonly { name: string; category: string }[] | null } | null | undefined)[]): Set<string> {
  return new Set(workflows.flatMap((w) => (w?.states ?? []).filter((st) => st.category === 'done').map((st) => st.name)))
}

/**
 * A day's part up to want rows: an answer stops at 8 KB as well as at its
 * limit, so it reads on from next_cursor until they are there. Its
 * rows_more is what is left after the last page read: a page that fails
 * after the first leaves those read, and the rest are asked for again. A
 * ticket reopened between two pages can come twice: its first row stays.
 */
export async function readOn(page: (limit: number, cursor?: string) => Promise<ProgressPage>, want: number): Promise<ProgressPage> {
  const left = leavingSignal() // each page after the first is the same reader's
  const first = await page(Math.min(want, LIMIT))
  const rows = [...(first.rows ?? [])]
  const held = new Set(rows.map((r) => r.key))
  let last = first
  while (last.next_cursor && rows.length < want) {
    const at = last.next_cursor
    try {
      const next = await readFor(left, () => page(Math.min(want - rows.length, LIMIT), at))
      if (!next.rows?.length) break
      rows.push(...next.rows.filter((r) => !held.has(r.key)))
      for (const r of rows) held.add(r.key)
      last = next
    } catch (e) {
      if (left?.aborted) throw e
      break
    }
  }
  return { ...first, rows, rows_more: last.rows_more, next_cursor: last.next_cursor }
}

/**
 * One project of a grouped day, or the tickets in none (no key): its rows
 * in the answer, and how many of its rows are not in it. A project the day
 * does not name has its heading from its rows, and no counts.
 */
export interface DayGroup {
  key?: string
  title?: string
  finished?: number
  technical: number
  rows: ProgressRow[]
  hidden: number
}

/**
 * A day read project by project, in the read's order: the projects it
 * names, those past them that only its rows name, and no project.
 */
export function dayGroups(d: Pick<ProgressPage, 'projects' | 'rows'>): { named: DayGroup[]; unnamed: DayGroup[]; none?: DayGroup } {
  const rows = d.rows ?? []
  const counted = (d.projects ?? []).map((p): DayGroup => {
    const own = rows.filter((r) => r.arc?.key === p.key)
    return { ...p, rows: own, hidden: Math.max(0, p.finished - p.technical - own.length) }
  })
  const unnamed = new Map<string, DayGroup>()
  for (const r of rows) {
    if (!r.arc || counted.some((g) => g.key === r.arc!.key)) continue
    const g = unnamed.get(r.arc.key) ?? { key: r.arc.key, title: r.arc.title, technical: 0, rows: [], hidden: 0 }
    g.rows.push(r)
    unnamed.set(r.arc.key, g)
  }
  return { named: counted.filter((g) => g.key), unnamed: [...unnamed.values()], none: counted.find((g) => !g.key) }
}

/** A project's name on one line with others: its title up to the first stop, at most 48 characters. */
export function shortTitle(title: string): string {
  const head = title.split(/[:.,] /)[0]!
  if (head.length <= 48) return head
  const cut = head.slice(0, 48)
  return `${cut.includes(' ') ? cut.slice(0, cut.lastIndexOf(' ')) : cut}…`
}

/** "3 technical tickets". */
export function technicalWords(n: number): string {
  return plural(n, 'technical ticket')
}

/**
 * The line that folds a day's technical tickets: how many, and in which
 * projects, most first, three of them named. The read puts no project last,
 * so they are sorted here. A board with no projects has the count alone.
 */
export function foldWords(d: Pick<ProgressPage, 'projects' | 'technical'>): string {
  const head = technicalWords(d.technical)
  const by = (d.projects ?? []).filter((p) => p.technical > 0).sort((a, b) => b.technical - a.technical)
  if (!by.some((p) => p.key)) return head
  const named = by.slice(0, 3)
  const left = d.technical - named.reduce((n, p) => n + p.technical, 0)
  const words = named.map((p) => `${p.technical} in ${p.key ? `${p.key} ${shortTitle(p.title ?? '')}`.trim() : 'no project'}`)
  return `${head}: ${words.join(', ')}${left > 0 ? `, ${left} in others` : ''}`
}

/** Who approved it, or closed it with no approval: the person by handle, else agents. Nothing where no move finished it. */
export function passedWords(r: Pick<ProgressRow, 'passed' | 'approved' | 'by'>): string {
  if (!r.passed) return ''
  return `${r.approved ? 'approved' : 'closed'} by ${r.passed === 'agents' ? 'agents' : (r.by ?? 'a person')}`
}
