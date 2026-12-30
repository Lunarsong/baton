import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Outlet, useLocation, useNavigate, useNavigationType } from 'react-router'
import { useArchived } from '../api/queries'
import { AskContext, workspaceChoice } from '../lib/ask'
import { ArchivedContext } from './Archived'
import { lastWs, rememberTicket, rememberWs, wsFromPath, wsOfTicket } from '../lib/current'
import { installInputMode } from '../lib/inputMode'
import { leaveThen, useLeft } from '../lib/drafts'
import { installShortcuts, useShortcuts } from '../lib/shortcuts'
import { useSession } from '../session'
import { AppBar } from './AppBar'
import { ArcPageContext } from './arcPage'
import { AskDialog } from './AskDialog'
import { ChooseWorkspace } from './ChooseWorkspace'
import { ClockBanner } from './ClockBanner'
import { HelpDialog } from './HelpDialog'
import { SignInBanner } from './SignInBanner'
import { decisionsHref } from '../lib/dashboard'
import { Page } from './Page'
import { QuickActions } from './QuickActions'
import s from './Layout.module.css'

/**
 * The app before the session is known: the bar's empty 56 pixels and a
 * page's loading frame, so the first screen is where the page will be, not
 * a spinner at the top left of an empty page (round 3, R3-04).
 */
export function ShellLoading() {
  return (
    <div className={s.layout}>
      <div className={s.barGhost} aria-hidden="true" />
      <main id="main" className={s.main} tabIndex={-1}>
        <Page loading="Loading" />
      </main>
    </div>
  )
}

/**
 * Every signed-in page: the app bar, the page, and the app's own keys (?
 * help, g n the Dashboard, g b the board, g d its Decisions, c create), which a page's
 * keys take before.
 */
