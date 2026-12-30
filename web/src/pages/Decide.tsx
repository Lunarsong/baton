// Decide (/decide, g d; slice 2b plan, section 6; appendix C5): the
// decisions waiting on me, in two tabs, Decide and Ratify, each overdue
// first, then by the work held up, every row saying what it is about and
// what waiting costs ("escalates Fri 17:00 · PA-42 waits on it";
// decide/QueueRow.tsx). Filters by project, urgency and
// kind; a search finds what was decided and why, with the answers
// verbatim. Batch mode stacks the page's cards: one Send, one 10-second
// undo, then each card's result (appendix F20).
//
// Nothing moves under the user (appendix C5; R175): news from the feed
// reads the queue again at once when nothing would move under the pointer:
// the queue shows no rows, the tab was hidden since the last read, or
// neither the pointer nor the focus is in the rows or the open card and no
// row's action is in flight. Rows that appear so are marked new for a
// moment. Otherwise news waits behind an "n updates" control, except that a
// card in batch mode whose decision was amended or answered is marked at
// once, its Send stopped until it is read again.
//
// A third tab, Approve (slice 2b follow-up plan, section 6), lists the
// enrolment requests and proposals waiting for the caller's approval
// (decide/ApproveTab.tsx).
//
// The page is the blend's decide.html on a desktop, and its
// decision-phone.html on a phone, where the Answer or Ratify tab's first
// decision is open under the tabs (R121b): its card whole, its Send bar
// across the screen, then the rest of the tab as rows, each opening its
// card in place, or where the next waiting work is. The search, the
// filters and batch mode follow the queue; an empty tab says only where
// the work is. The Approve tab is decision-2c.html's list at every width
// (R161): on a phone too, Approve in a batch sits in the page's head, the
// search and the filters above the rows, and each row opens its review
// step or card; nothing is approved from the list.
import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useLocation } from 'react-router'
import { api, call } from '../api/client'
import { getDecision, useConfig, useDecisionList, useOwnRecords, useWorkspaces, type DecisionListQuery, useNeedsCounts, useNeedsSection } from '../api/queries'
import type { DecisionAnswerBatchResult, DecisionKind, DecisionRow, DecisionView, FeedEvent } from '../api/types'
import { invalidate } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { ArrowRight, Info } from '../icons'
import {
  answerBody,
  BATCH_MAX,
  cutText,
  batchBody,
  elsewhereText,
  tabWhy,
  tabAfterRead,
  asksAnswer,
  batchSummary,
  decisionActions,
  draftProblem,
  emptyOnScreen,
  kindsOf,
  liveMark,
  newDraft,
  orderQueue,
  outcomeOf,
  purposeOf,
  resultsByCard,
  SEED_KINDS,
  sendBlocked,
  splitQueue,
  URGENCIES,
  wsOfDecision,
  type Purpose,
} from '../lib/decisions'
import { useAtOnce, useFresh } from '../lib/atOnce'
import { plural } from '../lib/format'
import { heldDraft, keeps, sendHeld, tookDraft } from '../lib/heldSend'
import { useNow, usePhone, useQuery } from '../lib/hooks'
import { useShortcuts } from '../lib/shortcuts'
import { newKey } from '../lib/useSubmit'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { EmptyState } from '../ui/EmptyState'
import type { PickerGroup } from '../ui/picker/types'
import { ErrorState } from '../ui/ErrorState'
import { Select } from '../ui/Select'
import { Skeleton } from '../ui/Skeleton'
import { Disclosure } from '../ui/Disclosure'
import { Loading } from '../ui/Spinner'
import { Tabs } from '../ui/Tabs'
import { LiveMark, PolledMark } from '../ui/LiveMark'
import { SearchField } from '../ui/SearchField'
import type { ApproveItem } from '../lib/approvals'
import { APPROVE_BATCH, approveItems, ApproveTab, batchItems, batchWords, useApproveQueue, type KeptApprovals } from './decide/ApproveTab'
import { DecisionCard, type CardState } from './decide/DecisionCard'
import { DecidedTab } from './decide/DecidedTab'
import { OwnRecords } from './decide/OwnRecords'
import { ownWaits } from '../lib/ownRecords'
import { QueueCard } from './decide/QueueCard'
import { QueueRow } from './decide/QueueRow'
import { aboutOf } from './decide/rowWords'
import { SendBar, useUndoSend } from './decide/SendBar'
import { afterAnswer, cardKey, clientHint, movedMark, problemDocOf } from './decide/useCard'
import { useDecisionFeed, useDelegates } from './decide/live'
import s from './decide/Decide.module.css'
import { NextStep } from '../ui/NextStep'
import { setTitle } from '../lib/title'
import { decisionsHref } from '../lib/dashboard'
import { afterRedaction, useRedactions } from '../lib/redacted'
import { DashTabs } from './dashboard/DashTabs'
import { leaveThen, useDraft } from '../lib/drafts'

type Tab = 'decide' | 'ratify' | 'approve' | 'decided'
const TABS: readonly Tab[] = ['decide', 'ratify', 'approve', 'decided']

