// The live feed (appendix C5, plan section 6): a long-poll on event.read
// that resumes from its cursor. It reports "live" after each answered read
// and "reconnecting" while reads fail, with the time of the last answer,
// which the board shows as "live / reconnecting / as of 10:42".
import type { FeedEvent, FeedPage } from '../api/types'
import { guard } from './guard'

const resumeFromCursor = guard('ui_feed_resume', 'after a failed read the feed starts again from the board, skipping or repeating events')
const pageHide = guard('ui_feed_pagehide', 'leaving the page leaves the long-poll for the browser to cut off mid-request')
const liveAtOnce = guard('ui_feed_live_at_once', 'every read is a long-poll, so a quiet feed shows "connecting" until its first wait ends')
const offlineAtOnce = guard('ui_feed_offline', 'with the browser offline the mark still says "live" until a read fails, which a held long-poll can take a long time to do')

/** idle: there is nothing to follow (a newcomer in no workspace), so no mark is drawn (round 3, R3-32). */
export type FeedState = 'connecting' | 'live' | 'reconnecting' | 'stopped' | 'idle'

export interface FeedStatus {
  state: FeedState
  /** When the server last answered (ms). */
  asOf?: number
}

export interface FeedOptions {
  /**
   * One read of the feed after a sequence number. With wait it is a
   * long-poll; without, the server answers at once. The feed waits only once
   * it has caught up: its first read, the first after a failure, and any read
   * after a page with has_more answer at once, so the mark says "live" as
   * soon as the server answers.
   */
  read: (after: number, signal: AbortSignal, wait: boolean) => Promise<FeedPage>
  /** The sequence the reader has already seen (the board's as_of_seq). */
  after: number
  /**
   * When the server last answered the reader (ms), as a page's own read of
   * the events just before: the feed is live as of then and its first
   * read waits, so it reads nothing at once that a long-poll would not
   * answer at once (BAT-160).
   */
  answered?: number
  onEvents: (events: FeedEvent[], page: FeedPage) => void
  onStatus?: (s: FeedStatus) => void
  /** The epoch changed (a restore): the reader reloads, and the feed restarts from head_seq. */
  onReset?: (page: FeedPage) => void
  /** Whether an error ends the feed for good (a 401 signs out). */
  fatal?: (e: unknown) => boolean
  /** How long to wait before the next read after an error; undefined takes the back-off. */
  retryDelay?: (attempt: number, e: unknown) => number | undefined
  now?: () => number
  sleep?: (ms: number, signal: AbortSignal) => Promise<void>
}

const backoff = [1000, 2000, 5000, 10000]

/** Hears the events any page's feed reads. */
export type Hearer = (events: FeedEvent[]) => void

const hearers = new Set<Hearer>()

/**
 * Hears every event a page's own feed reads, without a long-poll of its
 * own (the server allows four per credential): the app bar's Decide count
 * follows the page's live feed instead of waiting for its minute.
 * Returns the function that stops hearing.
 */
export function hearEvents(h: Hearer): () => void {
  hearers.add(h)
  return () => {
    hearers.delete(h)
  }
}

