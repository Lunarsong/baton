// A page's live feed over the viewer's workspaces (plan section 6, ruling
// 14; slice 2c's C5, P-13), from a cursor map, every workspace's
// ("PA:1131,PB:77"). It reads event.list briefly first and after each
// failure, so the mark says live as soon as the server answers and a restore
// (a new epoch) is seen; once caught up it follows event.stream, each
// frame's id: the cursor after its event. A stream that ends before a frame
// or comment, or goes silent past the server's 15-second comment, is a
// failure; after two in a row the feed keeps event.list's long-poll for the
// page's life, as it does when given no stream. Failing reads say
// "reconnecting" and back off, and the feed resumes from its cursor. The bar
// and the bell hear what it reads.
import { ApiError } from '../api/client'
import type { EventListPage, FeedEvent } from '../api/types'
import { tellHearers, type FeedStatus } from './feed'
import { guard } from './guard'
import { readFrames, type StreamFrame } from './stream'

const resumeFromCursor = guard('ui_list_feed_resume', 'after a failed read or stream the feed starts again from the heads it began at, repeating every event')
const fallBack = guard('ui_stream_fallback', 'a stream that keeps failing is opened again for ever, so the page never falls back to the long-poll')
const stallCut = guard('ui_stream_stall', 'a stream gone silent still says live')

export interface ListFeedOptions {
  /**
   * One event.list read after the cursor, held open while nothing comes:
   * briefly (short) for the first read and the first after a failure.
   */
  read: (after: string, signal: AbortSignal, short: boolean) => Promise<EventListPage>
  /**
   * Opens event.stream after the cursor; resume when it opens again after
   * one has run. Without it the feed long-polls.
   */
  open?: (after: string, resume: boolean, signal: AbortSignal) => Promise<ReadableStream<Uint8Array>>
  /** Every workspace's cursor the reader has seen ('' for the heads). */
  after: string
  onEvents: (events: FeedEvent[]) => void
  onStatus?: (s: FeedStatus) => void
  /** A restore: the reader reads its state again, and the feed follows from the heads. */
  onReset?: () => void
  /** Whether an error ends the feed for good (a 401 signs out). */
  fatal?: (e: unknown) => boolean
  /** How long to wait before the next read after an error; undefined takes the back-off. */
  retryDelay?: (attempt: number, e: unknown) => number | undefined
  sleep?: (ms: number, signal: AbortSignal) => Promise<void>
  now?: () => number
  /** Silence that ends a stream as failed (default 45 s, three of the server's comments). */
  stallMs?: number
}

const backoff = [1000, 2000, 5000, 10000]

/** Streams failing in a row, each before a frame or comment, after which the feed keeps the long-poll (ruling 14). */
export const STREAM_FAILURES = 2

class StreamEnded extends Error {
  constructor() {
    super('The stream ended.')
    this.name = 'StreamEnded'
  }
}

function defaultSleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) return resolve()
    const t = setTimeout(resolve, ms)
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(t)
        resolve()
      },
      { once: true },
    )
  })
}

export class ListFeed {
  private ctl = new AbortController()
  private cursor: string
  private readonly start: string
  private readonly o: ListFeedOptions
  private status: FeedStatus = { state: 'connecting' }
  private epoch = ''
  /** Streams in a row that failed before a frame or comment. */
  private failedStreams = 0
  /** The open stream, which going offline ends without counting it failed. */
  private streamCtl?: AbortController
  private cut = false
  /** Ends the wait before the next read early, when the browser is back online. */
  private wake?: AbortController

  constructor(o: ListFeedOptions) {
    this.o = o
    this.cursor = o.after
    this.start = o.after
  }

  /** The cursor the next read sends. */
  get after(): string {
    return this.cursor
  }

  /** Whether the feed follows the stream once caught up. */
  get streams(): boolean {
    return !!this.o.open && (this.failedStreams < STREAM_FAILURES || fallBack.off())
  }

  stop(): void {
    this.ctl.abort()
    this.set({ state: 'stopped', asOf: this.status.asOf })
  }

  private set(s: FeedStatus) {
    this.status = s
    this.o.onStatus?.(s)
  }

