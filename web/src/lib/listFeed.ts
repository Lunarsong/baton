// A page's live feed over the viewer's workspaces (plan section 6, ruling
// 14; slice 2c's C5, P-13), from a cursor map, every workspace's, kept and
// sent as the server gave it ("PA:1131-1a2b3c4d,PB:77-9c0d1e2f"). It reads
// event.list briefly first and after each failure, so the mark says live as
// soon as the server answers and a restore (a place cut from its history) is
// seen; once caught up it follows event.stream, each
// frame's id: the cursor after its event. A stream that ends before a frame
// or comment, or goes silent past the server's 15-second comment, is a
// failure; after two in a row the feed keeps event.list's long-poll for the
// page's life, as it does when given no stream. Failing reads say
// "reconnecting" and back off, and the feed resumes from its cursor. Out of
// sight, or refused a held read, it keeps the rules of heldReads.ts. The bar
// and the bell hear what it reads.
import { ApiError } from '../api/client'
import type { EventListPage, FeedEvent } from '../api/types'
import { readAllAgain } from '../api/useApi'
import { isCut, NO_EPOCH, refusedCursor, tellHearers, type FeedStatus } from './feed'
import { guard } from './guard'
import { ASK_MS, HeldReads, Rested, type HeldReadsOptions } from './heldReads'
import { readFrames, type StreamFrame } from './stream'

const resumeFromCursor = guard('ui_list_feed_resume', 'after a failed read or stream the feed starts again from the heads it began at, repeating every event')
const fallBack = guard('ui_stream_fallback', 'a stream that keeps failing is opened again for ever, so the page never falls back to the long-poll')
const goesOnWithout = guard('ui_feed_gone', 'once any workspace of the reader is archived, or no longer theirs, a page of another one says "not live" until it is reloaded, and the Dashboard asks for ever')
const stallCut = guard('ui_stream_stall', 'a stream gone silent still says live')

export interface ListFeedOptions extends HeldReadsOptions {
  /**
   * One event.list read after the cursor, held open while nothing comes, or
   * answered at once (short): the first read, the first after a failure or
   * out of sight, one with more to read, and each while the page asks.
   */
  read: (after: string, signal: AbortSignal, short: boolean) => Promise<EventListPage>
  /**
   * Opens event.stream after the cursor; resume when it opens again after
   * one has run. Without it the feed long-polls.
   */
  open?: (after: string, resume: boolean, signal: AbortSignal) => Promise<ReadableStream<Uint8Array>>
  /** Every workspace's cursor the reader has seen ('' for the heads). */
  after: string
  /** The page's workspace, when it is a page of one. */
  ws?: string
  onEvents: (events: FeedEvent[]) => void
  onStatus?: (s: FeedStatus) => void
  /** A restore: the reader reads its state again, once, and the feed follows from the heads. */
  onReset?: () => void
  /** Whether an error ends the feed for good (a 401 signs out). */
  fatal?: (e: unknown) => boolean
  /** How long to wait before the next read after an error; undefined takes the back-off. */
  retryDelay?: (attempt: number, e: unknown) => number | undefined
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
  private readonly held: HeldReads

