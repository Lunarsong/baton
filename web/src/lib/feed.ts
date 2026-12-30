// The live feed (appendix C5, plan section 6): a long-poll on event.read
// that resumes from its cursor. It reports "live" after each answered read
// and "reconnecting" while reads fail, with the time of the last answer,
// which the board shows as "live / reconnecting / as of 10:42". Out of
// sight, or refused a held read, it keeps the rules of heldReads.ts.
import { ApiError } from '../api/client'
import type { FeedEvent, FeedPage } from '../api/types'
import { readAllAgain } from '../api/useApi'
import { guard } from './guard'
import { ASK_MS, HeldReads, Rested, type HeldReadsOptions } from './heldReads'
import { REDACTED, redactionHeard } from './redacted'

const resumeFromCursor = guard('ui_feed_resume', 'after a failed read the feed starts again from the board, skipping or repeating events')
const pageHide = guard('ui_feed_pagehide', 'leaving the page leaves the long-poll for the browser to cut off mid-request')
const comesBack = guard('ui_feed_back', 'a page the Back button brings back as it was says "not live" until it is reloaded')
const liveAtOnce = guard('ui_feed_live_at_once', 'every read is a long-poll, so a quiet feed shows "connecting" until its first wait ends')
const restoredBehind = guard('ui_feed_past_head', 'after a restore to before its cursor a page says "reconnecting" until it is reloaded')
const cutKnown = guard('ui_feed_restarted', 'an answer that says the place read from is not in the server’s history is told from a restore by its epoch alone, so a page starts again twice')
const offlineAtOnce = guard('ui_feed_offline', 'with the browser offline the mark still says "live" until a read fails, which a held long-poll can take a long time to do')

/** idle: there is nothing to follow (a newcomer in no workspace), so no mark is drawn (round 3, R3-32). */
export type FeedState = 'connecting' | 'live' | 'reconnecting' | 'stopped' | 'idle'

export interface FeedStatus {
  state: FeedState
  /** When the server last answered (ms). */
  asOf?: number
}

export interface FeedOptions extends HeldReadsOptions {
  /**
   * One read of the feed after a sequence number. With wait it is a
   * long-poll; without, the server answers at once. The feed waits only once
   * it has caught up: its first read, the first after a failure, and any read
   * after a page with has_more answer at once, so the mark says "live" as
   * soon as the server answers. mark is after's own (a page's next_mark):
   * sent with it, the server says when that event is no longer in its
   * history. There is none for a sequence no page gave.
   */
  read: (after: number, signal: AbortSignal, wait: boolean, mark?: string) => Promise<FeedPage>
  /** The sequence the reader has already seen (the board's as_of_seq). */
  after: number
  /** after's mark, when a page's next_after was that sequence. */
  mark?: string
  /**
   * When the server last answered the reader (ms), as a page's own read of
   * the events just before: the feed is live as of then and its first
   * read waits, so it reads nothing at once that a long-poll would not
   * answer at once (BAT-160).
   */
  answered?: number
  onEvents: (events: FeedEvent[], page: FeedPage) => void
  onStatus?: (s: FeedStatus) => void
  /** The cursor is not in the server's history, or the epoch changed (a restore): the reader reloads, and the feed restarts from head_seq. */
  onReset?: (page: FeedPage) => void
  /** Whether an error ends the feed for good (a 401 signs out). */
  fatal?: (e: unknown) => boolean
  /** How long to wait before the next read after an error; undefined takes the back-off. */
  retryDelay?: (attempt: number, e: unknown) => number | undefined
}

const backoff = [1000, 2000, 5000, 10000]

/** What a feed's epoch is once the server refused its cursor: no server's, so its next answer reads as a restore. */
export const NO_EPOCH = 'none'

/**
 * Whether the server refused the cursor itself: event.stream one that is
 * not in its history, and an older server one past its head, or one with a
 * mark, which it does not know. A page sends no cursor but one the server
 * gave it, so the server was restored from an older backup, or is an older
 * one.
 */
export function refusedCursor(e: unknown): boolean {
  return e instanceof ApiError && e.code === 'validation_failed' && ['after', 'mark'].includes(e.problem.field ?? '') && !restoredBehind.off()
}

/** Whether a page says that a place it was read from is not in the server's history, as after a restore from an older backup. */
export function isCut(page: { restarted?: boolean | string[] | null }): boolean {
  return !cutKnown.off() && (Array.isArray(page.restarted) ? page.restarted.length > 0 : page.restarted === true)
}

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

/**
 * Hands the events a feed read to every hearer. A redaction among them is
 * heard here, after the page's own feed took its events, so whatever that
 * read is read again too (lib/redacted).
 */
export function tellHearers(events: FeedEvent[]): void {
  const redactions = events.filter((e) => e.type === REDACTED)
  if (redactions.length) redactionHeard(redactions.map((e) => e.object))
  for (const h of hearers) h(events)
}

/** Runs the feed until stop() or a fatal error. */
export class Feed {
  private ctl = new AbortController()
  private cursor: number
  /** The cursor's mark: only ever the one its own page gave with it. */
  private mark?: string
  private readonly start: number
  private epoch = ''
  private status: FeedStatus = { state: 'connecting' }
  private readonly o: FeedOptions
  private readonly held: HeldReads