  /** Says live, telling onStatus only when the state changes. */
  private live(at: number) {
    if (this.status.state !== 'live') this.set({ state: 'live', asOf: at })
    else this.status = { state: 'live', asOf: at }
  }

  private deliver(events: FeedEvent[]) {
    if (events.length === 0) return
    this.o.onEvents(events)
    tellHearers(events)
  }

  /** The browser went offline: the mark says so at once, and an open stream ends without counting as failed. */
  offline(): void {
    if (this.ctl.signal.aborted) return
    if (this.status.state === 'live' || this.status.state === 'connecting') this.set({ state: 'reconnecting', asOf: this.status.asOf })
    if (this.streamCtl) {
      this.cut = true
      this.streamCtl.abort()
    }
  }

  /** The browser is back online: a feed waiting out its back-off reads again now. */
  online(): void {
    this.wake?.abort()
  }

  /** Follows one stream until it ends; true when it gave a frame or comment. */
  private async follow(resume: boolean, now: () => number): Promise<boolean> {
    const signal = this.ctl.signal
    const ctl = new AbortController()
    const end = () => ctl.abort()
    signal.addEventListener('abort', end, { once: true })
    this.streamCtl = ctl
    let gave = false
    const onFrames = (frames: StreamFrame[]) => {
      const events: FeedEvent[] = []
      for (const f of frames) {
        if (f.kind === 'problem') {
          this.deliver(events)
          throw new ApiError(f.problem)
        }
        gave = true
        if (f.kind === 'event') {
          events.push(f.event)
          if (f.id) this.cursor = f.id
        }
      }
      this.failedStreams = 0
      this.live(now())
      this.deliver(events)
    }
    try {
      const body = await this.o.open!(this.cursor, resume, ctl.signal)
      await readFrames(body, ctl.signal, onFrames, stallCut.off() ? Infinity : (this.o.stallMs ?? 45_000))
    } catch (e) {
      if (!gave && !this.cut && !signal.aborted) this.failedStreams++
      throw e
    } finally {
      signal.removeEventListener('abort', end)
      this.streamCtl = undefined
    }
    if (!gave && !this.cut) this.failedStreams++
    this.cut = false
    return gave
  }

  async run(): Promise<void> {
    const signal = this.ctl.signal
    const now = this.o.now ?? Date.now
    const sleep = this.o.sleep ?? defaultSleep
    let failures = 0
    let caughtUp = false
    let opened = false
    this.set({ state: 'connecting' })
    while (!signal.aborted) {
      try {
        if (caughtUp && this.streams) {
          const resume = opened
          opened = true
          if (await this.follow(resume, now)) failures = 0
          if (signal.aborted) return
          throw new StreamEnded()
        }
        const short = this.status.state !== 'live'
        const page = await this.o.read(this.cursor, signal, short)
        if (signal.aborted) return
        failures = 0
        if (this.epoch && page.epoch !== this.epoch) {
          // A restore: the reader reads its state again, and the feed follows from the heads.
          this.epoch = page.epoch
          this.cursor = ''
          caughtUp = false
          this.live(now())
          this.o.onReset?.()
          continue
        }
        this.epoch = page.epoch
        if (page.next_after) this.cursor = page.next_after
        caughtUp = !page.has_more
        this.live(now())
        this.deliver(page.events ?? [])
      } catch (e) {
        this.cut = false
        if (signal.aborted) return
        if (this.o.fatal?.(e)) {
          this.set({ state: 'stopped', asOf: this.status.asOf })
          return
        }
        if (resumeFromCursor.off()) this.cursor = this.start
        caughtUp = false
        this.set({ state: 'reconnecting', asOf: this.status.asOf })
        const delay = this.o.retryDelay?.(failures, e) ?? backoff[Math.min(failures, backoff.length - 1)]
        failures++
        // The wait ends early on stop() or when the browser is back online.
        const wake = new AbortController()
        this.wake = wake
        const stopWait = () => wake.abort()
        signal.addEventListener('abort', stopWait, { once: true })
        await sleep(delay, wake.signal)
        signal.removeEventListener('abort', stopWait)
        this.wake = undefined
      }
    }
  }
}
