// The admins' clock banner (R217, B3-G39): one line above the page naming
// the server's newest clock jump and when it happened, in the kit's Alert as
// the app's other banners are, for the admins of the workspaces it was
// recorded in. Dismiss hides it in this browser until a newer jump.
import { useEffect, useMemo, useState } from 'react'
import { api, call } from '../api/client'
import { clockJump, type ClockJumpEvent } from '../lib/clockJump'
import { useNow } from '../lib/hooks'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import s from './Layout.module.css'

const DISMISSED = 'baton.clockJump.dismissed'
/** How often the banner reads again: the jumps are rare, so no long-poll. */
const EVERY_MS = 10 * 60_000

function readDismissed(): number {
  try {
    return Number(localStorage.getItem(DISMISSED)) || 0
  } catch {
    return 0
  }
}

export function ClockBanner() {
  const { me, isAdmin } = useSession()
  const now = useNow(EVERY_MS)
  const admin = useMemo(() => (me?.memberships ?? []).filter((m) => m.access === 'admin').map((m) => m.workspace), [me])
  const [events, setEvents] = useState<ClockJumpEvent[]>([])
  const [dismissed, setDismissed] = useState(readDismissed)

  useEffect(() => {
    if (!admin.length) return
    const ctl = new AbortController()
    const start = admin.map((ws) => `${ws}:0`).join(',')
    let after = start
    const read = async () => {
      // From each admin workspace's start, a page at a time: the type filter
      // keeps the pages small, and the cursor carries on from there.
      const got: ClockJumpEvent[] = []
      let again = false
      for (let page = 0; page < 5; page++) {
        const r = await call(() => api.GET('/v1/events', { params: { query: { after, types: ['clock.jumped'], full: true, limit: 50, wait: 0 } }, signal: ctl.signal }), { once: true })
        if (r.restarted?.length) {
          // The server went back to a backup: the jumps it holds now, from the start.
          ;[after, again] = [start, true]
          continue
        }
        got.push(...(r.events ?? []))
        after = r.next_after || after
        if (!r.has_more) break
      }
      if (again || got.length) setEvents((was) => (again ? got : [...was, ...got]))
    }
    read().catch(() => {})
    const t = window.setInterval(() => read().catch(() => {}), EVERY_MS)
    return () => {
      ctl.abort()
      window.clearInterval(t)
    }
  }, [admin])

  const jump = clockJump(events, isAdmin, dismissed, now)
  if (!jump) return null
  const dismiss = () => {
    setDismissed(jump.at)
    try {
      localStorage.setItem(DISMISSED, String(jump.at))
    } catch {
      // A browser without storage shows it again next time.
    }
  }
  return (
    <div className={s.banner}>
      <Alert
        tone="warning"
        testid="clock-banner"
        action={
          <Button size="sm" variant="ghost" onClick={dismiss} data-testid="clock-banner-dismiss">
            Dismiss
          </Button>
        }
      >
        <p>{jump.words}</p>
      </Alert>
    </div>
  )
}
