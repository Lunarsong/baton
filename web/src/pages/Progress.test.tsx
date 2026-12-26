// @vitest-environment jsdom
// The Progress page over answers in progress.get's shape: what it asks for,
// and what stands where. Its layout, focus rings and widths are the browser
// spec's (e2e/314-progress.spec.ts).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes, useNavigate, type NavigateFunction } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ProgressPage as Answer, ProgressRow } from '../lib/progress'

type Query = { from: string; until: string; arc?: string; part?: string; order?: string; limit: number; cursor?: string }
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true })

const H = 3_600_000
const now = new Date(2026, 11, 26, 12).getTime()
const day = (n: number) => new Date(2026, 11, n).getTime()

let asked: Query[] = []
let projects = 1
let answer: (q: Query) => Answer
let heard: ((es: unknown[]) => void) | undefined
let follow: { read: (after: string, signal: AbortSignal, short: boolean) => unknown; open: (after: string, resume: boolean, signal: AbortSignal) => unknown } | undefined
let feeds: Record<string, unknown>[] = []

vi.mock('../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: (f: () => unknown) => Promise.resolve(f()),
  api: {
    GET: (path: string, { params }: { params: { query: Query } }) => {
      if (path.endsWith('/config')) return { config: { workflow: { states: [{ name: 'doing', category: 'active' }, { name: 'done', category: 'done' }] } }, arc_workflow_effective: { states: [] } }
      if (path.endsWith('/tickets') && projects < 0) return Promise.reject(new Error('refused'))
      if (path.endsWith('/tickets')) return { tickets: Array.from({ length: projects }, () => ({ key: 'PA-20' })) }
      if (path.startsWith('/v1/events')) {
        feeds.push(params.query)
        return {}
      }
      if (path.endsWith('/progress')) {
        asked.push(params.query)
        return answer(params.query)
      }
      return { workspaces: [{ key: 'PA', name: 'Project A', open_tickets: 1 }] }
    },
  },
}))
vi.mock('../session', async (orig) => {
  const me = { person: { handle: 'lead', operator: false, display_name: 'lead' }, memberships: [{ workspace: 'PA', name: 'Project A', access: 'admin', roles: [] }] }
  return { ...((await orig()) as Record<string, unknown>), useMe: () => me, useSession: () => ({ me, isAdmin: () => true, membership: () => me.memberships[0] }) }
})
vi.mock('../lib/listFeed', () => ({
  ListFeed: class {
    constructor(o: { onEvents: (es: unknown[]) => void } & NonNullable<typeof follow>) {
      heard = o.onEvents
      follow = o
    }
    async run() {}
    stop() {}
    leave() {}
    back() {}
    offline() {}
    online() {}
  },
}))

const { ProgressPage } = await import('./Progress')
const { clearCache } = await import('../api/useApi')
const { progressPlaces } = await import('./progress/place')

const row = (n: number, arc?: string, more: Partial<ProgressRow> = {}): ProgressRow => ({
  key: `PA-${n}`,
  title: `Ticket ${n}`,
  type: 'task',
  line: `What **${n}** does now.`,
  at: 0,
  passed: 'agents',
  ...(arc ? { arc: { key: arc, title: `Project ${arc}: in full` } } : {}),
  ...more,
})
const page = (p: Partial<Answer>): Answer => ({ total: 0, technical: 0, rows: [], rows_more: 0, projects: [], as_of_seq: 9, ...p })
/** Rows from a list, cut after size of them, as an answer of 8 KB is. */
function part(all: ProgressRow[], q: Query, size = 50): Pick<Answer, 'rows' | 'rows_more' | 'next_cursor'> {
  const at = Number(q.cursor ?? 0)
  const to = Math.min(all.length, at + Math.min(q.limit, size))
  return { rows: all.slice(at, to), rows_more: all.length - to, next_cursor: to < all.length ? String(to) : undefined }
}
const onDay = (q: Query, n: number) => Date.parse(q.from) === day(n)

