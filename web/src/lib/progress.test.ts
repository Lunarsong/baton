import { describe, expect, it } from 'vitest'
import { dayBounds, dayGroups, daysShown, daysToReread, dayStart, doneStates, foldWords, passedWords, readOn, shortTitle, type Calendar, type DayRead, type ProgressPage, type ProgressRow } from './progress'

const H = 3_600_000

/** A calendar an hour ahead of UTC, two from 29 March to 25 October 2026 (both changes at 01:00 UTC), whatever zone the test runs in. */
const spring = Date.UTC(2026, 2, 29, 1)
const autumn = Date.UTC(2026, 9, 25, 1)
const ahead = (at: number) => (at >= spring && at < autumn ? 2 * H : H)
const zone: Calendar = {
  date: (at) => {
    const t = new Date(at + ahead(at))
    return [t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate()]
  },
  start: (y, m, d) => {
    const wall = Date.UTC(y, m, d)
    return wall - ahead(wall - H)
  },
}
const hours = (b: { from: string; until: string }) => (Date.parse(b.until) - Date.parse(b.from)) / H

describe('a day is the reader’s', () => {
  it('runs to the next date’s start, 23 or 25 hours where the clocks change', () => {
    const day = (y: number, m: number, d: number) => dayBounds(dayStart(Date.UTC(y, m, d, 12), zone), zone)
    expect(day(2026, 2, 28)).toEqual({ from: '2026-03-27T23:00:00.000Z', until: '2026-03-28T23:00:00.000Z' })
    expect(day(2026, 2, 29)).toEqual({ from: '2026-03-28T23:00:00.000Z', until: '2026-03-29T22:00:00.000Z' })
    expect(hours(day(2026, 2, 29))).toBe(23)
    expect(hours(day(2026, 9, 25))).toBe(25)
    // The day after starts where it ended.
    expect(day(2026, 9, 26).from).toBe(day(2026, 9, 25).until)
    // A month's end.
    expect(day(2026, 11, 31).until).toBe('2026-12-31T23:00:00.000Z')
  })
})

describe('daysShown', () => {
  const d = (n: number) => zone.start(2026, 11, n)
  const at = (n: number) => d(n) + 9 * H
  const read = (total: number, rows: number, earlier?: number): DayRead => ({ total, rows, earlier: earlier === undefined ? undefined : at(earlier) })
  const shown = (reads: [number, DayRead][], loads = 1) => daysShown(d(26), new Map(reads.map(([n, r]) => [d(n), r])), loads, zone)

  it('asks for today, then for the day that holds the newest ticket before it', () => {
    expect(shown([])).toEqual({ days: [d(26)], reading: true })
    expect(shown([[26, read(0, 0, 23)]])).toEqual({ days: [d(26), d(23)], reading: true })
  })

  it('stops at three days with something finished, an empty today not among them', () => {
    const reads: [number, DayRead][] = [[26, read(0, 0, 23)], [23, read(44, 3, 21)], [21, read(51, 0, 18)], [18, read(3, 1, 16)]]
    expect(shown(reads)).toEqual({ days: [26, 23, 21, 18].map(d), reading: false, next: d(16) })
  })

  it('stops at twelve rows, and Earlier goes on from there', () => {
    const reads: [number, DayRead][] = [[26, read(9, 6, 25)], [25, read(46, 6, 20)]]
    expect(shown(reads)).toEqual({ days: [d(26), d(25)], reading: false, next: d(20) })
    expect(shown(reads, 2)).toEqual({ days: [d(26), d(25), d(20)], reading: true })
  })

  it('ends where nothing is earlier: an empty workspace is one read', () => {
    expect(shown([[26, read(0, 0)]])).toEqual({ days: [d(26)], reading: false })
    expect(shown([[26, read(1, 1, 24)], [24, read(1, 0)]])).toEqual({ days: [d(26), d(24)], reading: false })
  })

  it('keeps a day it has read when a ticket finished today fills the load before it', () => {
    const before: [number, DayRead][] = [[26, read(0, 0, 23)], [23, read(4, 3, 21)], [21, read(5, 0, 18)], [18, read(3, 1, 16)]]
    const after: [number, DayRead][] = [[26, read(1, 1, 23)], ...before.slice(1)]
    expect(shown(after)).toEqual(shown(before))
  })

  it('keeps the days it has read while a new day is read, as at midnight', () => {
    expect(shown([[25, read(2, 2, 23)], [23, read(1, 1)]])).toEqual({ days: [26, 25, 23].map(d), reading: true })
  })

  it('never goes round on a read that names its own day', () => {
    expect(shown([[26, read(1, 1, 26)]])).toEqual({ days: [d(26)], reading: false })
  })
})

