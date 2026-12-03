import { describe, expect, it, vi } from 'vitest'
import type { EventListPage, FeedEvent } from '../api/types'
import type { FeedStatus } from './feed'
import { ListFeed } from './listFeed'

const ev = (ws: string, seq: number): FeedEvent => ({ seq, at: seq, type: 'wait.added', object_type: 'wait', object: `w_${seq}`, workspace: ws, actor: { handle: 'impl-1', kind: 'agent' } as FeedEvent['actor'] })
const page = (events: FeedEvent[], next: string): EventListPage => ({ epoch: 'e1', events, next_after: next, has_more: false })
const noSleep = () => Promise.resolve()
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
