// The board (plan section 6): the workflow's states as columns, cards that
// drag between them (the server decides each drop), a move picker on m and
// on phones, swimlanes computed in the browser, and live updates from a
// long-poll on event.read that change cards in place and hold anything
// that would reorder them behind "n updates". A card opens its ticket in
// place, in a side panel addressed as ?peek=KEY (the owner's report F2),
// and the board keeps its place for Back from a ticket's page.
import { ArchivedBanner, archivedTitle, useArchivedHere } from '../components/Archived'
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call, isAbort, type ProblemDoc } from '../api/client'
import { useConfig, useMembers } from '../api/queries'
import type { Board, FeedEvent } from '../api/types'
import { invalidate, TRUST_FEED } from '../api/useApi'
import { useMoveFlow, type MoveSubject } from '../components/MoveFlow'
import { ArcMark, CategoryShape, Dots, Filter as FilterIcon, Pause, Plus, Warning, Workflow as WorkflowIcon } from '../icons'
import { everyArcOrder, focusLanes } from '../lib/arcs'
import { Key } from '../ui/Key'
import { GroupedPicker } from '../ui/picker/Picker'
import { useArcs, useFocus } from './arcs/data'
import { approvalMoves, UNREAD, type Approval } from '../lib/approvalCall'
import { boardReview, dropAction, forYouHref } from '../lib/review'
import { applyKeys, columnOf, fromBoard, longColumnName, merge, narrow, type Shown } from '../lib/board'
import { assigneeGroups, cardMatches, chosenCount, filterFrom, filtering, NO_ASSIGNEE, NO_FILTER, withFilter, type BoardFilter } from '../lib/boardFilter'
import { localInput, showsView, viewParts, viewState, type ViewPart, type ViewState } from '../lib/views'
import { FilterBar, PhoneViewLine, SaveViewDialog, useViews, ViewSelect } from './board/SavedViews'
import { cx } from '../lib/cx'
import { lastTicket } from '../lib/current'
import { stopOnPageHide, watchNetwork, type FeedStatus } from '../lib/feed'
import { readFor } from '../lib/longRead'
import { ListFeed } from '../lib/listFeed'
import { openEventStream, readEventList } from '../lib/stream'
import { plural } from '../lib/format'
import { usePhone, useNow, useStored } from '../lib/hooks'
import { step } from '../lib/keys'
import { claimsAgainst } from '../lib/claims'
import { buildLanes, emptyLaneName, laneClaims, type Lane, type LaneMode } from '../lib/lanes'
import { AgentsStrip } from './board/AgentsStrip'
import { PEEK_PARAM, peekSearch, recallPlace, rememberPlace, type BoardPlace } from '../lib/peek'
import { conflictText, failureText } from '../lib/problem'
import { useShortcuts } from '../lib/shortcuts'
import { allowedTargets, configTargets, eitherStateLabel, stateDescription, stateLabel } from '../lib/workflow'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button, ButtonLink } from '../ui/Button'
import { EmptyState } from '../ui/EmptyState'
import { Count } from '../ui/Count'
import { Select } from '../ui/Select'
import { TextField } from '../ui/TextField'
import { LiveMark } from '../ui/LiveMark'
import { Popover, PopoverItem } from '../ui/Popover'
import { SearchField } from '../ui/SearchField'
import { CheckList } from '../components/CheckList'
import { Skeleton } from '../ui/Skeleton'
import { ErrorState } from '../ui/ErrorState'
import { Tabs } from '../ui/Tabs'
import { useToast } from '../ui/Toast'
import { briefsByKey, CardView, type ArcBrief } from './board/CardView'
import { heardReads } from './board/heard'
import { NotMovedLine } from './board/NotMovedLine'
import { notMovedRows } from '../lib/notMoved'
import { TicketPeek } from './board/TicketPeek'
import type { WhoKind } from '../ui/Who'
import s from './board/Board.module.css'
import { setTitle } from '../lib/title'

const laneModes = ['none', 'holder', 'team', 'assignee', 'label', 'arc'] as const

/** A finished column: its work is over, and its head offers "…" rather than "+". */
function finished(category: string): boolean {
  return category === 'done' || category === 'closed'
}

/** The finished columns whose cards this viewer hides, per workspace, in this browser. */
function useHiddenColumns(ws: string): [Set<string>, (state: string) => void] {
  const storeKey = `baton.hidden-columns:${ws}`
  const read = () => {
    try {
      const v = JSON.parse(localStorage.getItem(storeKey) ?? '[]') as unknown
      return new Set(Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])
    } catch {
      return new Set<string>()
    }
  }
  const [hidden, setHidden] = useState<Set<string>>(read)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => setHidden(read()), [storeKey])
  const toggle = (state: string) =>
    setHidden((h) => {
      const next = new Set(h)
      if (next.has(state)) next.delete(state)
      else next.add(state)
      try {
        localStorage.setItem(storeKey, JSON.stringify([...next]))
      } catch {
        // A convenience only.
      }
      return next
    })
  return [hidden, toggle]
}

/**
 * Focuses a card's title link (the first, when the card is in several
 * lanes) and scrolls the whole card into view: a card at the board's edge
 * is not left half outside its clip.
 */
function focusCard(key: string): void {
  const link = document.querySelector<HTMLElement>(`[data-card-link="${CSS.escape(key)}"]`)
  if (!link) return
  link.focus({ preventScroll: true })
  const card = link.closest('article') ?? link
  card.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
}

/** A card's title link, where focus goes. */
function cardLink(key: string): HTMLElement | null {
  return document.querySelector<HTMLElement>(`[data-card-link="${CSS.escape(key)}"]`)
}

/** The cards drawn in a card's column, or its lane's cell of it (the focused one's, when it is in several): those after it, then those before it, the nearest first. */
function cardsBeside(key: string): string[] {
  const own = document.activeElement?.closest<HTMLElement>(`[data-key="${CSS.escape(key)}"]`) ?? cardLink(key)
  const column = own?.closest('[data-testid="column"]')
  const keys = [...(column?.querySelectorAll<HTMLElement>('[data-card-link]') ?? [])].map((l) => l.dataset.cardLink!)
  const at = keys.indexOf(key)
  return at < 0 ? [] : [...keys.slice(at + 1), ...keys.slice(0, at).reverse()]
}

/**
 * Focuses what stands in for a card that moved where no card is drawn, a
 * column whose cards are hidden or a phone's other state: the next card of
 * the column it left, else what says it is there.
 */
function focusBeside(beside: string[], to: string): void {
  const next = beside.find((k) => cardLink(k))
  if (next) focusCard(next)
  else document.querySelector<HTMLElement>(`[data-testid="column"][data-state="${CSS.escape(to)}"] [data-testid="column-hidden"] button, [role=tab][aria-selected=true]`)?.focus()
}

/**
 * Whether nothing holds focus, as after a dialog that closed: the page's
 * body or its main region, or a control no longer on the page. With a
 * card's key, its link left behind in a column it has moved out of counts
 * as lost too.
 */
function focusIsLost(key?: string): boolean {
  const a = document.activeElement as HTMLElement | null
  if (!a || a === document.body || a.id === 'main' || !a.isConnected) return true
  return !!key && a.dataset.cardLink === key && a !== cardLink(key)
}

