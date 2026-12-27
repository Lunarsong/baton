import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { ProblemNotice } from '../components/ProblemNotice'
import { agentsURL } from '../lib/agentMessage'
import { normalizeCode } from '../lib/approvals'
import { endedText, unconfirmedText } from '../lib/problem'
import { useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { TextField } from '../ui/TextField'
import { AuthCard } from './AuthCard'
import s from './AuthCard.module.css'

/**
 * Why someone opening a link while signed out is asked to sign in (critique
 * C-22): an approval link names its code, so the page does not read like a
 * session timeout. "" for any other next path.
 */
export function nextText(next: string): string {
  const u = new URL(next, 'http://next.invalid')
  if (u.pathname === '/approve' || u.pathname.startsWith('/approve/')) {
    const code = normalizeCode(u.searchParams.get('code') ?? '')
    return code ? `Sign in to approve the connection waiting with code ${code}. A request lasts 10 minutes.` : 'Sign in to approve a connection.'
  }
  const proposal = /^\/p\/([A-Z][A-Z0-9]*-P\d+)$/.exec(u.pathname)?.[1]
  if (proposal) return `Sign in to see proposal ${proposal}: it waits for an admin's approval.`
  const decision = /^\/d\/([A-Z][A-Z0-9]*-D\d+)$/.exec(u.pathname)?.[1]
  if (decision) return `Sign in to see decision ${decision}.`
  return ''
}

/**
 * A next path that stays on this site, else the Dashboard. The path is read as
 * a browser reads it: "/\host" and "/<tab>/host" name another site too, and a
 * move there fails and leaves the page empty.
 */
export function safeNext(next: string | null): string {
  if (!next?.startsWith('/')) return '/'
  try {
    const u = new URL(next, 'http://next.invalid')
    return u.origin === 'http://next.invalid' && !u.pathname.startsWith('//') ? u.pathname + u.search + u.hash : '/'
  } catch {
    return '/'
  }
}

export function LoginPage() {
  const { status, signedIn, ended, unconfirmed } = useSession()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))
  const [handle, setHandle] = useState('')
  const [password, setPassword] = useState('')

  const submit = useSubmit(async () => {
    const r = await call(() => api.POST('/v1/auth/login', { body: { handle: handle.trim().toLowerCase(), password } }), { allow401: true })
    signedIn(r)
    navigate(next, { replace: true })
  })

  if (status === 'in' && !submit.busy) return <Navigate to={next} replace />

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (handle.trim() && password) void submit.run()
  }

  const err = submit.error instanceof ApiError ? submit.error.problem : undefined
  // A handle that is not one (spaces, capitals the page did not lower)
  // fails the schema with 400; it reads the same as a wrong one.
  const wrong = err?.code === 'unauthenticated' || (err?.code === 'validation_failed' && err.field === 'handle')
  // A link opened while signed out says what waits; a session that ended
  // says why, and the generic "Sign in to continue." gives way to the link's line.
  const why = nextText(next)
  const endedLine = ended && (ended.code === 'session_ended' || !why) ? endedText(ended) : ''
  return (
    <AuthCard title="Sign in">
      {!submit.error && endedLine && (
        <Alert tone="info" testid="login-ended">
          {endedLine}
        </Alert>
      )}
      {!submit.error && unconfirmed.length > 0 && (
        <Alert tone="warning" testid="login-unconfirmed">
          {unconfirmedText(unconfirmed)}
        </Alert>
      )}
      {!submit.error && why && (
        <Alert tone="neutral" role="none" testid="login-next">
          {why}
        </Alert>
      )}
      {/* An error looks like one (audit F11): the kit's danger Alert, and
          both fields marked. */}
      {wrong ? (
        <Alert tone="danger" testid="login-error">
          Wrong handle or password.
        </Alert>
      ) : err?.code === 'rate_limited' ? (
        <Alert tone="danger" testid="login-error">
          Too many failed sign-ins. Try again in {Math.max(1, Math.ceil((err.retry_after_ms ?? 1000) / 1000))} s.
        </Alert>
      ) : (
        <ProblemNotice error={submit.error} />
      )}
      <form onSubmit={onSubmit} noValidate>
        <TextField
          label="Handle"
          name="handle"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          value={handle}
          onChange={(e) => setHandle(e.target.value)}
          aria-invalid={wrong || undefined}
          required
          autoFocus
        />
        <TextField
          label="Password"
          name="password"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          aria-invalid={wrong || undefined}
          required
        />
        <div className={s.actions}>
          <Button type="submit" variant="primary" busy={submit.busy}>
            Sign in
          </Button>
        </div>
        <p className={s.forgot} data-testid="login-forgot">
          Forgot your password? Ask an operator for a reset link.
        </p>
        {/* The server's own page for agents (GET /agents), not a route of the UI's. */}
        <p className={s.forgot} data-testid="login-agents">
          Connecting an agent? Give it <a href="/agents">{agentsURL(window.location.origin)}</a>
        </p>
      </form>
    </AuthCard>
  )
}