describe('daysToReread', () => {
  const [a, b, c] = [26, 23, 21].map((n) => zone.start(2026, 11, n)) as [number, number, number]
  const holds = (day: number, key: string) => day === b && key === 'PA-7'
  it('is the day alone', () => {
    expect(daysToReread([a, b, c], { key: 'PA-9', at: a + H, into: true, out: false }, holds, zone)).toEqual([a])
    expect(daysToReread([a, b, c], { key: 'PA-7', at: a + H, into: false, out: true }, holds, zone)).toEqual([b])
  })
  it('is the day after one not shown, whose read names the day before', () => {
    expect(daysToReread([a, b, c], { key: 'PA-9', at: b + 30 * H, into: true, out: false }, holds, zone)).toEqual([a])
    expect(daysToReread([a], { key: 'PA-9', at: a + 60 * H, into: true, out: false }, holds, zone)).toEqual([])
  })
  it('is every day shown when none shows the reopened ticket', () => {
    expect(daysToReread([a, b, c], { key: 'PA-8', at: a + H, into: false, out: true }, holds, zone)).toEqual([a, b, c])
  })
})

const row = (n: number, arc?: string): ProgressRow => ({ key: `PA-${n}`, title: `Ticket ${n}`, type: 'task', at: n, passed: 'agents', ...(arc ? { arc: { key: arc, title: `Project ${arc}` } } : {}) })
const answer = (p: Partial<ProgressPage>): ProgressPage => ({ total: 0, technical: 0, rows: [], rows_more: 0, projects: [], as_of_seq: 1, ...p })

describe('readOn', () => {
  /** A list of n, whose answers stop after size rows however many are asked for, as one of 8 KB does. */
  const server = (n: number, size: number, failAt?: number) => {
    const asked: [number, string | undefined][] = []
    const page = async (limit: number, cursor?: string) => {
      asked.push([limit, cursor])
      if (failAt === asked.length) throw new Error('busy')
      const from = Number(cursor ?? 0)
      const to = Math.min(n, from + Math.min(limit, size))
      return answer({ total: n, technical: n, rows: Array.from({ length: to - from }, (_, i) => row(from + i + 1)), rows_more: n - to, next_cursor: to < n ? String(to) : undefined })
    }
    return { page, asked }
  }

  it('reads on from an answer cut short until the number promised is there', async () => {
    const s = server(45, 33)
    const r = await readOn(s.page, 45)
    expect(r.rows!.map((x) => x.key)).toEqual(Array.from({ length: 45 }, (_, i) => `PA-${i + 1}`))
    expect(r.rows_more).toBe(0)
    expect(s.asked).toEqual([[45, undefined], [12, '33']])
  })

  it('stops at the number asked for, and says how many are left', async () => {
    const s = server(45, 33)
    const r = await readOn(s.page, 10)
    expect(r.rows).toHaveLength(10)
    expect(r.rows_more).toBe(35)
    expect(s.asked).toHaveLength(1)
  })

  it('keeps one row of a ticket that two pages hold, as one reopened between them can be', async () => {
    const pages = [answer({ rows: [row(1), row(2)], rows_more: 2, next_cursor: 'a' }), answer({ rows: [row(2), row(3)], rows_more: 0 })]
    const r = await readOn(async (_, cursor) => pages[cursor ? 1 : 0]!, 4)
    expect(r.rows!.map((x) => x.key)).toEqual(['PA-1', 'PA-2', 'PA-3'])
  })

  it('says what is left when a later page fails; a first page that fails is the read’s failure', async () => {
    const r = await readOn(server(45, 33, 2).page, 45)
    expect(r.rows).toHaveLength(33)
    expect(r.rows_more).toBe(12)
    await expect(readOn(server(45, 33, 1).page, 45)).rejects.toThrow('busy')
  })
})