export function BoardPage() {
  const { ws = '' } = useParams()
  const navigate = useNavigate()
  const location = useLocation()
  const [params, setParams] = useSearchParams()
  // The ticket open in place over the board (the owner's report F2).
  const peekKey = params.get(PEEK_PARAM) || undefined
  // Where this history entry left the board, when Back returns to it from
  // a ticket's page: its scroll, a phone's state and the card last focused.
  const [saved] = useState<BoardPlace | undefined>(() => recallPlace(location.key))
  const toast = useToast()
  const phone = usePhone()
  const now = useNow()
  const { membership, me } = useSession()
  // On a phone the board first shows the state of the ticket last opened
  // here, its card scrolled into view (round 2, R2-77).
  const [lastKey] = useState(() => lastTicket(me?.person.handle))
  // The board's feed reads the config again on its events (R385).
  const config = useConfig(ws, TRUST_FEED)
  const cfg = config.data?.config
  const archived = useArchivedHere()

  const [shown, setShownState] = useState<Shown>()
  // Each project's and effort's title and steps that the cards name, from board.get's arcs (R465).
  const [arcs, setArcs] = useState<Record<string, ArcBrief>>({})
  const [pending, setPending] = useState<string[]>([])
  const [error, setError] = useState<unknown>()
  // Try again after a failed first load reads the board afresh (audit F12).
  const [attempt, setAttempt] = useState(0)
  const [feedFrom, setFeedFrom] = useState<number>()
  const [feed, setFeed] = useState<FeedStatus>({ state: 'connecting' })
  // Lanes by holder are the default for a workspace with claims (ruling
  // R184): until the viewer picks, a board where anything is held shows them.
  const [lanesPicked, setLanes] = useStored<LaneMode | ''>('baton.lanes', '', laneModes)
  const [hidden, toggleHidden] = useHiddenColumns(ws)
  const [dragging, setDragging] = useState<{ key: string; from: string }>()
  const [tab, setTab] = useState<string | undefined>(() => saved?.tab)
  const [sel, setSel] = useState<string | undefined>(() => saved?.focus)

  const shownRef = useRef<Shown | undefined>(undefined)
  // The card a move just placed, and the column it went to: focus follows
  // it in the commit that draws it there (BAT-23).
  const focusAfterMove = useRef<{ key: string; to: string } | undefined>(undefined)
  // The card last focused, or whose Move button was pressed, and the cards beside it, for a move to where no card is drawn (BAT-270).
  const beside = useRef<{ key: string; keys: string[] } | undefined>(undefined)
  // The cards beside one approved in the review step to where no card is drawn, and its new state: for when the step closes.
  const afterReview = useRef<{ keys: string[]; to: string } | undefined>(undefined)
  const latest = useRef<Board | undefined>(undefined)
  const draggingRef = useRef(false)
  const deferred = useRef(false)
  const refreshTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  const access = membership(ws)?.access
  const canWrite = access === 'admin' || access === 'member'
  const roles = membership(ws)?.roles
  // Each member's kind, for an assignee's face (an agent's marked).
  const members = useMembers(ws)
  const kinds = useMemo(() => Object.fromEntries((members.data?.members ?? []).map((m) => [m.handle, m.kind])) as Record<string, WhoKind>, [members.data])
  // The approval waiting on the viewer for a card, from the workflow's
  // edges out of its state: a drop, a pick or a chip onto one of them opens
  // the review step (ruling 27). Only a person signs in on the web. Until
  // the workflow is read whether a move approves cannot be told, so a move
  // that may waits for it (review round 2, B1).
  const approvalOf = useCallback(
    (t: MoveSubject): Approval => (!canWrite ? undefined : cfg ? approvalMoves(cfg, t.from, configTargets(cfg, t.from), { human: true, access, roles: roles ?? [] }) : UNREAD),
    [cfg, canWrite, access, roles],
  )

  const show = useCallback((next: Shown, p: string[]) => {
    shownRef.current = next
    setShownState(next)
    setPending(p)
  }, [])

  const load = useCallback(() => call(() => api.GET('/v1/workspaces/{ws}/board', { params: { path: { ws } } })), [ws])

  // Ends when the board is left: a slow read of it, asked for again with
  // longer to read, stops then.
  const left = useRef<AbortController>(undefined)

  // The first load of this workspace's board.
  useEffect(() => {
    let live = true
    const gone = (left.current = new AbortController())
    shownRef.current = undefined
    latest.current = undefined
    setShownState(undefined)
    setPending([])
    setError(undefined)
    setFeedFrom(undefined)
    setArcs({})
    performance.mark('baton:board-start')
    readFor(gone.signal, load).then(
      (b) => {
        if (!live) return
        latest.current = b
        setArcs(briefsByKey({}, b.arcs))
        show(fromBoard(b), [])
        setFeedFrom(b.as_of_seq)
      },
      (e) => live && setError(e),
    )
    return () => {
      live = false
      gone.abort()
    }
  }, [ws, load, show, attempt])

  /** Fetches the board and merges it; own keys are placed at once. */
  const refresh = useCallback(
    async (own?: string[]) => {
      let b: Board
      try {
        b = await readFor(left.current?.signal, load)
      } catch (e) {
        if (isAbort(e)) return
        if (!(e instanceof ApiError && e.status === 401)) toast(`The board could not be refreshed: ${failureText(e)}`, 'error')
        return
      }
      if (latest.current && latest.current.as_of_seq > b.as_of_seq) b = latest.current
      latest.current = b
      const briefs = b.arcs
      setArcs((prev) => briefsByKey(prev, briefs))
      const cur = shownRef.current
      if (!cur) return show(fromBoard(b), [])
      if (draggingRef.current && !own) {
        // A dragged board freezes its layout (appendix C5).
        deferred.current = true
        return
      }
      const r = own ? applyKeys(cur, b, own) : merge(cur, b)
      show(r.shown, r.pending)
    },
    [load, show, toast],
  )

  const scheduleRefresh = useCallback(() => {
    clearTimeout(refreshTimer.current)
    refreshTimer.current = setTimeout(() => void refresh(), 80)
  }, [refresh])

  // Live updates: one stream from the board's as_of_seq, falling back to
  // event.list's long-poll (ruling 14). The reads cover every workspace of
  // the viewer's; the board takes its own.
  useEffect(() => {
    if (feedFrom === undefined) return
    const f = new ListFeed({
      after: `${ws}:${feedFrom}`,
      ws,
      read: (after, signal, short) => readEventList(after, short, { limit: 500 }, signal),
      open: (after, resume, signal) => openEventStream(after, resume, { limit: 500 }, signal),
      onEvents: (all: FeedEvent[]) => {
        const events = all.filter((e) => e.workspace === ws)
        if (events.length === 0) return
        for (const k of heardReads(events, ws)) invalidate(k)
        scheduleRefresh()
      },
      onReset: () => {
        // The restored board's sequence may be lower than the one on screen.
        latest.current = undefined
        scheduleRefresh()
      },
      onStatus: setFeed,
      fatal: (e) => e instanceof ApiError && [401, 403, 404].includes(e.status),
      retryDelay: (_n, e) => (e instanceof ApiError && e.problem.retry_after_ms ? e.problem.retry_after_ms : undefined),
    })
    void f.run()
    const unlisten = stopOnPageHide(f)
    const unwatch = watchNetwork(f)
    return () => {
      unlisten()
      unwatch()
      f.stop()
      clearTimeout(refreshTimer.current)
    }
  }, [ws, feedFrom, scheduleRefresh])

  const applyAll = useCallback(() => {
    if (latest.current) show(fromBoard(latest.current), [])
  }, [show])

  const subject = useCallback(
    (key: string): MoveSubject | undefined => {
      const cur = shownRef.current
      const from = cur && columnOf(cur, key)
      const card = cur?.cards[key]
      return card && from ? { key, version: card.version, from, title: card.title } : undefined
    },
    [],
  )

  const move = useMoveFlow({
    config: cfg,
    approval: approvalOf,
    configRead: config,
    reviewFrom: { from: 'board', ws },
    // Back to the board, under the step, closes the step (review round 3, B1).
    reviewBackCloses: true,
    onReviewClosed: () =>
      setParams(
        (ps) => {
          ps.delete('review')
          return ps
        },
        { replace: true },
      ),
    // The counts the column heads draw: a full column's target says so in the picker (round 3, R3-19).
    counts: shown ? Object.fromEntries(shown.columns.map((c) => [c.state, (shown.layout[c.state] ?? []).length])) : undefined,
    // The moved card is drawn again in its new column, so focus, which a
    // keyboard move left on the card's old link, follows it there once the
    // board has drawn it (the layout effect below).
    onMoved: (t, to) => {
      focusAfterMove.current = { key: t.key, to }
      void refresh([t.key])
    },
    onConflict: (t, p: ProblemDoc, kept) => {
      if (!kept) toast(conflictText(t.key, p), 'error')
      void refresh([t.key])
    },
  })

  const moveRef = useRef(move)
  moveRef.current = move

  // ?review=KEY (a card's For you · Approve chip, and the review step's
  // Next): the ticket's review step over the board, which sends nothing on
  // open (ruling 27). Next names the following ticket, which the open step
  // shows; an address that names none closes it (review round 3, B1).
  const reviewKey = params.get('review')
  const reviewBefore = useRef<string | null>(null)
  useEffect(() => {
    const act = boardReview(reviewBefore.current, reviewKey, moveRef.current.reviewingKey)
    reviewBefore.current = reviewKey
    if (act.kind === 'open' || act.kind === 'show') {
      beside.current = { key: act.key, keys: cardsBeside(act.key) }
      moveRef.current.review({ key: act.key, from: 'board', ws })
    } else if (act.kind === 'close') moveRef.current.closeReview()
    // Once for each change of the key the address names.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reviewKey])

  // Dragging (desktop): the columns the workflow allows from the card's state light up.
  const onDragStart = useCallback(
    (key: string) => {
      const from = shownRef.current && columnOf(shownRef.current, key)
      if (!from) return
      draggingRef.current = true
      setDragging({ key, from })
    },
    [],
  )
  const onDragEnd = useCallback(() => {
    draggingRef.current = false
    setDragging(undefined)
    if (deferred.current) {
      deferred.current = false
      scheduleRefresh()
    }
  }, [scheduleRefresh])

  const allowed = useMemo(() => new Set(dragging ? allowedTargets(cfg, dragging.from) : []), [cfg, dragging])

  // While dragging, the allowed columns scrolled out of sight are named at
  // the board's edge, since their highlight cannot be seen.
  const boardRef = useRef<HTMLDivElement>(null)
  const [offscreen, setOffscreen] = useState<{ left: string[]; right: string[] }>({ left: [], right: [] })
  useEffect(() => {
    const board = boardRef.current
    if (!dragging || !board) {
      setOffscreen({ left: [], right: [] })
      return
    }
    const measure = () => {
      const view = board.getBoundingClientRect()
      const left: string[] = []
      const right: string[] = []
      board.querySelectorAll<HTMLElement>('[data-testid="column-head"]').forEach((h) => {
        const st = h.dataset.state ?? ''
        if (!allowed.has(st)) return
        const r = h.getBoundingClientRect()
        if (r.right <= view.left + 8) left.push(st)
        else if (r.left >= view.right - 8) right.push(st)
      })
      setOffscreen({ left, right })
    }
    measure()
    board.addEventListener('scroll', measure, { passive: true })
    return () => board.removeEventListener('scroll', measure)
  }, [dragging, allowed])

  function onDrop(e: DragEvent, to: string) {
    e.preventDefault()
    const d = dragging
    onDragEnd()
    if (!d || d.from === to) return
    const t = subject(d.key)
    if (t) moveRef.current.move(t, to)
  }

  const onMoveButton = useCallback(
    (key: string) => {
      const t = subject(key)
      if (!t) return
      beside.current = { key, keys: cardsBeside(key) }
      moveRef.current.pick(t)
    },
    [subject],
  )

  const onFocusCard = useCallback((key: string) => {
    beside.current = { key, keys: cardsBeside(key) }
    setSel(key)
  }, [])

  // A card opens its ticket in place: a history entry of its own, so Back
  // closes it with the board as it was (the owner's report F2).
  const openPeek = useCallback(
    (key: string) => {
      setSel(key)
      navigate({ search: peekSearch(location.search, key) }, { state: { peek: true } })
    },
    [navigate, location.search],
  )
  // Closing goes back to the entry the board opened it from; a panel opened
  // from a shared link is closed in place, so Back then leaves the board.
  const peekPushed = !!(location.state as { peek?: boolean } | null)?.peek
  const closePeek = useCallback(() => {
    if (peekPushed) navigate(-1)
    else setParams((ps) => {
      ps.delete(PEEK_PARAM)
      return ps
    }, { replace: true })
  }, [peekPushed, navigate, setParams])
  // Focus goes back to the card; a card the panel moved out of sight is
  // brought into view first, never one still where it was.
  const peekReturn = useCallback(() => {
    const k = peekKey
    const link = k ? cardLink(k) : null
    const cardEl = link?.closest('article')
    const board = boardRef.current
    if (cardEl && board) {
      const r = cardEl.getBoundingClientRect()
      const v = board.getBoundingClientRect()
      const seen = r.left >= v.left - 1 && r.right <= v.right + 1 && r.top >= 0 && r.bottom <= window.innerHeight
      if (!seen) cardEl.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    }
    return link
  }, [peekKey])
  const onPeekChanged = useCallback((key: string) => void refresh([key]), [refresh])

  const columns = shown?.columns ?? []
  // Where a new ticket starts: the workflow's first state.
  const initial = cfg?.workflow?.initial
  const lastState = lastKey ? columns.find((c) => (shown?.layout[c.state] ?? []).includes(lastKey))?.state : undefined
  const phoneState = phone ? (tab && columns.some((c) => c.state === tab) ? tab : (lastState ?? columns[0]?.state)) : undefined
  const visibleColumns = phone ? columns.filter((c) => c.state === phoneState) : columns
  // The toolbar's filter (R121b): the words in "Filter cards" and the
  // choices under Filter, kept in the address. It is held here first, so a
  // box ticks and a letter appears at once, and the address follows; Back
  // or a link that changes the address brings its filter here.
  const [filter, setFilterNow] = useState<BoardFilter>(() => filterFrom(params))
  // The filters written to the address and not yet seen back, so one that
  // arrives late (the "b" of "ba" typed quickly) is not taken for a change.
  const written = useRef<string[]>([])
  const fromAddress = useMemo(() => filterFrom(params), [params])
  useEffect(() => {
    const seen = JSON.stringify(fromAddress)
    const i = written.current.indexOf(seen)
    if (i >= 0) {
      written.current = written.current.slice(i + 1)
      return
    }
    written.current = []
    setFilterNow((f) => (JSON.stringify(f) === seen ? f : fromAddress))
  }, [fromAddress])
  const setFilter = useCallback(
    (f: BoardFilter) => {
      setFilterNow(f)
      written.current.push(JSON.stringify(filterFrom(withFilter(new URLSearchParams(), f))))
      setParams((ps) => withFilter(ps, f), { replace: true, state: location.state })
    },
    [setParams, location.state],
  )
  const narrowed = filtering(filter)
  // Waiting on: the tickets with an open wait a chosen party owes, as the
  // server says (ticket.list's waiting_on), read again as the board changes.
  const waitingKeys = useWaitingKeys(ws, filter.waiting, shown?.asOfSeq)
  // Changed since: the tickets changed at or after its time (ticket.list's changed_since).
  const changedKeys = useListedKeys(ws, filter.since ? { changed_since: filter.since } : undefined, shown?.asOfSeq)
  // The cards drawn: those the filter keeps, a hidden finished column's left
  // out. The heads count the board's own cards, so a WIP limit reads true
  // whatever is drawn.
  const view = useMemo(
    () => (shown && (hidden.size > 0 || narrowed) ? narrow(shown, (card, state) => !hidden.has(state) && cardMatches(card, filter, waitingKeys, changedKeys)) : shown),
    [shown, hidden, narrowed, filter, waitingKeys, changedKeys],
  )
  // How many of the board's cards the filter keeps, a hidden column's included.
  const matching = useMemo(() => (shown && narrowed ? Object.values(shown.cards).filter((c) => cardMatches(c, filter, waitingKeys, changedKeys)).length : 0), [shown, narrowed, filter, waitingKeys, changedKeys])
  const anyHeld = !!shown && (shown.agents.length > 0 || Object.values(shown.cards).some((c) => !!c.holder))
  const lanes: LaneMode = lanesPicked || (anyHeld ? 'holder' : 'none')
  // Saved views (board-3.html): the view picked is in the address (?view=id);
  // picking one sets the filter and the lanes it keeps.
  const savedViews = useViews(ws)
  const viewId = params.get('view') ?? ''
  const pickedView = savedViews.views.find((v) => v.id === viewId)
  const viewNow: ViewState = { filter, lanes }
  const viewChanged = !!pickedView && !showsView(pickedView, viewNow)
  const [savingView, setSavingView] = useState(false)
  const wsName = membership(ws)?.name || ws
  const pickView = useCallback(
    (id: string) => {
      const v = savedViews.views.find((x) => x.id === id)
      const next = v ? viewState(v.filter) : { filter: NO_FILTER, lanes: '' }
      setFilterNow(next.filter)
      written.current.push(JSON.stringify(filterFrom(withFilter(new URLSearchParams(), next.filter))))
      if (next.lanes && laneModes.includes(next.lanes as LaneMode)) setLanes(next.lanes as LaneMode)
      setParams(
        (ps) => {
          const out = withFilter(ps, next.filter)
          if (v) out.set('view', v.id)
          else out.delete('view')
          return out
        },
        { replace: true, state: location.state },
      )
    },
    [savedViews.views, setLanes, setParams, location.state],
  )
  // A link that names a view and no filter shows the view's filter once the views are read.
  const viewApplied = useRef('')
  useEffect(() => {
    if (!pickedView || viewApplied.current === pickedView.id) return
    viewApplied.current = pickedView.id
    if (!filtering(filter)) pickView(pickedView.id)
  }, [pickedView, filter, pickView])
  const removePart = (p: ViewPart) => {
    if (p.key === 'q') setFilter({ ...filter, q: '' })
    else if (p.key === 'since') setFilter({ ...filter, since: undefined })
    else if (p.key !== 'lanes') setFilter({ ...filter, [p.key]: [] })
  }
  // Lanes by arc read the arcs, for each lane's title and step, and the focus,
  // for their order and which are paused (arc-steps-compare.html).
  const arcList = useArcs(lanes === 'arc' ? ws : undefined)
  const focus = useFocus(lanes === 'arc' ? ws : undefined)
  // The order folds no idea (a clock of 0), so it holds still as time passes.
  const arcOrder = useMemo(() => (arcList.data ? everyArcOrder(focusLanes(focus.data, arcList.data.arcs, 0), arcList.data.arcs) : undefined), [arcList.data, focus.data])
  const laneCtx = useMemo(() => ({ kinds, roles: Object.fromEntries((members.data?.members ?? []).map((m) => [m.handle, m.roles])), arcs: arcOrder }), [kinds, members.data, arcOrder])
  // Cards under a paused arc leave their column's count, which says how many
  // in words beside it (BAT-D22; board.get's count leaves them out too).
  const pausedBy = useMemo(() => {
    const out: Record<string, number> = {}
    if (shown) for (const c of shown.columns) out[c.state] = (shown.layout[c.state] ?? []).filter((k) => shown.cards[k]?.paused).length
    return out
  }, [shown])
  const laneData = useMemo(() => (view ? buildLanes(view, lanes, laneCtx) : undefined), [view, lanes, laneCtx])
  // The one Not moved line (BAT-163): the Not moved tickets among the cards
  // drawn, so the filter and the lanes apply to it as to the cards, each
  // once, in the board's order; on a phone every column's, not the tab's.
  const notMoved = useMemo(() => {
    if (!view || !laneData) return []
    const drawn = new Set(laneData.lanes.flatMap((l) => Object.values(l.cells).flat()))
    const stateOf: Record<string, string> = {}
    for (const col of view.columns) for (const k of view.layout[col.state] ?? []) if (drawn.has(k)) stateOf[k] = col.state
    return notMovedRows(Object.keys(stateOf), view.cards, (k) => stateOf[k], cfg)
  }, [view, laneData, cfg])
  // Whether the board, unfiltered, has Not moved tickets: the search keeps
  // the line's room while a filter leaves none, so it does not widen as you type.
  const anyNotMoved = useMemo(() => !!shown && Object.values(shown.cards).some((c) => c.behind), [shown])
  const totals = useMemo(() => (shown && view !== shown ? buildLanes(shown, lanes, laneCtx).totals : laneData?.totals) ?? {}, [shown, view, lanes, laneCtx, laneData])
  const pendingSet = useMemo(() => new Set(pending), [pending])

  // The board's place for this history entry, kept as the entry is left
  // (the board's page left for a ticket's, or the peek opened or closed),
  // while its cards are still drawn, so Back from a ticket's page finds it
  // as it was (the owner's report F2).
  const placeRef = useRef<{ tab?: string; sel?: string }>({})
  placeRef.current = { tab: phone ? phoneState : undefined, sel }
  useLayoutEffect(() => {
    const entry = location.key
    return () => {
      const board = boardRef.current
      if (!board) return
      rememberPlace(entry, { x: board.scrollLeft, y: window.scrollY, tab: placeRef.current.tab, focus: placeRef.current.sel })
    }
  }, [location.key])
  // Back to this entry from a ticket's page: the board's place restored
  // once its cards are drawn, and focus on the card left from, without
  // moving anything.
  const restored = useRef(false)
  useLayoutEffect(() => {
    if (restored.current || !shown || !saved) return
    restored.current = true
    if (boardRef.current) boardRef.current.scrollLeft = saved.x
    window.scrollTo({ left: window.scrollX, top: saved.y, behavior: 'instant' })
    if (saved.focus && !peekKey) cardLink(saved.focus)?.focus({ preventScroll: true })
  }, [shown, saved, peekKey])

  // A moved card drawn in its new column takes focus back in the same
  // commit, when the move left it nowhere: on the page, or on the card's
  // old link, which this commit removes (BAT-23). A frame scheduled after
  // the refresh could run before React drew it, find focus still on the old
  // link, and leave it there to fall to the page's body.
  useLayoutEffect(() => {
    const want = focusAfterMove.current
    if (!want || !shown || columnOf(shown, want.key) !== want.to) return
    focusAfterMove.current = undefined
    if (!focusIsLost(want.key)) {
      // The review step is still open over the board: once it has closed.
      if (!cardLink(want.key) && beside.current?.key === want.key) afterReview.current = { keys: beside.current.keys, to: want.to }
      return
    }
    if (cardLink(want.key)) focusCard(want.key)
    else if (beside.current?.key === want.key) focusBeside(beside.current.keys, want.to)
  }, [shown])
  const reviewing = move.reviewingKey
  useEffect(() => {
    if (reviewing) return
    const left = afterReview.current
    afterReview.current = undefined
    if (left && focusIsLost()) focusBeside(left.keys, left.to)
  }, [reviewing])

  // The first card takes keyboard focus once every column is shown: the
  // moment the board is usable (appendix C5's 1.5 s target). Not on a touch
  // screen, which has no keyboard cursor to place (round 1, R1-05); and its
  // ring shows only once a key is pressed (lib/inputMode). In lanes the
  // first card is the first lane's, so the board opens at its top.
  const focusedOnce = useRef<string>('')
  useEffect(() => {
    if (!shown || focusedOnce.current === ws) return
    focusedOnce.current = ws
    const order = lanes !== 'none' && laneData ? laneData.lanes.map((l) => l.cells) : [view?.layout ?? {}]
    const first = order.flatMap((cells) => visibleColumns.flatMap((c) => cells[c.state] ?? []))[0]
    const active = document.activeElement
    const touch = typeof matchMedia === 'function' && (matchMedia('(hover: none)').matches || matchMedia('(pointer: coarse)').matches)
    if (first && !touch && !saved && (!active || active === document.body || active.id === 'main')) focusCard(first)
    // A phone opens on the last ticket's state (R2-77: phoneState), at the
    // board's top, as every page opens (BAT-106), never scrolled to that
    // ticket's card; Back from a ticket keeps the place the board had (report F2).
    performance.mark('baton:board-usable')
  }, [shown, ws, visibleColumns])

  // h or l on a phone's board changed the state: focus its first card, or
  // the chosen tab when the state holds none, as the kit's tabs move focus
  // with their arrows (round 3, R3-16; WCAG 2.4.3 at 400% zoom).
  const keyedTab = useRef(false)
  const headId = useId()
  // The columns whose heads have no room for their paused words beside the
  // name: their notes say them (BAT-111).
  const [pausedAway, setPausedAway] = useState<ReadonlySet<string>>(() => new Set())
  const onPausedAway = useCallback((state: string, away: boolean) => {
    setPausedAway((was) => {
      if (was.has(state) === away) return was
      const next = new Set(was)
      if (away) next.add(state)
      else next.delete(state)
      return next
    })
  }, [])
  useEffect(() => {
    if (!keyedTab.current || !shown || !phoneState) return
    keyedTab.current = false
    const first = (view?.layout[phoneState] ?? [])[0]
    requestAnimationFrame(() => {
      if (first && document.querySelector(`[data-card-link="${CSS.escape(first)}"]`)) focusCard(first)
      else document.querySelector<HTMLElement>('[role=tab][aria-selected=true]')?.focus()
    })
  }, [phoneState, shown])

  // The board scrolls sideways: its edges fade while there is more beyond
  // them (round 1, R1-67). On a desktop its sideways bar is a bar of its own
  // after it, pinned to the window's foot while the board is in view and
  // kept in step with the board both ways, and the board reaches at least
  // the window's foot (BAT-139; the owner's BAT-D82, option B). A phone
  // shows one column and never scrolls sideways, so it has neither.
  const [edges, setEdges] = useState<{ left: boolean; right: boolean }>({ left: false, right: false })
  const barRef = useRef<HTMLDivElement>(null)
  // The places this code last gave the bar and the board, until each is heard.
  const synced = useRef({ bar: NaN, board: NaN })
  const wide = !phone && (edges.left || edges.right)
  useEffect(() => {
    const board = boardRef.current
    if (!board) return
    const ends = () => {
      const left = board.scrollLeft > 1
      const right = board.scrollLeft + board.clientWidth < board.scrollWidth - 1
      setEdges((e) => (e.left === left && e.right === right ? e : { left, right }))
      const bar = barRef.current
      const x = board.scrollLeft
      if (Math.abs(x - synced.current.board) < 1) synced.current.board = NaN
      else if (bar && Math.abs(bar.scrollLeft - x) >= 1) {
        synced.current.bar = x
        bar.scrollLeft = x
      }
    }
    const measure = () => {
      const bar = barRef.current
      if (bar) {
        ;(bar.firstElementChild as HTMLElement).style.width = `${board.scrollWidth}px`
        // Scroll bars that take no room (overlay bars, as on a Mac with
        // only a trackpad) get transparent room for the thumb to show in.
        const overlay = bar.offsetHeight - bar.clientHeight === 0
        if (overlay !== bar.hasAttribute('data-overlay')) bar.toggleAttribute('data-overlay', overlay)
      }
      if (phone) board.style.removeProperty('--reach')
      else board.style.setProperty('--reach', `${Math.max(0, Math.floor(document.documentElement.clientHeight - (board.getBoundingClientRect().top + window.scrollY) - (bar?.offsetHeight ?? 0)))}px`)
      ends()
    }
    measure()
    board.addEventListener('scroll', ends, { passive: true })
    window.addEventListener('resize', measure)
    // A size heard is measured on the next frame: --reach resizes what is
    // observed, which within the observer's own delivery is a loop.
    let frame = 0
    const ro =
      typeof ResizeObserver === 'undefined'
        ? undefined
        : new ResizeObserver(() => {
            cancelAnimationFrame(frame)
            frame = requestAnimationFrame(measure)
          })
    ro?.observe(board)
    // What sits above the board moves it: the tools, a note, the columns a drag may reach.
    if (board.parentElement) ro?.observe(board.parentElement)
    return () => {
      board.removeEventListener('scroll', ends)
      window.removeEventListener('resize', measure)
      cancelAnimationFrame(frame)
      ro?.disconnect()
    }
  }, [shown, lanes, phone, wide])
  // The bar moved: the board follows. Each side hears the other's scroll a
  // frame late, so a scroll this code made is passed over when it is heard,
  // or the echo of an old place would pull back a board the keys have moved
  // on since; and the two stay a whole pixel apart at least, so they never
  // chase a fraction.
  const barScrolled = useCallback(() => {
    const bar = barRef.current
    const board = boardRef.current
    if (!bar || !board) return
    const x = bar.scrollLeft
    if (Math.abs(x - synced.current.bar) < 1) synced.current.bar = NaN
    else if (Math.abs(board.scrollLeft - x) >= 1) {
      synced.current.board = x
      board.scrollLeft = x
    }
  }, [])

  useEffect(() => {
    setTitle(`${archivedTitle(`${ws} board`, archived)} · Baton`)
  }, [ws, error, archived])

  // Keys: j and k within a column, h and l between columns, Enter opens, m moves.
  useShortcuts((a) => {
    if (!shown) return false
    const grid = visibleColumns.map((c) => view?.layout[c.state] ?? [])
    const focusedKey = (document.activeElement as HTMLElement | null)?.dataset?.cardLink
    const cur = focusedKey ?? sel
    let pos = null as { col: number; row: number } | null
    if (cur) {
      const col = grid.findIndex((keys) => keys.includes(cur))
      if (col >= 0) pos = { col, row: grid[col].indexOf(cur) }
    }
    switch (a) {
      case 'down':
      case 'up':
      case 'left':
      case 'right': {
        if (phone && (a === 'left' || a === 'right')) {
          const i = columns.findIndex((c) => c.state === phoneState)
          const next = columns[Math.max(0, Math.min(columns.length - 1, i + (a === 'left' ? -1 : 1)))]
          if (next) {
            // Focus follows to the new state's first card, or its tab when
            // it holds none, not to the page's top (round 3, R3-16).
            keyedTab.current = true
            setTab(next.state)
          }
          return true
        }
        const np = step(grid, pos, a)
        if (np) focusCard(grid[np.col][np.row])
        return true
      }
      case 'open':
        // Enter on a focused card is its link's own click, which opens it
        // in place; from the page, the selected card opens the same way.
        if (focusedKey) return false
        if (cur) {
          openPeek(cur)
          return true
        }
        return false
      case 'move': {
        if (!cur || !canWrite) return false
        const t = subject(cur)
        if (t) move.pick(t)
        return true
      }
      default:
        return false
    }
  })

  // Failed and loading, the board keeps its own wide frame and its title
  // row, so nothing jumps when it arrives (round 2, R2-08).
  if (error) return <ErrorState page="Board" frame={{ wide: true }} error={error} what={`The ${ws} board`} title={`The ${ws} board could not be read.`} onRetry={() => setAttempt((n) => n + 1)} />
  if (!shown || !laneData)
    return (
      <div className={s.page}>
        <div className={s.toolbar}>
          <h1 className={s.heading}>Board</h1>
        </div>
        <Skeleton kind="board" what={`Loading the ${ws} board`} />
      </div>
    )

  const boardEmpty = Object.keys(shown.cards).length === 0
  const total = Object.keys(shown.cards).length
  const chosen = chosenCount(filter)
  const clearFilter = () => setFilter(NO_FILTER)
  // Who a card can be filtered by: Agents and People who can hold a ticket, then no one.
  const assigneeChoices = assigneeGroups(members.data?.members ?? [], filter.assignee)
  // Whom a card waits on: me, each other person or agent, then each role
  // (slice 2c plan, section 6).
  const myHandle = me?.person.handle ?? ''
  const memberRows = members.data?.members ?? []
  const waitingChoices = [
    { value: 'me', label: 'Me' },
    ...memberRows
      .filter((m) => m.handle !== myHandle)
      .map((m) => ({
        value: `actor:${m.handle}`,
        label:
          m.kind === 'agent' ? (
            <>
              {m.handle} <span className={s.kind}>(agent)</span>
            </>
          ) : (
            m.handle
          ),
      })),
    ...[...new Set(memberRows.flatMap((m) => m.roles ?? []))].sort().map((r) => ({ value: `role:${r}`, label: `role ${r}` })),
  ]
  // Each value names itself ("Lanes: none"), so its resting value reads as
  // a choice, not a status; the select is named "Lanes", words it shows
  // (R3-43).
  const laneOptions = [
    { value: 'none', label: 'Lanes: none' },
    { value: 'arc', label: 'Lanes: project' },
    { value: 'holder', label: 'Lanes: holder' },
    { value: 'team', label: 'Lanes: team' },
    { value: 'assignee', label: 'Lanes: assignee' },
    { value: 'label', label: 'Lanes: label' },
  ]
  const laned = lanes !== 'none'
  // A lane's claims against its limit (board-3.html): a holder's from the
  // Agents strip, a team's against its role's limit; a person's or an
  // agent past the strip's twenty, counted from the cards.
  const laneClaimsText = (lane: Lane) => {
    if (!lane.id || !view || (lanes !== 'holder' && lanes !== 'team')) return undefined
    const agent = lanes === 'holder' ? view.agents.find((a) => a.actor === lane.id) : undefined
    if (agent) return claimsAgainst(agent.claims, agent.limit)
    const n = laneClaims(view, lane)
    const limit = lanes === 'team' ? cfg?.limits?.roles?.[lane.id] : undefined
    return n || limit ? claimsAgainst(String(n), limit ? String(limit) : undefined) : undefined
  }
  const matchingWords = `${matching} of ${plural(total, 'card')} ${matching === 1 ? 'matches' : 'match'}`
  // A lane's name: an assignee's handle with an agent's kind in words, a
  // label, or "No assignee" and "No label".
  // An arc's lane is named by the arc, its key and title, then its step,
  // "Building · paused" when a pause holds it; the lane of tickets with no
  // arc is "No arc", loose work (arc-steps-compare.html).
  const arcLaneHead = (key: string) => {
    const arc = arcList.data?.arcs.find((a) => a.key === key)
    const step = arc ? (arcList.data?.labels[arc.state] ?? arc.state) : undefined
    const held = (focus.data?.paused ?? []).some((p) => p.arc === key)
    return (
      <>
        <b className={cx(s.laneTitle, s.laneArc)} data-testid="lane-arc">
          {key ? (
            <>
              <ArcMark size={14} aria-hidden="true" />
              <Key>{key}</Key>
              {arc?.title}
            </>
          ) : (
            'No project'
          )}
        </b>
        <span className={s.laneStep} data-testid="lane-step">
          {key ? (step ? `${step}${held ? ' · paused' : ''}` : '') : 'Loose work'}
        </span>
      </>
    )
  }
  const laneName = (lane: { id: string; title: string }) => {
    if (!lane.id) return lanes === 'assignee' ? 'No assignee' : emptyLaneName(lanes)
    return (lanes === 'assignee' || lanes === 'holder') && kinds[lane.id] === 'agent' ? `${lane.title} (agent)` : lane.title
  }

  /**
   * A column's head (board.html's .col-head): the category's shape, the
   * state's name as the heading, its count as a tinted pill, and its action:
   * "+" on an open column, "…" on a finished one (R121b). Under it, the
   * column's note (.col-note): a full or over-full column's badge, and how
   * many of its cards the viewer owes, in plain words, "6 for you"
   * (board-2c.html; ruling 18). A column whose name is long says its count
   * there too, "6 of 7 for you", so its name stays whole; the head then
   * keeps the count for screen readers only. The accent's fill is the bar's
   * count's alone.
   */
  const columnTop = (c: Shown['columns'][number], ci: number) => {
    const paused = pausedBy[c.state] ?? 0
    const count = (totals[c.state] ?? 0) - paused
    const over = !!c.wip && count > c.wip
    const full = !!c.wip && count === c.wip
    const forYou = c.forYou ?? 0
    const longName = forYou > 0 && !over && !full && longColumnName(cfg, c.state)
    const pausedBelow = paused > 0 && pausedAway.has(c.state)
    const noted = over || full || forYou > 0 || pausedBelow
    return (
      <div key={c.state} className={cx(s.colTop, laned && s.hcell, dragging && allowed.has(c.state) && laned && s.hcellAllowed)} data-testid="column-head" data-state={c.state}>
        <header className={s.colHead}>
          {/* The shape says the category; its words are its name and title,
              not beside the state (audit F19). */}
          <span className={s.colShape} role="img" aria-label={`${c.category} category`} title={`Category: ${c.category}`}>
            <CategoryShape category={c.category} />
          </span>
          {/* The name stays whole; the paused words go to the note first (BAT-111). */}
          {/* The column by its label (R31); its description, else its key,
              on hover and on focus. */}
          <h2 className={s.colName} id={`${headId}-${ci}-name`} title={stateDescription(cfg, c.state) ?? `${stateLabel(cfg, c.state)} (key ${c.state})`} tabIndex={stateDescription(cfg, c.state) ? 0 : undefined} data-testid="column-name">
            {stateLabel(cfg, c.state)}
          </h2>
          {over || full ? (
            <span className="sr-only">{plural(count, 'ticket')}</span>
          ) : longName ? (
            <span className="sr-only">
              <span data-testid="column-count">{count}</span> {count === 1 ? 'ticket' : 'tickets'}
            </span>
          ) : (
            <Count n={c.wip ? `${count}/${c.wip}` : count} testid="column-count" data-wip={c.wip ? 'room' : undefined} title={c.wip ? `${count} of a limit of ${c.wip}` : undefined} />
          )}
          {/* Cards under a paused arc, outside the count, in words beside it
              (arc-steps-compare.html's head), whole; with no room there,
              whole on the note under it. */}
          {paused > 0 && <PausedRoom n={paused} state={c.state} away={pausedBelow} onAway={onPausedAway} />}
          {finished(c.category) ? (
            // A finished column's "…": its cards hidden or shown, for this
            // viewer, in this browser.
            <Popover label={`More for ${stateLabel(cfg, c.state)}`} text={null} icon={<Dots size={14} />} variant="ghost" size="sm" className={s.colAction} boxClassName={s.colMore} testid="column-more">
              {(close) => (
                <PopoverItem
                  onClick={() => {
                    toggleHidden(c.state)
                    close()
                  }}
                  testid="column-hide"
                >
                  {hidden.has(c.state) ? `Show the cards in ${stateLabel(cfg, c.state)}` : `Hide the cards in ${stateLabel(cfg, c.state)}`}
                </PopoverItem>
              )}
            </Popover>
          ) : (
            canWrite && (
              // An open column's "+": New ticket, with this state chosen.
              <ButtonLink
                to={c.state === initial ? `/w/${ws}/new` : `/w/${ws}/new?state=${encodeURIComponent(c.state)}`}
                variant="ghost"
                size="sm"
                icon={<Plus size={14} />}
                className={s.colAction}
                aria-label={`New ticket in ${stateLabel(cfg, c.state)}`}
                title={`New ticket in ${stateLabel(cfg, c.state)}`}
                data-testid="column-add"
              />
            )
          )}
        </header>
        {noted && (
          <p className={s.colNote} data-testid="column-note">
            {/* A full or over-full column says so in one badge, the count and
                a word, never by colour alone (audit F09). */}
            {(over || full) && (
              <Badge tone={over ? 'danger' : 'warning'} title={wipTitle(c.wip!)}>
                <Warning size={12} />
                <span data-testid="column-count" data-wip={over ? 'over' : 'full'} title={wipTitle(c.wip!)}>{`${count}/${c.wip}`}</span>
                {over ? ' · over' : ' · full'}
              </Badge>
            )}
            {/* How many of its cards the viewer owes, in plain words. */}
            {forYou > 0 && (
              <span className={s.colFor} data-testid="column-for-you">
                {longName ? `${forYou} of ${count} for you` : `${forYou} for you`}
              </span>
            )}
            {pausedBelow && <PausedWords n={paused} />}
          </p>
        )}
      </div>
    )
  }

  /** What a column says it holds, as its region's name: "In progress, 3 tickets, full at its limit of 3". */
  const columnName = (c: Shown['columns'][number]) => {
    const paused = pausedBy[c.state] ?? 0
    const count = (totals[c.state] ?? 0) - paused
    const parts = [stateLabel(cfg, c.state), count === 0 ? 'no tickets' : plural(count, 'ticket')]
    if (c.wip) parts.push(count > c.wip ? `over its limit of ${c.wip}` : count === c.wip ? `full at its limit of ${c.wip}` : `limit ${c.wip}`)
    if ((c.forYou ?? 0) > 0) parts.push(`${c.forYou} for you`)
    if (paused > 0) parts.push(`${paused} paused`)
    return parts.join(', ')
  }

  /**
   * A column's cards, or a lane's cell of them: each card, the hidden
   * cards' line, the drop hint while dragging, and in the first state's
   * column the quiet "+ New ticket" row at its foot (R121b). An empty
   * column says "No tickets" in its well (board.html's wont-fix); in lanes
   * or a narrowed board an empty cell has no words (board-states.html).
   */
  const cardsOf = (c: Shown['columns'][number], keys: string[], li: number) => {
    const isAllowed = !!dragging && allowed.has(c.state)
    const hiddenHere = hidden.has(c.state)
    const addRow = canWrite && !laned && !narrowed && c.state === initial && !isAllowed
    // Onto an edge that closes the viewer's approval wait, the drop opens
    // the review step, and the column says so while the card is over it.
    const dragged = dragging ? subject(dragging.key) : undefined
    const reviews = isAllowed && dragged ? dropAction(approvalOf(dragged), c.state).kind === 'review' : false
    return (
      <>
        {isAllowed && (
          <div className={s.dropHint} data-testid="drop-hint">
            {reviews ? `Drop to review ${dragging!.key} for approval` : 'Drop to move here'}
          </div>
        )}
        {/* A finished column this viewer hides says so once, in its first lane. */}
        {hiddenHere && li === 0 && !isAllowed && (
          <div className={s.hiddenCell} data-testid="column-hidden">
            <span>{plural(totals[c.state] ?? 0, 'card')} hidden</span>
            <Button variant="link" size="sm" onClick={() => toggleHidden(c.state)} aria-label={`Show the cards in ${stateLabel(cfg, c.state)}`}>
              Show
            </Button>
          </div>
        )}
        {/* On a phone an empty board's state says it once; the column draws
            no second "No tickets" well (round 2, R2-76). */}
        {keys.length === 0 && !hiddenHere && !isAllowed && !laned && !narrowed && !(phone && boardEmpty) && (
          <div className={s.emptyCell} data-testid="column-empty">
            No tickets
          </div>
        )}
        {keys.length > 0 && (
          <div className={s.cards}>
            {keys.map((k) => {
              const card = shown.cards[k]
              if (!card) return null
              return (
                <CardView
                  key={k}
                  card={card}
                  now={now}
                  draggable={!phone && canWrite}
                  dragging={dragging?.key === k}
                  waiting={pendingSet.has(k)}
                  lanes={laneData.multi[k]}
                  inArcLane={lanes === 'arc'}
                  arcBrief={card.arc ? arcs[card.arc] : undefined}
                  showMove={phone && canWrite}
                  phone={phone}
                  forYouHref={forYouHref(card, ws)}
                  finished={finished(c.category)}
                  heldIn={c.category === 'review' ? stateLabel(cfg, c.state) : undefined}
                  stateName={card.quiet ? stateLabel(cfg, c.state) : undefined}
                  backTo={card.quiet?.back_to ? eitherStateLabel(config.data, card.quiet.back_to) : undefined}
                  me={card.quiet ? me?.person.handle : undefined}
                  kinds={kinds}
                  onDragStart={onDragStart}
                  onDragEnd={onDragEnd}
                  onMove={onMoveButton}
                  onFocusCard={onFocusCard}
                  onOpen={openPeek}
                />
              )
            })}
          </div>
        )}
        {addRow && (
          <Link to={`/w/${ws}/new`} className={s.addRow} data-testid="column-add-row">
            <Plus size={14} />
            New ticket
          </Link>
        )}
      </>
    )
  }

  /** A drop target's attributes: the columns the workflow allows light up while a card is dragged. */
  const dropProps = (c: Shown['columns'][number]) => {
    const isAllowed = !!dragging && allowed.has(c.state)
    const isSource = dragging?.from === c.state
    return {
      'data-testid': 'column',
      'data-state': c.state,
      'data-category': c.category,
      'data-drop': dragging ? (isAllowed ? 'allowed' : isSource ? 'source' : 'other') : undefined,
      onDragOver:
        dragging && !isSource
          ? (e: DragEvent) => {
              e.preventDefault()
              e.dataTransfer.dropEffect = 'move'
            }
          : undefined,
      onDrop: dragging && !isSource ? (e: DragEvent) => onDrop(e, c.state) : undefined,
    }
  }

  return (
    <>
    {/* An archived workspace's board says so under the bar, with Restore;
        restored, the board reads itself again and is live (R397). */}
    {archived && <ArchivedBanner w={archived} onRestored={() => setAttempt((a) => a + 1)} />}
    <div className={s.page}>
      {/* board.html's title row: the page's name and Live, then what waits
          to be shown and what the filter keeps (board-states.html's note),
          then the tools and New ticket, the view's one primary action. On a
          phone the tools take a row of their own under it. */}
      <div className={s.toolbar} data-testid="board-toolbar" data-not-moved={anyNotMoved || undefined}>
        <h1 className={s.heading}>Board</h1>
        <LiveMark status={feed} now={now} className={s.live} archived={!!archived} />
        {/* What changes here is said as it changes: one live region, always
            in the page, so its words are heard as a change. */}
        <span className="sr-only" aria-live="polite" data-testid="board-live">
          {[pending.length > 0 ? `${plural(pending.length, 'update')} waiting` : '', narrowed && !phone ? matchingWords : ''].filter(Boolean).join('. ')}
        </span>
        <span className={s.note} data-testid="board-note">
          {/* Not moved, one line for the whole board (BAT-163); on a phone under the tools. */}
          <NotMovedLine rows={notMoved} phone={phone} onOpen={openPeek} />
          {pending.length > 0 && (
            <Button size="sm" onClick={applyAll} data-testid="updates">
              {plural(pending.length, 'update')}
            </Button>
          )}
        </span>
        <span className={s.spacer} />
        <div className={s.controls} data-testid="board-tools">
          <SearchField label="Filter cards" placeholder="Filter cards" className={s.search} value={filter.q} onChange={(q) => setFilter({ ...filter, q })} testid="board-search" />
          <Popover
            label="Filter the cards"
            text={
              // Its words, "Filter" (on a phone the icon alone) and how many
              // filters are on, drawn for the eye; its name said once, in
              // words: "Filter, 2 on".
              <>
                {!phone && <span aria-hidden="true">Filter</span>}
                {chosen > 0 && (
                  <span className={s.onN} aria-hidden="true">
                    {chosen}
                  </span>
                )}
                <span className="sr-only">{chosen > 0 ? `Filter, ${chosen} on` : 'Filter'}</span>
              </>
            }
            icon={<FilterIcon size={14} />}
            className={s.filterButton}
            boxClassName={s.filterBox}
            panelClassName={s.filterPanel}
            testid="board-filter"
          >
            {() => (
              <>
                {phone && narrowed && (
                  <p className={s.popNote} data-testid="board-matching">
                    {matchingWords}
                  </p>
                )}
                <CheckList legend="Type" items={(cfg?.types ?? []).map((v) => ({ value: v }))} value={filter.type} onChange={(v) => setFilter({ ...filter, type: v })} />
                <CheckList legend="Priority" items={(cfg?.priorities ?? []).map((v) => ({ value: v }))} value={filter.priority} onChange={(v) => setFilter({ ...filter, priority: v })} />
                <CheckList legend="Label" items={(cfg?.labels ?? []).map((v) => ({ value: v }))} value={filter.label} onChange={(v) => setFilter({ ...filter, label: v })} empty="This workspace declares no labels." />
                <GroupedPicker
                  label="Assignee"
                  groups={assigneeChoices}
                  extra={{ value: NO_ASSIGNEE, label: 'No assignee' }}
                  you={myHandle}
                  multi
                  value={filter.assignee}
                  onChange={(v) => setFilter({ ...filter, assignee: v })}
                  placeholder="Search agents and people"
                  empty="Anyone"
                  testid="board-filter-assignee"
                />
                <CheckList legend="Waiting on" items={waitingChoices} value={filter.waiting} onChange={(v) => setFilter({ ...filter, waiting: v })} />
                <TextField
                  label="Changed since"
                  hint="The cards whose tickets changed at or after this time."
                  type="datetime-local"
                  value={localInput(filter.since)}
                  onChange={(e) => {
                    const at = e.target.value ? new Date(e.target.value) : undefined
                    setFilter({ ...filter, since: at && !Number.isNaN(at.getTime()) ? at.toISOString() : undefined })
                  }}
                  data-testid="board-since"
                />
                {narrowed && (
                  <div className={s.popEnd} data-testid="board-filter-end">
                    <span>{chosen > 0 ? `${plural(chosen, 'filter')} on` : null}</span>
                    <Button variant="link" size="sm" onClick={clearFilter} data-testid="board-filter-clear">
                      Clear the filter
                    </Button>
                    {phone && (!pickedView || viewChanged) && (
                      <Button size="sm" aria-haspopup="dialog" onClick={() => setSavingView(true)} data-testid="board-save-view">
                        Save view…
                      </Button>
                    )}
                  </div>
                )}
              </>
            )}
          </Popover>
          <ViewSelect views={savedViews.views} picked={pickedView} changed={viewChanged} me={me?.person.handle ?? ''} wsName={wsName} onPick={pickView} />
          <Select label="Lanes" className={s.lanesSelect} value={lanes} onChange={(e) => setLanes(e.target.value as LaneMode)} options={laneOptions} hideLabel />
          {/* On a phone the way to the workflow editor is an icon button in the tools' row, so the title row stays as drawn (R183). */}
          {phone && <ButtonLink to={`/w/${ws}/admin/workflow`} icon={<WorkflowIcon size={14} />} className={s.workflowIcon} aria-label="Workflow" title="Workflow" data-testid="board-workflow" />}
        </div>
        {/* The workflow editor, a quiet button beside the view's one primary (workflow-editor.html, "the board's way in"). */}
        {!phone && (
          <ButtonLink to={`/w/${ws}/admin/workflow`} variant="ghost" className={s.workflowLink} data-testid="board-workflow">
            Workflow
          </ButtonLink>
        )}
        {canWrite && (
          <ButtonLink to={`/w/${ws}/new`} variant="primary" icon={<Plus size={14} />} className={s.newTicket} title="Create a ticket (c)" aria-keyshortcuts="c" keyHint="C">
            New ticket
          </ButtonLink>
        )}
      </div>

      {/* The filter bar under the title (board-3.html's saved views): what the board keeps, and Save view…. */}
      {!phone && <FilterBar parts={viewParts(viewNow, pickedView && typeof pickedView.filter.lanes === 'string' ? `Lanes: ${lanes}` : '')} picked={pickedView} changed={viewChanged} onRemove={removePart} onClear={clearFilter} onSave={() => setSavingView(true)} />}
      {/* A phone's view picked, on one line that opens the filters (board-3.html). */}
      {phone && (
        <PhoneViewLine
          parts={viewParts(viewNow)}
          picked={pickedView}
          changed={viewChanged}
          onOpen={() => document.querySelector<HTMLElement>('[data-testid="board-tools"] [data-testid="board-filter"]')?.click()}
        />
      )}
      {savingView && (
        <SaveViewDialog
          ws={ws}
          wsName={wsName}
          state={viewNow}
          laneWords={`Lanes: ${lanes}`}
          picked={pickedView}
          me={me?.person.handle ?? ''}
          admin={access === 'admin'}
          onClose={() => setSavingView(false)}
          onSaved={(v) => {
            setSavingView(false)
            void savedViews.reload().then(() => setParams((ps) => {
              const out = new URLSearchParams(ps)
              out.set('view', v.id)
              return out
            }, { replace: true, state: location.state }))
          }}
        />
      )}

      {/* The Agents strip, under the title and above the lanes (BAT-D42); on a phone one line above the states. */}
      {shown && <AgentsStrip agents={shown.agents} count={shown.agentsCount} phone={phone} now={now} />}

      {phone && (
        <Tabs
          label="States"
          className={s.stateTabs}
          value={phoneState ?? ''}
          onChange={setTab}
          tabs={columns.map((c) => {
            // A full or over-full column says so on its tab in its badge, the
            // count and a word, as the desktop's note does; a state whose
            // cards wait for the viewer's approval tints its count (F4).
            const np = pausedBy[c.state] ?? 0
            const n = (totals[c.state] ?? 0) - np
            const over = c.wip ? n > c.wip : false
            const full = c.wip ? n === c.wip : false
            // Its "n for you" in the tint a count of the viewer's own takes
            // (DC-G7), and its paused cards in words (arc-steps-compare.html).
            const forMe = (c.forYou ?? 0) > 0 ? <Count n={`${c.forYou} for you`} tone="waiting" testid="tab-for-you" /> : null
            const mine =
              forMe || np > 0 ? (
                <>
                  {forMe}
                  {np > 0 && <Count n={`${np} paused`} testid="tab-paused" />}
                </>
              ) : null
            if (over || full)
              return {
                id: c.state,
                label: (
                  <>
                    {stateLabel(cfg, c.state)}
                    <Badge tone={over ? 'danger' : 'warning'}>{`${n}/${c.wip} · ${over ? 'over' : 'full'}`}</Badge>
                    {mine}
                  </>
                ),
              }
            if (mine)
              return {
                id: c.state,
                label: (
                  <>
                    {stateLabel(cfg, c.state)}
                    <Count n={c.wip ? `${n}/${c.wip}` : n} />
                    {mine}
                  </>
                ),
              }
            return { id: c.state, label: stateLabel(cfg, c.state), count: c.wip ? `${n}/${c.wip}` : n }
          })}
        />
      )}

      {(offscreen.left.length > 0 || offscreen.right.length > 0) && (
        <div className={s.offscreen} data-testid="offscreen-targets" aria-live="polite">
          {offscreen.left.length > 0 && <span>← also allowed: {offscreen.left.join(', ')}</span>}
          {offscreen.right.length > 0 && <span className={s.offscreenRight}>also allowed: {offscreen.right.join(', ')} →</span>}
        </div>
      )}
      {boardEmpty && <EmptyBoard ws={ws} canWrite={canWrite} />}
      {/* The board scrolls sideways, so it takes focus itself: a keyboard
          user scrolls it to the columns off screen even when it holds no
          card to focus. Its edges fade while there is more beyond them. */}
      <div
        className={cx(s.board, laned && s.laned)}
        data-testid="board"
        ref={boardRef}
        tabIndex={0}
        role="region"
        aria-label={`${ws} board columns`}
        data-more-left={edges.left ? '' : undefined}
        data-more-right={edges.right ? '' : undefined}
        data-bar={wide ? '' : undefined}
        data-keeps-quick-room={phone ? undefined : ''}
      >
        {!laned
          ? // board.html: one well per column, its head inside it, the well
            // ending with its content.
            visibleColumns.map((c, ci) => {
              const isAllowed = !!dragging && allowed.has(c.state)
              return (
                <section
                  key={c.state}
                  className={cx(s.col, finished(c.category) && s.finished, isAllowed && s.colAllowed, dragging?.from === c.state && s.colSource, phone && boardEmpty && s.colQuiet)}
                  aria-label={columnName(c)}
                  {...dropProps(c)}
                >
                  {columnTop(c, ci)}
                  {cardsOf(c, laneData.lanes[0]?.cells[c.state] ?? [], 0)}
                </section>
              )
            })
          : // board-states.html's lanes: a row of heads, then each lane's
            // name and its row of small wells.
            [
              <div key="_heads" className={s.headRow}>
                {visibleColumns.map((c, ci) => columnTop(c, ci))}
              </div>,
              ...laneData.lanes.map((lane, li) => (
                <div key={lane.id || '_'} className={s.lane} data-testid="lane">
                  <div className={s.laneHead} data-testid="lane-head">
                    {lanes === 'arc' ? arcLaneHead(lane.id) : <b className={s.laneTitle}>{laneName(lane)}</b>}
                    {(() => {
                      const c = laneClaimsText(lane)
                      return c ? (
                        <span className={cx(s.laneClaims, c.full && s.laneClaimsFull)} data-testid="lane-claims">
                          {c.text}
                        </span>
                      ) : null
                    })()}
                    {/* A phone shows one state: its lane counts what is on screen (round 1, R1-52). */}
                    <span className={s.laneCount} data-testid="lane-count">{phone && phoneState ? `${(lane.cells[phoneState] ?? []).length} here · ${lane.count} in all` : plural(lane.count, 'card')}</span>
                  </div>
                  <div className={s.laneRow}>
                    {visibleColumns.map((c) => (
                      <section
                        key={c.state}
                        className={cx(s.cell, finished(c.category) && s.finished, !!dragging && allowed.has(c.state) && s.colAllowed, dragging?.from === c.state && s.colSource)}
                        aria-label={`${stateLabel(cfg, c.state)}, ${laneName(lane)}`}
                        {...dropProps(c)}
                      >
                        {cardsOf(c, lane.cells[c.state] ?? [], li)}
                      </section>
                    ))}
                  </div>
                </div>
              )),
            ]}
      </div>
      {/* The board's sideways bar, pinned to the window's foot (BAT-139):
          a mouse's aid, kept in step with the board, which keeps its own
          keys; so it is neither heard nor a stop for Tab. */}
      {wide && (
        <div className={s.bar} ref={barRef} onScroll={barScrolled} aria-hidden="true" tabIndex={-1} data-board-bar="" data-testid="board-bar">
          <div className={s.barSpan} />
        </div>
      )}
      {move.ui}
      {peekKey && (
        <TicketPeek key={peekKey} ticketKey={peekKey} onChanged={onPeekChanged} onClose={closePeek} returnFocus={peekReturn} />
      )}
    </div>
    </>
  )
}

/**
 * The room beside a column's count for "‖ n paused" whole (BAT-111). It asks
 * for none, so the name never gives way to it. Too narrow, the words wrap
 * onto a line it clips; onAway hears so, the head's note says them, and this
 * copy is hidden and quiet.
 */
function PausedRoom({ n, state, away, onAway }: { n: number; state: string; away: boolean; onAway: (state: string, away: boolean) => void }) {
  const ref = useRef<HTMLSpanElement>(null)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const check = () => onAway(state, el.scrollHeight > el.clientHeight + 1)
    check()
    const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(check)
    ro?.observe(el)
    return () => ro?.disconnect()
  }, [n, state, onAway])
  return (
    <span ref={ref} className={s.colPausedRoom} aria-hidden={away || undefined}>
      <PausedWords n={n} shown={!away} />
    </span>
  )
}

