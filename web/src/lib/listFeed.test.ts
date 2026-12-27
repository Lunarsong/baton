import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import type { EventListPage, FeedEvent } from '../api/types'
import { stopOnPageHide, type FeedStatus } from './feed'
import { cutBy, FeedClock, HandSight, limited, noSleep, pastItsHead } from './feedClock.test-util'
import { ASK_MS, HUNG_MS, LATE_MS, TRY_MS, UNSEEN_MS } from './heldReads'
import { ListFeed } from './listFeed'

const ev = (ws: string, seq: number): FeedEvent => ({ seq, at: seq, type: 'wait.added', object_type: 'wait', object: `w_${seq}`, workspace: ws, actor: { handle: 'impl-1', kind: 'agent' } as FeedEvent['actor'] })
const page = (events: FeedEvent[], next: string): EventListPage => ({ epoch: 'e1', events, next_after: next, has_more: false })
const enc = new TextEncoder()

/** A stream that sends these chunks and ends; with none, one that stays silent until cancelled. */
function body(...chunks: string[]): ReadableStream<Uint8Array> {
  return new ReadableStream({
    start(c) {
      if (chunks.length === 0) return
      for (const s of chunks) c.enqueue(enc.encode(s))
      c.close()
    },
  })
}
const frame = (e: FeedEvent, id: string) => `id: ${id}\ndata: ${JSON.stringify(e)}\n\n`

/** A scripted event.list and event.stream: each read or open takes the next answer; the feed stops when the reads run out. */
function scripted(answers: (EventListPage | Error)[], streams: (ReadableStream<Uint8Array> | Error)[] = []) {
  const afters: string[] = []
  const shorts: boolean[] = []
  const opens: string[] = []
  let feed: ListFeed | undefined
  return {
    afters,
    shorts,
    opens,
    bind: (f: ListFeed) => (feed = f),
    read: async (after: string, _signal: AbortSignal, short: boolean) => {
      afters.push(after)
      shorts.push(short)
      const a = answers.shift()
      if (!a) {
        feed?.stop()
        return page([], after)
      }
      if (a instanceof Error) throw a
      return a
    },
    open: async (after: string, resume: boolean) => {
      opens.push(`${resume ? 'resume' : 'open'} ${after}`)
      const s = streams.shift() ?? body()
      if (s instanceof Error) throw s
      return s
    },
  }
}

