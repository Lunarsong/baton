// The bell (R194; bell-3.html views 5 to 7): the person's own notifications,
// beside the Dashboard's one count. While any row is new it carries a small dot
// in the accent's tone, never a number and never the danger's red; its
// label, its tooltip and the list's heading say how many are new. Rows link
// to where the person acts and never act in place (R92). Opening a row
// reads it; Mark all read reads them all. A row that arrives while the list
// is open waits behind an "n new" pill, so nothing moves under the pointer
// (R175); into an empty list, as one opened before its first read, rows go at
// once. The list is read once a minute, when the window gains focus and
// when the page's feed hears a notifying event, not on each page opened
// (R375).
import { useEffect, useId, useRef, useState, type ComponentType } from 'react'
import { Link, useLocation } from 'react-router'
import { api, call } from '../api/client'
import { useApi } from '../api/useApi'
import { Agent, Ban, Bell as BellIcon, Chevron, Clock, Flag, Key, Pause, Swap, Undo } from '../icons'
import { cx } from '../lib/cx'
import { hearEvents } from '../lib/feed'
import { ago } from '../lib/format'
import { useNow } from '../lib/hooks'
import { bellDot, bellLabel, bellRow, NOTIFY_EVENTS, readAll, readOne, type BellRow, type Notification } from '../lib/notifications'
import { useMenuClosing } from '../lib/useMenuClosing'
import { Button } from '../ui/Button'
import { CoordChip } from '../ui/CoordChip'
import s from './Bell.module.css'

const KEY = 'notification.list'
/** How often the bell reads again, beside a page change, focus and its events in a page's feed. */
const EVERY_MS = 60_000

const ICONS: Record<BellRow['kind'], ComponentType<{ size?: number; className?: string }>> = {
  claim_taken_over: Swap,
  claim_broken: Ban,
  sign_in_failed: Key,
  answer_overridden: Undo,
  escalated: Flag,
  item_due: Clock,
  arc_paused: Pause,
  arc_sent_back: Undo,
  agent_not_listening: Agent,
  pickup_passed: Clock,
  pickup_told: Agent,
  coordinator_acted: Agent,
}

const EMPTY =
  'No notifications. Items for you that are overdue, urgent or due within a day, escalations to you, overrides of your answers, your claims taken over or broken, and failed sign-ins to your account come here. Everything else goes to your digest.'

const UNREAD = 'Your notifications could not be read. The bell reads again within a minute.'