export function DecidePage() {
  const [params, setQuery] = useQuery()
  const tab: Tab = TABS.find((t) => t !== 'decide' && t === params.get('tab')) ?? 'decide'
  const ws = params.get('ws') ?? ''
  const urgency = (params.get('urgency') ?? '') as DecisionListQuery['urgency'] | ''
  const kind = params.get('kind') ?? ''
  const q = params.get('q') ?? ''
  // One ticket's decisions: the queue a ticket's composer links to when
  // more than two wait on the viewer (R209 item 5's ruling).
  const ticket = /^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$/.test(params.get('ticket') ?? '') ? (params.get('ticket') ?? '') : ''
  const [qDraft, setQDraft] = useState(q)
  // Batch mode holds the cards it started with: answering them empties the
  // queue, and their results must stay on screen.
  const [batchRows, setBatchRows] = useState<DecisionRow[] | null>(null)
  const batch = batchRows !== null
  // A batch whose Send counts, or was undone or refused away from it: the
  // page opens on it. Its link back does so from the page's list too.
  const { key: visit, state: visited } = useLocation()
  const came = useRef(false)
  useEffect(() => {
    const to = came.current ? (visited as { heldBack?: string } | null)?.heldBack : undefined
    if (came.current && !to) return
    came.current = true
    const last = to === APPROVE_BATCH ? undefined : heldDraft<KeptBatch>(BATCH)
    if (last) setBatchRows(last.kept.rows)
    const approvals = to === BATCH ? undefined : heldDraft<KeptApprovals>(APPROVE_BATCH)
    if (approvals) setApproveBatch(approvals.kept.items)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visit])
  // Once a batch has sent, its one primary under the results is the way
  // back; the header's copy goes (round 2, R2-79).
  const [batchFinished, setBatchFinished] = useState(false)
  useEffect(() => {
    if (!batch) setBatchFinished(false)
  }, [batch])
  // A batch answers: one asked only the viewer's view stays out (R406 part 4).
  const setBatch = (on: boolean) => setBatchRows(on ? shown.filter(asksAnswer).slice(0, BATCH_MAX) : null)
  const workspaces = useWorkspaces()
  const now = useNow(30_000)
  const phone = usePhone()
  const navigate = useNavigate()
  const [updates, setUpdates] = useState(0)
  // The row j and k chose: none until a key is pressed, so no row looks
  // chosen on first paint (round 1, R1-05).
  const [focus, setFocus] = useState(-1)
  // The Approve tab's batch, held here so its toggle sits in the header's
  // slot on every tab (round 1, R1-23).
  const [approveBatch, setApproveBatch] = useState<ApproveItem[] | null>(null)

  // A new tab, filter or search is a new queue: a phone's open card is
  // its first again.
  const set = (k: string, v: string) => {
    setQuery({ [k]: v, open: '' })
    setFocus(-1)
  }

  useEffect(() => {
    setTitle('Dashboard · Baton')
  }, [])

  // The Dashboard's quiet line opens Decide with others=1 (R406): what the viewer
  // may still answer that is asked of someone else, never counted.
  const others = !q && params.get('others') === '1'
  const query: DecisionListQuery = q
    ? { q, workspace: ws || undefined, urgency: urgency || undefined, kind: kind || undefined, ticket: ticket || undefined, limit: 50 }
    : { waiting_on: 'me', others: others || undefined, workspace: ws || undefined, urgency: urgency || undefined, kind: kind || undefined, ticket: ticket || undefined, limit: 50 }
  const list = useDecisionList(query)
  const rows = useMemo(() => list.data?.decisions ?? [], [list.data])
  // What each row is about, in words: the page's tickets and their projects or efforts (R469, R472).
  const about = useMemo(() => ({ tickets: new Map((list.data?.tickets ?? []).map((t) => [t.key, t])), arcs: new Map((list.data?.arcs ?? []).map((a) => [a.key, a])) }), [list.data])
  const ordered = useMemo(() => orderQueue(rows, now), [rows, now])
  const { me, membership } = useSession()
  // A decision the viewer asked of someone else waits on them: after the
  // viewer's own, under "You asked", and not counted (R2-24), as the
  // server's rows say (asked; ruling 30).
  const split = useMemo(() => {
    const sq = splitQueue(ordered)
    const asked = sq.decide.filter((r) => r.asked)
    return { decide: [...sq.decide.filter((r) => !r.asked), ...asked], ratify: sq.ratify, asked: asked.length }
  }, [ordered])
  const shown = q ? ordered : tab === 'approve' || tab === 'decided' ? [] : split[tab]
  const approving = !q && tab === 'approve'
  // What agents decided without asking (BAT-185): under the Ratify tab's
  // rows, in its number, and in no other count. The number is unfiltered,
  // as the tabs' are.
  const ownCount = useDecisionList({ waiting_on: 'me', own_records: true, limit: 1 })
  const own = useOwnRecords(!q && tab === 'ratify' ? { workspace: ws || undefined, urgency: urgency || undefined, kind: kind || undefined, ticket: ticket || undefined } : null)
  const ownRows = !q && tab === 'ratify' ? (own.data?.rows ?? []) : []
  const ownShown = useRef<string[]>([])
  if (ownRows.length === 0) ownShown.current = []
  const approveQueue = useApproveQueue(now)
  // The tabs' counts are needs.get's breakdown, the source the app bar's
  // count reads (slice 2c plan, section 0; ruling 21): unfiltered, as the
  // bar's is, so a count never disagrees with the bar.
  const needs = useNeedsCounts()
  const nc = needs.data
  // The Approve tab lists the Approve source, as the Dashboard does: tickets
  // waiting for approval beside the requests and proposals (ruling 27).
  const approveSource = useNeedsSection(approving ? 'approve' : null, ws)
  const reloadSource = approveSource.reload
  useEffect(() => {
    if (!approving) return
    const t = setInterval(() => void reloadSource(), 15_000)
    return () => clearInterval(t)
  }, [approving, reloadSource])
  const approveList = approveItems(approveQueue.items, approveSource.data?.rows ?? undefined)
  const toBatch = batchItems(approveList)
  // /decide opens on the first tab that holds items, in the order Decide,
  // Ratify, Approve (ruling R107; R83d, finding r-18), once both lists are
  // read. It judges from the first read made after the page opened, never
  // from the app bar's cached copy, which can be a minute old; and once
  // more if the next read finds the tab it chose empty and another not. A
  // tab in the address, or one the person chose, stands, and so does one
  // with a card open or a batch on screen (tabAfterRead).
  const mountedAt = useRef(Date.now())
  const tabStands = useRef(!!params.get('tab'))
  const reads = useRef(0)
  const engaged = useRef(false)
  const fresh = !!list.at && list.at >= mountedAt.current
  useEffect(() => {
    if (q || tab === 'decided' || !fresh || approveQueue.loading || !nc) return
    const counts = { decide: nc.decide, ratify: nc.ratify, approve: nc.approve }
    const next = tabAfterRead(tab, counts, { stands: tabStands.current, reads: reads.current, engaged: engaged.current })
    reads.current++
    if (next) set('tab', next === 'decide' ? '' : next)
    // Each fresh read is judged once; a choice of tab afterwards stands.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fresh, list.at, approveQueue.loading, !!nc])

  // A phone's open card (R121b): the decision named in the address
  // (?open=, a row opened in place), else the tab's first that waits on
  // the viewer, kept once a fresh read has shown it, so a send's reload
  // leaves its result where it was rather than moving the next card under
  // the person.
  const openParam = params.get('open') ?? ''
  const cardFirst = phone && !q && !batch && (tab === 'decide' || tab === 'ratify')
  const mine = tab === 'decide' ? split.decide.slice(0, split.decide.length - split.asked) : tab === 'ratify' ? split.ratify : []
  // The card opened in place answers: a lean row opens its own page, where
  // the weigh-in card is (R406 part 4).
  const firstKey = mine.find(asksAnswer)?.key ?? ''
  // The queue the card was kept for: its tab and filters.
  const queueSig = [tab, ws, urgency, kind].join('|')
  const [pinned, setPinned] = useState<{ sig: string; key: string }>()
  useEffect(() => {
    if (!cardFirst || openParam || !fresh || list.loading || !firstKey || pinned?.sig === queueSig) return
    setPinned({ sig: queueSig, key: firstKey })
  }, [cardFirst, openParam, fresh, list.loading, firstKey, queueSig, pinned?.sig])
  // Another queue lets the card go: back on this one, its first is open
  // again, or its empty state says where the work is.
  useEffect(() => {
    setPinned((p) => (p && p.sig !== queueSig ? undefined : p))
  }, [queueSig])
  const openKey = cardFirst ? openParam || (pinned?.sig === queueSig ? pinned.key : firstKey) : ''
  // A card open or a batch on screen keeps the tab (tabAfterRead).
  engaged.current = !!openKey || batch || !!approveBatch
  // A row opened in place: the card comes to the top and takes focus, as
  // a page would.
  const lastOpen = useRef(openParam)
  useEffect(() => {
    if (openParam === lastOpen.current) return
    lastOpen.current = openParam
    if (!openParam) return
    window.scrollTo({ top: 0 })
    document.querySelector<HTMLElement>('[data-testid="queue-card"]')?.focus({ preventScroll: true })
  }, [openParam])

  // News from the feed shows at once when nothing would move under the
  // person, else waits behind "n updates" (R175; appendix C5).
  const wss = useMemo(() => [...new Set(rows.map((r) => r.workspace))], [rows])
  // The feed's news per decision, with the sequence that brought it: a card
  // read again after it ignores what it has already seen.
  const [marks, setMarks] = useState<Marks>({})
  // The queue takes news at once; batch mode, a search and the Decided tab
  // keep it behind "n updates".
  const queueRef = useRef(false)
  queueRef.current = !batch && !q && tab !== 'decided'
  const emptyRef = useRef(false)
  emptyRef.current = shown.length + ownRows.length === 0
  const rowsEl = useRef<HTMLUListElement>(null)
  // The rows, and on a phone the card open above them.
  const atOnce = useAtOnce(() => [rowsEl.current, document.querySelector('[data-testid="queue-card"]'), document.querySelector('[data-testid="own-records"]')])
  const { fresh: marked, arrived, mark: markFresh } = useFresh()
  // The decisions read before news read the queue again at once: the rows
  // the next read adds are marked new.
  const before = useRef<Set<string> | null>(null)
  const rowsRef = useRef(rows)
  rowsRef.current = rows
  useEffect(() => {
    const had = before.current
    if (!had || !list.data) return
    before.current = null
    markFresh((list.data.decisions ?? []).map((r) => r.key).filter((k) => !had.has(k)))
  }, [list.data, markFresh])
  const readAgain = () => Promise.all([list.reload(), ownCount.reload(), own.reload()])
  const reloadList = useRef(readAgain)
  reloadList.current = readAgain
  const onEvents = useCallback(
    (_: string, es: FeedEvent[]) => {
      if (queueRef.current && atOnce(emptyRef.current)) {
        // The queue reads again: what it reads is news to no row, as after "n updates: show".
        before.current = new Set(rowsRef.current.map((r) => r.key))
        setUpdates(0)
        setMarks({})
        void reloadList.current()
        return
      }
      // The viewer's own answers are on screen already: Send reads the lists again.
      setUpdates((n) => n + es.filter((e) => e.type !== 'decision.taken' && !(me?.sessionId && e.actor?.session === me.sessionId)).length)
      setMarks((m) => {
        const next = { ...m }
        for (const e of es) {
          const k = liveMark(e, e.object, me?.sessionId)
          if (k) next[e.object] = { mark: k, seq: e.seq }
        }
        return next
      })
    },
    [me?.sessionId, atOnce],
  )
  // The feed hears every workspace the viewer belongs to, the ones on
  // screen first, whatever is listed: an empty Decide is live too, and a
  // decision raised while it is open appears. The Workspace filter narrows it.
  const memberWss = useMemo(() => (me?.memberships ?? []).map((m) => m.workspace), [me])
  const live = useDecisionFeed(ws ? [ws] : [...wss, ...memberWss], onEvents, null)

  // Every list on screen is read again: the queue, or the Decided tab's three.
  const showUpdates = () => {
    setUpdates(0)
    setMarks({})
    invalidate((k) => k.startsWith('decision.list:'))
  }

  useShortcuts((a) => {
    // Down through the rows, then what agents decided under them.
    const keys = [...shown.map((r) => r.key), ...ownShown.current]
    if (batch || keys.length === 0) return false
    if (a === 'down') setFocus((i) => Math.min(i + 1, keys.length - 1))
    else if (a === 'up') setFocus((i) => Math.max(i - 1, 0))
    else if (a === 'open' && focus >= 0) leaveThen(() => navigate(`/d/${keys[Math.min(focus, keys.length - 1)]}`, { state: { from: window.location.search } }))
    else return false
    return true
  }, !batch)

  // j and k move real focus to the row's link, from the page too, so a
  // screen reader hears it, Tab goes on from it, and the ring is the kit's
  // (round 2, R2-34); the row still starts unchosen (R1-05).
  useEffect(() => {
    if (batch || focus < 0) return
    document.querySelector<HTMLElement>(`[data-row-index="${focus}"] a`)?.focus()
  }, [focus, batch])

  // A tab claims a count only once the counts and its list are read: while
  // loading, or when a read failed, it shows "–", never 0 (audit F01).
  const listKnown = list.data !== undefined
  const counts = { decide: listKnown && nc ? nc.decide : '–', ratify: listKnown && nc && ownCount.data ? nc.ratify + ownCount.data.total : '–', approve: nc ? nc.approve : '–' }
  // Where the waiting work is, for an empty tab (R107): only what was read.
  const elsewhere = elsewhereText(tab, { decide: nc?.decide ?? 0, ratify: nc?.ratify ?? 0, approve: nc?.approve ?? 0 })
  // What agents decided is no work that waits: the empty tab names it, and Next never leads there.
  const ownElsewhere = tab !== 'ratify' && !nc?.ratify && ownCount.data?.total ? [{ tab: 'ratify' as const, text: `${ownCount.data.total} decided by agents without you` }] : []
  // Each a link to its tab, as the empty tab of decision-phone.html draws it.
  const pointers = elsewhere.length + ownElsewhere.length ? (
    <ul className={s.elsewhere} data-testid="decide-elsewhere">
      {[...elsewhere, ...ownElsewhere].map((e) => (
        <li key={e.tab}>
          <Link
            to={tabHref(e.tab)}
            replace
            onClick={() => {
              tabStands.current = true
              setFocus(-1)
            }}
            data-tab={e.tab}
          >
            {e.text} →
          </Link>
        </li>
      ))}
    </ul>
  ) : null
  const questions = useWholeQuestions(shown)
  const filtersOn = [ws, urgency, kind, ticket].filter(Boolean).length
  // The "no single workspace" scope has one name, the switcher's (round 3, R3-44).
  const wsOptions = [{ value: '', label: 'All workspaces' }, ...(workspaces.data?.workspaces ?? []).map((w) => ({ value: w.key, label: `${w.key} · ${w.name}` }))]
  const kindOptions = [{ value: '', label: 'Every kind' }, ...[...new Set([...SEED_KINDS.map((k) => k.name), ...rows.map((r) => r.kind)])].map((k) => ({ value: k, label: k }))]

  // On a phone the filters fold behind one row (round 1, R1-23), but on
  // the Approve tab, which decision-2c.html draws at 390 with its
  // filters in view (R161).
  const fold = phone && !approving
  // One ticket's queue says so, with the way back to every ticket's: in the
  // toolbar's row, and on a phone at the head, in view on arrival rather
  // than among the folded filters at the foot (item 5's rulings).
  const oneTicket = ticket ? (
    <span className={s.ticketFilter} data-testid="filter-ticket">
      <span>
        For <Link to={`/t/${ticket}`}>{ticket}</Link>
      </span>
      <Button size="sm" variant="ghost" onClick={() => set('ticket', '')} aria-label={`Show every ticket's decisions, not only ${ticket}'s`} data-testid="filter-ticket-clear">
        Every ticket
      </Button>
    </span>
  ) : null
  // The quiet line's decisions say so, with the way back to the viewer's own.
  const othersChip = others ? (
    <span className={s.ticketFilter} data-testid="filter-others">
      <span>Asked of someone else, not counted</span>
      <Button size="sm" variant="ghost" onClick={() => set('others', '')} aria-label="Show the decisions asked of you" data-testid="filter-others-clear">
        Yours
      </Button>
    </span>
  ) : null
  const ticketChip =
    oneTicket || othersChip ? (
      <>
        {othersChip}
        {oneTicket}
      </>
    ) : null
  const foldOn = [ws, urgency, kind].filter(Boolean).length
  // The selects at their own width, their labels for screen readers (the
  // first option says what each is): one toolbar row with the search
  // (round 1, R1-23).
  const filters = (
    <div className={s.filters} data-testid="decide-filter-selects">
      <Select label="Workspace" hideLabel={!fold} value={ws} onChange={(e) => set('ws', e.target.value)} options={wsOptions} data-testid="filter-ws" />
      <Select label="Urgency" hideLabel={!fold} value={urgency ?? ''} onChange={(e) => set('urgency', e.target.value)} options={[{ value: '', label: 'Any urgency' }, ...URGENCIES.map((u) => ({ value: u, label: u }))]} data-testid="filter-urgency" />
      <Select label="Kind" hideLabel={!fold} value={kind} onChange={(e) => set('kind', e.target.value)} options={kindOptions} data-testid="filter-kind" />
      {!fold && ticketChip}
    </div>
  )

  // The header's one slot, the same on every tab (round 1, R1-23): a batch
  // of the tab's items, or back to the list. On a phone it follows the
  // queue, as the search does, until batch mode is on.
  const headAction = q ? undefined : approving ? (
    // Requests and proposals only, never a ticket's approval, and it says how many (ruling 27).
    toBatch.length > 0 && !approveBatch ? (
      <Button onClick={() => setApproveBatch(toBatch.slice(0, 20))} data-testid="approve-batch-toggle">
        Approve in a batch · {batchWords(toBatch.slice(0, 20))}
      </Button>
    ) : undefined
  ) : batchFinished ? undefined : shown.some(asksAnswer) || batch ? (
    // Secondary in both states (critique C-08): a mode of the page, not its main action.
    <Button
      onClick={() => {
        if (batch) void list.reload()
        setBatch(!batch)
      }}
      data-testid="batch-toggle"
    >
      {batch ? 'Back to the list' : 'Answer in a batch'}
    </Button>
  ) : undefined
  // The mark that says the page keeps itself up to date: the Approve tab's
  // queue is read every 15 s, not from the feed.
  const mark = approving ? <PolledMark every="15 s" testid="approve-polled" className={s.live} /> : <LiveMark status={live} failed={!!list.error && !list.data} className={s.live} />
  // The Approve tab keeps its tools above its list on a phone too
  // (decision-2c.html at 390; R161).
  const phoneFoot = phone && !q && !batch && !approving
  // The tab's empty state: nothing listed and no card open. A card sent as
  // the tab's last stays open with its Next (decision-phone.html's second
  // screen), so the tab is not empty on screen.
  const emptyTab = emptyOnScreen(tab, { known: listKnown, listed: shown.length + ownRows.length, open: !!openKey })
  const chooseTab = (t: string) => {
    tabStands.current = true
    setBatch(false)
    setApproveBatch(null)
    set('tab', t === 'decide' ? '' : t)
  }
  // A tab's address, the filters kept and a phone's open card cleared, as set does.
  function tabHref(t: string): string {
    const next = new URLSearchParams(window.location.search)
    if (t === 'decide') next.delete('tab')
    else next.set('tab', t)
    next.delete('open')
    const q = next.toString()
    return decisionsHref(q ? `?${q}` : '')
  }

  // A phone's open card: where the next waiting work is, once it is sent
  // (inside the card), and before it is (the dashed row under it), from
  // this tab first, then the others.
  const openHref = (key: string) => {
    const next = new URLSearchParams(window.location.search)
    next.set('open', key)
    return `?${next.toString()}`
  }
  const nextHere = mine.find((r) => r.key !== openKey && asksAnswer(r))
  const firstOf: Record<string, string | undefined> = { decide: split.decide.find((r) => !r.asked)?.key, ratify: split.ratify[0]?.key }
  const nextElsewhere = elsewhere.map((e) => ({ ...e, key: firstOf[e.tab], text: `${e.tab === 'decide' ? `${counts.decide} to answer` : e.tab === 'ratify' ? `${nc?.ratify} to ratify` : `${counts.approve} to approve`}${firstOf[e.tab] ? `, ${firstOf[e.tab]}` : ''}` }))
  // Nothing else waits in this tab: the next tab with work, or none.
  const nextTab = nextElsewhere.length ? (
    <Button variant="primary" onClick={() => chooseTab(nextElsewhere[0].tab)} data-testid="next-decision" data-tab={nextElsewhere[0].tab}>
      Next: {nextElsewhere[0].text} →
    </Button>
  ) : (
    <p className={s.muted} data-testid="queue-done">
      Nothing else waits on you.
    </p>
  )
  const afterSent = nextHere ? <NextStep to={openHref(nextHere.key)} lead="Next: " label={`${nextHere.key} · ${cutText(nextHere.question, nextHere.truncated)}`} testid="next-decision" /> : nextTab
  // Each a link to its tab, as decision-phone.html's .queue-next is.
  const queueNextOf = (more: boolean) =>
    !more && nextElsewhere.length ? (
      <ul className={s.queueNext} data-testid="queue-next">
        {nextElsewhere.map((e) => (
          <li key={e.tab}>
            <Link
              to={tabHref(e.tab)}
              replace
              className={s.queueNextItem}
              onClick={() => {
                tabStands.current = true
                setFocus(-1)
              }}
              data-tab={e.tab}
            >
              <ArrowRight size={14} />
              Next: {e.text}
            </Link>
          </li>
        ))}
      </ul>
    ) : null
  const queueNext = queueNextOf(!!nextHere)

  // One toolbar (decide.html's .decide-tools): the kit's search (Enter
  // searches) and the filters; on a phone the filters fold behind one row
  // (round 1, R1-23), but on the Approve tab (R161).
  const toolbar = !batch && !approveBatch && (
    <>
      <div className={s.toolbar}>
        <form
          className={s.searchForm}
          onSubmit={(e) => {
            e.preventDefault()
            set('q', qDraft)
          }}
        >
          <SearchField
            label="Search what was decided, and why"
            value={qDraft}
            onChange={setQDraft}
            onClear={() => {
              setQDraft('')
              set('q', '')
            }}
            placeholder="Search what was decided, and why"
            enterKeyHint="search"
            testid="decide-search"
          />
        </form>
        {!fold && filters}
      </div>
      {fold && (
        <Disclosure testid="decide-filters" className={s.filtersFold} flush open={foldOn > 0 ? true : undefined} summary={`Filters${foldOn ? ` · ${foldOn} on` : ''}`}>
          {filters}
        </Disclosure>
      )}
    </>
  )

  const row = (r: DecisionRow, i: number) => (
    <Fragment key={r.key}>
      {!q && tab === 'decide' && split.asked > 0 && i === shown.length - split.asked && (
        <li className={s.askedHead} role="presentation" data-testid="decide-asked-head">
          You asked; these wait on someone else, and you may answer them too.
        </li>
      )}
      <QueueRow
        r={r}
        now={now}
        index={i}
        focused={i === focus}
        search={!!q}
        onRatifyTab={!q && tab === 'ratify'}
        mark={marks[r.key]?.mark}
        whole={questions[r.key]}
        viewer={me?.person.handle ?? ''}
        roles={membership(r.workspace)?.roles ?? undefined}
        about={aboutOf(r.ticket, about.tickets, about.arcs)}
        inPlace={cardFirst && asksAnswer(r) ? openHref(r.key) : undefined}
        onFocus={() => setFocus(i)}
        fresh={marked.has(r.key)}
      />
    </Fragment>
  )
  const why = tabWhy(tab, split.decide, { records: ownRows.length, ratify: split.ratify.length, waits: ownRows.some(ownWaits) })
  const rowsLabel = q ? 'Search results' : tab === 'ratify' ? 'Waiting for your ratification' : 'Waiting for your answer'

  // The tab strip sits right under the heading on every tab, so it never
  // moves; search and filters belong to the Decide and Ratify panels
  // (critique C-08). The live mark ends its row on a desktop and on a
  // phone's Approve tab, whose head holds its batch (decision-2c.html at
  // 390; R161), and sits beside the title on a phone's other tabs
  // (decision-phone.html's .ptitle).
  const strip = q ? undefined : (
    <div className={s.tabsRow}>
      <Tabs
        variant="segmented"
        label="Decisions"
        value={tab}
        onChange={chooseTab}
        tabs={[
          // Each count is of things waiting on the viewer, so above zero
          // it takes the accent's tint; only the app bar's is filled.
          // The page is Decide; its first tab is what you do there,
          // Answer, so one word never has two counts (round 1, R1-23).
          { id: 'decide', label: 'Answer', count: counts.decide, attention: true },
          { id: 'ratify', label: 'Ratify', count: counts.ratify, attention: !!nc?.ratify || ownRows.some(ownWaits) },
          { id: 'approve', label: 'Approve', count: counts.approve, attention: true },
          // What is done has no count: nothing there waits (R104).
          { id: 'decided', label: 'Decided' },
        ]}
      />
      {/* The row's right-hand slot stays on every tab (critique C-08). */}
      {(!phone || approving) && mark}
    </div>
  )

  return (
    <Page
      testid="decide-page"
      title="Dashboard"
      titleClassName={s.phoneTitle}
      docTitle="Decisions"

      // On a phone the page's name keeps the live mark beside it, as the
      // board's does; batch mode's way back stays in reach at the top, and
      // the Approve tab's batch sits there as on a desktop (R161).
      actions={phone ? (batch || approving ? headAction : q ? undefined : mark) : headAction}
    >
      <DashTabs current="decisions" />
      {strip}

      {/* What the tab holds and what acting there does, in one line, on a
          phone too (R107): Decide's says an answer, a lean, or both. */}
      {!q && !batch && (
        <p className={s.tabWhy} data-testid="tab-explanation" title={why}>
          <Info size={16} />
          <span>{why}</span>
        </p>
      )}

      {fold && !batch && ticketChip && <div className={s.ticketHead}>{ticketChip}</div>}
      {!phoneFoot && toolbar}

      {/* How many rows appeared at once, said once to a screen reader. */}
      <span className="sr-only" aria-live="polite" data-testid="decide-arrived">
        {arrived > 0 ? `${plural(arrived, 'new row')} shown` : ''}
      </span>
      {updates > 0 && !batch && (
        <p>
          <Button size="sm" onClick={showUpdates} data-testid="updates">
            {plural(updates, 'update')}: show
          </Button>
        </p>
      )}

      {approving ? (
        <ApproveTab
          queue={approveQueue}
          source={approveSource.data || approveSource.error ? { rows: approveSource.data?.rows, error: approveSource.error, loading: approveSource.loading } : { loading: true }}
          from={{ ws: ws || undefined }}
          now={now}
          elsewhere={pointers}
          batch={approveBatch}
          onBatchDone={() => setApproveBatch(null)}
        />
      ) : tab === 'decided' && !q ? (
        <DecidedTab filters={{ workspace: ws || undefined, urgency: urgency || undefined, kind: kind || undefined }} now={now} />
      ) : (
        <>
          {/* A list that could not be read never says nothing waits (audit F01):
              the failure, with Try again, stands in for the list; a failed
              refresh keeps the rows already read under its notice. */}
          {list.error && listKnown && <ProblemNotice error={list.error} title="The list could not be refreshed; it shows what was read before." />}
          {batchRows ? (
            <Batch
              rows={batchRows}
              marks={marks}
              now={now}
              onDone={() => {
                setBatchRows(null)
                void list.reload()
              }}
              onFinished={setBatchFinished}
            />
          ) : openKey ? (
            // A phone: the open card, then the rest of the tab as rows.
            <>
              <QueueCard key={openKey} decisionKey={openKey} onRatifyTab={tab === 'ratify'} now={now} after={afterSent} queueNext={queueNext} />
              {shown.some((r) => r.key !== openKey) && (
                <ul ref={rowsEl} className={s.rows} data-testid="decide-rows" aria-label={rowsLabel}>
                  {shown.map((r, i) => (r.key === openKey ? null : row(r, i)))}
                </ul>
              )}
            </>
          ) : list.error && !listKnown ? (
            <ErrorState inline error={list.error} what="Your decisions" title="The decisions could not be read." onRetry={() => Promise.all([list.reload(), needs.reload()])} />
          ) : list.loading && !list.data ? (
            <Skeleton kind="rows" what="Loading the decisions" />
          ) : shown.length === 0 && (ownRows.length > 0 || (own.error && !own.data)) ? null : shown.length === 0 && !q && tab === 'ratify' && !own.data ? (
            <Skeleton kind="rows" what="Loading the decisions" />
          ) : shown.length === 0 ? (
            <EmptyState title={q ? 'No decision matches.' : tab === 'ratify' ? 'Nothing to ratify.' : 'Nothing to decide.'} testid="decide-empty">
              {q
                ? 'Each word is looked for in the question, the options, the answers and their comments.'
                : tab === 'ratify'
                  ? 'When an agent answers a decision that needs a human’s sign-off, it waits here for you to confirm or override.'
                  : 'Decisions addressed to you, to your roles, or that your authority covers appear here.'}
              {!q && pointers}
            </EmptyState>
          ) : (
            <ul ref={rowsEl} className={s.rows} data-testid="decide-rows" aria-label={rowsLabel}>
              {shown.map(row)}
            </ul>
          )}
          {/* What agents decided without the viewer (BAT-185), under what waits on them. */}
          {!batchRows && !!own.error && tab === 'ratify' && !q && <ProblemNotice error={own.error} title="What agents decided without you could not be read." />}
          {!batchRows && ownRows.length > 0 && <OwnRecords rows={ownRows} total={own.data?.total ?? 0} start={shown.length} focus={focus} onFocus={setFocus} shown={ownShown} after={shown.length > 0 || !!openKey} />}
          {list.data?.next_cursor && !batch && (
            <p className={s.more}>
              Showing {shown.length} of {list.data.total}. Narrow the filters to see the rest.
            </p>
          )}
        </>
      )}

      {/* A phone: the search, the filters and batch mode after the queue,
          so the open card comes first, as decision-phone.html draws it. A
          card sent as the tab's last keeps the search and Filters under it
          and its Next, as the second screen draws them. An empty tab says
          only where the work is, as its empty tab does; with a filter on,
          the tools stay, so it can be cleared. */}
      {phoneFoot && !(emptyTab && filtersOn === 0) && (toolbar || headAction) && (
        <div className={s.foot} data-testid="decide-foot">
          {toolbar}
          {headAction && <p className={s.footAction}>{headAction}</p>}
        </div>
      )}
    </Page>
  )
}

type Marks = Record<string, { mark: NonNullable<ReturnType<typeof liveMark>>; seq: number }>

interface BatchCard {
  /** The feed sequence this card has seen: a mark at or before it is old news. */
  readSeq: number
  row: DecisionRow
  d?: DecisionView
  omitted?: Record<string, number>
  error?: unknown
  purpose: Purpose
  state: CardState
}

/** A workspace's decision kinds and the members a decision may be delegated to. */
interface WorkspaceFacts {
  kinds: DecisionKind[]
  delegates: PickerGroup[]
}

/** Reads one workspace's facts for batch mode and hands them up; it shows nothing. */
function LoadWorkspaceFacts({ ws, onFacts }: { ws: string; onFacts: (ws: string, f: WorkspaceFacts) => void }) {
  const config = useConfig(ws)
  const delegates = useDelegates(ws)
  const kinds = kindsOf(config.data?.config)
  const sig = JSON.stringify([kinds, delegates])
  useEffect(() => {
    onFacts(ws, { kinds, delegates })
    // sig stands for kinds and delegates, which are new arrays each render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ws, sig, onFacts])
  return null
}

/**
 * Batch mode: the page's cards stacked, one Send for every card with an
 * answer chosen, one undo window, then each card's own result (ruling R45).
 */
const BATCH = 'batch:decide'
interface KeptBatch {
  rows: DecisionRow[]
  cards: BatchCard[]
}
/** A card's words at Send, by its decision. */
const sentOf = (k: KeptBatch) => k.cards.filter((c) => c.d && c.state.draft.mode !== '' && !c.state.ack && !sendBlocked(c.state))

export function Batch({ rows, marks, now, onDone, onFinished }: { rows: DecisionRow[]; marks: Marks; now: number; onDone: () => void; onFinished?: (done: boolean) => void }) {
  const [last] = useState(() => heldDraft<KeptBatch>(BATCH))
  useEffect(() => tookDraft(BATCH), [])
  const [cards, setCards] = useState<BatchCard[]>(() => last?.kept.cards ?? rows.map((row) => ({ row, readSeq: marks[row.key]?.seq ?? 0, purpose: purposeOf(row), state: { draft: newDraft({}, purposeOf(row)) } })))
  const [focus, setFocus] = useState(0)
  const [summary, setSummary] = useState('')
  const [error, setError] = useState<unknown>(last?.error)
  const undo = useUndoSend(BATCH, {
    sent: (h) => {
      const sent = sentOf(h.held.kept as KeptBatch)
      const results = resultsByCard((h.reply as { results: Parameters<typeof resultsByCard>[0] }).results, sent.length)
      setSummary(batchSummary(results))
      const byKey = new Map(sent.map((c, i) => [c.row.key, { r: results[i], sent: c.state.draft }]))
      setCards((cs) =>
        cs.map((c) => {
          const got = byKey.get(c.row.key)
          return got ? { ...c, state: resultState(c.state, got.r, got.sent) } : c
        }),
      )
    },
    refused: (h) => setError(h.error),
  })
  const busy = undo.busy
  // Words typed on a card and not sent are kept, as on a decision's own page.
  useDraft(cards.some(({ state: { ack, draft: d } }) => !ack && !!(d.text || d.comment || d.reasoning || d.evidence).trim()) && !undo.waiting && !busy)
  const { me: who, membership } = useSession()
  // Roles, decision kinds and members differ by workspace: each card is
  // judged by its own workspace's, each read once for the batch.
  const viewerOf = (w: string | undefined) => ({ handle: who?.person.handle ?? '', human: true, access: membership(w)?.access, roles: membership(w)?.roles ?? [] })
  const workspaces = [...new Set(rows.map((r) => r.workspace))].sort()
  const [facts, setFacts] = useState<Record<string, WorkspaceFacts>>({})
  const onFacts = useCallback((ws: string, f: WorkspaceFacts) => setFacts((prev) => ({ ...prev, [ws]: f })), [])
  const kindsFor = (key: string) => facts[wsOfDecision(key) ?? '']?.kinds ?? SEED_KINDS
  const delegatesFor = (key: string) => facts[wsOfDecision(key) ?? '']?.delegates ?? []

  // Each card read with view=card, a few at a time: once per set of
  // decisions, so a new page of the queue moves nothing under the user.
  const keySig = rows.map((r) => r.key).join(',')
  useEffect(() => {
    let live = true
    let next = 0
    const one = async () => {
      while (live && next < rows.length) {
        const i = next++
        const key = rows[i].key
        try {
          const r = await getDecision(key, true)
          if (!live) return
          // Words back from an undone Send are marked, where the decision moved since.
          const was = (c: BatchCard) => (c.state.ack || !c.d ? c.state : { ...c.state, mark: movedMark(r.decision, c.d) ?? c.state.mark })
          setCards((cs) => cs.map((c) => (c.row.key === key ? { ...c, d: r.decision, omitted: r.omitted, state: c.d ? was(c) : { draft: newDraft(r.decision, c.purpose) } } : c)))
        } catch (e) {
          if (live) setCards((cs) => cs.map((c) => (c.row.key === key ? { ...c, error: e } : c)))
        }
      }
    }
    void Promise.all(Array.from({ length: 4 }, one))
    return () => {
      live = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [keySig])

  // The feed's marks reach the cards at once: news newer than what each card has read.
  useEffect(() => {
    setCards((cs) =>
      cs.map((c) => {
        const m = marks[c.row.key]
        return m && m.seq > c.readSeq && !c.state.ack ? { ...c, readSeq: m.seq, state: { ...c.state, mark: m.mark } } : c
      }),
    )
  }, [marks])

  const setState = (i: number, st: CardState) => setCards((cs) => cs.map((c, j) => (j === i ? { ...c, state: st } : c)))

  const ready = cards.filter((c) => c.d && c.state.draft.mode !== '' && !c.state.ack && !sendBlocked(c.state))
  const unfinished = ready.find((c) => draftProblem(c.state.draft, c.d!.options ?? []) !== '')
  const untouched = cards.filter((c) => c.d && !c.state.ack && c.state.draft.mode === '' && !sendBlocked(c.state)).length
  const stale = cards.filter((c) => c.d && !c.state.ack && sendBlocked(c.state)).length
  const problem = unfinished ? `${unfinished.row.key}: ${draftProblem(unfinished.state.draft, unfinished.d!.options ?? [], unfinished.purpose)}` : ''
  const canSend = !undo.waiting && !busy && ready.length > 0 && !unfinished
  // A send is done and nothing else is ready: the batch says so and leads back.
  const finished = !!summary && ready.length === 0 && stale === 0 && !undo.waiting && !busy
  useEffect(() => onFinished?.(finished), [finished, onFinished])

  const reread = async (i: number) => {
    const key = cards[i].row.key
    try {
      const r = await getDecision(key, true)
      setCards((cs) => cs.map((c, j) => (j === i ? { ...c, d: r.decision, omitted: r.omitted, state: { draft: c.state.draft } } : c)))
    } catch (e) {
      setCards((cs) => cs.map((c, j) => (j === i ? { ...c, error: e } : c)))
    }
  }

  const send = () => {
    // Pressed again while the window runs, it sends at once (ruling R91).
    if (undo.waiting) {
      undo.sendNow()
      return
    }
    if (!canSend) return
    const batch = ready.map((c) => ({ key: c.row.key, body: answerBody(c.state.draft, c.d!.version) }))
    const key = newKey()
    setSummary('')
    setError(undefined)
    const request = batchBody(batch.map((b) => ({ decision: b.key, body: { ...b.body, client_hint: clientHint() } })), key)
    const kept: KeptBatch = { rows, cards }
    const resultsOf = (r: { results: Parameters<typeof resultsByCard>[0] }) => resultsByCard(r.results, batch.length)
    undo.start(
      () =>
        sendHeld(() => call(() => api.POST('/v1/decisions/answers', { body: request, keepalive: keeps(request) }))).then((r) => {
          const results = resultsOf(r)
          batch.forEach((b, i) => {
            const res = results[i]
            if (res && res.status < 300) afterAnswer(b.key, res.ack)
          })
          invalidate((k) => k.startsWith('decision.list:'))
          return r
        }),
      {
        what: plural(batch.length, 'answer'),
        keys: batch.map((b) => b.key),
        body: request,
        back: { to: window.location.pathname + window.location.search, words: batch.length === 1 ? 'Open the answer' : 'Open the answers' },
        kept,
        // All of it gone is plain good news; else how many went, and which did not.
        says: (r: { results: Parameters<typeof resultsByCard>[0] }) => {
          const results = resultsOf(r)
          const not = batch.filter((_, i) => !((results[i]?.status ?? 500) < 300)).map((b) => b.key)
          return not.length ? { not: `${batchSummary(results)}. Not sent: ${not.join(', ')}.` } : undefined
        },
      },
    )
  }

  // j and k move between cards, bringing the next into view. A click that
  // focuses a card does not scroll, so the click lands where it was aimed.
  const moveFocus = (to: number) => {
    const i = Math.max(0, Math.min(to, cards.length - 1))
    setFocus(i)
    document.querySelector<HTMLElement>(`[data-batch-index="${i}"]`)?.scrollIntoView({ block: 'nearest' })
  }

  useShortcuts((a) => {
    if (a === 'down') {
      moveFocus(focus + 1)
      return true
    }
    if (a === 'up') {
      moveFocus(focus - 1)
      return true
    }
    if (a === 'undo') return undo.undo()
    const c = cards[focus]
    if (!c?.d) return false
    const acts = decisionActions(c.d, viewerOf(c.row.workspace), kindsFor(c.row.key))
    return cardKey(a, { state: c.state, setState: (st) => setState(focus, st), waiting: undo.waiting, undo: undo.undo }, c.d.options ?? [], c.purpose, acts.delegate)
  })


  return (
    <div data-testid="batch">
      {workspaces.map((w) => (
        <LoadWorkspaceFacts key={w} ws={w} onFacts={onFacts} />
      ))}
      {/* One line (audit F25); once a send is done, one quiet notice says
          what it did instead (round 1, R1-09). */}
      {summary ? (
        <Alert tone="success" testid="batch-summary">
          {summary}.
        </Alert>
      ) : (
        <p className={s.batchNote}>{plural(rows.length, 'card')}: pick answers on any of them, then Send; you get 10 s to undo.</p>
      )}
      <ProblemNotice error={error} />
      {cards.map((c, i) => (
        <div key={c.row.key} data-batch-index={i}>
          {c.d ? (
            <DecisionCard
              d={c.d}
              purpose={c.purpose}
              state={c.state}
              // A batch's cards all turn into results at once: focus stays (R3-24).
              focusResult={false}
              onState={(st) => setState(i, st)}
              actions={decisionActions(c.d, viewerOf(c.row.workspace), kindsFor(c.row.key))}
              delegates={delegatesFor(c.row.key)}
              kinds={kindsFor(c.row.key)}
              locked={undo.waiting || busy}
              focused={i === focus}
              omitted={c.omitted}
              now={now}
              onFocus={() => setFocus(i)}
              onReread={() => void reread(i)}
              onSendKey={send}
              foldComment
            />
          ) : c.error ? (
            <ProblemNotice error={c.error} title={`${c.row.key} could not be read.`} />
          ) : (
            <Loading what={`Loading ${c.row.key}`} />
          )}
        </div>
      ))}
      {finished ? (
        // Done: the view's one primary is the way back (round 1, R1-09).
        <p className={s.batchDone} data-testid="batch-done">
          <Button variant="primary" onClick={onDone} data-testid="batch-back">
            Back to the list
          </Button>
        </p>
      ) : (
      <SendBar
        testid="batch-send-bar"
        standalone
        // In words a first-timer reads at once (round 1, R1-74).
        summary={
          ready.length
            ? [`${plural(ready.length, 'answer')} ready to send`, untouched ? `${plural(untouched, 'card')} ${untouched === 1 ? 'has' : 'have'} no answer and ${untouched === 1 ? 'stays' : 'stay'} in your queue` : '', stale ? `${plural(stale, 'card')} to read again` : ''].filter(Boolean).join(' · ')
            : stale
              ? `${plural(stale, 'card')} to read again`
              : 'Pick an answer on any card to send it.'
        }
        sending={plural(ready.length, 'answer')}
        problem={problem}
        canSend={canSend}
        waiting={undo.waiting}
        msLeft={undo.msLeft}
        busy={busy}
        label={ready.length > 1 ? `Send ${ready.length} answers` : 'Send'}
        onSend={send}
        onUndo={undo.undo}
        onSendNow={undo.sendNow}
      />
      )}
      {!finished && (
        <p className={s.more}>
          <Button variant="ghost" onClick={onDone}>
            Back to the list
          </Button>
        </p>
      )}
    </div>
  )
}

/** A card's state after its batch result. */
function resultState(st: CardState, r: DecisionAnswerBatchResult | undefined, sent: CardState['draft']): CardState {
  if (!r) return { ...st, sent, outcome: outcomeOf(problemDocOf(new Error('The batch reply had no result for this card.'))) }
  if (r.status >= 200 && r.status < 300 && r.ack) return { draft: st.draft, sent, ack: r.ack, ackAt: Date.now() }
  const p = r.problem ? ({ ...r.problem } as Parameters<typeof outcomeOf>[0]) : problemDocOf(new Error(`The server answered ${r.status}.`))
  return { ...st, sent, outcome: outcomeOf(p), ack: undefined }
}

/**
 * The whole question of each row the list cut to its 400 bytes (appendix
 * C2): a row whose question cannot be read cannot be triaged, so each cut
 * one is read once, with view=card, a few at a time, and one that says it
 * was redacted again after each redaction.
 */
function useWholeQuestions(rows: DecisionRow[]): Record<string, string> {
  const [got, setGot] = useState<Record<string, string>>({})
  const asked = useRef(new Set<string>())
  const mounted = useRef(true)
  useEffect(
    () => () => {
      mounted.current = false
    },
    [],
  )
  const redactions = useRedactions()
  const sig = rows
    .filter((r) => r.truncated)
    .map((r) => (r.redacted ? `${r.key}@${redactions}` : r.key))
    .join(',')
  useEffect(() => {
    const due = sig.split(',').filter((k) => k && !asked.current.has(k))
    for (const k of due) asked.current.add(k)
    const keys = due.map((k) => k.split('@')[0])
    // One read before the redaction is let go of, whatever its read again answers.
    setGot((g) => (keys.some((k) => k in g) ? Object.fromEntries(Object.entries(g).filter(([k]) => !keys.includes(k))) : g))
    let next = 0
    const one = async () => {
      while (next < keys.length) {
        const k = keys[next++]
        const q = await afterRedaction(() => getDecision(k, true)).then(
          (r) => r.decision.question,
          () => '',
        )
        if (mounted.current && q) setGot((g) => ({ ...g, [k]: q }))
      }
    }
    void Promise.all(Array.from({ length: 3 }, one))
  }, [sig])
  return got
}
