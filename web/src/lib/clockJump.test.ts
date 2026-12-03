import { describe, expect, it } from 'vitest'
import { clockJump, CLOCK_JUMP_SHOWN_MS } from './clockJump'
import { dateTime } from './format'

const now = Date.UTC(2026, 10, 4, 12, 0)
const admin = (ws: string | undefined) => ws === 'PA'

describe('clockJump (ui_clock_banner_admins)', () => {
  it('names the newest jump in an admin workspace, its size, its way and when, once for every workspace', () => {
    const at = now - 3600_000
    const j = clockJump(
      [
        { workspace: 'PA', seq: 4, at: at - 86400_000, data: { jump_ms: 5_000 } },
        { workspace: 'PA', seq: 9, at, data: { jump_ms: -190_000 } },
        { workspace: 'PA', seq: 10, at: at + 2, data: { jump_ms: -190_000 } },
      ],
      admin,
      0,
      now,
    )
    expect(j?.at).toBe(at + 2)
    expect(j?.words).toBe(`The server’s clock jumped 3 min back at ${dateTime(at + 2)}: times recorded around then may be out of order.`)
  })

  it('names only jumps in workspaces the viewer is an admin of', () => {
    expect(clockJump([{ workspace: 'PB', seq: 3, at: now - 60_000, data: { jump_ms: 42_000 } }], admin, 0, now)).toBeUndefined()
  })

  it('says seconds under a minute, and forward for a positive jump', () => {
    expect(clockJump([{ workspace: 'PA', seq: 3, at: now - 60_000, data: { jump_ms: 42_000 } }], admin, 0, now)?.words).toMatch(/^The server’s clock jumped 42 s forward at /)
  })

  it('stays gone once dismissed, and leaves out jumps older than a week', () => {
    const e = { workspace: 'PA', seq: 3, at: now - 60_000, data: { jump_ms: 42_000 } }
    expect(clockJump([e], admin, e.at, now)).toBeUndefined()
    expect(clockJump([{ ...e, at: now - CLOCK_JUMP_SHOWN_MS - 1 }], admin, 0, now)).toBeUndefined()
  })
})
