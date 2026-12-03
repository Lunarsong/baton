import { useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { ProblemNotice } from '../components/ProblemNotice'
import { parseLinkFragment } from '../lib/links'
import { checkNewPassword } from '../lib/password'
import { useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { TextField } from '../ui/TextField'
import { AuthCard } from './AuthCard'
import s from './AuthCard.module.css'

/**
 * Accepting an invitation (/invite#token) or a password reset
 * (/reset#token): set a password, then signed in. The token is the bearer
 * of password.link_accept.
 */
export function LinkAcceptPage({ kind }: { kind: 'invitation' | 'reset' }) {
  const location = useLocation()
  const navigate = useNavigate()
  const { signedIn } = useSession()
  const { token, handle } = parseLinkFragment(location.hash)
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [checked, setChecked] = useState(false)
  const [endTokens, setEndTokens] = useState(false)
  const pw = checkNewPassword(password, again, handle)

  const submit = useSubmit(async () => {
    const r = await call(
      () =>
        api.POST('/v1/password-links/accept', {
          headers: { Authorization: `Bearer ${token}` },
          body: {
            password,
            ...(kind === 'invitation' && name.trim() ? { display_name: name.trim() } : {}),
            ...(kind === 'reset' && endTokens ? { end_tokens: true } : {}),
          },
        }),
      { allow401: true },
    )
    signedIn(r)
    navigate('/', { replace: true })
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (!pw.password && !pw.again) void submit.run()
  }

  const title = kind === 'invitation' ? 'Accept your invitation' : 'Reset your password'
  if (!token) {
    return (
      <AuthCard title={title} footer={<Link to="/login">Sign in instead</Link>}>
        <Alert tone="neutral" role="none" testid="link-missing">
          This page needs the link an operator gave you, which ends in <code>#</code> and a token.
        </Alert>
      </AuthCard>
    )
  }

  // A link refused as used, expired or replaced: the message stands in for
  // the form, which could never succeed (audit F11).
  const dead = submit.error instanceof ApiError && submit.error.status === 401
  if (dead) {
    return (
      <AuthCard title={title} footer={<Link to="/login">Sign in instead</Link>}>
        <Alert tone="danger" testid="link-dead" title="This link is no longer valid.">
          <p>It was used, it expired after 24 hours, or a newer link replaced it. Ask an operator for a new link.</p>
        </Alert>
      </AuthCard>
    )
  }

  return (
    <AuthCard title={title}>
      <ProblemNotice error={submit.error} />
      <form onSubmit={onSubmit} noValidate>
        {handle && (
          <>
            <p className={s.lead} data-testid="link-handle">
              You will sign in as <strong>{handle}</strong>.
            </p>
            {/* For password managers: they save the new password with this. */}
            <TextField label="Handle" name="username" autoComplete="username" value={handle} readOnly />
          </>
        )}
        {/* Optional, as the API's default to the handle makes it (round 3, R3-62). */}
        {kind === 'invitation' && (
          <TextField label="Display name (optional)" name="display_name" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} hint="Shown beside your handle; your handle if empty." />
        )}
        <TextField
          label="New password"
          name="password"
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          hint="12 to 256 characters."
          error={checked ? pw.password : undefined}
          required
          autoFocus
        />
        <TextField
          label="New password again"
          name="password_again"
          type="password"
          autoComplete="new-password"
          value={again}
          onChange={(e) => setAgain(e.target.value)}
          error={checked ? pw.again : undefined}
          required
        />
        {kind === 'reset' && (
          <Checkbox
            className={s.check}
            name="end_tokens"
            checked={endTokens}
            onChange={(e) => setEndTokens(e.target.checked)}
            label="Also revoke my personal tokens, ending the CLI sessions they started. Do this if a token may have been seen by someone else; your other web sessions end either way."
          />
        )}
        <div className={s.actions}>
          <Button type="submit" variant="primary" busy={submit.busy}>
            Set password and sign in
          </Button>
        </div>
      </form>
    </AuthCard>
  )
}
