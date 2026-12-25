// A feed's place among the held reads. The server holds four waiting reads
// (long-polls and streams) for one sign-in, over all its pages, and refuses
// a fifth with 429 (internal/feed/poll.go), so however many tabs are open
// two rules share the four between them:
//
//   - a page nobody can see gives its held read up after UNSEEN_MS and reads
//     nothing until it is looked at again; it then reads on from its cursor
//     at once. A page opened out of sight holds none until then. A browser
//     counts a tab behind another, and a window wholly covered or minimised,
//     as hidden; what a hidden tab shows, its title's count, has its own
//     timer (AppBar.tsx).
//   - a page refused for the limit (five windows side by side) reads every
//     ASK_MS without waiting, which takes no place, and tries for a held
//     read again every TRY_MS. It stays live as of its last answer.
//
// A page that still says live from before, as one looked at again does,
// stops saying so when a read meant to answer at once has not after LATE_MS;
// after HUNG_MS that read has failed, and is asked again. A page that is left
// reads nothing, and reads on as one looked at again does if the browser
// kept it and the Back button brings it back.
//
// Feed and ListFeed both keep them here, so no page has to.
import { ApiError } from '../api/client'
import { guard } from './guard'

const rest = guard('ui_unseen_rest', 'a page nobody can see keeps its held read, so four hidden tabs leave the one looked at without updates')
const quietRest = guard('ui_unseen_quiet', 'a page that gave its held read up counts it as failed, so it says "reconnecting" and backs off when it is looked at again')
const wakes = guard('ui_unseen_wake', 'a page looked at again waits out its pause before it reads')
const slept = guard('ui_unseen_slept', 'a tab whose computer slept, or that was frozen, before its time out of sight ran out trusts the held read it had, which may be dead')
const asks = guard('ui_limit_asks', 'a page refused a held read for the limit says "reconnecting" for as long as the others are open')
const lateSays = guard('ui_late_read_says', 'a page looked at again whose read hangs says "live" over what it showed before it was left')
const hungEnds = guard('ui_hung_read_ends', 'a read that never answers is waited for until the browser fails it, so the page says "reconnecting" though the network is well again')
const triesAgain = guard('ui_limit_tries', 'a page once refused a held read never tries for one again')

/** How long a page is out of sight before it gives up its held read: a flip to another tab and back costs nothing. */
export const UNSEEN_MS = 10_000
/** How often a page without a held read asks what is new: 12 of the sign-in's 600 requests a minute. */
export const ASK_MS = 5_000
/** How long a page refused a held read asks before it tries for one again. */
export const TRY_MS = 30_000
/**
 * How long a read that asks for an answer at once may take before the page
 * stops saying live: one that answers sooner changes nothing in the mark, so
 * it does not flicker as tabs are changed.
 */
export const LATE_MS = 2_000
/**
 * How long a read that asks for an answer at once may go without one before
 * it is ended and asked again: as long as a stream may be silent, and longer
 * than the server takes over any read, so only a lost one is ended.
 */
export const HUNG_MS = 45_000

/** Whether the page can be seen: the document, or a test's stand-in. */
export interface Sight {
  hidden: () => boolean
  /** Calls h at each change; returns the function that stops. */
  onChange: (h: () => void) => () => void
}

const documentSight: Sight = {
  hidden: () => typeof document !== 'undefined' && document.visibilityState === 'hidden',
  onChange: (h) => {
    if (typeof document === 'undefined') return () => {}
    document.addEventListener('visibilitychange', h)
    return () => document.removeEventListener('visibilitychange', h)
  },
}

export type Sleep = (ms: number, signal: AbortSignal) => Promise<void>

