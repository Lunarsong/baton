import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import type { FeedEvent, FeedPage } from '../api/types'
import { Feed, stopOnPageHide, watchNetwork, type FeedStatus } from './feed'
import { cutBy, FeedClock, HandSight, limited, noSleep, pastItsHead } from './feedClock.test-util'
import { ASK_MS, HeldReads, HUNG_MS, LATE_MS, TRY_MS, UNSEEN_MS } from './heldReads'

function ev(seq: number): FeedEvent {
  return { seq, at: seq * 1000, type: 'ticket.updated', object_type: 'ticket', object: `t_${seq}`, actor: { handle: 'impl-1', kind: 'agent' } }
}

function page(events: FeedEvent[], head: number, epoch = 'e1'): FeedPage {
  const last = events.length ? events[events.length - 1].seq : head
  return { epoch, events, next_after: last, has_more: false, head_seq: head }
}

/** A scripted feed: each read takes the next step, a page or an error. */
function scripted(steps: (FeedPage | Error)[]) {
  const afters: number[] = []
  const waits: boolean[] = []
  const marks: (string | undefined)[] = []
  let feed: Feed | undefined
  const read = async (after: number, _signal: AbortSignal, wait: boolean, mark?: string) => {
    afters.push(after)
    waits.push(wait)
    marks.push(mark)
    const s = steps.shift()
    if (!s) {
      feed?.stop()
      throw new Error('done')
    }
    if (s instanceof Error) throw s
    return s
  }
  return { afters, waits, marks, read, bind: (f: Feed) => (feed = f) }
}

