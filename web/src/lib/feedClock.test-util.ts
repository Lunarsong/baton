// What the feeds' tests pass in for the time and for whether the page can be
// seen: a clock moved by hand, whose sleeps end as it passes them, and a page
// hidden and shown by hand.
import { ApiError } from '../api/client'
import { HUNG_MS, type Sight, type Sleep } from './heldReads'

export class FeedClock {
  private at = 1_000_000
  private sleepers: { until: number; end: () => void }[] = []

  now = (): number => this.at

  sleep: Sleep = (ms, signal) =>
    new Promise((resolve) => {
      if (signal.aborted) return resolve()
      const s = {
        until: this.at + ms,
        end: () => {
          this.sleepers = this.sleepers.filter((x) => x !== s)
          resolve()
        },
      }
      this.sleepers.push(s)
      signal.addEventListener('abort', s.end, { once: true })
    })

  /** The computer asleep, or the tab frozen, for ms: the time moves on and no sleep does. */
  asleep(ms: number): void {
    this.at += ms
    for (const s of this.sleepers) s.until += ms
  }

  /** Moves the clock on, ending each sleep at its own time, and lets what follows from each run. */
  async pass(ms: number): Promise<void> {
    const to = this.at + ms
    await settle()
    for (;;) {
      const next = this.sleepers.filter((s) => s.until <= to).sort((a, b) => a.until - b.until)[0]
      if (!next) break
      this.at = Math.max(this.at, next.until)
      next.end()
      await settle()
    }
    this.at = to
  }
}

/** Lets everything already resolved run. */
export async function settle(): Promise<void> {
  for (let i = 0; i < 3; i++) await new Promise((r) => setTimeout(r, 0))
}

/** Passes every back-off at once; a read's time to answer never runs out. */
export const noSleep: Sleep = (ms) => (ms < HUNG_MS ? Promise.resolve() : new Promise(() => {}))

/** What a read waits on, cut off as the browser cuts one whose signal aborts. */
export function cutBy<T>(p: Promise<T>, signal: AbortSignal): Promise<T> {
  return new Promise((resolve, reject) => {
    const cut = () => reject(new DOMException('aborted', 'AbortError'))
    if (signal.aborted) return cut()
    signal.addEventListener('abort', cut, { once: true })
    p.then(resolve, reject)
  })
}

/** A page hidden and shown by hand. */
export class HandSight implements Sight {
  private handlers = new Set<() => void>()
  private out: boolean
  constructor(hidden = false) {
    this.out = hidden
  }
  hidden = (): boolean => this.out
  onChange = (h: () => void): (() => void) => {
    this.handlers.add(h)
    return () => {
      this.handlers.delete(h)
    }
  }
  /** How many follow whether the page can be seen. */
  get followers(): number {
    return this.handlers.size
  }
  private to(hidden: boolean) {
    this.out = hidden
    for (const h of [...this.handlers]) h()
  }
  hide(): void {
    this.to(true)
  }
  show(): void {
    this.to(false)
  }
  /** In sight again, with no event that says so. */
  showUnsaid(): void {
    this.out = false
  }
}

/** The server's refusal of a cursor past its head, as after a restore to an older backup. */
export const pastItsHead = (field = 'after'): ApiError =>
  new ApiError({ type: 'about:blank', title: 'Validation failed', status: 400, code: 'validation_failed', detail: 'after is beyond the latest sequence number.', fix: '', retryable: false, field })

/** The server's refusal of a fifth held read, or of any request past the sign-in's allowance. */
export const limited = (): ApiError =>
  new ApiError({ type: 'about:blank', title: 'Rate limited', status: 429, code: 'rate_limited', detail: 'This credential already holds 4 open long-polls; at most 4 are open at once.', fix: '', retryable: true, retry_after_ms: 25_000 })