  constructor(o: FeedOptions) {
    this.o = o
    this.held = new HeldReads(o)
    this.cursor = o.after
    this.mark = o.mark
    this.start = o.after
  }

  /** The last sequence handed to onEvents (or the starting one). */
  get after(): number {
    return this.cursor
  }

  /** Moves the cursor forward, as when the reader reloaded at a newer sequence. */
  advance(seq: number): void {
    if (seq > this.cursor) [this.cursor, this.mark] = [seq, undefined]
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

  /**
   * The browser went offline (audit F38): the mark stops saying "live" at
   * once, rather than when a held long-poll finally fails. A page out of
   * sight that reads nothing learns it from its next read.
   */
  offline(): void {
    if (this.ctl.signal.aborted || this.held.resting || offlineAtOnce.off()) return
    if (this.status.state === 'live' || this.status.state === 'connecting') this.set({ state: 'reconnecting', asOf: this.status.asOf })
  }

  /** A read that should have answered at once has not: the mark stops saying live, as of the last answer. */
  private late(): void {
    if (this.status.state === 'live') this.set({ state: 'reconnecting', asOf: this.status.asOf })
  }

  /** The browser is back online: a feed waiting out its back-off reads again now. */
  online(): void {
    this.held.wake()
  }

  async run(): Promise<void> {
    const signal = this.ctl.signal
    const now = this.o.now ?? Date.now
    let failures = 0
    const answered = this.o.answered
    // Whether the server has answered the reader since it was last looked at.
    let heard = answered !== undefined
    let caughtUp = liveAtOnce.off() || heard
    this.set(answered !== undefined ? { state: 'live', asOf: answered } : { state: 'connecting' })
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
      const wait = caughtUp && !this.held.asking
      try {
        const page = wait ? await this.held.hold(signal, (s) => this.o.read(this.cursor, s, true, this.mark)) : await this.held.atOnce(signal, (s) => this.o.read(this.cursor, s, false, this.mark), () => this.late())
        if (signal.aborted) return
        failures = 0
        heard = true
        caughtUp = !page.has_more || liveAtOnce.off()
        const cut = isCut(page)
        if (cut || (this.epoch && page.epoch !== this.epoch)) {
          // The epoch of an answer to a cut place is no server's: the next answer's is taken as it comes.
          this.epoch = cut ? '' : page.epoch
          ;[this.cursor, this.mark] = [page.head_seq, page.next_after === page.head_seq ? page.next_mark : undefined]
          this.set({ state: 'live', asOf: now() })
          readAllAgain()
          this.o.onReset?.(page)
          continue
        }
        this.epoch = page.epoch
        const events = (page.events ?? []).filter((e) => e.seq > this.cursor)
        if (page.next_after >= this.cursor) [this.cursor, this.mark] = [page.next_after, page.next_mark]
        this.set({ state: 'live', asOf: now() })
        if (events.length > 0) {
          this.o.onEvents(events, page)
          tellHearers(events)
        }
      } catch (e) {
        if (signal.aborted) return
        // Looked at again already: it reads at once, as after a rest.
        if (e instanceof Rested && !this.held.resting) heard = caughtUp = false
        // Given up out of sight, or refused for the limit: neither is a failure.
        if (e instanceof Rested || (wait && this.held.refused(e))) continue
        if (this.o.fatal?.(e)) {
          this.set({ state: 'stopped', asOf: this.status.asOf })
          return
        }
        if (resumeFromCursor.off()) [this.cursor, this.mark] = [this.start, this.o.mark]
        // The next answer, from the start, is then read as a new epoch's.
        if (refusedCursor(e)) [this.cursor, this.mark, this.epoch] = [0, undefined, NO_EPOCH]
        caughtUp = liveAtOnce.off()
        this.set({ state: 'reconnecting', asOf: this.status.asOf })
        const delay = this.o.retryDelay?.(failures, e) ?? backoff[Math.min(failures, backoff.length - 1)]
        failures++
        await this.held.pause(delay, signal)
      }
    }
  }
}

/**
 * Stops a feed's reads while the page is left (a reload, a typed address):
 * its long-poll then ends through the feed's own abort rather than being cut
 * off by the browser mid-request, and the server's slot for it (four per
 * credential) is freed at once. A page the browser kept and the Back button
 * brings back (pageshow, which also comes as any page opens) reads on.
 * Returns the function that stops listening.
 */
export function stopOnPageHide(f: Pick<Feed, 'stop' | 'leave' | 'back'>, target: Pick<Window, 'addEventListener' | 'removeEventListener'> = window): () => void {
  const hide = () => {
    if (!pageHide.off()) f[comesBack.off() ? 'stop' : 'leave']()
  }
  const show = () => f.back()
  target.addEventListener('pagehide', hide)
  target.addEventListener('pageshow', show)
  return () => {
    target.removeEventListener('pagehide', hide)
    target.removeEventListener('pageshow', show)
  }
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
