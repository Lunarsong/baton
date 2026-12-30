// The signed-in session (plan section 6): auth.session on load gives the
// person, their memberships, the CSRF token, their look (theme and palette,
// lib/look.ts) and whether their single-key shortcuts are on
// (lib/shortcuts.ts). A sign-in, setup or accepted link returns the same. Any 401 drops the session and
// opens the sign-in page, which says why the session ended; so does finding
// that someone else has signed in on this browser.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate } from 'react-router'
import { api, ApiError, call, isSomeoneElse, setCSRFToken, someoneElse, setUnauthenticatedHandler, shownPerson, unauthenticated, type ProblemDoc } from './api/client'
import type { AuthSession, Membership, PersonView, SignedIn } from './api/types'
import { clearCache } from './api/useApi'
import { ReaderWorkspaces } from './lib/keyRefs'
import { sendAllHeld, sessionOver, thisSession } from './lib/heldSend'
import { afterSignIn } from './lib/links'
import { membershipsCut } from './lib/pages'
import { applyLook } from './lib/look'
import { setSingleKeys } from './lib/shortcuts'
import { useClearToasts } from './ui/Toast'

export interface Me {
  person: PersonView
  memberships: Membership[]
  sessionId: string
}

export interface SessionValue {
  status: 'loading' | 'out' | 'in'
  me?: Me
  /** Why the last session ended, when a 401 ended it. */
  ended?: ProblemDoc
  /** The user signed out here: the sign-in page needs no way back. */
  signedOut: boolean
  /** The keys of what sign-out sent and heard no reply to, which the sign-in page says. */
  unconfirmed: readonly string[]
  /** Takes the reply of a sign-in, setup, accepted link or auth.session. */
  signedIn(s: SignedIn | AuthSession): void
  signOut(): Promise<void>
  /** Reads auth.session again (after a membership or look change). */
  refresh(): Promise<void>
  /** The caller's membership of a workspace, if any. */
  membership(ws: string | undefined): Membership | undefined
  isAdmin(ws: string | undefined): boolean
}

const SessionContext = createContext<SessionValue | null>(null)

export function useSession(): SessionValue {
  const v = useContext(SessionContext)
  if (!v) throw new Error('useSession: no SessionProvider')
  return v
}

/** The signed-in person; only for pages behind RequireSession. */
export function useMe(): Me {
  const { me } = useSession()
  if (!me) throw new Error('useMe: not signed in')
  return me
}

/** Paths that work without a session. */
export const publicPaths = ['/setup', '/login', '/invite', '/reset']