  constructor(o: ListFeedOptions) {
    this.o = o
    this.held = new HeldReads(o)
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

  /** The page is left: the open read ends, and none begins until back(). */
  leave(): void {
    this.held.leave()
  }

  /** The browser brought the page back: it reads on from its cursor at once. */
  back(): void {
    this.held.back()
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

  /**
   * Whether the feed goes on after e: the 404 of a workspace in the cursor
   * that was archived, or is no longer the reader's. A page of one goes on
   * from its own part of the cursor, so it misses nothing of its own; any
   * other from the heads, its state read again. Each time the cursor is
   * shorter; what is left of a page of one is its own workspace, whose 404 is
   * an error like any other.
   */
  private without(e: unknown): boolean {
    if (goesOnWithout.off() || !(e instanceof ApiError) || e.code !== 'not_found' || !this.cursor) return false
    if (!this.o.ws) {
      // The next answer, from the heads, is then read as a new epoch's.
      [this.cursor, this.epoch] = ['', NO_EPOCH]
      return true
    }
    const places = this.cursor.split(',')
    const own = places.find((p) => p.startsWith(`${this.o.ws}:`))
    if (!own || places.length < 2) return false
    this.cursor = own
    return true
  }

  private deliver(events: FeedEvent[]) {
    if (events.length === 0) return
    this.o.onEvents(events)
    tellHearers(events)
  }

  /**
   * The browser went offline: the mark says so at once, and an open stream
   * ends without counting as failed. A page out of sight that reads nothing
   * learns it from its next read.
   */
  offline(): void {
    if (this.ctl.signal.aborted || this.held.resting) return
    if (this.status.state === 'live' || this.status.state === 'connecting') this.set({ state: 'reconnecting', asOf: this.status.asOf })
    if (this.streamCtl) {
      this.cut = true
      this.streamCtl.abort()
    }
  }

  /** A read that should have answered at once has not: the mark stops saying live, as of the last answer. */
  private late(): void {
    if (this.status.state === 'live') this.set({ state: 'reconnecting', asOf: this.status.asOf })
  }

  /** The browser is back online: a feed waiting out its back-off reads again now. */
  online(): void {
    this.held.wake()
  }

  /** Follows one stream until it ends or the signal aborts; true when it gave a frame or comment. */
  private async follow(resume: boolean, now: () => number, signal: AbortSignal): Promise<boolean> {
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
      if (!gave && !this.cut && !signal.aborted && !this.held.refused(e)) this.failedStreams++
      throw e
    } finally {
      signal.removeEventListener('abort', end)
      this.streamCtl = undefined
    }
    if (!gave && !this.cut && !signal.aborted) this.failedStreams++
    this.cut = false
    return gave
  }

  async run(): Promise<void> {
    const signal = this.ctl.signal
    const now = this.o.now ?? Date.now
    let failures = 0
    // Whether a read has answered since the start, the last failure or
    // restore, or since the page was last looked at. A stream may then open
    // though there is more to read: it brings a long absence's events
    // without a request a page.
    let heard = false
    let caughtUp = false
    let opened = false
    this.set({ state: 'connecting' })
    this.held.watch(signal)
    while (!signal.aborted) {
      if (this.held.rests(heard || failures > 0)) {
        await this.held.seen(signal)
        heard = caughtUp = false
        continue
      }
      if (caughtUp && this.held.asking) {
        await this.held.pause((this.status.asOf ?? 0) + ASK_MS - now(), signal)
        if (signal.aborted || this.held.resting) continue
      }
      const asking = this.held.asking
      const streams = heard && this.streams && !asking
      const wait = streams || (caughtUp && !asking)
      try {
        if (streams) {
          const resume = opened
          opened = true
          if (await this.held.hold(signal, (s) => this.follow(resume, now, s))) failures = 0
          if (signal.aborted) return
          throw new StreamEnded()
        }
        const page: EventListPage = wait ? await this.held.hold(signal, (s) => this.o.read(this.cursor, s, false)) : await this.held.atOnce(signal, (s) => this.o.read(this.cursor, s, true), () => this.late())
        if (signal.aborted) return
        failures = 0
        heard = true
        const cut = isCut(page)
        if (cut || (this.epoch && page.epoch !== this.epoch)) {
          // A restore: the reader reads its state again, and the feed
          // follows from the heads: those a cut answer gives, whose epoch is
          // no server's, so the next answer's is taken as it comes.
          this.epoch = cut ? '' : page.epoch
          this.cursor = cut ? page.next_after : ''
          heard = caughtUp = false
          this.live(now())
          readAllAgain()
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
        // Looked at again already: it reads at once, as after a rest.
        if (e instanceof Rested && !this.held.resting) heard = caughtUp = false
        // Given up out of sight, or refused for the limit: neither is a failure.
        if (e instanceof Rested || (wait && this.held.refused(e))) continue
        const gone = this.without(e)
        if (!gone && this.o.fatal?.(e)) {
          this.set({ state: 'stopped', asOf: this.status.asOf })
          return
        }
        if (!gone && resumeFromCursor.off()) this.cursor = this.start
        // The next answer, from the heads, is then read as a new epoch's.
        if (refusedCursor(e)) [this.cursor, this.epoch] = ['', NO_EPOCH]
        heard = caughtUp = false
        // The server answered: a workspace gone is no lost connection.
        if (!gone) this.set({ state: 'reconnecting', asOf: this.status.asOf })
        const delay = this.o.retryDelay?.(failures, e) ?? backoff[Math.min(failures, backoff.length - 1)]
        failures++
        await this.held.pause(delay, signal)
      }
    }
  }
}