/** "‖ n paused": cards under a paused arc, outside the column's count; its title and test id only where it shows. */
function PausedWords({ n, shown = true }: { n: number; shown?: boolean }) {
  return (
    <span className={s.colPaused} data-testid={shown ? 'column-paused' : undefined} title={shown ? `${n} paused: cards under a paused project, outside the column's count` : undefined}>
      <Pause size={12} aria-hidden="true" className={s.colPausedMark} />
      {n} paused
    </span>
  )
}


/** What a column's WIP limit means, on its count. */
function wipTitle(limit: number): string {
  return `WIP limit ${limit}: a move into a full column is refused, unless a human confirms it, on the record`
}

/**
 * An empty board's first steps, in words: the view's one New ticket is the
 * toolbar's (round 1, R1-06), so the empty state explains rather than
 * repeating it.
 */
function EmptyBoard({ ws, canWrite }: { ws: string; canWrite: boolean }) {
  return (
    <EmptyState className={s.emptyBoard} title={`${ws} has no tickets yet.`}>
      {canWrite ? (
        <>
          Tickets move left to right through these states. Create the first one with New ticket above, or connect an agent from <Link to={`/team?ws=${ws}`}>Team</Link>.
        </>
      ) : (
        'Tickets move left to right through these states; they appear here as they are created.'
      )}
    </EmptyState>
  )
}

