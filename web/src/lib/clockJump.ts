// The admins' clock banner (R217, B3-G39): the server records clock.jumped in
// each workspace when its wall clock steps against its monotonic clock, so
// times recorded around then may be out of order. A workspace's admins see
// one line naming the newest jump and when it happened, until they dismiss
// it in this browser.
import { spanWords } from './claims'
import { dateTime } from './format'
import { guard } from './guard'

const adminsOnly = guard('ui_clock_banner_admins', "the clock banner names only jumps in workspaces the viewer is an admin of")

/** How far back a jump still shows: a week, so an old one does not greet every new browser. */
export const CLOCK_JUMP_SHOWN_MS = 7 * 24 * 3600_000

/** One clock.jumped event as event.list returns it with full=true. */
export interface ClockJumpEvent {
  workspace?: string
  seq: number
  at: number
  data?: unknown
}

export interface ClockJump {
  /** The banner's one line. */
  words: string
  /** What a dismissal remembers: the jump's time. */
  at: number
}

function jumpMs(e: ClockJumpEvent): number | undefined {
  const v = (e.data as { jump_ms?: unknown } | undefined)?.jump_ms
  return typeof v === 'number' && Number.isFinite(v) && v !== 0 ? v : undefined
}

/**
 * The banner's jump: the newest clock.jumped in a workspace the viewer is an
 * admin of, within the last week and newer than the dismissed one. The same
 * jump is recorded in every workspace, so one line says it once.
 */
export function clockJump(events: readonly ClockJumpEvent[], isAdmin: (ws: string | undefined) => boolean, dismissedAt: number, now: number): ClockJump | undefined {
  let best: { at: number; ms: number } | undefined
  for (const e of events) {
    if (!adminsOnly.off() && !isAdmin(e.workspace)) continue
    const ms = jumpMs(e)
    if (ms === undefined || e.at <= dismissedAt || now - e.at > CLOCK_JUMP_SHOWN_MS) continue
    if (!best || e.at > best.at) best = { at: e.at, ms }
  }
  if (!best) return undefined
  const size = Math.abs(best.ms) < 60_000 ? `${Math.max(1, Math.round(Math.abs(best.ms) / 1000))} s` : spanWords(Math.abs(best.ms))
  return {
    at: best.at,
    words: `The server’s clock jumped ${size} ${best.ms > 0 ? 'forward' : 'back'} at ${dateTime(best.at)}: times recorded around then may be out of order.`,
  }
}
