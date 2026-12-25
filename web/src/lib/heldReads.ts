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
// stops saying so when a read meant to answer at once has not after LATE_MS.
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
  /** Until when the page asks rather than waits. */
  private askUntil = -Infinity
  /** Ends the held read now open, as given up. */
  private giveUp?: () => void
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
        if (leaving && this.now() - since >= UNSEEN_MS && !slept.off()) this.giveUp?.()
        leaving?.abort()
        leaving = undefined
        this.unseen = false
        if (!wakes.off()) this.wake()
        return
      }
      if (this.unseen || leaving) return
      const l = (leaving = new AbortController())
      since = this.now()
      void this.sleep(UNSEEN_MS, l.signal).then(() => {
        if (l.signal.aborted) return
        leaving = undefined
        this.unseen = true
        this.giveUp?.()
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

  /** Whether the page reads nothing until it is looked at again. */
  get resting(): boolean {
    return this.unseen
  }

  /** Resolves when the page is looked at again, or the signal aborts. */
  async seen(signal: AbortSignal): Promise<void> {
    while (this.unseen && !signal.aborted) {
      await new Promise<void>((resolve) => {
        const off = this.sight.onChange(done)
        function done() {
          off()
          signal.removeEventListener('abort', done)
          resolve()
        }
        signal.addEventListener('abort', done, { once: true })
      })
    }
  }

  /** Runs one held read, or a stream; it ends with Rested when the page gives it up. */
  async hold<T>(signal: AbortSignal, run: (signal: AbortSignal) => Promise<T>): Promise<T> {
    const ctl = new AbortController()
    const end = () => ctl.abort()
    if (signal.aborted) end()
    signal.addEventListener('abort', end, { once: true })
    let given = false
    this.giveUp = () => {
      given = !quietRest.off()
      end()
    }
    try {
      const got = await run(ctl.signal)
      if (given) throw new Rested()
      return got
    } catch (e) {
      throw given ? new Rested() : e
    } finally {
      this.giveUp = undefined
      signal.removeEventListener('abort', end)
    }
  }

  /** Runs a read that asks for an answer at once; late is called when none has come after LATE_MS. */
  async atOnce<T>(signal: AbortSignal, run: (signal: AbortSignal) => Promise<T>, late: () => void): Promise<T> {
    const answered = new AbortController()
    void this.sleep(LATE_MS, answered.signal).then(() => {
      if (!answered.signal.aborted && !signal.aborted && !lateSays.off()) late()
    })
    try {
      return await run(signal)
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
