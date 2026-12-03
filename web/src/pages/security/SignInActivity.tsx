// The account's sign-in activity (/me#signins; security.html's second
// frame): the last 30 days of sign-ins and failures, grouped by address and
// minute, read with me.signins. While the bell's failed sign-ins row is
// unread when the page opens, the section opens with a notice saying how
// many, from where and when; Change password is its primary, and That was
// me reads the row, which clears the notice and the bell's dot.
import { useEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router'
import { api, call } from '../../api/client'
import { invalidate, useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Check, Close, Key, Warning } from '../../icons'
import { cx } from '../../lib/cx'
import { useNow } from '../../lib/hooks'
import { readOne, type Notification } from '../../lib/notifications'
import { recentSignIns, signInLine, signInNotice, SIGNIN_DAYS, unreadSigninRow, type SignIn } from '../../lib/security'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Skeleton } from '../../ui/Skeleton'
import s from './Security.module.css'

/** The bell's read, shared, so reading the row here clears the bell's dot. */
const BELL = 'notification.list'
const PAGES = 5

async function readSignins(): Promise<SignIn[]> {
  const rows: SignIn[] = []
  const from = Date.now() - SIGNIN_DAYS * 86400_000
  let after: number | undefined
  for (let i = 0; i < PAGES; i++) {
    const r = await call(() => api.GET('/v1/me/signins', { params: { query: after ? { after } : {} } }))
    rows.push(...(r.signins ?? []))
    if (!r.next_after || rows.some((x) => x.at < from)) break
    after = r.next_after
  }
  return rows
}

export function SignInActivity({ onChangePassword }: { onChangePassword: () => void }) {
  const now = useNow(60_000)
  const q = useApi('me.signins', readSignins)
  const bell = useApi(BELL, () => call(() => api.GET('/v1/notifications')))
  const { hash } = useLocation()
  const ref = useRef<HTMLElement>(null)
  // The row unread when the page opened: opening it from the bell reads it
  // on the way here, and the notice still opens the section.
  const [held, setHeld] = useState<Notification>()
  const [cleared, setCleared] = useState<ReadonlySet<string>>(new Set())
  const [busy, setBusy] = useState(false)
  const unread = unreadSigninRow(bell.data?.notifications ?? undefined)
  useEffect(() => {
    if (unread && !cleared.has(unread.id) && unread.id !== held?.id) setHeld(unread)
  }, [unread, cleared, held])
  useEffect(() => {
    if (hash === '#signins' && q.data) ref.current?.scrollIntoView({ block: 'start' })
  }, [hash, q.data])

  const rows = recentSignIns(q.data ?? [], now)
  const notice = signInNotice(held, q.data ?? [], now)
  const thatWasMe = async () => {
    if (!held) return
    setBusy(true)
    try {
      const body = readOne(held)
      if (body) await call(() => api.POST('/v1/read-markers', { body }))
      setCleared((c) => new Set([...c, held.id]))
      setHeld(undefined)
      invalidate(BELL)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section ref={ref} className={s.panel} aria-labelledby="signins-title" id="signins" data-testid="signins">
      <div className={s.panelHead}>
        <Key size={14} />
        <h2 id="signins-title">Sign-in activity</h2>
        <span className={s.end}>Last {SIGNIN_DAYS} days</span>
      </div>
      {notice && (
        <Alert tone="warning" className={s.notice} testid="signin-notice">
          <p>
            <b>{notice.count} failed sign-ins to your account</b>
            {notice.addresses.length > 0 && (
              <>
                {' '}
                from{' '}
                {notice.addresses.map((a, i) => (
                  <span key={a}>
                    {i > 0 && (i === notice.addresses.length - 1 ? ' and ' : ', ')}
                    <code>{a}</code>
                  </span>
                ))}
                , {notice.addresses.length > 1 ? 'addresses' : 'an address'} new to you
              </>
            )}
            , {notice.span}. If that was not you, change your password.
          </p>
          <div className={s.acts}>
            <Button size="sm" variant="primary" onClick={onChangePassword} data-testid="signin-change-password">
              Change password
            </Button>
            <Button size="sm" variant="ghost" onClick={() => void thatWasMe()} busy={busy} data-testid="signin-that-was-me">
              That was me
            </Button>
          </div>
        </Alert>
      )}
      <ProblemNotice error={q.error} />
      {q.loading && !q.data ? (
        <Skeleton kind="rows" what="Loading your sign-in activity" />
      ) : q.data ? (
        rows.length ? (
          <ul className={s.signins} data-testid="signin-list">
            {rows.map((r) => {
              const l = signInLine(r, now)
              const Icon = l.tone === 'warn' ? Warning : l.tone === 'ok' ? Check : Close
              return (
                <li key={`${r.minute}-${r.address}-${r.result}`} className={cx(l.tone === 'warn' && s.warnLine)} data-tone={l.tone}>
                  <Icon size={16} aria-hidden="true" />
                  <span className={s.st}>{l.title}</span>
                  <span className={s.m}>
                    {l.address ? (
                      <>
                        <code>{l.address}</code> ·{' '}
                      </>
                    ) : null}
                    {l.meta}
                  </span>
                </li>
              )
            })}
          </ul>
        ) : (
          <p className={s.empty}>No sign-ins in the last {SIGNIN_DAYS} days.</p>
        )
      ) : null}
      <p className={s.foot}>Baton remembers the last 8 addresses you signed in from. From those, a wrong password never locks you out.</p>
    </section>
  )
}
