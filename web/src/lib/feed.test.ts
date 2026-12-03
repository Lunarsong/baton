import { describe, expect, it } from 'vitest'
import type { FeedEvent, FeedPage } from '../api/types'
import { Feed, stopOnPageHide, watchNetwork, type FeedStatus } from './feed'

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
  let feed: Feed | undefined
  const read = async (after: number, _signal: AbortSignal, wait: boolean) => {
    afters.push(after)
    waits.push(wait)
    const s = steps.shift()
    if (!s) {
      feed?.stop()
      throw new Error('done')
    }
    if (s instanceof Error) throw s
    return s
  }
  return { afters, waits, read, bind: (f: Feed) => (feed = f) }
}

const noSleep = async () => {}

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