export function SessionProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<SessionValue['status']>('loading')
  const [me, setMe] = useState<Me>()
  const [ended, setEnded] = useState<ProblemDoc>()
  const [signedOut, setSignedOut] = useState(false)
  const [unconfirmed, setUnconfirmed] = useState<readonly string[]>([])
  // Set from sign-out until the next sign-in: a request that the sign-out
  // itself cut off (a long-poll) answers 401, which is no news then.
  const leaving = useRef(false)
  const navigate = useNavigate()
  const clearToasts = useClearToasts()
  // Whose session this tab shows, or showed last: only a sign-in here changes it, never a read of the browser's session.
  const shown = useRef('')

  const signedInRef = useRef<(s: SignedIn | AuthSession) => void>(() => {})
  const signedIn = useCallback((s: SignedIn | AuthSession) => {
    leaving.current = false
    // Someone else, by a link opened here: what the last person left waiting is not theirs to send.
    if (isSomeoneElse(shown.current, s.person.handle)) {
      clearToasts()
      sessionOver()
      clearCache()
    }
    shown.current = s.person.handle
    setSignedOut(false)
    setUnconfirmed([])
    setCSRFToken(s.csrf_token, s.person.handle)
    applyLook({ theme: s.person.theme, palette: s.person.palette })
    setSingleKeys(s.person.shortcuts !== false)
    setMe({ person: s.person, memberships: s.memberships ?? [], sessionId: s.session.id })
    setEnded(undefined)
    setStatus('in')
    // A sign-in's answer is at most 1 KB, so it may list only the
    // memberships that fit (appendix C2; slice 1 ruling R14): auth.session
    // lists them all.
    if (membershipsCut(s)) {
      const still = thisSession()
      void call(() => api.GET('/v1/auth/session'), { allow401: true }).then(
        (full) => {
          if (still() && !isSomeoneElse(shown.current, full.person.handle)) signedInRef.current(full)
        },
        () => {},
      )
    }
  }, [clearToasts])
  signedInRef.current = signedIn

  const dropSession = useCallback(() => {
    sessionOver()
    setCSRFToken('')
    clearCache()
    setMe(undefined)
    setStatus('out')
  }, [])

  const refresh = useCallback(async () => {
    try {
      const s = await call(() => api.GET('/v1/auth/session'), { allow401: true })
      if (isSomeoneElse(shown.current, s.person.handle)) throw new ApiError(someoneElse())
      signedIn(s)
    } catch (e) {
      // A read that failed on its way says nothing of the session: the page stays as it is.
      if (shownPerson() && !(e instanceof ApiError && e.status === 401)) throw e
      dropSession()
      // A cookie whose session has ended (disabled, revoked, idle): the
      // sign-in page says why. No cookie at all needs no explaining.
      if (e instanceof ApiError && e.code === 'session_ended') setEnded(e.problem)
      throw e
    }
  }, [signedIn, dropSession])

  useEffect(() => {
    refresh().catch(() => {})
  }, [refresh])

  // A 401 from any read or write: the session is gone. Say why on the
  // sign-in page, and come back here after signing in.
  useEffect(() => {
    setUnauthenticatedHandler((p) => {
      if (leaving.current) return
      dropSession()
      setEnded(p)
      const here = afterSignIn(window.location)
      if (!publicPaths.some((x) => window.location.pathname.startsWith(x))) {
        navigate(`/login?next=${encodeURIComponent(here)}`, { replace: true })
      }
    })
    return () => setUnauthenticatedHandler(() => {})
  }, [navigate, dropSession])

  // While this tab was out of sight, someone else may have signed in from
  // another: its reads would show theirs under this person's name.
  useEffect(() => {
    const look = async () => {
      const mine = shownPerson()
      if (!mine || document.visibilityState === 'hidden') return
      const now = (await api.GET('/v1/auth/session').catch(() => undefined))?.data
      if (now && shownPerson() === mine && isSomeoneElse(mine, now.person.handle)) unauthenticated(someoneElse())
    }
    const on = () => void look()
    window.addEventListener('focus', on)
    document.addEventListener('visibilitychange', on)
    return () => {
      window.removeEventListener('focus', on)
      document.removeEventListener('visibilitychange', on)
    }
  }, [])

  const signOut = useCallback(async () => {
    leaving.current = true
    // Before what waited is sent: one that does not go is said on the sign-in page, by its key alone.
    clearToasts()
    // An answer in its undo window was given in this session: it goes before the session does.
    const unheard = await sendAllHeld()
    try {
      await call(() => api.POST('/v1/auth/logout'), { allow401: true })
    } catch {
      // Signed out either way: the cookie's session is gone or ending.
    }
    setUnconfirmed(unheard())
    setEnded(undefined)
    setSignedOut(true)
    dropSession()
    navigate('/login', { replace: true })
  }, [navigate, dropSession, clearToasts])

  const value = useMemo<SessionValue>(() => {
    const membership = (ws: string | undefined) => (ws ? me?.memberships.find((m) => m.workspace === ws) : undefined)
    return {
      status,
      me,
      ended,
      signedOut,
      unconfirmed,
      signedIn,
      signOut,
      refresh,
      membership,
      isAdmin: (ws) => membership(ws)?.access === 'admin',
    }
  }, [status, me, ended, signedOut, unconfirmed, signedIn, signOut, refresh])

  // The same set while the workspaces are the same, so no text is drawn again.
  const joined = me?.memberships.map((m) => m.workspace).join(' ')
  const workspaces = useMemo(() => (joined === undefined ? undefined : new Set(joined.split(' ').filter(Boolean))), [joined])

  return (
    <SessionContext.Provider value={value}>
      <ReaderWorkspaces.Provider value={workspaces}>{children}</ReaderWorkspaces.Provider>
    </SessionContext.Provider>
  )
}