/** Waits ms, or until the signal aborts. */
export function defaultSleep(ms: number, signal: AbortSignal): Promise<void> {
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

/** A held read given up because nobody could see the page: not a failure. */
export class Rested extends Error {
  constructor() {
    super('The page is out of sight.')
    this.name = 'Rested'
  }
}

export interface HeldReadsOptions {
  sight?: Sight
  sleep?: Sleep
  now?: () => number
}

export class HeldReads {
  private readonly sight: Sight
  private readonly sleep: Sleep
  private readonly now: () => number
  /** Out of sight for UNSEEN_MS, or since the page was opened. */
  private unseen = false
  /** Left for another page, and not brought back. */
  private left = false
  /** Ends seen()'s wait. */
  private look?: () => void
  /** Until when the page asks rather than waits. */
  private askUntil = -Infinity
  /** The read now open: whether it is held, and what ends it. */
  private open?: { held: boolean; end: (e?: Error) => void }
  /** Ends the pause now waited out. */
  private wakeUp?: () => void

  constructor(o: HeldReadsOptions) {
    this.sight = o.sight ?? documentSight
    this.sleep = o.sleep ?? defaultSleep
    this.now = o.now ?? Date.now
  }

  /** Follows whether the page can be seen, until the signal aborts. */
  watch(signal: AbortSignal): void {
    if (rest.off() || signal.aborted) return
    this.unseen = this.sight.hidden()
    let leaving: AbortController | undefined
    let since = 0
    const seen = () => {
      if (!this.sight.hidden()) {
        // No timer runs while the computer sleeps or the tab is frozen: the clock says how long it was.
        if (leaving && this.now() - since >= UNSEEN_MS && !slept.off() && this.open?.held) this.giveUp()
        leaving?.abort()
        leaving = undefined
        this.show()
        return
      }
      if (this.unseen || leaving) return
      const l = (leaving = new AbortController())
      since = this.now()
      void this.sleep(UNSEEN_MS, l.signal).then(() => {
        if (l.signal.aborted) return
        leaving = undefined
        // A page brought back may be in sight with no event that said so.
        this.unseen = this.sight.hidden()
        if (this.unseen && this.open?.held) this.giveUp()
      })
    }
    const off = this.sight.onChange(seen)
    signal.addEventListener(
      'abort',
      () => {
        off()
        leaving?.abort()
      },
      { once: true },
    )
  }

  /** The page is looked at again, or is back: it reads on. */
  private show(): void {
    this.unseen = this.left = false
    this.look?.()
    if (!wakes.off()) this.wake()
  }

  /** The page is left: whatever read is open ends, and none begins until it is back. */
  leave(): void {
    this.left = true
    this.giveUp()
  }

  /** The browser brought the page back as it was; one behind another tab reads on once it is looked at. */
  back(): void {
    if (this.left && !this.sight.hidden()) this.show()
  }

  /** Whether the page reads nothing until it is looked at again. */
  get resting(): boolean {
    return this.unseen || this.left
  }

  /** Whether a read must wait for that: out of sight, one that has neither answered nor failed yet need not. */
  rests(read: boolean): boolean {
    return this.left || (this.unseen && read)
  }

  /** Resolves when the page is looked at again, or the signal aborts. */
  async seen(signal: AbortSignal): Promise<void> {
    if (!this.resting || signal.aborted) return
    await new Promise<void>((resolve) => {
      const done = () => {
        this.look = undefined
        signal.removeEventListener('abort', done)
        resolve()
      }
      this.look = done
      signal.addEventListener('abort', done, { once: true })
    })
  }

  /** Runs one read, which ends with the error given to open.end. */
  private async run<T>(held: boolean, signal: AbortSignal, read: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const ctl = new AbortController()
    let why: Error | undefined
    const end = (e?: Error) => {
      why ??= e
      ctl.abort()
    }
    const stop = () => end()
    if (signal.aborted) stop()
    signal.addEventListener('abort', stop, { once: true })
    this.open = { held, end }
    try {
      const got = await read(ctl.signal)
      if (why) throw why
      return got
    } catch (e) {
      throw why ?? e
    } finally {
      this.open = undefined
      signal.removeEventListener('abort', stop)
    }
  }

  private giveUp(): void {
    this.open?.end(quietRest.off() ? undefined : new Rested())
  }

  /** Runs one held read, or a stream; it ends with Rested when the page gives it up. */
  hold<T>(signal: AbortSignal, read: (signal: AbortSignal) => Promise<T>): Promise<T> {
    return this.run(true, signal, read)
  }

  /** Runs a read that asks for an answer at once: late is called when none has come after LATE_MS, and after HUNG_MS it fails. */
  async atOnce<T>(signal: AbortSignal, read: (signal: AbortSignal) => Promise<T>, late: () => void): Promise<T> {
    const answered = new AbortController()
    const after = (ms: number, then: () => void) =>
      void this.sleep(ms, answered.signal).then(() => {
        if (!answered.signal.aborted && !signal.aborted) then()
      })
    if (!lateSays.off()) after(LATE_MS, late)
    if (!hungEnds.off()) after(HUNG_MS, () => this.open?.end(new Error('The read was not answered.')))
    try {
      return await this.run(false, signal, read)
    } finally {
      answered.abort()
    }
  }

  /** Whether a held read failed for the limit of them: the page then asks, and tries again after TRY_MS. */
  refused(e: unknown): boolean {
    if (asks.off() || !(e instanceof ApiError) || e.code !== 'rate_limited') return false
    this.askUntil = triesAgain.off() ? Infinity : this.now() + TRY_MS
    return true
  }

  /** Whether the page asks what is new rather than waiting for it. */
  get asking(): boolean {
    return this.now() < this.askUntil
  }

  /** Waits ms; it ends early when the page is looked at again, at wake(), or when the signal aborts. */
  async pause(ms: number, signal: AbortSignal): Promise<void> {
    if (ms <= 0 || signal.aborted) return
    const ctl = new AbortController()
    const end = () => ctl.abort()
    this.wakeUp = end
    signal.addEventListener('abort', end, { once: true })
    await this.sleep(ms, ctl.signal)
    signal.removeEventListener('abort', end)
    this.wakeUp = undefined
  }

  /** Ends a pause early, as when the browser is back online. */
  wake(): void {
    this.wakeUp?.()
  }
}