/**
 * The keys of the tickets with an open wait one of the parties owes (me,
 * actor:<handle>, role:<label>), from ticket.list's waiting_on, read again
 * when the board moves on. Undefined until read, or with none chosen.
 */
function useWaitingKeys(ws: string, parties: readonly string[], asOf: number | undefined): ReadonlySet<string> | undefined {
  const [keys, setKeys] = useState<{ for: string; keys: ReadonlySet<string> }>()
  const want = parties.join(',')
  useEffect(() => {
    if (!want) return
    let live = true
    void (async () => {
      const out = new Set<string>()
      for (const party of want.split(',')) {
        let cursor: string | undefined
        for (let i = 0; i < 10; i++) {
          const r = await call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { waiting_on: party, limit: 200, ...(cursor ? { cursor } : {}) } } }))
          for (const t of r.tickets ?? []) out.add(t.key)
          cursor = r.next_cursor
          if (!cursor) break
        }
      }
      if (live) setKeys({ for: want, keys: out })
    })().catch(() => undefined)
    return () => {
      live = false
    }
  }, [ws, want, asOf])
  return want && keys?.for === want ? keys.keys : undefined
}

/** The keys ticket.list lists for a query (Changed since's changed_since), read again as the board changes; undefined until read. */
function useListedKeys(ws: string, query: { changed_since: string } | undefined, asOf: number | undefined): ReadonlySet<string> | undefined {
  const [keys, setKeys] = useState<{ for: string; keys: ReadonlySet<string> }>()
  const want = query ? JSON.stringify(query) : ''
  useEffect(() => {
    if (!want) return
    let live = true
    void (async () => {
      const out = new Set<string>()
      let cursor: string | undefined
      for (let i = 0; i < 10; i++) {
        const r = await call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { ...(JSON.parse(want) as { changed_since: string }), limit: 200, ...(cursor ? { cursor } : {}) } } }))
        for (const t of r.tickets ?? []) out.add(t.key)
        cursor = r.next_cursor
        if (!cursor) break
      }
      if (live) setKeys({ for: want, keys: out })
    })().catch(() => undefined)
    return () => {
      live = false
    }
  }, [ws, want, asOf])
  return want && keys?.for === want ? keys.keys : undefined
}

