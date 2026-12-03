// The next sign-in's notice (security.html's third frame): while the bell's
// failed sign-ins row is unread, one line above the page says so and links
// to the account's sign-in activity, in the kit's Alert as the app's other
// banners are. It goes once the person opens the account page, or dismisses
// it; either keeps it gone in this browser until a newer row. Neither reads
// the row: the bell keeps it, and That was me on the account clears it.
import { useEffect, useState } from 'react'
import { useLocation } from 'react-router'
import { api, call } from '../api/client'
import { useApi } from '../api/useApi'
import { Close } from '../icons'
import { signInBanner, unreadSigninRow } from '../lib/security'
import { Alert } from '../ui/Alert'
import { Button, ButtonLink } from '../ui/Button'
import f from '../pages/security/Security.module.css'
import s from './Layout.module.css'

const GONE = 'baton.signinBanner.gone'

function readGone(): string {
  try {
    return localStorage.getItem(GONE) ?? ''
  } catch {
    return ''
  }
}

export function SignInBanner() {
  // The bell's read, which the bell reads again each minute.
  const q = useApi('notification.list', () => call(() => api.GET('/v1/notifications')), { trust: 60_000 })
  const { pathname } = useLocation()
  const [gone, setGone] = useState(readGone)
  const row = unreadSigninRow(q.data?.notifications ?? undefined)
  const hide = (id: string) => {
    setGone(id)
    try {
      localStorage.setItem(GONE, id)
    } catch {
      // A browser without storage shows it again next time.
    }
  }
  const onAccount = pathname === '/me'
  useEffect(() => {
    if (row && onAccount && gone !== row.id) hide(row.id)
  }, [row, onAccount, gone])

  if (!row || onAccount || gone === row.id) return null
  const words = signInBanner(row)
  return (
    <div className={s.banner}>
      <Alert
        tone="warning"
        className={f.inline}
        testid="signin-banner"
        action={
          <>
            <ButtonLink size="sm" to="/me#signins" data-testid="signin-banner-open">
              Sign-in activity
            </ButtonLink>
            <Button size="sm" variant="ghost" aria-label="Dismiss" onClick={() => hide(row.id)} data-testid="signin-banner-dismiss">
              <Close size={14} />
            </Button>
          </>
        }
      >
        <p>
          <b>{words.lead}</b>
          {words.rest}
        </p>
      </Alert>
    </div>
  )
}
