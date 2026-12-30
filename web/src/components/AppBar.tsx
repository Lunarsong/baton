import { Fragment, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router'
import { needsKeys, useNeedsCounts, useWorkspaces } from '../api/queries'
import type { FeedEvent, WorkspaceSummary } from '../api/types'
import { heardOf, invalidate, type Heard } from '../api/useApi'
import { ChevronDown, Help, Inbox, Lanes, Logo, Search } from '../icons'
import { wsOfTicket } from '../lib/current'
import { cx } from '../lib/cx'
import { leaveThen } from '../lib/drafts'
import { hearEvents } from '../lib/feed'
import { breakdown, changesCount, countText, needsName, partialCount } from '../lib/needs'
import { saveModifier } from '../lib/keys'
import { useSingleKeys } from '../lib/shortcuts'
import { setTitleCount } from '../lib/title'
import { useMenuClosing } from '../lib/useMenuClosing'
import { onArcPage } from './arcPage'
import { Bell } from './Bell'
import { useMe, useSession } from '../session'
import { Count } from '../ui/Count'
import { Shortcut } from '../ui/Shortcut'
import { Avatar } from '../ui/Who'
import s from './AppBar.module.css'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

/** The switcher's value for All workspaces (ruling R102). */
export const ALL_WORKSPACES = '*'

/** What the account page holds, in the owner's words "settings" and "themes" (the blend's account menu). */
const accountHint = 'Settings: themes, shortcuts, name and password'

/** A place under Manage: its link, the path that is its own, and whether pages below that path are its too (not with end). */
interface Place {
  to: string
  path: string
  name: string
  end?: boolean
  testid?: string
}

/** The pages whose scope the switcher sets in place, with ?ws= (ruling R102; slice 2c plan, section 6). */
const SCOPED = ['/', '/decide', '/team', '/owed']

/**
 * The app bar on every page, as the blend draws it: one quiet 56-pixel bar,
 * see-through over what scrolls under it, and nothing above or around it
 * (R110 as R122 keeps it). In order: the brand's square and "Baton", the
 * workspace switcher (from workspace.list), then words-only nav: the places
 * people work in every day, the Dashboard with the one count, Projects,
 * Board, Progress and Docs, then Manage, one menu that holds the places where a
 * workspace and the server are kept (R216; BAT-66): Team, Templates, an
 * admin's Config, Grants and Lint, the operator's Server admin, each for
 * those who may see it. For a viewer with one of them it is that link. At
 * the right are Search, a box that opens the search over the page (D136 A),
 * Keyboard shortcuts and the account's menu, its face and
 * handle. The Dashboard's count is the screen's one filled count (slice 2c
 * plan, section 0; R63). No theme toggle (R121b): the look is chosen on the
 * account page.
 *
 * The count is needs.get?fields=counts, read on each page, on focus, every
 * 15 s, and at once when an open page's feed hears an event that can change
 * it (ruling 21); the bar holds no long-poll of its own. It spans every
 * workspace, whatever the switcher shows; "–" while it is not known, never
 * 0. The page's title carries it too (lib/title).
 *
 * Below 1,100 pixels the nav folds behind Menu, so the bar never widens the
 * page: the mark, the switcher, Search's magnifier, the Dashboard's count as its own 44-pixel control
 * with the inbox mark (its word too, but on a phone), which never folds into Menu, and Menu, each a
 * 44-pixel target (needs-phone.html, screen 6). Menu hangs its list under
 * itself: Projects, Board, Progress and Docs, the heading Manage over the same places
 * in the same order, Keyboard shortcuts where there is a keyboard, a rule,
 * then the account's items. On a phone it spans the screen under the bar;
 * where the list is taller than the screen it scrolls.
 *
 * The switcher scopes the Dashboard and Team (ruling R102; section 6):
 * on them it shows the page's scope, All workspaces among the choices, and
 * choosing changes the scope in place. Elsewhere a workspace opens its
 * board, and All workspaces the workspace list at /workspaces, since a
 * board or a ticket has no all-workspace form. A page of one workspace
 * names it; a page of none names the one used last, or says "Workspace",
 * muted, as account.html draws it. The nav's workspace pages (Projects, Board,
 * Progress, Docs, Templates, Config, Grants, Lint) are the workspace used last, whatever
 * the switcher reads. Projects is every member's, whatever their arcs level,
 * and current on the Arcs page, Change focus, New arc and an arc's own page
 * (the arcs plan's section 6; arcPage is the arc the ticket page shows).
 */
// The least of the switcher's name that reads as a name: whole, or this much
// of it before its ellipsis.
const NAME_MIN = 48

/**
 * A batch of live events from any page's feed, by workspace (each event's
 * ticket names it), for invalidate; undefined when one names none, so the
 * count is read again.
 */
function heardBatch(es: readonly FeedEvent[]): Heard[] | undefined {
  const by = new Map<string, FeedEvent[]>()
  for (const e of es) {
    const ws = wsOfTicket(e.tickets?.[0] ?? e.object)
    if (!ws) return undefined
    by.set(ws, [...(by.get(ws) ?? []), e])
  }
  return [...by].map(([ws, xs]) => heardOf(ws, xs)!)
}

/**
 * Whether the bar's items fit as it is laid out now: nothing past its end,
 * and the switcher's name whole, or as wide as it ever gets (the bar has
 * room to spare); with cut, enough of it to read, so its tile and arrow stay
 * inside its box.
 */
function fits(bar: HTMLElement, cut: boolean): boolean {
  const end = bar.getBoundingClientRect().right - parseFloat(getComputedStyle(bar).paddingRight)
  for (const c of Array.from(bar.children)) if (c.getBoundingClientRect().right > end + 0.5) return false
  const name = bar.querySelector<HTMLElement>('[data-testid="workspace-switcher-name"]')
  if (!name || name.clientWidth >= name.scrollWidth) return true
  return cut ? name.clientWidth >= NAME_MIN : (bar.querySelector<HTMLElement>('[data-spare]')?.offsetWidth ?? 0) > 0
}

/**
 * From 1,100 pixels the bar measures what fits as it lays out, its width or
 * its words changing (R372): the whole bar with the switcher's name
 * (data-fit "full"); else the links tightened (BAT-144's step, "tight");
 * else Search's box shrinks to its magnifier (data-search "icon"), with the
 * links whole or tightened, then the switcher's name cut short with an
 * ellipsis too; else the nav folds behind Menu as below 1,100 ("fold"). In each the switcher's tile and
 * arrow are whole and its name shows, never hidden. Below 1,100 the bar's
 * media rule folds it; where the switcher's tile and arrow would then not
 * fit, as on a phone 320 wide or beside a long key, the Dashboard's word
 * gives way to its mark and count and the gaps between the controls close
 * ("short"); then Search goes into Menu, as its first row (data-search
 * "menu"); and only then does the tile's key take two lines ("lines",
 * WorkspaceSwitcher.module.css). Nothing in the bar is ever cut there.
 * onFold hears each measure that leaves the nav behind Menu.
 */
function useFit(bar: RefObject<HTMLElement | null>, onFold: () => void) {
  const fold = useRef(onFold)
  useLayoutEffect(() => {
    fold.current = onFold
  })
  useLayoutEffect(() => {
    const el = bar.current
    if (!el || !window.matchMedia) return
    const wide = window.matchMedia('(min-width: 1100px)')
    const measure = () => {
      if (!wide.matches) {
        delete el.dataset.fit
        delete el.dataset.search
        const sw = el.querySelector('[data-testid="workspace-switcher-name"]')?.closest('button')
        const over = () => !!sw && sw.scrollWidth > sw.clientWidth
        if (over()) el.dataset.fit = 'short'
        if (over()) el.dataset.search = 'menu'
        if (over()) el.dataset.fit = 'lines'
        fold.current()
        return
      }
      for (const [fit, search, cut] of [['full', 'box', false], ['tight', 'box', false], ['full', 'icon', false], ['tight', 'icon', false], ['tight', 'icon', true]] as const) {
        el.dataset.fit = fit
        el.dataset.search = search
        if (fits(el, cut)) return
      }
      el.dataset.fit = 'fold'
      fold.current()
    }
    measure()
    // Its width (the header's own box), its words (a count, a handle, a
    // name, a link), and its font, once loaded. Only data-fit and data-search change the
    // header's attributes, and its box keeps its size, so neither observer
    // hears its own change.
    const sized = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(measure)
    sized?.observe(el)
    const worded = new MutationObserver(measure)
    worded.observe(el, { childList: true, characterData: true, subtree: true })
    // The font: WebKit may fire no loadingdone for a font that arrives
    // late (BAT-152), so the bar measures again when the fonts are ready,
    // once now and after each loading event.
    let on = true
    const fonts = (document as { fonts?: FontFaceSet }).fonts
    const whenReady = () => void fonts?.ready?.then(() => on && measure())
    whenReady()
    fonts?.addEventListener?.('loading', whenReady)
    fonts?.addEventListener?.('loadingdone', measure)
    wide.addEventListener?.('change', measure)
    return () => {
      on = false
      sized?.disconnect()
      worded.disconnect()
      fonts?.removeEventListener?.('loading', whenReady)
      fonts?.removeEventListener?.('loadingdone', measure)
      wide.removeEventListener?.('change', measure)
    }
  }, [bar])
}

export function AppBar({ ws, arcPage, archived, onHelp, onSearch }: { ws: string | undefined; arcPage?: string; /** The archived workspace the page shows (R397), which the switcher names. */ archived?: WorkspaceSummary; onHelp: () => void; /** Opens Search; undefined for a viewer with nothing to search. */ onSearch?: () => void }) {
  const me = useMe()
  const { isAdmin, signOut } = useSession()
  const workspaces = useWorkspaces()
  const navigate = useNavigate()
  const location = useLocation()
  const singleKeys = useSingleKeys()
  const [open, setOpen] = useState(false)
  const switchId = useId()
  // What of the bar fits, measured as it lays out (useFit, R372).
  const barRef = useRef<HTMLElement>(null)
  const [manageOpen, setManageOpen] = useState(false)
  const manageRef = useRef<HTMLDivElement>(null)
  // A browser takes the focus from what the fold hides before the bar has
  // measured, so Manage remembers that it had it, from when its list opens:
  // a blur while its button still shows is the reader's own, unless it is
  // the window's, which leaves the element active.
  const manageFocus = useRef(false)
  // Its button leaves the bar as the nav folds: Manage closes, and Menu, which holds its places then, takes the focus it had.
  useFit(barRef, () => {
    if (!manageRef.current?.querySelector('#appbar-manage')) return
    const had = manageFocus.current
    manageFocus.current = false
    setManageOpen(false)
    if (had) menuButton()?.focus()
  })
  const counts = useNeedsCounts()
  const known = counts.data
  const reloadCounts = counts.reload
  // Read on focus and every 15 s: an enrolment request waits 10 minutes, so
  // it must not expire unseen (ruling 21). A page opened reads nothing: the
  // count is trusted until an event or a write changes it (BAT-160).
  useEffect(() => {
    const onFocus = () => void reloadCounts()
    window.addEventListener('focus', onFocus)
    const t = setInterval(() => void reloadCounts(), 15_000)
    return () => {
      window.removeEventListener('focus', onFocus)
      clearInterval(t)
    }
  }, [reloadCounts])
  // An open page's own feed brings news: the count follows it at once,
  // unless it was read after the page's own write of that news (R375).
  useEffect(() => {
    let t: ReturnType<typeof setTimeout> | undefined
    let news: FeedEvent[] = []
    const stop = hearEvents((es) => {
      const counted = es.filter((e) => changesCount(e.type))
      if (!counted.length) return
      news.push(...counted)
      clearTimeout(t)
      t = setTimeout(() => {
        const heard = heardBatch(news)
        news = []
        invalidate(needsKeys.counts, heard)
      }, 250)
    })
    return () => {
      stop()
      clearTimeout(t)
    }
  }, [])
  // A count is claimed only once it is read: while loading, or when the
  // read failed, the badge says "–", never 0 (audit F01).
  // A busy server's partial count shows what was read, marked "3+", and the
  // breakdown names the section it left out (R225).
  const counted = !!known
  const partial = partialCount(known)
  // The title carries the count, "+" as the bar's; none once the bar is gone (signed out).
  const total = known?.total
  useEffect(() => {
    setTitleCount(total, partial)
  }, [total, partial])
  useEffect(() => () => setTitleCount(undefined), [])
  const shown = countText(known)
  // The one filled count on the screen, while something waits on the
  // viewer; quiet at 0 or before it is known (colour kept for meaning).
  const countTone = (total ?? 0) > 0 ? 'filled' : 'quiet'
  // The tooltip breaks the count down (R107); on a phone, where nothing
  // hovers, the Dashboard's section heads do.
  const why = breakdown(known)

  const [accountOpen, setAccountOpen] = useState(false)
  useEffect(() => {
    setOpen(false)
    setAccountOpen(false)
    setManageOpen(false)
  }, [location.pathname])

  const accountRef = useRef<HTMLDivElement>(null)
  useMenuClosing(accountOpen, () => setAccountOpen(false), accountRef, () => accountRef.current?.querySelector<HTMLElement>('button'))
  const menuRef = useRef<HTMLDivElement>(null)
  const menuButton = () => menuRef.current?.querySelector<HTMLElement>('[aria-controls="appbar-nav"]')
  useMenuClosing(open, () => setOpen(false), menuRef, menuButton)
  useMenuClosing(manageOpen, () => setManageOpen(false), manageRef, () => manageRef.current?.querySelector<HTMLElement>('button'))

  const list = workspaces.data?.workspaces ?? []
  const wsList = workspaces.data?.workspaces
  const wsNames = useMemo(() => new Map((wsList ?? []).map((w) => [w.key, w.name] as const)), [wsList])
  // On the Dashboard, Decide and Team the switcher is the page's scope: ?ws=,
  // or All workspaces, in the text colour as decide.html draws it;
  // elsewhere nothing chosen is the muted "Workspace" (account.html).
  const scoped = SCOPED.includes(location.pathname)
  const scopeWs = scoped ? (new URLSearchParams(location.search).get('ws') ?? '') : ''
  const isListed = (key: string | undefined) => !!key && list.some((w) => w.key === key)
  const switchValue = scoped ? (!scopeWs ? ALL_WORKSPACES : isListed(scopeWs) ? scopeWs : '') : isListed(ws) ? (ws ?? '') : ''
  const choose = (v: string) => {
    if (!v) return
    if (scoped) {
      const ps = new URLSearchParams(location.search)
      if (v === ALL_WORKSPACES) ps.delete('ws')
      else ps.set('ws', v)
      // A new scope is a new list: a phone's open card is its first again.
      ps.delete('open')
      const q = ps.toString()
      // Leaving by navigate() asks first while a draft is open (R361).
      leaveThen(() => navigate(`${location.pathname}${q ? `?${q}` : ''}`))
    } else leaveThen(() => navigate(v === ALL_WORKSPACES ? '/workspaces' : `/w/${v}/board`))
  }
  const admin = isAdmin(ws) || (me.person.operator && !!ws)
  // The workspace's own pages show once the list holds it.
  const here = isListed(ws)
  const link = ({ isActive }: { isActive: boolean }) => cx(s.link, isActive && s.active)
  // The Dashboard holds the decisions (BAT-244, D115 A): a decision's own
  // page, a proposal's and an approval's mark it too.
  const inNeeds = location.pathname === '/' || location.pathname.startsWith('/d/') || location.pathname.startsWith('/p/') || location.pathname.startsWith('/approve')
  // The Arcs page's own pages and an arc's own page are Arcs', as the arc pages mark it.
  const arcsBase = `/w/${ws}/arcs`
  const inArcs = location.pathname === arcsBase || location.pathname.startsWith(`${arcsBase}/`) || onArcPage(location.pathname, arcPage)
  const item = ({ isActive }: { isActive: boolean }) => cx(s.navmenuItem, isActive && s.active)
  // Team opens on what the switcher reads: its workspace, or All
  // workspaces from a page that spans them; on Team itself, the page's scope.
  const onTeam = location.pathname === '/team'
  const teamTo = onTeam ? `/team${location.search}` : switchValue && switchValue !== ALL_WORKSPACES ? `/team?ws=${encodeURIComponent(switchValue)}` : '/team'
  // Where a workspace and the server are kept: Manage's places, in two groups with a rule between them.
  const places: Place[][] = [
    [
      { to: teamTo, path: '/team', name: 'Team', testid: 'nav-team' },
      ...(here ? [{ to: `/w/${ws}/templates`, path: `/w/${ws}/templates`, name: 'Templates' }] : []),
      ...(here && admin ? [{ to: `/w/${ws}/admin/config`, path: `/w/${ws}/admin/config`, name: 'Config' }] : []),
    ],
    [
      ...(here && admin ? [{ to: `/w/${ws}/admin/grants`, path: `/w/${ws}/admin/grants`, name: 'Grants' }, { to: `/w/${ws}/admin/lint`, path: `/w/${ws}/admin/lint`, name: 'Lint' }] : []),
      ...(me.person.operator ? [{ to: '/admin', path: '/admin', name: 'Server admin', end: true }] : []),
    ],
  ].filter((group) => group.length > 0)
  // While the workspaces are read, Manage keeps its place, as the switcher does.
  const one = workspaces.data && places.length === 1 && places[0]!.length === 1 ? places[0]![0]! : undefined
  const inManage = places.flat().some((p) => location.pathname === p.path || (!p.end && location.pathname.startsWith(`${p.path}/`)))
  const helpName = singleKeys ? 'Keyboard shortcuts (?)' : 'Keyboard shortcuts'

  return (
    <header className={s.bar} ref={barRef}>
      <Link to="/" className={s.brand} aria-label="Baton: Dashboard">
        <span className={s.mark} aria-hidden="true">
          <Logo size={16} />
        </span>
        <span className={s.brandText}>Baton</span>
      </Link>
      <span className={s.divider} aria-hidden="true" />

      {/* The switcher keeps its place while the list loads or if it could
          not be read, so the bar keeps its shape; only a viewer with no
          workspace at all has none. Nothing chosen reads "Workspace",
          muted (round 1, R1-13). */}
      {(list.length > 0 || !workspaces.data) && (
        <div className={s.switcher}>
          <WorkspaceSwitcher
            choices={[{ value: ALL_WORKSPACES, name: 'All workspaces', all: true }, ...list.map((w) => ({ value: w.key, name: w.name }))]}
            value={switchValue}
            placeholder="Workspace"
            archived={!scoped && archived ? { value: archived.key, name: archived.name || archived.key } : undefined}
            disabled={list.length === 0}
            onChoose={choose}
          />
        </div>
      )}

      {/* Dashboard is named by its words and its count, "Dashboard, 19", so a
          voice user's "click Dashboard" finds it (WCAG 2.5.3); the breakdown
          is its title and description (R136's BAR-10, R137's B2-G3). */}
      <span id={`${switchId}-needs-why`} className="sr-only">
        {why}
      </span>
      <nav className={s.nav} aria-label="Main">
        <Link to="/" className={cx(s.link, inNeeds && s.active)} aria-current={inNeeds ? 'page' : undefined} aria-describedby={`${switchId}-needs-why`} title={why} data-testid="nav-needs">
          Dashboard
          <span className="sr-only">, </span>
          <Count n={shown} tone={countTone} className={s.navCount} testid="needs-count" data-known={counted} data-partial={partial} />
        </Link>
        {here && (
          <Link to={arcsBase} className={cx(s.link, inArcs && s.active)} aria-current={inArcs ? 'page' : undefined} data-testid="nav-arcs">
            Projects
          </Link>
        )}
        {here && (
          <NavLink to={`/w/${ws}/board`} className={link}>
            Board
          </NavLink>
        )}
        {here && (
          <NavLink to={`/w/${ws}/progress`} className={link} data-testid="nav-progress">
            Progress
          </NavLink>
        )}
        {here && (
          <NavLink to={`/w/${ws}/docs`} className={link} data-testid="nav-docs">
            Docs
          </NavLink>
        )}
        {one ? (
          <NavLink to={one.to} end={one.end} className={link} data-testid={one.testid}>
            {one.name}
          </NavLink>
        ) : (
          <div
            className={s.manage}
            ref={manageRef}
            onFocus={() => {
              manageFocus.current = true
            }}
            onBlur={(e) => {
              if (e.currentTarget.getClientRects().length && !e.currentTarget.contains(document.activeElement)) manageFocus.current = false
            }}
          >
            <button
              type="button"
              className={cx(s.link, s.manageButton, inManage && s.active)}
              aria-expanded={manageOpen}
              aria-controls="appbar-manage"
              // The page itself is named in the list; its heading names it too.
              aria-current={inManage ? 'true' : undefined}
              onClick={() => {
                manageFocus.current = !!manageRef.current?.contains(document.activeElement)
                setManageOpen((o) => !o)
              }}
              data-testid="nav-manage"
            >
              Manage
              <ChevronDown size={12} />
            </button>
            {manageOpen && (
              <div id="appbar-manage" className={cx(s.menu, s.manageMenu)}>
                {places.map((group, i) => (
                  <Fragment key={group[0]!.name}>
                    {i > 0 && <div className={s.menuSep} aria-hidden="true" />}
                    {group.map((p) => (
                      <NavLink key={p.name} to={p.to} end={p.end} className={({ isActive }) => cx(s.menuItem, isActive && s.active)} onClick={() => setManageOpen(false)} data-testid={p.testid}>
                        {p.name}
                      </NavLink>
                    ))}
                  </Fragment>
                ))}
              </div>
            )}
          </div>
        )}
      </nav>
      <span className={s.spacer} data-spare="" />

      {/* Search: a box with its keys, or its magnifier where the bar is
          narrow. It is a button: the field is the search's own. */}
      {onSearch && (
        <button type="button" className={s.search} onClick={onSearch} aria-label="Search" title={`Search (${saveModifier() === '⌘' ? '⌘K' : 'Ctrl+K'})`} data-testid="bar-search">
          <Search size={14} className={s.searchMark} />
          <span className={s.searchWord}>Search</span>
          <span className={s.searchKeys} aria-hidden="true">
            <Shortcut keys={['Mod+K']} />
          </span>
        </button>
      )}

      {/* Below 1,100 pixels the count keeps its own place in the bar, before
          Menu, and never folds into it (needs-phone.html, screen 6). */}
      <Link to="/" className={cx(s.needsShort, inNeeds && s.active)} aria-current={inNeeds ? 'page' : undefined} aria-label={needsName(known)} aria-describedby={`${switchId}-needs-why`} title={why} data-testid="phone-needs" data-known={counted} data-partial={partial}>
        <Inbox size={16} />
        <span className={s.needsWord} aria-hidden="true">
          Dashboard
        </span>
        <Count n={shown} tone={countTone} aria-hidden="true" />
      </Link>

      {/* The bell beside the count, at every width: a dot while anything
          is new, never a number (R194). */}
      <Bell names={wsNames} />

      {/* Keyboard shortcuts: a quiet icon button, its name for screen
          readers, its key while single keys are on. */}
      <button type="button" className={s.help} onClick={onHelp} aria-label={helpName} title={helpName} data-help-button>
        <Help size={18} />
      </button>

      {/* The account: its face and handle, and one menu holding the
          account page, tokens and sign-out. */}
      <div className={s.account} ref={accountRef}>
        <button
          type="button"
          className={s.me}
          aria-expanded={accountOpen}
          aria-controls="appbar-account"
          // Its words first, "lead, account menu"; the face is drawn, so its
          // initial is not a word in the name (round 3, R3-43).
          aria-label={`${me.person.handle}, account menu`}
          onClick={() => setAccountOpen((o) => !o)}
          data-testid="account-menu"
        >
          <Avatar handle={me.person.handle} kind="human" size={28} />
          <span className={s.handle}>{me.person.handle}</span>
          <ChevronDown size={12} className={s.meChevron} />
        </button>
        {accountOpen && (
          <div id="appbar-account" className={s.menu}>
            {/* Named by its own words, so a voice user's "Your account" finds it (round 2, R2-53). */}
            <NavLink to="/me" end className={({ isActive }) => cx(s.menuItem, isActive && s.active)}>
              <span className={s.mi}>
                <span>Your account</span>
                <span className={s.miHint}>{accountHint}</span>
              </span>
            </NavLink>
            <NavLink to="/me/tokens" className={({ isActive }) => cx(s.menuItem, isActive && s.active)}>
              Personal tokens
            </NavLink>
            <button type="button" className={s.menuItem} onClick={() => leaveThen(() => void signOut())}>
              Sign out
            </button>
          </div>
        )}
      </div>

      <div className={s.menuBox} ref={menuRef}>
        <button type="button" className={s.menuButton} aria-expanded={open} aria-controls="appbar-nav" onClick={() => setOpen((o) => !o)}>
          <Lanes size={20} />
          <span className={s.menuWord}>Menu</span>
        </button>
        {open && (
          <nav id="appbar-nav" className={s.navmenu} aria-label="Main">
            {/* Shown where the bar has no room for Search's magnifier. */}
            {onSearch && (
              <button
                type="button"
                className={cx(s.navmenuItem, s.navmenuSearch)}
                onClick={() => {
                  setOpen(false)
                  onSearch()
                }}
                data-testid="menu-search"
              >
                Search
              </button>
            )}
            {here && (
              <Link to={arcsBase} className={cx(s.navmenuItem, inArcs && s.active)} aria-current={inArcs ? 'page' : undefined}>
                Projects
              </Link>
            )}
            {here && (
              <NavLink to={`/w/${ws}/board`} className={item}>
                Board
              </NavLink>
            )}
            {here && (
              <NavLink to={`/w/${ws}/progress`} className={item}>
                Progress
              </NavLink>
            )}
            {here && (
              <NavLink to={`/w/${ws}/docs`} className={item}>
                Docs
              </NavLink>
            )}
            <div className={s.manageGroup} role={one ? undefined : 'group'} aria-labelledby={one ? undefined : `${switchId}-manage`}>
              {!one && (
                <p id={`${switchId}-manage`} className={s.navmenuHead}>
                  Manage
                </p>
              )}
              {places.flat().map((p) => (
                <NavLink key={p.name} to={p.to} end={p.end} className={item}>
                  {p.name}
                </NavLink>
              ))}
            </div>
            {/* A touch screen has no keys to list, so Keyboard shortcuts
                and its rule are not offered there. */}
            <div className={s.keysGroup}>
              <div className={s.navmenuSep} aria-hidden="true" />
              <button
                type="button"
                className={s.navmenuItem}
                onClick={() => {
                  setOpen(false)
                  onHelp()
                }}
                data-help-button
              >
                Keyboard shortcuts
                {singleKeys && <kbd>?</kbd>}
              </button>
            </div>
            <div className={s.navmenuSep} aria-hidden="true" />
            <NavLink to="/me" end className={item}>
              <span className={s.mi}>
                <span>Your account</span>
                <span className={s.miHint}>{accountHint}</span>
              </span>
            </NavLink>
            <NavLink to="/me/tokens" className={item}>
              Personal tokens
            </NavLink>
            <button type="button" className={s.navmenuItem} onClick={() => leaveThen(() => void signOut())}>
              Sign out
            </button>
          </nav>
        )}
      </div>
    </header>
  )
}