export function Layout() {
  const location = useLocation()
  const navigate = useNavigate()
  const [help, setHelp] = useState(false)
  // The arc whose own page shows, for the bar's Arcs (the ticket page says so).
  const [arcPage, setArcPage] = useState<string>()
  // Ask from anywhere (D68 B): q opens it on every page; a page's own Ask…
  // opens it on its ticket (R248).
  const [asking, setAsking] = useState<{ ticket?: string }>()
  const [choosing, setChoosing] = useState(false)
  // The scope of the Dashboard and Team (?ws=) counts as the workspace
  // shown, as a path's does.
  const scoped = location.pathname === '/' || location.pathname === '/decide' || location.pathname === '/team'
  const pathWs = wsFromPath(location.pathname) ?? (scoped ? wsFromPath(`/w/${new URLSearchParams(location.search).get('ws') ?? ''}`) : undefined)
  // A page that names no workspace keeps the one used last on this
  // account, or the viewer's only one, so the bar keeps its shape after a
  // cold open, from a bookmark or a link (round 1, R1-07).
  const { me } = useSession()
  const account = me?.person.handle
  const memberships = me?.memberships ?? []
  const remembered = lastWs(account)
  const fallback = remembered && memberships.some((m) => m.workspace === remembered) ? remembered : memberships.length === 1 ? memberships[0].workspace : undefined
  const ws = pathWs ?? fallback
  // Ask names the workspace it asks in with a select whenever it isn't
  // opened on a ticket, starting at the page's workspace, else the one used
  // last (R283, R284). With neither, the select starts at the first and
  // comes first, and New ticket chooses a workspace first (R248). With one
  // workspace to file in, neither asks. With none, + and q don't show, and
  // the shortcuts help offers neither (R286).
  const choice = useMemo(() => workspaceChoice(memberships, pathWs, remembered), [pathWs, memberships, remembered])
  const listed = choice.options.length > 1 ? choice.options : undefined
  // A page of an archived workspace, as an operator reads it (R397): the
  // bar names it, its pages say so, and since nothing can be added there,
  // neither + nor c and q show.
  const pageWs = wsFromPath(location.pathname)
  const archived = useArchived(pageWs)
  const canStart = choice.options.length > 0 && !archived
  // Restored, the workspace is live and its Restore (the banner's, or
  // Config's) goes with the focus on it: the focus goes to the page's main
  // region, as a dialog's close sends it, not to the page's body.
  const wasArchived = useRef<string>(undefined)
  useLayoutEffect(() => {
    const was = wasArchived.current
    wasArchived.current = archived?.key
    const lost = !document.activeElement || document.activeElement === document.body
    if (was && !archived && was === pageWs && lost) document.getElementById('main')?.focus()
  }, [archived, pageWs])

  useEffect(() => {
    if (pathWs) rememberWs(pathWs, account)
  }, [pathWs, account])

  // The ticket last opened, for the phone board's first tab (round 2, R2-77).
  const ticketShown = /^\/t\/([^/]+)$/.exec(location.pathname)?.[1]
  useEffect(() => {
    if (ticketShown) rememberTicket(decodeURIComponent(ticketShown), account)
  }, [ticketShown, account])

  // The shell stays over a change of page: a dialog of its own whose text
  // the person discarded to leave goes with the page (BAT-314).
  useLeft(() => {
    setHelp(false)
    setAsking(undefined)
    setChoosing(false)
  })

  // A link to another page opens it at its top, as a browser's own page
  // load does: the ticket's page opened from a board scrolled down starts
  // at its title (the owner's report F2). Back and Forward keep the places
  // pages restore themselves (the board's own), and a change of the search
  // alone (a filter, a tab, the ticket in place) moves nothing.
  const navType = useNavigationType()
  useLayoutEffect(() => {
    if (navType === 'PUSH') window.scrollTo({ left: 0, top: 0, behavior: 'instant' })
    // Only a new path: the navigation's type is read as it was then.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [location.pathname])

  useEffect(() => installShortcuts(), [])
  useEffect(() => installInputMode(), [])

  const shownTicket = ticketShown ? decodeURIComponent(ticketShown) : undefined
  const starts = useMemo(
    () => ({
      // On a ticket of a workspace the person only reads (q or +), Ask asks
      // in one to file in, as from any other page (R286).
      ask: (ticket?: string) => setAsking({ ticket: choice.options.some((o) => o.value === wsOfTicket(ticket ?? '')) ? ticket : undefined }),
      // The page's, the one used last, or the only one to file in, never one
      // the person only reads (R283); New ticket's page names it in its own
      // select.
      create: () => {
        const to = listed && !choice.chosen ? undefined : (choice.start ?? ws)
        // Leaving by navigate() asks first while a draft is open (R361).
        if (to) leaveThen(() => navigate(`/w/${to}/new`))
        else setChoosing(true)
      },
    }),
    [ws, listed, choice, navigate],
  )

  useShortcuts((a) => {
    switch (a) {
      case 'help':
        setHelp(true)
        return true
      case 'needs':
        leaveThen(() => navigate('/'))
        return true
      case 'board':
        if (!ws) return false
        leaveThen(() => navigate(`/w/${ws}/board`))
        return true
      case 'decide':
        leaveThen(() => navigate(decisionsHref()))
        return true
      case 'create':
        if (!canStart) return false
        starts.create()
        return true
      case 'ask':
        if (!canStart) return false
        starts.ask(shownTicket)
        return true
      default:
        return false
    }
  })

  return (
    <div className={s.layout}>
      <a className={s.skip} href="#main">
        Skip to content
      </a>
      <AppBar ws={ws} arcPage={arcPage} archived={archived} onHelp={() => setHelp(true)} />
      <main id="main" className={s.main} tabIndex={-1}>
        <ClockBanner />
        <SignInBanner />
        <AskContext.Provider value={starts}>
          <ArcPageContext.Provider value={setArcPage}>
            <ArchivedContext.Provider value={archived}>
              <Outlet />
            </ArchivedContext.Provider>
          </ArcPageContext.Provider>
        </AskContext.Provider>
      </main>
      {canStart && <QuickActions onNew={starts.create} onAsk={() => starts.ask(shownTicket)} />}
      {help && <HelpDialog onClose={() => setHelp(false)} canStart={canStart} />}
      {asking && (ws || choice.start) && (
        <AskDialog
          ws={asking.ticket ? (ws ?? choice.start) : listed ? undefined : (choice.start ?? ws)}
          workspaces={asking.ticket ? undefined : listed}
          start={choice.start}
          chooseFirst={!choice.chosen}
          ticket={asking.ticket}
          onClose={() => setAsking(undefined)}
        />
      )}
      {choosing && choice.start && (
        <ChooseWorkspace
          options={choice.options}
          start={choice.start}
          onClose={() => setChoosing(false)}
          onChoose={(w) => {
            setChoosing(false)
            leaveThen(() => navigate(`/w/${w}/new`))
          }}
        />
      )}
    </div>
  )
}