/** The bell and its list. names: workspace names by key, for each row's place. */
export function Bell({ names }: { names: ReadonlyMap<string, string> }) {
  const q = useApi(KEY, () => call(() => api.GET('/v1/notifications')), { trust: EVERY_MS })
  const reload = q.reload
  const location = useLocation()
  const now = useNow(EVERY_MS)
  const [open, setOpen] = useState(false)
  const [held, setHeld] = useState<ReadonlySet<string> | null>(null)
  const [heldAsOf, setHeldAsOf] = useState<Readonly<Record<string, number>> | undefined>()
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const pop = useRef<HTMLElement>(null)
  const headId = useId()

  useEffect(() => {
    const onFocus = () => void reload()
    window.addEventListener('focus', onFocus)
    const t = setInterval(() => void reload(), EVERY_MS)
    const stop = hearEvents((es) => {
      if (es.some((e) => NOTIFY_EVENTS.includes(e.type))) void reload()
    })
    return () => {
      window.removeEventListener('focus', onFocus)
      clearInterval(t)
      stop()
    }
  }, [reload])
  useEffect(() => setOpen(false), [location.pathname])

  const latest: Notification[] = q.data?.notifications ?? []
  const fresh = q.data?.new ?? 0
  const label = bellLabel(fresh)
  const close = () => {
    setOpen(false)
    setHeld(null)
  }
  useMenuClosing(open, close, box, () => box.current?.querySelector<HTMLElement>('button'))

  // While open, the rows shown are those there when it opened, or the first to come into an empty list; later ones wait behind the pill.
  const holding = open && !!held?.size
  const shown = holding ? latest.filter((n) => held!.has(n.id)) : latest
  const arrived = holding ? latest.filter((n) => !held!.has(n.id)).length : 0
  // The rows held and the list's as_of as they were read: Mark all read reads to there, not past a row behind the pill.
  const hold = () => {
    setHeld(new Set(latest.map((n) => n.id)))
    setHeldAsOf(q.data?.as_of)
  }
  useEffect(() => {
    if (open && held?.size === 0 && latest.length > 0) hold()
  })
  const toggle = () => {
    if (open) return close()
    hold()
    setOpen(true)
    void reload()
  }

  const read = async (bodies: ReturnType<typeof readAll>) => {
    for (const body of bodies) await call(() => api.POST('/v1/read-markers', { body }))
  }
  const openRow = (n: Notification) => {
    const body = readOne(n)
    close()
    if (body) read([body]).then(reload, () => {})
  }
  const markAll = async () => {
    setBusy(true)
    try {
      // The rows shown, not those waiting behind the pill.
      await read(readAll(shown, held ? heldAsOf : q.data?.as_of))
      await reload()
      // Mark all read goes once nothing is new: focus stays in the list, so Esc still closes it.
      pop.current?.focus()
    } catch {
      // The rows stay new; the next read shows them as they are.
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className={s.box} ref={box}>
      <button type="button" className={cx(s.bell, bellDot(fresh) && s.dot)} aria-haspopup="dialog" aria-expanded={open} aria-label={label} title={label} onClick={toggle} data-testid="bell" data-dot={bellDot(fresh) || undefined}>
        <BellIcon size={18} />
      </button>
      {open && (
        <section ref={pop} tabIndex={-1} className={s.pop} role="dialog" aria-labelledby={headId} data-testid="bell-list">
          <div className={s.head}>
            <h2 id={headId}>{label}</h2>
            {fresh > 0 && (
              <Button variant="ghost" size="sm" busy={busy} onClick={() => void markAll()} data-testid="bell-read-all">
                Mark all read
              </Button>
            )}
          </div>
          {arrived > 0 && (
            <Button size="sm" className={s.pill} onClick={hold} data-testid="bell-pill">
              {arrived} new
            </Button>
          )}
          {shown.length === 0 ? (
            // With rows behind the pill, those shown having gone, the pill says it all.
            arrived === 0 && <p className={s.empty}>{q.data ? EMPTY : q.error ? UNREAD : 'Reading your notifications…'}</p>
          ) : (
            <ul className={s.list}>
              {shown.map((n) => {
                const r = bellRow(n)
                const Icon = ICONS[r.kind] ?? BellIcon
                // A failed sign-ins row names its times in its line, so it
                // draws no age (bell-3.html).
                const place = r.kind === 'sign_in_failed' ? '' : [names.get(r.ws) ?? r.ws, ago(r.at, now)].filter(Boolean).join(' · ')
                return (
                  <li key={r.id}>
                    <Link className={cx(s.row, r.fresh && s.unread, r.tone && s[r.tone])} to={r.href} onClick={() => openRow(n)} data-testid="bell-row" data-new={r.fresh || undefined}>
                      <Icon size={16} className={s.icon} />
                      <span className={s.nt}>
                        {r.chip ? (
                          <>
                            {r.chip} <CoordChip /> {r.title.slice(r.chip.length).trimStart()}
                          </>
                        ) : (
                          r.title
                        )}
                      </span>
                      <span className={s.nm}>
                        {r.fresh && <span className={s.new}>New</span>}
                        {r.quote && <span>{r.quote}</span>}
                        {place && <span>{place}</span>}
                      </span>
                      <Chevron size={14} className={s.go} />
                    </Link>
                  </li>
                )
              })}
            </ul>
          )}
          <div className={s.foot}>
            <span>The last 30 days</span>
            <Link to="/me#signins" onClick={close}>
              Sign-in activity
            </Link>
          </div>
        </section>
      )}
    </div>
  )
}