describe('Feed (ui_feed_resume)', () => {
  it('hands on each event once, in order, and resumes from its cursor after a failure', async () => {
    const sc = scripted([page([ev(11), ev(12)], 12), new Error('connection reset'), page([ev(13)], 13)])
    const got: number[] = []
    const states: FeedStatus['state'][] = []
    const f = new Feed({ read: sc.read, after: 10, onEvents: (es) => got.push(...es.map((e) => e.seq)), onStatus: (s) => states.push(s.state), sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(got).toEqual([11, 12, 13])
    expect(sc.afters).toEqual([10, 12, 12, 13])
    expect(states).toContain('reconnecting')
    expect(states.at(-1)).toBe('stopped')
  })

  it('drops events at or before its cursor', async () => {
    const sc = scripted([page([ev(9), ev(10), ev(11)], 11)])
    const got: number[] = []
    const f = new Feed({ read: sc.read, after: 10, onEvents: (es) => got.push(...es.map((e) => e.seq)), sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(got).toEqual([11])
  })
})

describe('Feed (ui_feed_live_at_once)', () => {
  it('answers at once until caught up, so the mark says live without waiting out a long-poll', async () => {
    const more = { ...page([ev(11)], 12), has_more: true }
    const sc = scripted([page([], 10), page([], 10), new Error('connection reset'), more, page([ev(12)], 12), page([], 12)])
    const states: FeedStatus['state'][] = []
    const f = new Feed({ read: sc.read, after: 10, onEvents: () => {}, onStatus: (s) => states.push(s.state), sleep: noSleep })
    sc.bind(f)
    await f.run()
    // First read: at once. Then long-polls; after the failure, at once again;
    // after a page with has_more, at once; then long-polls.
    expect(sc.waits).toEqual([false, true, true, false, false, true, true])
    expect(states.slice(0, 2)).toEqual(['connecting', 'live'])
  })

  it('starts with a long-poll, live as of the page\'s own read, when the server has just answered it (BAT-160)', async () => {
    const sc = scripted([page([ev(11)], 11), page([], 11)])
    const marks: FeedStatus[] = []
    const f = new Feed({ read: sc.read, after: 10, answered: 5000, onEvents: () => {}, onStatus: (s) => marks.push(s), sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(sc.waits).toEqual([true, true, true])
    expect(sc.afters).toEqual([10, 11, 11])
    expect(marks[0]).toEqual({ state: 'live', asOf: 5000 })
  })
})

describe('Feed', () => {
  it('restarts from head_seq when the epoch changes', async () => {
    const sc = scripted([page([ev(11)], 11, 'e1'), page([], 4, 'e2'), page([ev(5)], 5, 'e2')])
    const got: number[] = []
    let resets = 0
    const f = new Feed({ read: sc.read, after: 10, onEvents: (es) => got.push(...es.map((e) => e.seq)), onReset: () => resets++, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(resets).toBe(1)
    expect(got).toEqual([11, 5])
    expect(sc.afters).toEqual([10, 11, 4, 5])
  })

  it('a restore to before its cursor is seen by the refusal, whatever the epoch: it hands on nothing old, and follows from the head', async () => {
    const sc = scripted([page([], 12), pastItsHead(), page([ev(1), ev(2)], 4), page([ev(5)], 5)])
    const got: number[] = []
    const resets: number[] = []
    const f = new Feed({ read: sc.read, after: 12, onEvents: (es) => got.push(...es.map((e) => e.seq)), onReset: (p) => resets.push(p.head_seq), sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(resets).toEqual([4])
    expect(sc.afters).toEqual([12, 12, 0, 4, 5])
    expect(got).toEqual([5])
  })

  /** What event.read answers a place that is not in its history with, its head at head. */
  const cut = (head: number, next_mark: string): FeedPage => ({ ...page([], head, 'restarted-1'), next_mark, restarted: true })

  it.each([
    ['once it follows', [{ ...page([ev(11)], 11), next_mark: 'aaaaaaaa' }], [10, 11, 15, 16], [undefined, 'aaaaaaaa', 'bbbbbbbb', 'cccccccc'], [11, 16]],
    ['at its first read', [], [10, 15, 16], [undefined, 'bbbbbbbb', 'cccccccc'], [16]],
  ] as [string, FeedPage[], number[], (string | undefined)[], number[]][])('a place that is not in the server’s history, %s, starts its reader again once, and it follows from the head with the head’s mark (ui_feed_restarted)', async (_when, before, afters, marks, events) => {
    const sc = scripted([...before, cut(15, 'bbbbbbbb'), { ...page([ev(16)], 16), next_mark: 'cccccccc' }])
    const got: number[] = []
    let resets = 0
    const f = new Feed({ read: sc.read, after: 10, onEvents: (es) => got.push(...es.map((e) => e.seq)), onReset: () => resets++, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(resets).toBe(1)
    expect(got).toEqual(events)
    expect(sc.afters).toEqual(afters)
    expect(sc.marks).toEqual(marks)
  })

  it('an older server, which takes no mark, is read again from the start without one, and followed from its head', async () => {
    const sc = scripted([pastItsHead('mark'), page([ev(1), ev(2)], 12), page([ev(13)], 13)])
    const got: number[] = []
    let resets = 0
    const f = new Feed({ read: sc.read, after: 12, mark: 'aaaaaaaa', onEvents: (es) => got.push(...es.map((e) => e.seq)), onReset: () => resets++, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(sc.marks).toEqual(['aaaaaaaa', undefined, undefined, undefined])
    expect(sc.afters).toEqual([12, 0, 12, 13])
    expect(got).toEqual([13])
    expect(resets).toBe(1)
  })

  it('stops for good on a fatal error', async () => {
    const sc = scripted([new Error('401')])
    const states: FeedStatus['state'][] = []
    const f = new Feed({ read: sc.read, after: 0, onEvents: () => {}, onStatus: (s) => states.push(s.state), fatal: () => true, sleep: noSleep })
    await f.run()
    expect(sc.afters).toEqual([0])
    expect(states).toEqual(['connecting', 'stopped'])
  })
})

describe('stopOnPageHide (ui_feed_pagehide)', () => {
  it('stops the feed, and its long-poll, when the page is left', async () => {
    let signal: AbortSignal | undefined
    const f = new Feed({
      read: (_after, s) => {
        signal = s
        return new Promise<FeedPage>(() => {})
      },
      after: 0,
      onEvents: () => {},
    })
    const target = new EventTarget()
    const unlisten = stopOnPageHide(f, target as unknown as Window)
    void f.run()
    await Promise.resolve()
    expect(signal?.aborted).toBe(false)
    target.dispatchEvent(new Event('pagehide'))
    expect(signal?.aborted).toBe(true)
    unlisten()
  })

  /** The browser's events as a page is left, and as the Back button brings it back, with and without the change of sight between. */
  for (const seen of [true, false]) {
    it(`a page the Back button brings back reads on from its cursor, once, ${seen ? 'where the browser says it was hidden' : 'where it says nothing of that'} (ui_feed_back)`, async () => {
      const s = heldServer()
      const target = new EventTarget()
      const unlisten = stopOnPageHide(s.f, target as unknown as Window)
      void s.f.run()
      target.dispatchEvent(new Event('pageshow'))
      await s.clock.pass(0)
      for (let i = 0; i < 2; i++) {
        target.dispatchEvent(new Event('pagehide'))
        if (seen) s.sight.hide()
        await s.clock.pass(60 * 60_000)
        expect(s.open()).toBe(0)
        s.commit()
        if (seen) s.sight.show()
        target.dispatchEvent(new Event('pageshow'))
        await s.clock.pass(0)
      }
      expect(s.reads).toEqual(['now 10', 'held 10', 'now 10', 'held 11', 'now 11', 'held 12'])
      expect(s.got).toEqual([11, 12])
      expect([...new Set(s.states())]).toEqual(['connecting', 'live'])
      unlisten()
      s.f.stop()
    })
  }

  it('brought back where the browser says only that it was hidden, it stays live past the time a hidden page rests at', async () => {
    const s = heldServer()
    const target = new EventTarget()
    const unlisten = stopOnPageHide(s.f, target as unknown as Window)
    void s.f.run()
    await s.clock.pass(0)
    target.dispatchEvent(new Event('pagehide'))
    s.sight.hide()
    s.sight.showUnsaid()
    target.dispatchEvent(new Event('pageshow'))
    await s.clock.pass(2 * UNSEEN_MS)
    expect(s.open()).toBe(1)
    unlisten()
    s.f.stop()
  })

  it('left before its first read answered, it reads nothing until it is back; brought back behind another tab, until it is looked at', async () => {
    const s = heldServer()
    const target = new EventTarget()
    const unlisten = stopOnPageHide(s.f, target as unknown as Window)
    s.slow.by = new Promise(() => {})
    void s.f.run()
    await s.clock.pass(0)
    target.dispatchEvent(new Event('pagehide'))
    s.slow.by = undefined
    s.sight.hide()
    await s.clock.pass(60_000)
    target.dispatchEvent(new Event('pageshow'))
    await s.clock.pass(60_000)
    expect(s.reads).toEqual(['now 10'])
    s.sight.show()
    await s.clock.pass(60_000)
    expect(s.reads).toEqual(['now 10', 'now 10', 'held 10'])
    unlisten()
    s.f.stop()
  })
})

describe('watchNetwork (ui_feed_offline, audit F38)', () => {
  it('stops saying live the moment the browser goes offline, while a long-poll is still held', async () => {
    const states: FeedStatus['state'][] = []
    let reads = 0
    const f = new Feed({
      // The first read answers at once; the second is a long-poll that never ends.
      read: async () => {
        reads++
        if (reads === 1) return page([], 5)
        return new Promise<FeedPage>(() => {})
      },
      after: 0,
      onEvents: () => {},
      onStatus: (s) => states.push(s.state),
    })
    const target = new EventTarget()
    const unwatch = watchNetwork(f, target as unknown as Window)
    void f.run()
    await new Promise((r) => setTimeout(r, 0))
    expect(states.at(-1)).toBe('live')
    target.dispatchEvent(new Event('offline'))
    expect(states.at(-1)).toBe('reconnecting')
    unwatch()
    f.stop()
  })

  it('reads again as soon as the browser is back online, not after its back-off', async () => {
    const steps: (FeedPage | Error)[] = [new Error('offline'), page([ev(6)], 6)]
    const got: number[] = []
    let f: Feed | undefined = undefined
    // A back-off that would last forever: only an abort ends it.
    const sleep = (_ms: number, signal: AbortSignal) => new Promise<void>((resolve) => signal.addEventListener('abort', () => resolve(), { once: true }))
    f = new Feed({
      read: async () => {
        const s = steps.shift()
        if (!s) {
          f?.stop()
          throw new Error('done')
        }
        if (s instanceof Error) throw s
        return s
      },
      after: 5,
      onEvents: (es) => got.push(...es.map((e) => e.seq)),
      sleep,
    })
    const target = new EventTarget()
    const unwatch = watchNetwork(f, target as unknown as Window)
    const done = f.run()
    await new Promise((r) => setTimeout(r, 0))
    expect(got).toEqual([])
    target.dispatchEvent(new Event('online'))
    await done
    expect(got).toEqual([6])
    unwatch()
  })
})

/** A server that holds a waiting read until an event comes, on a clock and a page moved by hand. */
function heldServer(o: { hidden?: boolean; answered?: boolean } = {}) {
  const clock = new FeedClock()
  const sight = new HandSight(o.hidden)
  const reads: string[] = []
  const got: number[] = []
  const marks: FeedStatus[] = []
  let events: FeedEvent[] = []
  let head = 10
  let open = 0
  let news = () => {}
  /** What the next reads throw, held ones and those answered at once. */
  const refuse: { held?: Error; now?: Error } = {}
  /** What the reads that ask for an answer at once wait on first. */
  const slow: { by?: Promise<void> } = {}
  const f = new Feed({
    after: head,
    answered: o.answered ? clock.now() : undefined,
    now: clock.now,
    sleep: clock.sleep,
    sight,
    onEvents: (es) => got.push(...es.map((e) => e.seq)),
    onStatus: (s) => marks.push(s),
    read: async (after, signal, wait) => {
      reads.push(`${wait ? 'held' : 'now'} ${after}`)
      const no = wait ? refuse.held : refuse.now
      if (no) throw no
      if (!wait && slow.by) await cutBy(slow.by, signal)
      if (wait && head <= after) {
        open++
        try {
          await new Promise<void>((resolve, reject) => {
            news = resolve
            signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')), { once: true })
          })
        } finally {
          open--
        }
      }
      return page(events.filter((e) => e.seq > after), head)
    },
  })
  return {
    clock,
    sight,
    reads,
    got,
    marks,
    refuse,
    slow,
    f,
    states: () => marks.map((m) => m.state),
    open: () => open,
    commit: () => {
      events = [...events, ev(++head)]
      news()
    },
  }
}

describe('Feed out of sight (BAT-279)', () => {
  it('gives its held read up once hidden for a while, reads nothing meanwhile, and reads on from its cursor at once when looked at again', async () => {
    const s = heldServer()
    void s.f.run()
    await s.clock.pass(0)
    expect(s.open()).toBe(1)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    expect(s.open()).toBe(0)
    s.commit()
    await s.clock.pass(10 * 60_000)
    expect(s.reads).toEqual(['now 10', 'held 10'])
    expect(s.got).toEqual([])

    s.sight.show()
    await s.clock.pass(0)
    expect(s.reads).toEqual(['now 10', 'held 10', 'now 10', 'held 11'])
    expect(s.got).toEqual([11])
    // Nothing failed, so the mark never said so.
    expect([...new Set(s.states())]).toEqual(['connecting', 'live'])
    expect(s.marks.at(-1)?.asOf).toBe(s.clock.now())
    s.f.stop()
  })

  it('a flip to another tab and back costs nothing: the held read stays', async () => {
    const s = heldServer()
    void s.f.run()
    await s.clock.pass(0)
    for (let i = 0; i < 3; i++) {
      s.sight.hide()
      await s.clock.pass(UNSEEN_MS - 1)
      s.sight.show()
      await s.clock.pass(1)
    }
    await s.clock.pass(60_000)
    expect(s.reads).toEqual(['now 10', 'held 10'])
    expect(s.open()).toBe(1)
    s.f.stop()
  })

  it('opened out of sight, it reads once and holds nothing until it is looked at', async () => {
    const s = heldServer({ hidden: true })
    void s.f.run()
    await s.clock.pass(60_000)
    expect(s.reads).toEqual(['now 10'])
    expect(s.states()).toEqual(['connecting', 'live'])
    s.sight.show()
    await s.clock.pass(0)
    expect(s.reads).toEqual(['now 10', 'now 10', 'held 10'])
    s.f.stop()
  })

  it('looked at again, it says live no longer than its read may take: one that hangs says reconnecting, as of the last answer, until it answers', async () => {
    const s = heldServer()
    void s.f.run()
    await s.clock.pass(0)
    const left = s.clock.now()
    s.sight.hide()
    await s.clock.pass(60 * 60_000)
    let answer = () => {}
    s.slow.by = new Promise((r) => (answer = r))
    s.sight.show()
    await s.clock.pass(LATE_MS - 1)
    expect(s.states()).toEqual(['connecting', 'live'])
    await s.clock.pass(1)
    expect(s.marks.at(-1)).toEqual({ state: 'reconnecting', asOf: left })
    answer()
    await s.clock.pass(0)
    expect(s.marks.at(-1)).toEqual({ state: 'live', asOf: s.clock.now() })
    // Answered in time, nothing is said, however long the held read after it lasts.
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.sight.show()
    await s.clock.pass(60_000)
    expect(s.states()).toEqual(['connecting', 'live', 'reconnecting', 'live', 'live'])
    s.f.stop()
  })

  it('a read at once that never answers is ended as failed after a while, and asked again from the same cursor', async () => {
    const s = heldServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.commit()
    s.slow.by = new Promise(() => {})
    s.sight.show()
    await s.clock.pass(HUNG_MS - 1)
    expect(s.reads).toEqual(['now 10', 'held 10', 'now 10'])
    // The network is well again: only a read that is asked again finds out.
    s.slow.by = undefined
    await s.clock.pass(1)
    expect(s.states().at(-1)).toBe('reconnecting')
    await s.clock.pass(1000)
    expect(s.reads.slice(3)).toEqual(['now 10', 'held 11'])
    expect(s.got).toEqual([11])
    expect(s.states().at(-1)).toBe('live')
    // One that answered is not ended, nor is the held read after it, however long it lasts.
    await s.clock.pass(10 * HUNG_MS)
    expect(s.reads).toHaveLength(5)
    s.f.stop()
  })

  it('asleep before its time out of sight ran out, it reads at once when looked at again rather than trust the read it held', async () => {
    const s = heldServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    s.clock.asleep(60 * 60_000)
    s.sight.show()
    await s.clock.pass(0)
    expect(s.reads).toEqual(['now 10', 'held 10', 'now 10', 'held 10'])
    expect(s.open()).toBe(1)
    expect([...new Set(s.states())]).toEqual(['connecting', 'live'])
    s.f.stop()
  })

  it('looked at again while it waits after a failure, it reads at once', async () => {
    const s = heldServer()
    s.refuse.now = new Error('connection reset')
    void s.f.run()
    await s.clock.pass(0)
    expect(s.states()).toEqual(['connecting', 'reconnecting'])
    s.refuse.now = undefined
    s.sight.hide()
    s.sight.show()
    await s.clock.pass(0)
    expect(s.states().at(-1)).toBe('live')
    s.f.stop()
  })

  it('the network gone and back while nobody looked is not said, as nothing failed', async () => {
    const s = heldServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.f.offline()
    await s.clock.pass(60_000)
    s.f.online()
    s.sight.show()
    await s.clock.pass(0)
    expect([...new Set(s.states())]).toEqual(['connecting', 'live'])
    s.f.stop()
  })

  it('stopped while out of sight, it ends', async () => {
    const s = heldServer()
    const run = s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.f.stop()
    await run
    expect(s.sight.followers).toBe(0)
    s.sight.show()
    await s.clock.pass(60_000)
    expect(s.reads).toHaveLength(2)
  })

  it('failing while nobody looks, it stops reading until it is looked at', async () => {
    const s = heldServer({ hidden: true })
    s.refuse.now = new Error('connection reset')
    void s.f.run()
    await s.clock.pass(60 * 60_000)
    expect(s.reads).toEqual(['now 10'])
    s.refuse.now = undefined
    s.sight.show()
    await s.clock.pass(0)
    expect(s.states()).toEqual(['connecting', 'reconnecting', 'live'])
    s.f.stop()
  })

  it('twenty looks and twenty waits leave nothing listening to the page or to the feed', async () => {
    const s = heldServer()
    void s.f.run()
    for (let i = 0; i < 20; i++) {
      s.sight.hide()
      await s.clock.pass(UNSEEN_MS)
      s.sight.show()
      await s.clock.pass(0)
    }
    expect(s.sight.followers).toBe(1)
    s.f.stop()

    const { signal } = new AbortController()
    const on = vi.spyOn(signal, 'addEventListener')
    const off = vi.spyOn(signal, 'removeEventListener')
    const held = new HeldReads({ sleep: noSleep, sight: s.sight })
    for (let i = 0; i < 20; i++) {
      await held.hold(signal, async () => {})
      await held.pause(1, signal)
      await held.atOnce(signal, async () => {}, () => {})
    }
    expect(off.mock.calls.length).toBe(on.mock.calls.length)
  })
})

describe('Feed refused a held read for the limit (BAT-279)', () => {
  it('reads every few seconds without waiting, live as of its last answer, and tries for a held read again now and then', async () => {
    const s = heldServer({ answered: true })
    s.refuse.held = limited()
    void s.f.run()
    await s.clock.pass(ASK_MS)
    s.commit()
    await s.clock.pass(ASK_MS)
    expect(s.got).toEqual([11])
    expect(s.reads).toEqual(['held 10', 'now 10', 'now 10'])
    expect(s.marks.at(-1)).toEqual({ state: 'live', asOf: s.clock.now() })
    // A place is free: it is taken at the next try, and kept.
    s.refuse.held = undefined
    await s.clock.pass(TRY_MS)
    expect(s.reads.filter((r) => r.startsWith('held'))).toEqual(['held 10', 'held 11'])
    expect(s.open()).toBe(1)
    const settled = s.reads.length
    await s.clock.pass(60_000)
    expect(s.reads).toHaveLength(settled)
    expect([...new Set(s.states())]).toEqual(['live'])
    s.f.stop()
  })

  it('a held read that fails for anything else is a failure and says so', async () => {
    const s = heldServer({ answered: true })
    s.refuse.held = new ApiError({ ...limited().problem, status: 503, code: 'busy' })
    void s.f.run()
    await s.clock.pass(0)
    expect(s.states()).toEqual(['live', 'reconnecting'])
    s.f.stop()
  })

  it('a read that asks for nothing to be held, refused, is a failure and says so', async () => {
    const s = heldServer({ answered: true })
    s.refuse.held = s.refuse.now = limited()
    void s.f.run()
    await s.clock.pass(ASK_MS)
    expect(s.states()).toEqual(['live', 'reconnecting'])
    s.f.stop()
  })
})