let root: ReturnType<typeof createRoot> | undefined
beforeEach(() => {
  vi.useFakeTimers({ now, toFake: ['Date', 'setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] })
  asked = []
  projects = 1
  heard = undefined
  localStorage.clear()
  clearCache()
  progressPlaces.forget()
})
afterEach(() => {
  if (root) act(() => root!.unmount())
  root = undefined
  document.body.innerHTML = ''
  vi.useRealTimers()
})
const settle = () => act(async () => void (await vi.advanceTimersByTimeAsync(20)))

let go: NavigateFunction
function Elsewhere() {
  go = useNavigate()
  return null
}

async function open(path = '/w/PA/progress') {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() =>
    root!.render(
      <MemoryRouter initialEntries={['/w/PA/board', path]}>
        <Elsewhere />
        <Routes>
          <Route path="*" element={null} />
          <Route path="/w/:ws/progress" element={<ProgressPage />} />
        </Routes>
      </MemoryRouter>,
    ),
  )
  await settle()
  return host
}
const texts = (el: ParentNode, sel: string) => [...el.querySelectorAll(sel)].map((e) => e.textContent)
const button = (el: ParentNode, name: string) => [...el.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)!
async function press(b: HTMLElement) {
  act(() => {
    b.focus()
    b.click()
  })
  await settle()
}

describe('a workspace that finished nothing', () => {
  it('says so after one read', async () => {
    answer = () => page({})
    const host = await open()
    expect(asked).toHaveLength(1)
    expect(asked[0]).toMatchObject({ from: new Date(day(26)).toISOString(), until: new Date(day(27)).toISOString(), order: 'pictures', limit: 6 })
    expect(host.querySelector('[data-testid="progress-empty"]')?.textContent).toContain('Nothing finished yet')
    expect(host.querySelector('[data-testid="progress-earlier"]')).toBeNull()
  })
})

describe('days', () => {
  it('passes over an empty today, draws a day all technical as one line, and Earlier goes on', async () => {
    const done: Record<number, number> = { 23: 4, 21: 51, 18: 1, 14: 2 }
    answer = (q) => {
      const at = Object.keys(done).map(Number).sort((a, b) => b - a)
      const n = at.find((d) => onDay(q, d))
      const next = at.find((d) => day(d) < Date.parse(q.from))
      return page({ total: n ? done[n] : 0, technical: n ? done[n] : 0, projects: n ? [{ key: 'PA-20', title: 'Gift cards: pay with one', finished: 1, technical: 1 }, { finished: done[n]! - 1, technical: done[n]! - 1 }].filter((p) => p.finished) : [], earlier_at: next && day(next) + 9 * H })
    }
    const host = await open()
    expect(texts(host, 'h2')).toEqual(['Wed 23 Dec · 4 finished', 'Mon 21 Dec · 51 finished', 'Fri 18 Dec · 1 finished'])
    expect(asked).toHaveLength(4)
    expect(texts(host, '[data-testid="progress-technical"] div > span')[1]).toBe('51 technical tickets: 50 in no project, 1 in PA-20 Gift cards')
    expect(host.querySelectorAll('[data-testid="progress-row"]')).toHaveLength(0)
    await press(button(host, 'Earlier'))
    expect(texts(host, 'h2')).toHaveLength(4)
    expect(document.activeElement?.textContent).toBe('Mon 14 Dec · 2 finished')
    expect(host.querySelector('[data-testid="progress-earlier"]')).toBeNull()
  })
})

describe('technical tickets', () => {
  const all = Array.from({ length: 45 }, (_, i) => row(100 + i, 'PA-20', { line: undefined }))
  beforeEach(() => {
    answer = (q) => page({ total: 45, technical: 45, projects: [{ key: 'PA-20', title: 'Gift cards', finished: 45, technical: 45 }], ...(q.part === 'technical' ? part(all, q, 33) : {}) })
  })

  it('open as ten titles, then all the rest, however many answers that takes', async () => {
    const host = await open()
    await press(button(host, 'Show 45 technical tickets'))
    const links = () => [...host.querySelectorAll<HTMLAnchorElement>('[data-testid="progress-titles"] a')]
    expect(links()).toHaveLength(10)
    expect(links()[0]!.getAttribute('href')).toBe('/t/PA-100')
    asked = []
    await press(button(host, 'Show 35 more of 45 technical tickets'))
    expect(asked.map((q) => [q.part, q.limit, q.cursor])).toEqual([['technical', 45, undefined], ['technical', 12, '33']])
    expect(links()).toHaveLength(45)
    expect(document.activeElement).toBe(links()[10])
    expect(host.querySelector('[data-testid="progress-more"]')).toBeNull()
    await press(button(host, 'Hide 45 technical tickets'))
    expect(links()).toHaveLength(0)
    await press(button(host, 'Show 45 technical tickets'))
    expect(links()).toHaveLength(10)
  })

  it('say what is left when an answer fails on the way, and read on when asked again', async () => {
    const whole = answer
    answer = (q) => {
      if (q.cursor) throw new Error('busy')
      return whole(q)
    }
    const host = await open()
    await press(button(host, 'Show 45 technical tickets'))
    await press(button(host, 'Show 35 more of 45 technical tickets'))
    expect(host.querySelectorAll('[data-testid="progress-titles"] a')).toHaveLength(33)
    answer = whole
    await press(button(host, 'Show 12 more of 45 technical tickets'))
    expect(host.querySelectorAll('[data-testid="progress-titles"] a')).toHaveLength(45)
  })
})

describe('the reader’s place', () => {
  /** Five days, each of 12 technical tickets and, on the 21st, two with rows. */
  const days = [24, 23, 21, 18, 14]
  let gone: string[] = []
  const scrolled = vi.fn()
  const world = (q: Query): Answer => {
    const n = days.find((d) => onDay(q, d))
    const next = days.find((d) => day(d) < Date.parse(q.from))
    if (!n) return page({ earlier_at: next && day(next) + 9 * H })
    const rows = (n === 21 ? [row(1), row(2)] : []).filter((r) => !gone.includes(r.key))
    const titles = Array.from({ length: 12 }, (_, i) => row(n * 100 + i, undefined, { line: undefined })).filter((r) => !gone.includes(r.key))
    return page({ total: rows.length + titles.length, technical: titles.length, projects: [{ finished: rows.length + titles.length, technical: titles.length }], earlier_at: next && day(next) + 9 * H, ...part(q.part === 'technical' ? titles : rows, q) })
  }
  const heads = (host: ParentNode) => texts(host, 'h2').map((t) => t!.split(' · ')[0])
  const titles = (host: ParentNode) => [...host.querySelectorAll<HTMLAnchorElement>('[data-testid="progress-titles"] a')]
  const to = async (where: string | number) => {
    act(() => void (typeof where === 'number' ? go(where) : go(where)))
    await settle()
  }
  /** Five days on screen, the 18th's twelve titles open, the page scrolled, and the link followed. */
  async function left(follow: (host: HTMLElement) => HTMLElement) {
    const host = await open()
    await press(button(host, 'Earlier'))
    await press(button(host.querySelector(`[data-day="${day(18)}"]`)!, 'Show 12 technical tickets'))
    await press(button(host, 'Show 2 more of 12 technical tickets'))
    vi.stubGlobal('scrollY', 640)
    const link = follow(host)
    await press(link)
    expect(host.querySelector('h2')).toBeNull()
    return host
  }
  beforeEach(() => {
    gone = []
    answer = world
    scrolled.mockClear()
    vi.stubGlobal('scrollTo', scrolled)
  })
  afterEach(() => vi.unstubAllGlobals())
  const all = ['Thu 24 Dec', 'Wed 23 Dec', 'Mon 21 Dec', 'Fri 18 Dec', 'Mon 14 Dec']

  it('is found again on Back from a ticket, and on Forward to the page: its days, its open lists, its scroll and the link followed', async () => {
    const host = await left((h) => titles(h)[11]!)
    for (const [away, back] of [[0, -1], [-1, 1]] as const) {
      if (away) await to(away)
      scrolled.mockClear()
      await to(back)
      expect(heads(host)).toEqual(all)
      expect(titles(host)).toHaveLength(12)
      expect(scrolled.mock.calls).toEqual([[expect.objectContaining({ top: 640 })]])
      expect(document.activeElement).toBe(titles(host)[11])
      vi.stubGlobal('scrollY', 640)
    }
  })

  it('is a visit’s own: opened anew, the page starts afresh', async () => {
    const host = await left((h) => titles(h)[0]!)
    scrolled.mockClear()
    await to('/w/PA/progress')
    expect(heads(host)).toEqual(all.slice(0, 3))
    expect(titles(host)).toHaveLength(0)
    expect(scrolled).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(document.body)
  })

  it.each([['at once', true], ['shown first as it was', false]])('has a day that changed since as it is now, %s; its heading takes the focus of a ticket that has left it', async (_, unread) => {
    const host = await left((h) => h.querySelector<HTMLElement>('[data-ticket="PA-1"] a')!)
    if (unread) clearCache()
    else await act(async () => void (await vi.advanceTimersByTimeAsync(60_000)))
    gone = ['PA-1', 'PA-1803']
    await to(-1)
    expect(heads(host)).toEqual(all)
    expect(titles(host).map((a) => a.getAttribute('href'))).not.toContain('/t/PA-1803')
    expect(titles(host)).toHaveLength(11)
    expect(document.activeElement?.textContent).toBe('Mon 21 Dec · 13 finished')
  })

  it('after a reload waits for the days and lists to be read, and leaves a reader who has moved on where they are', async () => {
    for (const moved of [false, true]) {
      const host = await left((h) => titles(h)[0]!)
      // A reload keeps the tab's session storage alone.
      const kept = sessionStorage.getItem('baton.progress-places')!
      progressPlaces.forget()
      sessionStorage.setItem('baton.progress-places', kept)
      clearCache()
      const lists: (() => void)[] = []
      const waits = (q: Query) => (q.part === 'technical' ? (new Promise((done) => lists.push(() => done(world(q)))) as unknown as Answer) : world(q))
      answer = waits
      scrolled.mockClear()
      await to(-1)
      expect(heads(host)).toEqual(all)
      expect(scrolled).not.toHaveBeenCalled()
      // Left and come back to before it was all there, it is still to be found.
      vi.stubGlobal('scrollY', 0)
      await to(1)
      await to(-1)
      if (moved) window.dispatchEvent(new Event('wheel'))
      for (const done of lists) done()
      await settle()
      expect(titles(host)).toHaveLength(12)
      if (!moved) expect(scrolled).toHaveBeenCalledWith(expect.objectContaining({ top: 640 }))
      expect(scrolled).toHaveBeenCalledTimes(moved ? 0 : 1)
      expect(document.activeElement).toBe(moved ? document.body : titles(host)[0])
      act(() => root!.unmount())
      root = undefined
      document.body.innerHTML = ''
      clearCache()
      progressPlaces.forget()
      answer = world
    }
  })
})

it('a page load’s first entry keeps its place in memory alone: every load names it alike', () => {
  const place = { y: 1, loads: 1, reads: [], opened: [] }
  progressPlaces.remember('default', place)
  progressPlaces.remember('a1b2', place)
  expect(progressPlaces.recall('default')).toEqual(place)
  expect(JSON.parse(sessionStorage.getItem('baton.progress-places')!)).toEqual([['a1b2', place]])
})

describe('a day grouped by project', () => {
  // Three projects with rows, the six of the answer stopping inside the second; one all technical; and no project.
  const a = [1, 2, 3, 4].map((n) => row(n, 'PA-20'))
  const b = [5, 6, 7].map((n) => row(n, 'PA-30'))
  const c = [8, 9].map((n) => row(n, 'PA-40'))
  const named = [
    { key: 'PA-20', title: 'Gift cards', finished: 5, technical: 1 },
    { key: 'PA-30', title: 'Receipts', finished: 3, technical: 0 },
    { key: 'PA-40', title: 'Refunds', finished: 2, technical: 0 },
    { key: 'PA-50', title: 'Search', finished: 2, technical: 2 },
    { finished: 1, technical: 1 },
  ]
  beforeEach(() => {
    answer = (q) => {
      const rows = q.arc === 'PA-30' ? b : q.arc === 'PA-40' ? c : [...a, ...b, ...c]
      const p = q.part === 'technical' ? part([row(60, 'PA-50'), row(61, 'PA-50')], q) : part(rows, q)
      return page({ total: 13, technical: 4, projects: named, ...p })
    }
  })
  const group = (host: ParentNode, key: string) => host.querySelector(`[data-project="${key}"]`)!
  const keys = (el: ParentNode) => [...el.querySelectorAll('[data-testid="progress-row"]')].map((r) => r.getAttribute('data-ticket'))

  it('is off at first, then one read a day in project order, remembered for this workspace', async () => {
    const host = await open()
    expect(asked.map((q) => q.order)).toEqual(['pictures'])
    expect(host.querySelector('[data-testid="progress-project"]')).toBeNull()
    asked = []
    await press(host.querySelector<HTMLElement>('[data-testid="progress-by-project"]')!)
    expect(asked.map((q) => [q.order, q.arc, q.limit])).toEqual([['project', undefined, 6]])
    expect(localStorage.getItem('baton.progress.byProject:PA')).toBe('on')
    expect([...host.querySelectorAll('[data-testid="progress-project"]')].map((g) => g.getAttribute('data-project'))).toEqual(['PA-20', 'PA-30', 'PA-40', 'PA-50', 'none'])
  })

  it('has Show more where the rows stop, and Show on a later project, each reading that project alone', async () => {
    localStorage.setItem('baton.progress.byProject:PA', 'on')
    const host = await open()
    expect(asked).toHaveLength(1)
    expect(keys(group(host, 'PA-20'))).toEqual(['PA-1', 'PA-2', 'PA-3', 'PA-4'])
    expect(group(host, 'PA-20').textContent).toContain('1 technical ticketShow')
    expect(keys(group(host, 'PA-30'))).toEqual(['PA-5', 'PA-6'])
    expect(keys(group(host, 'PA-40'))).toEqual([])
    expect(group(host, 'PA-40').textContent).toContain('2 finishedShow')
    expect(group(host, 'PA-50').textContent).toContain('2 technical ticketsShow')
    expect(group(host, 'PA-20').querySelector('h3 a')?.getAttribute('href')).toBe('/t/PA-20')
    asked = []
    await press(button(group(host, 'PA-30'), 'Show 1 more of Receipts'))
    await press(button(group(host, 'PA-40'), 'Show 2 tickets of Refunds'))
    await press(button(group(host, 'PA-50'), 'Show 2 technical tickets of Search'))
    await press(button(group(host, 'none'), 'Show 1 technical ticket in no project'))
    expect(asked.map((q) => [q.arc, q.part])).toEqual([['PA-30', 'rows'], ['PA-40', 'rows'], ['PA-50', 'technical'], ['none', 'technical']])
    expect(keys(group(host, 'PA-30'))).toEqual(['PA-5', 'PA-6', 'PA-7'])
    expect(keys(group(host, 'PA-40'))).toEqual(['PA-8', 'PA-9'])
    expect(group(host, 'PA-50').querySelectorAll('[data-testid="progress-titles"] a')).toHaveLength(2)
  })

  it('counts the projects past those the day names in words alone, and heads their rows from the rows', async () => {
    localStorage.setItem('baton.progress.byProject:PA', 'on')
    const whole = answer
    answer = (q) => ({ ...whole(q), projects: named.filter((p) => p.key !== 'PA-30'), more_projects: { projects: 2, finished: 4, technical: 1 } })
    const host = await open()
    const line = host.querySelector('[data-testid="progress-more-projects"]')!
    expect(line.textContent).toBe('2 more projects · 4 finished')
    expect(line.querySelector('button')).toBeNull()
    expect([...host.querySelectorAll('[data-testid="progress-project"]')].map((g) => g.getAttribute('data-project'))).toEqual(['PA-20', 'PA-40', 'PA-50', 'PA-30', 'none'])
    expect(group(host, 'PA-30').querySelector('h3')?.textContent).toBe('Project PA-30: in fullPA-30')
    expect(keys(group(host, 'PA-30'))).toEqual(['PA-5', 'PA-6'])
  })

  it('has no switch on a board with no projects, whatever this browser remembers', async () => {
    localStorage.setItem('baton.progress.byProject:PA', 'on')
    projects = 0
    const host = await open()
    expect(host.querySelector('[data-testid="progress-by-project"]')).toBeNull()
    expect(host.querySelector('[data-testid="progress-project"]')).toBeNull()
  })
})

describe('a read that fails', () => {
  const byPictures = () => page({ total: 1, rows: [row(1, 'PA-20')], projects: [{ key: 'PA-20', title: 'Gift cards', finished: 1, technical: 0 }] })
  it('of the switch says so over the day as it was, and Try again draws it by project', async () => {
    let refuse = true
    answer = (q) => {
      if (q.order === 'project' && refuse) throw new Error('refused')
      return byPictures()
    }
    const host = await open()
    await press(host.querySelector<HTMLElement>('[data-testid="progress-by-project"]')!)
    expect(host.querySelectorAll('[data-testid="progress-row"]')).toHaveLength(1)
    expect(host.querySelector('[data-testid="progress-project"]')).toBeNull()
    expect(host.querySelector('[data-testid="progress-day"] [role="alert"]')).not.toBeNull()
    refuse = false
    await press(button(host, 'Try again'))
    expect(host.querySelectorAll('[data-testid="progress-project"]')).toHaveLength(1)
    expect(host.querySelector('[role="alert"]')).toBeNull()
  })

  it('of Earlier’s leaves one way to try again, with the focus on it, and goes on from there', async () => {
    let refuse = true
    answer = (q) => {
      const at = [24, 23, 22, 21].find((d) => onDay(q, d))
      if (at === 21 && refuse) throw new Error('refused')
      const next = [24, 23, 22, 21].find((d) => day(d) < Date.parse(q.from))
      return page({ total: at ? 1 : 0, technical: at ? 1 : 0, projects: at ? [{ finished: 1, technical: 1 }] : [], earlier_at: next && day(next) + 9 * H })
    }
    const host = await open()
    const again = () => [...host.querySelectorAll('button')].filter((b) => b.textContent === 'Try again')
    await press(button(host, 'Earlier'))
    expect(host.querySelector('[role="alert"]')).not.toBeNull()
    expect(host.querySelector('[data-testid="progress-earlier"]')).toBeNull()
    expect(again()).toHaveLength(1)
    expect(document.activeElement).toBe(again()[0])
    refuse = false
    await press(again()[0]!)
    expect(texts(host, 'h2')).toHaveLength(4)
    expect(document.activeElement?.textContent).toBe('Mon 21 Dec · 1 finished')
  })

  it('of Show more puts the focus on Try again, then on the first new ticket', async () => {
    let refuse = true
    const all = Array.from({ length: 14 }, (_, i) => row(i + 1))
    answer = (q) => {
      if (q.limit > 6 && refuse) throw new Error('refused')
      return onDay(q, 26) ? page({ total: 14, projects: [{ finished: 14, technical: 0 }], ...part(all, q) }) : page({})
    }
    const host = await open()
    await press(button(host, 'Show 8 more on Sat 26 Dec'))
    expect(document.activeElement?.textContent).toBe('Try again')
    await press(button(host, 'Try again'))
    expect(document.activeElement?.textContent).toBe('Try again')
    refuse = false
    await press(button(host, 'Try again'))
    expect(host.querySelectorAll('[data-testid="progress-row"]')).toHaveLength(14)
    expect(document.activeElement?.getAttribute('href')).toBe('/t/PA-7')
  })

  it('of whether there are projects leaves the switch where this browser has it on', async () => {
    localStorage.setItem('baton.progress.byProject:PA', 'on')
    projects = -1
    answer = byPictures
    const host = await open()
    const by = host.querySelector<HTMLInputElement>('[data-testid="progress-by-project"]')
    expect(by?.checked).toBe(true)
  })
})

describe('a row', () => {
  it('draws its line’s Markdown, who approved it, its project, and three pictures and "+n", which opens the ticket', async () => {
    const pic = (i: number) => ({ id: `at_0000000000000000000000000${i}`, ticket: 'PA-1', state: 'ready' as const, filename: `shot-${i}.png`, sha256: 'a'.repeat(64) })
    answer = (q) =>
      onDay(q, 26)
        ? page({ total: 4, rows: [row(1, 'PA-20', { passed: 'person', approved: true, by: 'lead', pictures: [pic(1), pic(2), pic(3)], pictures_more: 2 }), row(20, 'PA-20', { arc_finished: true, passed: 'person', approved: true, by: 'sam' }), row(2, 'PA-20', { passed: undefined }), row(3, undefined, { passed: undefined })], projects: [{ key: 'PA-20', title: 'Gift cards', finished: 4, technical: 0 }] })
        : page({})
    const host = await open()
    const [one, two, three, four] = [...host.querySelectorAll('[data-testid="progress-row"]')]
    expect(one!.querySelector('strong')?.textContent).toBe('1')
    expect(one!.textContent).toContain('PA-20 Project PA-20·approved by lead')
    expect(one!.querySelectorAll('[data-testid="progress-pictures"] img')).toHaveLength(3)
    expect([...one!.querySelectorAll('img')].every((i) => /\/thumbnail/.test(i.getAttribute('src') ?? ''))).toBe(true)
    expect(button(one!, '2 more pictures: open PA-1').textContent).toBe('+2')
    expect(two!.textContent).toContain('Project finished·approved by sam')
    // No move finished these: their project alone, or nothing.
    expect(three!.textContent).toMatch(/PA-20 Project PA-20$/)
    expect(four!.textContent).toMatch(/does now\.$/)
  })
})

describe('one project', () => {
  it('is read with ?arc=, with a way back to all and no switch', async () => {
    answer = () => page({ total: 1, rows: [row(1, 'PA-20')], projects: [{ key: 'PA-20', title: 'Gift cards', finished: 1, technical: 0 }] })
    const host = await open('/w/PA/progress?arc=PA-20')
    expect(asked.map((q) => q.arc)).toEqual(['PA-20'])
    expect(host.querySelector('[data-testid="progress-only"]')?.textContent).toBe('Only PA-20 Gift cardsShow every project')
    expect(host.querySelector('[data-testid="progress-by-project"]')).toBeNull()
  })
})

describe('live', () => {
  it('a ticket finished or reopened reads its day again, and no other', async () => {
    answer = (q) => page(onDay(q, 26) ? { total: 1, rows: [row(1)], earlier_at: day(24) + H } : { total: 1, rows: [row(2)] })
    await open()
    expect(asked).toHaveLength(2)
    const hear = async (es: unknown[]) => {
      asked = []
      act(() => heard!(es))
      await act(async () => void (await vi.advanceTimersByTimeAsync(1100)))
      return asked.map((q) => Date.parse(q.from))
    }
    const move = (key: string, from: string, to: string) => ({ type: 'ticket.transitioned', workspace: 'PA', seq: 10, at: now, object: key, tickets: [key], data: { from, to } })
    expect(await hear([move('PA-9', 'doing', 'done')])).toEqual([day(26)])
    expect(await hear([move('PA-2', 'done', 'doing')])).toEqual([day(24)])
    expect(await hear([move('PA-3', 'todo', 'doing')])).toEqual([])
    // An event has its from and to only where it is asked for whole.
    const { signal } = new AbortController()
    feeds = []
    await follow!.read('PA:9', signal, true)
    await follow!.open('PA:9', false, signal)
    expect(feeds).toEqual([expect.objectContaining({ after: 'PA:9', full: true }), expect.objectContaining({ after: 'PA:9', full: true })])
  })
})