describe('dayGroups', () => {
  const day = answer({
    total: 14,
    technical: 4,
    rows: [row(1, 'PA-20'), row(2, 'PA-20'), row(3, 'PA-30'), row(4, 'PA-30')],
    rows_more: 6,
    projects: [
      { key: 'PA-20', title: 'Gift cards', finished: 3, technical: 1 },
      { key: 'PA-30', title: 'Receipts', finished: 5, technical: 0 },
      { key: 'PA-40', title: 'Refunds', finished: 5, technical: 2 },
      { finished: 1, technical: 1 },
    ],
  })
  it('puts each row under its project, and says how many of a project’s are not in the answer', () => {
    const { named, unnamed, none } = dayGroups(day)
    expect(unnamed).toEqual([])
    expect([...named, none!].map((g) => [g.key, g.rows.map((r) => r.key), g.hidden, g.technical])).toEqual([
      ['PA-20', ['PA-1', 'PA-2'], 0, 1],
      ['PA-30', ['PA-3', 'PA-4'], 3, 0], // the rows stop inside it
      ['PA-40', [], 3, 2], // its rows come after the answer
      [undefined, [], 0, 1],
    ])
  })
  it('heads a row of a project the day does not name from the row’s own arc, with no counts', () => {
    const d = dayGroups({ projects: day.projects!.slice(0, 1), rows: [row(1, 'PA-20'), row(9, 'PA-50'), row(10, 'PA-50')] })
    expect(d.named.map((g) => g.rows.length)).toEqual([1])
    expect(d.unnamed).toEqual([{ key: 'PA-50', title: 'Project PA-50', technical: 0, hidden: 0, rows: [row(9, 'PA-50'), row(10, 'PA-50')] }])
    expect(d.none).toBeUndefined()
  })
})

describe('the words', () => {
  it('counts technical tickets by project, most first, no project in its place, three named', () => {
    const projects = [
      { key: 'PA-20', title: 'Gift cards: pay with one, or a part', finished: 3, technical: 3 },
      { key: 'PA-30', title: 'Receipts', finished: 2, technical: 0 },
      { key: 'PA-40', title: 'Refunds', finished: 1, technical: 1 },
      { key: 'PA-50', title: 'Search', finished: 2, technical: 2 },
      { finished: 39, technical: 37 },
    ]
    expect(foldWords({ technical: 43, projects })).toBe('43 technical tickets: 37 in no project, 3 in PA-20 Gift cards, 2 in PA-50 Search, 1 in others')
    // The projects past those named count here only by their technical tickets.
    expect(foldWords({ technical: 7, projects: projects.slice(0, 3) })).toBe('7 technical tickets: 3 in PA-20 Gift cards, 1 in PA-40 Refunds, 3 in others')
    expect(foldWords({ technical: 4, projects: projects.slice(0, 3) })).toBe('4 technical tickets: 3 in PA-20 Gift cards, 1 in PA-40 Refunds')
    expect(foldWords({ technical: 1, projects: [{ finished: 1, technical: 1 }] })).toBe('1 technical ticket')
  })
  it('names a project up to its first stop', () => {
    expect(shortTitle('Gift cards')).toBe('Gift cards')
    expect(shortTitle('Every screen of the checkout reads the same total as the receipt')).toBe('Every screen of the checkout reads the same…')
  })
  it('says who approved a ticket or, with no approval, who closed it, and nothing where no move did', () => {
    expect(passedWords({ passed: 'person', approved: true, by: 'lead' })).toBe('approved by lead')
    expect(passedWords({ passed: 'agents', approved: true })).toBe('approved by agents')
    expect(passedWords({ passed: 'person', by: 'lead' })).toBe('closed by lead')
    expect(passedWords({ passed: 'agents' })).toBe('closed by agents')
    expect(passedWords({})).toBe('')
  })
  it('takes the done states of every workflow, never a closed one', () => {
    expect([...doneStates({ states: [{ name: 'done', category: 'done' }, { name: 'dropped', category: 'closed' }] }, { states: [{ name: 'accepted', category: 'done' }] }, undefined)]).toEqual(['done', 'accepted'])
  })
})
