import { useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { api, ApiError, call } from '../api/client'
import type { Membership } from '../api/types'
import { ProblemNotice } from '../components/ProblemNotice'
import { checkHandle, checkNewPassword } from '../lib/password'
import { useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { TextField } from '../ui/TextField'
import { AuthCard } from './AuthCard'
import { checkWorkspaceKey } from './ServerAdmin'
import s from './AuthCard.module.css'

/** Where a new operator lands: the board of the workspace they named, else their first workspace's. */
export function landing(memberships: Membership[] | null | undefined, named: string): string {
  const ms = memberships ?? []
  const first = ms.find((m) => m.workspace === named) ?? ms[0]
  return first ? `/w/${first.workspace}/board` : '/'
}

/** A key typed so far that breaks the rule whatever follows: said at once (R364). */
export function keyTypedError(key: string): string {
  return key && !/^[A-Z][A-Z0-9]*$/.test(key) ? 'Letters and digits only, starting with a letter.' : ''
}

/** The key's rules, and the ticket keys it makes, as the person types it. */
export function keyHint(key: string): string {
  const rule = '2 to 10 capital letters or digits, starting with a letter.'
  return key ? `${rule} Its tickets read ${key}-1, ${key}-2.` : `${rule} It prefixes ticket keys, as PA does in PA-7.`
}

/**
 * First-run setup (/setup#token): the token sits after "#", so it never
 * reaches a log; this page sends it as the bearer of setup.complete.
 */
export function SetupPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const { signedIn, status, me } = useSession()
  const token = location.hash.replace(/^#/, '')
  const [handle, setHandle] = useState('')
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [wsName, setWsName] = useState('')
  const [wsKey, setWsKey] = useState('')
  const [checked, setChecked] = useState(false)

  const handleError = checkHandle(handle)
  const pw = checkNewPassword(password, again, handle)
  const nameError = wsName.trim() ? '' : 'A workspace needs a name.'
  const keyError = keyTypedError(wsKey) || (checked ? checkWorkspaceKey(wsKey) : '')
  const valid = !handleError && !pw.password && !pw.again && !nameError && !checkWorkspaceKey(wsKey)

  const submit = useSubmit(async () => {
    const r = await call(
      () =>
        api.POST('/v1/setup', {
          headers: { Authorization: `Bearer ${token}` },
          body: { handle, password, ...(name.trim() ? { display_name: name.trim() } : {}), workspace_key: wsKey, workspace_name: wsName.trim() },
        }),
      { allow401: true },
    )
    signedIn(r)
    navigate(landing(r.memberships, wsKey), { replace: true })
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (valid) void submit.run()
  }

  if (!token) {
    return (
      // A missing link is the neutral notice, as on the invitation page
      // (round 2, R2-61); danger is for a link the server refused.
      <AuthCard title="Set up Baton" footer={<Link to="/login">Sign in instead</Link>}>
        <Alert tone="neutral" role="none" testid="link-missing">
          This page needs the setup link that <code>baton serve</code> printed, which ends in <code>#</code> and a token. Run <code>baton admin setup-link</code> for the current one.
        </Alert>
      </AuthCard>
    )
  }

  // A spent setup link answers 401 (a used or expired link is a dead
  // credential, checked first) or 404 (an operator exists): either way this
  // link will not set anything up, and the likeliest reason is that setup
  // is done.
  const spent = submit.error instanceof ApiError && (submit.error.status === 401 || submit.error.status === 404)

  if (status === 'in' && me && !submit.busy) {
    return (
      <AuthCard title="Set up Baton">
        <p className={s.lead} data-testid="setup-done">
          Setup is done: you are signed in as {me.person.handle}. <Link to="/workspaces">Go to your workspaces</Link>.
        </p>
      </AuthCard>
    )
  }

  return (
    <AuthCard title="Set up Baton" footer="There is no default password: this account is the first operator.">
      {spent ? (
        <div data-testid="setup-done">
          <p className={s.lead}>
            This setup link was already used or has expired. If setup is done, <Link to="/login">sign in</Link>.
          </p>
          <p className={s.lead}>
            If no operator exists yet, run <code>baton admin setup-link</code> on the server for a new link.
          </p>
        </div>
      ) : (
        <form onSubmit={onSubmit} noValidate>
          {/* Spoken to the reader, who is creating their own account, and
              saying what an operator is (round 3, R3-62). */}
          <p className={s.lead}>Create your account and name the first workspace. As the first operator you run this server: you add people and workspaces, and you are an admin of every workspace.</p>
          <ProblemNotice error={submit.error} />
          <TextField
            label="Handle"
            name="handle"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            value={handle}
            onChange={(e) => setHandle(e.target.value)}
            hint={
              <>
                Lower-case letters, digits, <code>.</code> <code>_</code> and <code>-</code>, starting with a letter or digit; at most 40. People see it, and you sign in with it.
              </>
            }
            error={checked ? handleError : undefined}
            required
            autoFocus
          />
          <TextField label="Display name (optional)" name="display_name" autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} hint="Shown beside your handle; your handle if empty." />
          <TextField
            label="Password"
            name="password"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            hint="12 to 256 characters."
            error={checked ? pw.password : undefined}
            required
          />
          <TextField
            label="Password again"
            name="password_again"
            type="password"
            autoComplete="new-password"
            value={again}
            onChange={(e) => setAgain(e.target.value)}
            error={checked ? pw.again : undefined}
            required
          />
          {/* The first workspace (R364): its name, and its key, upper case
              as typed, with its rules and the ticket keys it makes, as
              Server admin's Create a workspace takes them. */}
          <TextField
            label="Workspace name"
            name="workspace_name"
            value={wsName}
            onChange={(e) => setWsName(e.target.value)}
            maxLength={80}
            hint="Your team's or project's name; you can add more workspaces on Server admin."
            error={checked ? nameError || undefined : undefined}
            required
          />
          <TextField
            label="Workspace key"
            name="workspace_key"
            autoCapitalize="characters"
            autoComplete="off"
            spellCheck={false}
            value={wsKey}
            onChange={(e) => setWsKey(e.target.value.toUpperCase())}
            maxLength={10}
            hint={<span data-testid="workspace-key-hint">{keyHint(wsKey)}</span>}
            error={keyError || undefined}
            required
          />
          <div className={s.actions}>
            <Button type="submit" variant="primary" busy={submit.busy}>
              Create operator
            </Button>
          </div>
        </form>
      )}
    </AuthCard>
  )
}