/** Hands events another feed read (the Dashboard's event.list) to every hearer. */
export function tellHearers(events: FeedEvent[]): void {
  for (const h of hearers) h(events)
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

/** Runs the feed until stop() or a fatal error. */
export class Feed {
  private ctl = new AbortController()
  private cursor: number
  private readonly start: number
  private epoch = ''
  private status: FeedStatus = { state: 'connecting' }
  private readonly o: FeedOptions
  /** Ends the wait before the next read early, when the browser is back online. */
  private wake?: AbortController

  constructor(o: FeedOptions) {
    this.o = o
    this.cursor = o.after
    this.start = o.after
  }

  /** The last sequence handed to onEvents (or the starting one). */
  get after(): number {
    return this.cursor
  }

  /** Moves the cursor forward, as when the reader reloaded at a newer sequence. */
  advance(seq: number): void {
    if (seq > this.cursor) this.cursor = seq
  }

  stop(): void {
    this.ctl.abort()
    this.set({ state: 'stopped', asOf: this.status.asOf })
  }

  private set(s: FeedStatus) {
    this.status = s
    this.o.onStatus?.(s)
  }

  /**
   * The browser went offline (audit F38): the mark stops saying "live" at
   * once, rather than when a held long-poll finally fails.
   */
  offline(): void {
    if (this.ctl.signal.aborted || offlineAtOnce.off()) return
    if (this.status.state === 'live' || this.status.state === 'connecting') this.set({ state: 'reconnecting', asOf: this.status.asOf })
  }

  /** The browser is back online: a feed waiting out its back-off reads again now. */
  online(): void {
    this.wake?.abort()
  }

  async run(): Promise<void> {
    const signal = this.ctl.signal
    const now = this.o.now ?? Date.now
    const sleep = this.o.sleep ?? defaultSleep
    let failures = 0
    const answered = this.o.answered
    let caughtUp = liveAtOnce.off() || answered !== undefined
    this.set(answered !== undefined ? { state: 'live', asOf: answered } : { state: 'connecting' })
    while (!signal.aborted) {
      try {
        const page = await this.o.read(this.cursor, signal, caughtUp)
        if (signal.aborted) return
        failures = 0
        caughtUp = !page.has_more || liveAtOnce.off()
        if (this.epoch && page.epoch !== this.epoch) {
          this.epoch = page.epoch
          this.cursor = page.head_seq
          this.set({ state: 'live', asOf: now() })
          this.o.onReset?.(page)
          continue
        }
        this.epoch = page.epoch
        const events = (page.events ?? []).filter((e) => e.seq > this.cursor)
        this.cursor = Math.max(this.cursor, page.next_after)
        this.set({ state: 'live', asOf: now() })
        if (events.length > 0) {
          this.o.onEvents(events, page)
          for (const h of hearers) h(events)
        }
      } catch (e) {
        if (signal.aborted) return
        if (this.o.fatal?.(e)) {
          this.set({ state: 'stopped', asOf: this.status.asOf })
          return
        }
        if (resumeFromCursor.off()) this.cursor = this.start
        caughtUp = liveAtOnce.off()
        this.set({ state: 'reconnecting', asOf: this.status.asOf })
        const delay = this.o.retryDelay?.(failures, e) ?? backoff[Math.min(failures, backoff.length - 1)]
        failures++
        // The wait ends early on stop() or when the browser is back online.
        const wake = new AbortController()
        this.wake = wake
        const end = () => wake.abort()
        signal.addEventListener('abort', end, { once: true })
        await sleep(delay, wake.signal)
        signal.removeEventListener('abort', end)
        this.wake = undefined
      }
    }
  }
}

/**
 * Stops a feed when the page is left (a reload, a typed address): its
 * long-poll then ends through the feed's own abort rather than being cut
 * off by the browser mid-request, and the server's slot for it (four per
 * credential) is freed at once. Returns the function that stops listening.
 */
export function stopOnPageHide(f: Pick<Feed, 'stop'>, target: Pick<Window, 'addEventListener' | 'removeEventListener'> = window): () => void {
  const h = () => {
    if (!pageHide.off()) f.stop()
  }
  target.addEventListener('pagehide', h)
  return () => target.removeEventListener('pagehide', h)
}

/**
 * Tells a feed when the browser goes offline and comes back (audit F38):
 * its mark says so at once, and it reads again as soon as the network
 * returns. Returns the function that stops listening.
 */
export function watchNetwork(f: Pick<Feed, 'offline' | 'online'>, target: Pick<Window, 'addEventListener' | 'removeEventListener'> = window): () => void {
  const off = () => f.offline()
  const on = () => f.online()
  target.addEventListener('offline', off)
  target.addEventListener('online', on)
  return () => {
    target.removeEventListener('offline', off)
    target.removeEventListener('online', on)
  }
}