describe('ListFeed (ui_list_feed_resume)', () => {
  it('hands on what it reads and resumes from its cursor after a failure', async () => {
    const sc = scripted([page([ev('PA', 11)], 'PA:11,PB:4'), new Error('connection reset'), page([ev('PB', 5)], 'PA:11,PB:5')])
    const got: string[] = []
    const states: FeedStatus['state'][] = []
    const f = new ListFeed({ read: sc.read, after: 'PA:10,PB:4', onEvents: (es) => got.push(...es.map((e) => `${e.workspace}:${e.seq}`)), onStatus: (s) => states.push(s.state), sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(got).toEqual(['PA:11', 'PB:5'])
    expect(sc.afters).toEqual(['PA:10,PB:4', 'PA:11,PB:4', 'PA:11,PB:4', 'PA:11,PB:5'])
    expect(states).toContain('reconnecting')
  })

  it('reads briefly first, and after a failure, so the mark says live at once', async () => {
    const sc = scripted([page([], 'PA:10'), page([], 'PA:10'), new Error('reset'), page([], 'PA:10')])
    const f = new ListFeed({ read: sc.read, after: 'PA:10', onEvents: () => {}, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(sc.shorts.slice(0, 4)).toEqual([true, false, false, true])
  })

  it('follows the stream once caught up, and opens it again from the last frame’s cursor after a brief read', async () => {
    const sc = scripted([page([], 'PA:10,PB:4'), page([], 'PA:12,PB:4')], [body(frame(ev('PA', 11), 'PA:11,PB:4'), ': keep-alive\n\n', frame(ev('PA', 12), 'PA:12,PB:4')), body(': keep-alive\n\n')])
    const got: number[] = []
    const f = new ListFeed({ read: sc.read, open: sc.open, after: 'PA:10,PB:4', onEvents: (es) => got.push(...es.map((e) => e.seq)), sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(got).toEqual([11, 12])
    expect(sc.opens).toEqual(['open PA:10,PB:4', 'resume PA:12,PB:4'])
    expect(sc.afters.slice(0, 2)).toEqual(['PA:10,PB:4', 'PA:12,PB:4'])
    expect(sc.shorts.slice(0, 2)).toEqual([true, true])
  })

  it('a refusal in the stream ends the feed when it is fatal, after the events before it', async () => {
    const problem = { type: 'about:blank', title: 'Unauthenticated', status: 401, code: 'unauthenticated', detail: 'Sign in.', fix: '', retryable: false }
    const sc = scripted([page([], 'PA:10')], [body(frame(ev('PA', 11), 'PA:11'), `event: problem\ndata: ${JSON.stringify(problem)}\n\n`)])
    const got: number[] = []
    const states: FeedStatus['state'][] = []
    const f = new ListFeed({ read: sc.read, open: sc.open, after: 'PA:10', onEvents: (es) => got.push(...es.map((e) => e.seq)), onStatus: (s) => states.push(s.state), fatal: (e) => (e as { status?: number }).status === 401, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(got).toEqual([11])
    expect(states.at(-1)).toBe('stopped')
  })
})

describe('ListFeed whose place is not in the server’s history (ui_feed_restarted)', () => {
  const cut: EventListPage = { epoch: 'restarted-1', events: [], next_after: 'PA:15-bbbbbbbb,PB:4-dddddddd', has_more: false, restarted: ['PA'] }

  it.each([
    ['once it follows', [page([ev('PA', 11)], 'PA:11-aaaaaaaa,PB:4-dddddddd')], ['PA:10,PB:4', 'PA:11-aaaaaaaa,PB:4-dddddddd'], [11, 16]],
    ['at its first read', [], ['PA:10,PB:4'], [16]],
  ] as [string, EventListPage[], string[], number[]][])('%s, starts its reader again once, and goes on from the places the answer gives', async (_when, before, afters, events) => {
    const sc = scripted([...before, cut, page([ev('PA', 16)], 'PA:16-cccccccc,PB:4-dddddddd')])
    const got: number[] = []
    let resets = 0
    const f = new ListFeed({ read: sc.read, after: 'PA:10,PB:4', onEvents: (es) => got.push(...es.map((e) => e.seq)), onReset: () => resets++, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(resets).toBe(1)
    expect(got).toEqual(events)
    expect(sc.afters).toEqual([...afters, cut.next_after, 'PA:16-cccccccc,PB:4-dddddddd'])
  })
})

describe('ListFeed when a workspace is gone (ui_feed_gone)', () => {
  const doc = { type: 'about:blank', title: 'Not found', status: 404, code: 'not_found' as const, detail: 'Workspace PB was not found.', fix: 'Check the key or id.', retryable: false }
  const gone = new ApiError(doc)
  const both = page([], 'PA:10,PB:4')

  /** Runs a feed over the answers; ws is the page's one workspace, whose loss ends it. */
  async function follow(ws: string | undefined, after: string, answers: (EventListPage | Error)[], streams?: (ReadableStream<Uint8Array> | Error)[]) {
    const sc = scripted(answers, streams)
    const out = { got: [] as number[], states: [] as FeedStatus['state'][], resets: 0, afters: sc.afters, opens: sc.opens }
    const f = new ListFeed({
      read: sc.read,
      open: streams && sc.open,
      after,
      ws,
      onEvents: (es) => {
        out.got.push(...es.map((e) => e.seq))
        if (out.got.includes(12)) f.stop()
      },
      onStatus: (s) => out.states.push(s.state),
      onReset: () => out.resets++,
      fatal: (e) => !!ws && (e as { status?: number }).status === 404,
      // The wait before the next read is over at once; no read is late.
      sleep: (ms) => (ms < LATE_MS ? Promise.resolve() : new Promise(() => {})),
    })
    sc.bind(f)
    await f.run()
    return out
  }

  it.each([
    ['at its first read', [], undefined, ['PA:10,PB:4', 'PA:10'], [12]],
    ['on the long-poll', [page([ev('PA', 11)], 'PA:11,PB:4')], undefined, ['PA:10,PB:4', 'PA:11,PB:4', 'PA:11'], [11, 12]],
    ['on the stream', [both], [body(frame(ev('PA', 11), 'PA:11,PB:4'), `event: problem\ndata: ${JSON.stringify(doc)}\n\n`)], ['PA:10,PB:4', 'PA:11'], [11, 12]],
    ['as the stream opens', [both], [gone], ['PA:10,PB:4', 'PA:10'], [12]],
  ] as [string, EventListPage[], (ReadableStream<Uint8Array> | Error)[] | undefined, string[], number[]][])('another’s, found %s: a page of one goes on from its own part of the cursor, live, and misses nothing', async (_when, before, streams, afters, events) => {
    const last = page([ev('PA', 12)], 'PA:12')
    const out = await follow('PA', 'PA:10,PB:4', streams ? [...before, last] : [...before, gone, last], streams)
    expect(out.got).toEqual(events)
    expect(out.afters).toEqual(afters)
    expect(out.resets).toBe(0)
    expect(out.states).toEqual(['connecting', 'live', 'stopped'])
  })

  it('its own: it ends after its own part alone is refused too', async () => {
    const out = await follow('PA', 'PA:10', [both, gone, gone, both])
    expect(out.afters).toEqual(['PA:10', 'PA:10,PB:4', 'PA:10'])
    expect(out.states.at(-1)).toBe('stopped')
  })

  it.each(['PA:10,PB:4', 'PB:4'])('a page of every workspace, from %s, reads its state again, once, and follows from the heads', async (after) => {
    const out = await follow(undefined, after, [gone, page([], 'PA:11'), page([], 'PA:11'), page([ev('PA', 12)], 'PA:12')])
    expect(out.afters).toEqual([after, '', '', 'PA:11'])
    expect([out.resets, out.got]).toEqual([1, [12]])
    expect(out.states).not.toContain('reconnecting')
  })

  it('a 404 of the heads, as a proxy’s own page, is an error like any other: it does not say live', async () => {
    const out = await follow(undefined, '', [gone, page([], 'PA:11'), page([ev('PA', 12)], 'PA:12')])
    expect(out.states).toEqual(['connecting', 'reconnecting', 'live', 'stopped'])
    expect([out.resets, out.got]).toEqual([0, [12]])
  })
})

describe('ListFeed (ui_stream_fallback)', () => {
  it('after two streams in a row end before a frame or comment, keeps event.list’s long-poll', async () => {
    const sc = scripted([page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10')], [new Error('refused'), new Error('refused'), new Error('refused')])
    const f = new ListFeed({ read: sc.read, open: sc.open, after: 'PA:10', onEvents: () => {}, sleep: noSleep, stallMs: 20 })
    sc.bind(f)
    await f.run()
    expect(sc.opens).toEqual(['open PA:10', 'resume PA:10'])
    // The brief read after each failure, then the long-poll.
    expect(sc.shorts.slice(0, 5)).toEqual([true, true, true, false, false])
  })

  it('a stream that gives a comment starts the count again', async () => {
    const sc = scripted([page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10')], [new Error('refused'), body(': keep-alive\n\n'), new Error('refused'), new Error('refused')])
    const f = new ListFeed({ read: sc.read, open: sc.open, after: 'PA:10', onEvents: () => {}, sleep: noSleep })
    sc.bind(f)
    await f.run()
    expect(sc.opens).toHaveLength(4)
  })
})

describe('ListFeed (ui_stream_stall)', () => {
  it('a stream gone silent ends as a failure, and the mark says reconnecting', async () => {
    const sc = scripted([page([], 'PA:10'), page([], 'PA:10'), page([], 'PA:10')], [body(), body()])
    const states: FeedStatus['state'][] = []
    const f = new ListFeed({ read: sc.read, open: sc.open, after: 'PA:10', onEvents: () => {}, onStatus: (s) => states.push(s.state), sleep: noSleep, stallMs: 20 })
    sc.bind(f)
    const run = f.run()
    await vi.waitFor(() => expect(states).toContain('reconnecting'), { timeout: 1000 })
    f.stop()
    await run
    expect(sc.opens[0]).toBe('open PA:10')
  })
})

/** A server whose streams stay open until ended by hand, on a clock and a page moved by hand. */
function openServer() {
  const clock = new FeedClock()
  const sight = new HandSight()
  const calls: string[] = []
  const got: number[] = []
  const states: FeedStatus['state'][] = []
  let events: FeedEvent[] = []
  let head = 10
  /** At most this many events a read, and then has_more. */
  let most = 500
  let refusing = false
  let epoch = 'e1'
  let resets = 0
  /** What the reads that ask for an answer at once throw. */
  const fail: { now?: Error } = {}
  /** What the reads that ask for an answer at once wait on first. */
  const slow: { by?: Promise<void> } = {}
  let sent: ReadableStreamDefaultController<Uint8Array> | undefined
  const after = (cursor: string) => events.filter((e) => e.seq > Number(cursor.split(':')[1]))
  const f = new ListFeed({
    after: 'PA:10',
    now: clock.now,
    sleep: clock.sleep,
    sight,
    stallMs: Infinity,
    onEvents: (es) => got.push(...es.map((e) => e.seq)),
    onStatus: (s) => states.push(s.state),
    onReset: () => resets++,
    read: async (cursor, signal, short) => {
      calls.push(`${short ? 'now' : 'held'} ${cursor}`)
      if (short && slow.by) await cutBy(slow.by, signal)
      if (short && fail.now) throw fail.now
      if (Number(cursor.split(':')[1]) > head) throw pastItsHead()
      const es = after(cursor).slice(0, most)
      if (!short && es.length === 0) await new Promise((_, reject) => signal.addEventListener('abort', () => reject(new Error('aborted')), { once: true }))
      return { ...page(es, `PA:${es.at(-1)?.seq ?? head}`), epoch, has_more: es.length < after(cursor).length }
    },
    open: async (cursor, resume, signal) => {
      calls.push(`${resume ? 'resume' : 'open'} ${cursor}`)
      if (refusing) throw limited()
      return new ReadableStream<Uint8Array>({
        start(c) {
          sent = c
          signal.addEventListener('abort', () => (sent = undefined), { once: true })
          c.enqueue(enc.encode(': keep-alive\n\n' + after(cursor).map((e) => frame(e, `PA:${e.seq}`)).join('')))
        },
      })
    },
  })
  return {
    clock,
    sight,
    calls,
    got,
    states: () => [...new Set(states)],
    said: () => states,
    f,
    slow,
    fail,
    resets: () => resets,
    /** The server restored from a backup, its head at n. */
    restore: (n: number, as = 'e2') => {
      epoch = as
      events = []
      head = n
    },
    streaming: () => !!sent,
    page: (n: number) => (most = n),
    refuse: (on: boolean) => (refusing = on),
    commit: () => {
      const e = ev('PA', ++head)
      events = [...events, e]
      sent?.enqueue(enc.encode(frame(e, `PA:${head}`)))
    },
    /** The server refuses the open stream's next read for the limit, in its last frame. */
    displace: () => {
      sent?.enqueue(enc.encode(`event: problem\ndata: ${JSON.stringify(limited().problem)}\n\n`))
      sent?.close()
      sent = undefined
    },
  }
}

describe('ListFeed out of sight (BAT-279)', () => {
  it('ends its stream once hidden for a while, and reads on from its cursor when looked at again, with nothing said to have failed', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.commit()
    await s.clock.pass(0)
    for (let i = 0; i < 3; i++) {
      s.sight.hide()
      await s.clock.pass(UNSEEN_MS)
      expect(s.streaming()).toBe(false)
      s.commit()
      await s.clock.pass(60_000)
      expect(s.got).toHaveLength(1 + i)
      s.sight.show()
      await s.clock.pass(0)
      expect(s.got).toHaveLength(2 + i)
      expect(s.streaming()).toBe(true)
    }
    expect(s.calls).toEqual(['now PA:10', 'open PA:10', 'now PA:11', 'resume PA:12', 'now PA:12', 'resume PA:13', 'now PA:13', 'resume PA:14'])
    expect(s.states()).toEqual(['connecting', 'live'])
    s.f.stop()
  })

  it('looked at again, it says live no longer than its read may take: one that hangs says reconnecting until it answers', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    let answer = () => {}
    s.slow.by = new Promise((r) => (answer = r))
    s.sight.show()
    await s.clock.pass(LATE_MS - 1)
    expect(s.states()).toEqual(['connecting', 'live'])
    await s.clock.pass(1)
    expect(s.states()).toEqual(['connecting', 'live', 'reconnecting'])
    answer()
    await s.clock.pass(60_000)
    expect(s.said().slice(-2)).toEqual(['reconnecting', 'live'])
    expect(s.streaming()).toBe(true)
    s.f.stop()
  })

  it('a read at once that never answers is ended as failed after a while, and asked again; a stream is not', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.slow.by = new Promise(() => {})
    s.sight.show()
    await s.clock.pass(HUNG_MS - 1)
    expect(s.calls.slice(2)).toEqual(['now PA:10'])
    s.slow.by = undefined
    await s.clock.pass(1001)
    expect(s.calls.slice(2)).toEqual(['now PA:10', 'now PA:10', 'resume PA:10'])
    expect(s.said().slice(-2)).toEqual(['reconnecting', 'live'])
    await s.clock.pass(10 * HUNG_MS)
    expect(s.streaming()).toBe(true)
    expect(s.calls).toHaveLength(5)
    s.f.stop()
  })

  it('asleep before its time out of sight ran out, it reads at once when looked at again and opens a new stream', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    s.clock.asleep(60 * 60_000)
    s.sight.show()
    await s.clock.pass(0)
    expect(s.calls).toEqual(['now PA:10', 'open PA:10', 'now PA:10', 'resume PA:10'])
    expect(s.states()).toEqual(['connecting', 'live'])
    s.f.stop()
  })

  it('a restore while nobody looked is seen at the first read: the page reads its state again, and the feed follows from the heads', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.restore(40)
    s.sight.show()
    await s.clock.pass(0)
    expect(s.resets()).toBe(1)
    expect(s.calls.slice(2)).toEqual(['now PA:10', 'now ', 'resume PA:40'])
    s.commit()
    await s.clock.pass(0)
    expect(s.got).toEqual([41])
    s.f.stop()
  })

  it('left, and brought back by the Back button, it opens its stream again from its cursor, with nothing said to have failed (ui_feed_back)', async () => {
    const s = openServer()
    const target = new EventTarget()
    const unlisten = stopOnPageHide(s.f, target as unknown as Window)
    void s.f.run()
    await s.clock.pass(0)
    target.dispatchEvent(new Event('pagehide'))
    await s.clock.pass(0)
    expect(s.streaming()).toBe(false)
    s.commit()
    target.dispatchEvent(new Event('pageshow'))
    await s.clock.pass(0)
    expect(s.calls).toEqual(['now PA:10', 'open PA:10', 'now PA:10', 'resume PA:11'])
    expect(s.got).toEqual([11])
    expect(s.states()).toEqual(['connecting', 'live'])
    unlisten()
    s.f.stop()
  })

  it('a restore to before the page’s cursor is seen by the refusal, whatever the epoch: the page reads its state again, and the feed follows from the heads', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.restore(4, 'e1')
    s.sight.show()
    await s.clock.pass(1000)
    expect(s.resets()).toBe(1)
    expect(s.calls.slice(2)).toEqual(['now PA:10', 'now ', 'now ', 'resume PA:4'])
    s.commit()
    await s.clock.pass(0)
    expect(s.got).toEqual([5])
    expect(s.said().at(-1)).toBe('live')
    s.f.stop()
  })

  it('a refusal of anything else keeps the cursor, and one that goes on is asked ever less often', async () => {
    const s = openServer()
    s.fail.now = pastItsHead('types')
    void s.f.run()
    await s.clock.pass(1000)
    expect(s.calls).toEqual(['now PA:10', 'now PA:10'])
    s.fail.now = pastItsHead()
    await s.clock.pass(60_000)
    expect(s.calls.length).toBeLessThan(12)
    expect(s.resets()).toBe(0)
    s.f.stop()
  })

  it('the network gone and back while nobody looked is not said, as nothing failed', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    s.f.offline()
    await s.clock.pass(60_000)
    s.f.online()
    s.sight.show()
    await s.clock.pass(0)
    expect(s.states()).toEqual(['connecting', 'live'])
    s.f.stop()
  })

  it('failing while nobody looks, it stops reading until it is looked at', async () => {
    const s = openServer()
    s.fail.now = new Error('connection reset')
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    const tried = s.calls.length
    await s.clock.pass(60 * 60_000)
    expect(s.calls.length - tried).toBeLessThanOrEqual(1)
    s.fail.now = undefined
    s.sight.show()
    await s.clock.pass(0)
    expect(s.streaming()).toBe(true)
    s.f.stop()
  })

  it('what a long absence left to read comes by the stream, not a request a page', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(0)
    s.sight.hide()
    await s.clock.pass(UNSEEN_MS)
    for (let i = 0; i < 9; i++) s.commit()
    s.page(2)
    s.sight.show()
    await s.clock.pass(0)
    expect(s.got).toEqual([11, 12, 13, 14, 15, 16, 17, 18, 19])
    expect(s.calls).toEqual(['now PA:10', 'open PA:10', 'now PA:10', 'resume PA:12'])
    s.f.stop()
  })
})

describe('ListFeed refused a stream for the limit (BAT-279)', () => {
  it('reads every few seconds without waiting, live, and tries the stream again now and then, however often it is refused', async () => {
    const s = openServer()
    s.refuse(true)
    void s.f.run()
    await s.clock.pass(ASK_MS)
    s.commit()
    await s.clock.pass(ASK_MS)
    expect(s.got).toEqual([11])
    expect(s.calls).toEqual(['now PA:10', 'open PA:10', 'now PA:10', 'now PA:10'])
    await s.clock.pass(3 * TRY_MS)
    s.refuse(false)
    await s.clock.pass(TRY_MS)
    expect(s.streaming()).toBe(true)
    // A refusal for the limit is not a stream that failed: the page never fell back to the long-poll.
    expect(s.calls.filter((c) => c.startsWith('held'))).toEqual([])
    expect(s.states()).toEqual(['connecting', 'live'])
    s.f.stop()
  })

  it('a read that asks for nothing to be held, refused, is a failure and says so', async () => {
    const s = openServer()
    s.refuse(true)
    void s.f.run()
    await s.clock.pass(0)
    s.fail.now = limited()
    await s.clock.pass(ASK_MS)
    expect(s.states()).toEqual(['connecting', 'live', 'reconnecting'])
    s.f.stop()
  })

  it('an open stream refused its next read by another page’s asks too, and says nothing failed', async () => {
    const s = openServer()
    void s.f.run()
    await s.clock.pass(ASK_MS)
    s.displace()
    s.commit()
    await s.clock.pass(0)
    expect(s.got).toEqual([11])
    expect(s.calls).toEqual(['now PA:10', 'open PA:10', 'now PA:10'])
    expect(s.states()).toEqual(['connecting', 'live'])
    s.f.stop()
  })
})
