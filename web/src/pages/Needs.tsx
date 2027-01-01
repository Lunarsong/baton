// The Dashboard, at / (slice 2c plan, sections 0 and 6; needs.html and
// needs-phone.html; R464 and d15c): everything waiting on the viewer, in
// every workspace they are in. Start here, when one item stands out, sits
// above the rest with its one button (needs/StartHere.tsx). "Group by: kind
// · project" is the person's saved choice. By kind, the sections: Decide,
// Ratify, Approve, Answer, Unblock, Review and Check, each with its mark, its
// name and its count; by project, each project's rows under its name
// (needs/ProjectGroups.tsx). After a dashed divider, quieter, what does not
// wait on the viewer: the empty kinds as one line, then FYI. Rows are
// summaries that open their detail (pages/needs/rows.tsx). Five rows show, then every weigh-in past them, as the server
// sends them (R427), then Show n more in place for the rest. Check is
// acknowledged and FYI dismissed from the section's head, in order, taking
// the rows shown and never one past them (P-15). The switcher's workspace
// and the urgency narrow the rows, never the count, and a line says so.
// One event.list long-poll with addressed_to=me keeps it live. New rows
// appear at once when nothing would move under the pointer: the page shows
// no rows, the tab was hidden since the last read, or neither the pointer
// nor the focus is in the list and no row's action is in flight. They are
// marked new for a moment, in the accent's tint. Otherwise they wait behind
// "n new", the accent's pill beside Live (R175; C5, P-13). Its one primary
// button is Start here's (R464); with no Start here, the bar's count is the
// only fill on it (R92, R110).
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call, isAbort } from '../api/client'
import { needsKeys, needsSection, useNeeds, useNeedsCounts, useNeedsSection, type NeedsQuery } from '../api/queries'
import type { CheckRow, EnrolmentRequestRow, EnrolmentRequestView, FeedEvent, NeedsGet, NeedsSection, OwedRow } from '../api/types'
import { invalidate } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { Check, ChevronDown, ChevronUp, Eye, Fork, Info, Question, Shield, Unlock, ArrowRight, Chevron } from '../icons'
import { cx } from '../lib/cx'
import { stopOnPageHide, watchNetwork, type FeedStatus } from '../lib/feed'
import { useAtOnce, useFresh } from '../lib/atOnce'
import { lastWs } from '../lib/current'
import { guard } from '../lib/guard'
import { plural } from '../lib/format'
import { useNow, useQuery } from '../lib/hooks'
import { afterOf, changesCount, checkLineKey, checkMarker, elsewhereRow, fyiMarkers, owedId, SECTION_EMPTY, SECTION_NAMES, UNREAD_LINE, unreadOf, VERBS, type SectionName } from '../lib/needs'
import { ListFeed } from '../lib/listFeed'
import { saveView } from '../lib/saveView'
import { openEventStream, readEventList } from '../lib/stream'
import { useSession } from '../session'
import { Button } from '../ui/Button'
import { Count } from '../ui/Count'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { FeedButton } from '../ui/FeedButton'
import { LiveMark } from '../ui/LiveMark'
import { Select } from '../ui/Select'
import { Skeleton } from '../ui/Skeleton'
import { useToast } from '../ui/Toast'
import { useRequests } from './approve/requests'
import { ApproveSelected } from './needs/ApproveSelected'
import { useSaid } from './arcs/landing'
import { useWholeRequests } from './decide/ApproveTab'
import type { ApproveItem } from '../lib/approvals'
import { ArcRowSection, ArcRowSeen, CheckRowView, NeedsRowLines, OwedRowView, useKinds } from './needs/rows'
import { arcsByKey, emptyKindsWords, GROUPED, groupOf, sectionPlace, type NeedsGroup } from '../lib/needsGroup'
import { Chips } from '../ui/Chips'
import { ProjectGroups } from './needs/ProjectGroups'
import { StartHere } from './needs/StartHere'
import { InPlaceContext, QuestionsHeard, SentLineView, useInPlace, useInPlaceHost } from './needs/inPlace'
import { changesQuestions } from './ticket/Composer'
import { useLookAgain } from './needs/lookAgain'
import { QuietLine, QuietRows } from './needs/quiet'
import { type AutoSection, ReadingSection, REVIEW_PART, UnreadSection, useCheckPartReads, usePartReads } from './needs/Unread'
import s from './needs/Needs.module.css'
import { decisionsHref } from '../lib/dashboard'
import { DashTabs } from './dashboard/DashTabs'

const URGENCIES = ['urgent', 'high', 'normal', 'low'] as const
const quietAloneGuard = guard('ui_needs_quiet_alone', 'a Dashboard with no row of the viewer’s says nothing waits on them and drops the line of what waits on someone else, which they may approve')

/** Each section's mark, as needs.html draws it. */
const MARKS: Record<SectionName, ReactNode> = {
  decide: <Fork size={16} />,
  ratify: <Check size={16} />,
  approve: <Shield size={16} />,
  answer: <Question size={16} />,
  unblock: <Unlock size={16} />,
  review: <Eye size={16} />,
  check: <Eye size={16} />,
  fyi: <Info size={16} />,
}

/** What Review, Check and FYI hold, since their rules and actions differ. */
const WHAT: Partial<Record<SectionName, string>> = {
  review: 'Work in a review state that waits on you: yours or your role’s, and never your own work. Overdue first.',
  check: 'What a default or an agent you answer for did, oldest first. Each counts until you acknowledge it.',
  fyi: 'News about your work since you last looked. Not counted.',
}

/** Gives a section its head's height as drawn (--head-h), which its rows keep clear of on a phone. */
function headHeight(head: HTMLElement | null) {
  const sec = head?.parentElement
  if (!sec || typeof ResizeObserver === 'undefined') return
  const ro = new ResizeObserver(() => sec.style.setProperty('--head-h', `${head.offsetHeight}px`))
  ro.observe(head)
  return () => ro.disconnect()
}

const checkId = (r: CheckRow) => `${r.source}:${r.id}`

/** Every row id a read holds, by section. */
function rowIds(d: NeedsGet | undefined): Set<string> {
  const out = new Set<string>()
  for (const sec of d?.sections ?? []) {
    for (const r of sec.rows ?? []) out.add(owedId(r))
    for (const r of sec.checks ?? []) out.add(checkId(r))
  }
  return out
}

export function NeedsPage() {
  const [params, setQuery] = useQuery()
  const ws = params.get('ws') ?? ''
  const urgency = (params.get('urgency') ?? '') as NeedsQuery['urgency'] | ''
  const q: NeedsQuery = { workspace: ws || undefined, urgency: urgency || undefined }
  const read = useNeeds(q)
  const now = useNow(30_000)
  const { me, membership, refresh } = useSession()
  const toast = useToast()
  // Group by: kind (today's sections) or project, the person's saved
  // choice (R464, R469), shown at once and saved through me.update. Once
  // the session is read again the tab follows the saved choice, so one
  // made later on another device shows here too.
  const [chosen, setChosen] = useState<NeedsGroup>()
  const group = chosen ?? groupOf(me?.person.needs_group)
  async function chooseGroup(g: NeedsGroup) {
    const p = me?.person
    if (g === group || !p) return
    setChosen(g)
    try {
      await saveView(p, { needs_group: g })
      await refresh()
      // A choice made while this one saved stays shown until its own save is read.
      setChosen((c) => (c === g ? undefined : c))
    } catch {
      // The session read again: the saved grouping shows, and the next save has its version.
      setChosen(undefined)
      toast('The grouping could not be saved, so the saved one shows.', 'error')
      void refresh()
    }
  }
  // What is on screen: the read as it stood when shown. A later read the
  // feed brings shows at once when nothing would move under the pointer,
  // its new rows marked new; otherwise its new rows wait behind "n new"
  // (R175; C5).
  const [shown, setShown] = useState<NeedsGet>()
  const [fresh, setFresh] = useState(0)
  const shownRef = useRef<NeedsGet | undefined>(undefined)
  shownRef.current = shown
  const holdNext = useRef(false)
  const listEl = useRef<HTMLDivElement>(null)
  // A row opens in place (R471): which one, the Sent line, K, J and Escape.
  const inPlace = useInPlaceHost(listEl)
  // While a row's dialog is open the read stands still, so a row it drops
  // stays with what is typed in the dialog; the last read shows once it closes.
  const lastRead = useRef(read.data)
  if (!inPlace.held) lastRead.current = read.data
  const data = lastRead.current
  // While a row is open nothing moves under it (R175, R471): Start here
  // keeps the item it showed, and takes the read's once the row closes.
  const startShown = useRef<NeedsGet['start']>(undefined)
  if (!inPlace.ctx.open) startShown.current = shown?.start
  const atOnce = useAtOnce(() => [listEl.current])
  const { fresh: marked, arrived, mark } = useFresh()
  useEffect(() => {
    if (!data) return
    const before = shownRef.current
    if (before && holdNext.current) {
      holdNext.current = false
      const had = rowIds(before)
      const added = [...rowIds(data)].filter((id) => !had.has(id))
      if (added.length > 0) {
        const empty = had.size === 0 && !(before.sections ?? []).some((sec) => (sec.asked ?? []).length > 0)
        if (!atOnce(empty)) {
          setFresh(added.length)
          return
        }
        mark(added)
      }
    }
    setShown(data)
    setFresh(0)
  }, [data, atOnce, mark])
  // A new filter is a new list.
  useEffect(() => {
    setShown(undefined)
    setFresh(0)
  }, [ws, urgency])

  const showNew = () => {
    if (data) setShown(data)
    setFresh(0)
  }
  const reload = read.reload
  // What a row's own action did, when the row it was on leaves (a Check
  // line's Acknowledge, R403): said in the page's status region, cleared
  // first, so two lines of the same words are each said (useSaid).
  const [said, say] = useSaid()
  // The sections Acknowledge emptied on this page: each keeps its line in the quiet tail, saying what was done.
  const [kept, setKept] = useState<ReadonlySet<SectionName>>(() => new Set())
  const changed = useCallback(
    (words?: string) => {
      invalidate(needsKeys.all)
      if (words) say(words)
    },
    [say],
  )

  // The live feed: one stream of what is addressed to me, from the heads the
  // read saw, falling back to event.list's long-poll (ruling 14).
  const [status, setStatus] = useState<FeedStatus>({ state: 'connecting' })
  // What comes by time has no event: the page looks for it when the bar's counts say to, as it does for news.
  useLookAgain(useNeedsCounts(), () => {
    holdNext.current = true
    void reload()
    invalidate(needsKeys.counts)
  })
  // You asked as one Retry read it, when the whole read left it out: Decide
  // and Answer each show their own part (R250).
  const [askedAgain, setAskedAgain] = useState<OwedRow[]>()
  const heads = afterOf(shown?.heads)
  const started = useRef(false)
  const [asksHeard, setAsksHeard] = useState<ReadonlyMap<string, number>>(new Map())
  useEffect(() => {
    if (!shown || started.current) return
    started.current = true
    // The app bar hears each batch after this page does, and reads the count
    // for one that can change it; the page reads it for any other.
    const heard = (es: readonly FeedEvent[]) => {
      const asks = es.filter(changesQuestions)
      if (asks.length > 0) setAsksHeard((was) => new Map([...was, ...asks.flatMap((e) => (e.tickets ?? []).map((k) => [k, e.seq] as const))]))
      holdNext.current = true
      void reload()
      if (!es.some((e) => changesCount(e.type))) invalidate(needsKeys.counts)
    }
    const feed = new ListFeed({
      after: afterOf(shown.heads),
      read: (after, signal, short) => readEventList(after, short, { limit: 50, addressed_to: 'me' }, signal),
      open: (after, resume, signal) => openEventStream(after, resume, { limit: 50, addressed_to: 'me' }, signal),
      onEvents: heard,
      onReset: () => heard([]),
      onStatus: setStatus,
      fatal: (e) => !isAbort(e) && e instanceof ApiError && e.status === 401,
    })
    void feed.run()
    const unwatch = watchNetwork(feed)
    const off = stopOnPageHide(feed)
    return () => {
      unwatch()
      off()
      feed.stop()
      started.current = false
    }
    // The feed starts once, at the heads of the first read shown.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [heads !== ''])

  const sections = useMemo(() => new Map((shown?.sections ?? []).map((sec) => [sec.section, sec])), [shown])
  // The read's projects and efforts, for each row's project and type lines (R465, R472).
  const arcs = useMemo(() => arcsByKey(shown?.arcs), [shown])
  const kindLines = useMemo(() => ({ arcs, group: 'kind' as const }), [arcs])
  const wss = useMemo(() => {
    const set = new Set<string>()
    for (const sec of shown?.sections ?? []) for (const r of [...(sec.rows ?? []), ...(sec.asked ?? [])]) if (r.workspace) set.add(r.workspace)
    return [...set].sort()
  }, [shown])
  const kindOf = useKinds(wss)
  // A request's words come from the requests read, as Team's rows' do.
  const hasRequests = (shown?.sections ?? []).some((sec) => (sec.rows ?? []).some((r) => r.kind === 'enrolment_request'))
  const requests = useRequests(hasRequests)
  // An arc's row under Approve: the list says the arc's tickets' updates stay on its page (needs-me-phone.html).
  const [hasArcRows, setArcRows] = useState(false)
  const arcSeen = useCallback(() => setArcRows(true), [])
  const requestOf = useMemo(() => {
    const by = new Map((requests.data?.requests ?? []).map((r) => [r.id, r]))
    return (id: string | undefined) => (id ? by.get(id) : undefined)
  }, [requests.data])
  // Each request whole, for the role it asks in each workspace, as the Approve tab reads them.
  const wholes = useWholeRequests(useMemo(() => (requests.data?.requests ?? []).map((r): ApproveItem => ({ kind: 'request', id: r.id, expires_at: r.expires_at, row: r })), [requests.data]))
  const wholeOf = useCallback((id: string | undefined) => (id ? wholes[id] : undefined), [wholes])

  const counts = shown?.counts
  const filtered = !!ws || !!urgency
  const filterWords = [urgency ? (urgency === 'urgent' || urgency === 'high' ? urgency : urgency) : '', ws ? `in ${membership(ws)?.name ?? ws}` : ''].filter(Boolean).join(' ')
  // A section a busy server left unread is not "nothing": it shows its line and Retry (R225).
  const unread = unreadOf(shown?.unread)
  // What Retry read of You asked holds only while the page still leaves it
  // out: a read that brings it, or a new filter, drops it, so a later busy
  // spell never shows those old rows.
  const askedOut = unread.has('asked')
  useEffect(() => {
    if (!askedOut) setAskedAgain(undefined)
  }, [askedOut])
  // Check and FYI, one part on the server, are read again by one chain of
  // automatic reads, and Review, another, by one of its own; each read is a
  // single request with the longer time a busy server needs: the chains are
  // their own back-off.
  const readAlone = (section: AutoSection) => needsSection({ ...q, section, limit: section === 'fyi' ? 10 : 5 }, { once: true, long: true })
  const checkRead = useCheckPartReads(unread, readAlone)
  const reviewRead = usePartReads(REVIEW_PART, unread, readAlone)
  const auto = (name: SectionName): { state?: 'reading' | 'failed'; again?: NeedsSection } => {
    if (name === 'review') return { state: reviewRead.state, again: reviewRead.again.review }
    return name === 'check' || name === 'fyi' ? { state: checkRead.state, again: checkRead.again[name] } : {}
  }
  // What waits on someone else and the viewer may give too keeps its quiet line under the empty page's words, as beside rows (BAT-245).
  const others = quietAloneGuard.off() ? [] : GROUPED.filter((name) => !!sections.get(name)?.others)
  const nothing = counts && counts.total === 0 && counts.fyi === 0 && counts.asked === 0 && counts.check === 0 && unread.size === 0

  const head = (
    <div className={s.head}>
      <h1 className={s.h1} tabIndex={-1}>
        Dashboard
      </h1>
      <LiveMark status={status} now={now} failed={!!read.error && !read.data} />
      {fresh > 0 && (
        <FeedButton news className={s.fresh} icon={<ChevronUp size={14} />} onClick={showNew} data-testid="needs-new">
          {fresh} new
        </FeedButton>
      )}
      {/* How many rows appeared at once, said once to a screen reader. */}
      <span className="sr-only" aria-live="polite" data-testid="needs-arrived">
        {arrived > 0 ? `${plural(arrived, 'new row')} shown` : ''}
      </span>
      <span className="sr-only" role="status" data-testid="needs-said">
        {said}
      </span>
      <span className={s.spacer} />
      {!nothing && (
        <span className={s.groupBy} data-testid="needs-group-by">
          <span aria-hidden="true">Group by</span>
          <Chips label="Group by" value={group} onChange={(id) => void chooseGroup(id as NeedsGroup)} chips={[{ id: 'kind', label: 'Kind' }, { id: 'project', label: 'Project' }]} testid="needs-group" />
        </span>
      )}
      {!nothing && (
        <Select
          label="Urgency"
          hideLabel
          className={s.urgency}
          value={urgency}
          onChange={(e) => setQuery({ urgency: e.target.value })}
          options={[{ value: '', label: 'Any urgency' }, ...URGENCIES.map((u) => ({ value: u, label: u }))]}
          data-testid="needs-urgency"
        />
      )}
    </div>
  )

  if (read.error && !read.data) {
    return (
      <Page docTitle="Dashboard">
        {head}
        <ErrorState inline error={read.error} what="What waits on you" title="What waits on you could not be read." onRetry={() => reload()} />
      </Page>
    )
  }
  if (!shown) {
    return (
      <Page docTitle="Dashboard">
        {head}
        <Skeleton kind="rows" what="Loading what waits on you" />
      </Page>
    )
  }
  const board = ws || lastWs(me?.person.handle) || me?.memberships[0]?.workspace
  const start = startShown.current
  // Its row comes off its section only while the read still has it.
  const startRow = start && (owedId(start.row) === (shown.start && owedId(shown.start.row)) || rowIds(shown).has(owedId(start.row))) ? start.row : undefined
  const view =(name: SectionName, o: { quiet?: boolean; grouped?: boolean } = {}) => (
    <SectionView
      key={name}
      name={name}
      sec={sections.get(name)!}
      unread={unread.has(name)}
      readAgain={auto(name).again}
      reading={auto(name).state === 'reading'}
      askedUnread={(name === 'decide' || name === 'answer') && unread.has('asked')}
      askedAgain={askedAgain}
      onAskedAgain={setAskedAgain}
      q={q}
      now={now}
      kindOf={kindOf}
      requestOf={requestOf}
      wholeOf={wholeOf}
      filtered={filtered}
      filterWords={filterWords}
      fresh={marked}
      onChanged={changed}
      onClear={() => setQuery({ ws: '', urgency: '' })}
      start={startRow?.section === name ? startRow : undefined}
      quiet={o.quiet}
      grouped={o.grouped}
      onEmptied={() => setKept((k) => new Set(k).add(name))}
    />
  )
  // Where each section goes (R464, d15c): by kind, a section with rows
  // stays in today's order; an empty one is a word in the quiet tail's line,
  // or its own line there when it carries more. By project, the rows go to
  // their projects, and a section's own line stays in the tail for what it
  // carries besides them: You asked, what waits on someone else, Acknowledge.
  const layout = { main: [] as SectionName[], tail: [] as SectionName[], empty: [] as SectionName[], grouped: new Set<SectionName>() }
  for (const name of GROUPED) {
    const sec = sections.get(name)
    if (!sec) continue
    const askedUnread = (name === 'decide' || name === 'answer') && unread.has('asked')
    const place = sectionPlace(sec, { unread: unread.has(name), askedUnread, filtered, start: startRow, kept: kept.has(name) })
    if (place === 'line') layout.empty.push(name)
    else if (place === 'tail') layout.tail.push(name)
    else if (place === 'main' && (group === 'kind' || unread.has(name))) layout.main.push(name)
    else if (place === 'main') {
      const rowsIn = (sec.rows ?? []).some((r) => !startRow || owedId(r) !== owedId(startRow)) || (sec.checks ?? []).length > 0 || sec.more > 0
      const carries = (sec.asked ?? []).length > 0 || !!sec.others || askedUnread || (name === 'check' && (sec.checks ?? []).length > 0)
      if (!rowsIn || carries) layout.tail.push(name)
      if (rowsIn) layout.grouped.add(name)
    }
  }
  // The rows held or just sent that this read still lists, in the tab's count no more than in their sections'.
  const heldRows = [...rowIds(shown)].filter((x) => inPlace.ctx.leaving.has(x)).length
  const tailWords = emptyKindsWords(layout.empty, (sections.get('fyi')?.checks ?? []).length > 0)
  return (
    <Page docTitle="Dashboard" testid="needs">
      {head}
      <DashTabs current="waiting" waiting={counts && heldRows > 0 ? counts.total - heldRows : undefined} />
      <ProblemNotice error={read.error} />
      {/* Over the list, and over the empty page once the last row has gone. */}
      {nothing && <SentLineView line={inPlace.line} said={inPlace.said} />}
      {nothing ? (
        <>
          <EmptyState title="Nothing waits on you." testid="needs-nothing">
            <p>New work shows here as it arrives, and the count in the bar says when.</p>
            <p>
              {board && (
                <>
                  <Link to={`/w/${board}/board`}>Open a board</Link> ·{' '}
                </>
              )}
              <Link to="/workspaces">Your workspaces</Link>
            </p>
          </EmptyState>
          {others.length > 0 && (
            <div className={s.quietAlone} data-testid="needs-quiet-alone">
              <InPlaceContext.Provider value={inPlace.ctx}>
                <NeedsRowLines.Provider value={kindLines}>{others.map((name) => view(name, { quiet: true }))}</NeedsRowLines.Provider>
              </InPlaceContext.Provider>
            </div>
          )}
        </>
      ) : (
        <>
          {filtered ? (
            <p className={s.filterNote} data-testid="needs-filter-note">
              Showing {filterWords || 'what matches'}. The count in the bar counts everything that waits on you.
            </p>
          ) : (
            <p className={s.explain}>
              <Info size={16} />
              {/* A phone keeps the shorter line needs-phone.html draws. */}
              <span>
                Everything waiting on you, in every workspace you are in. Overdue first<span className={s.wideOnly}>; each row opens what it needs</span>.
              </span>
            </p>
          )}
          <SentLineView line={inPlace.line} said={inPlace.said} />
          {/* The list: where the pointer and the focus hold new rows back. */}
          <div ref={listEl} data-testid="needs-list">
            <InPlaceContext.Provider value={inPlace.ctx}>
            <QuestionsHeard.Provider value={asksHeard}>
            <ArcRowSeen.Provider value={arcSeen}>
              <NeedsRowLines.Provider value={kindLines}>
                {start && <StartHere start={start} now={now} kindOf={kindOf} fresh={marked.has(owedId(start.row))} onChanged={changed} />}
                {/* One list of keyed parts, so a section keeps its state when it moves between the main part and the tail. */}
                {[
                  ...layout.main.map((name) => view(name)),
                  group === 'project' && <ProjectGroups key="groups" sections={shown.sections ?? []} arcs={arcs} start={start} q={q} now={now} kindOf={kindOf} requestOf={requestOf} wholeOf={wholeOf} fresh={marked} onChanged={changed} />,
                  <div key="tail" className={s.tail} data-testid="needs-tail">
                    {tailWords && (
                      <p className={s.tailLine} data-testid="needs-empty-kinds">
                        <b>Not waiting on you.</b> {tailWords}
                      </p>
                    )}
                  </div>,
                  ...layout.tail.map((name) => view(name, { quiet: true, grouped: group === 'project' && layout.grouped.has(name) })),
                  sections.has('fyi') && view('fyi', { quiet: true }),
                ]}
              </NeedsRowLines.Provider>
            </ArcRowSeen.Provider>
            </QuestionsHeard.Provider>
            </InPlaceContext.Provider>
          </div>
          {hasArcRows && (
            <p className={s.explain} data-testid="needs-arc-foot">
              <Info size={16} />
              <span>Updates from the tickets under these projects stay on each project’s page.</span>
            </p>
          )}
        </>
      )}
    </Page>
  )
}

/**
 * One section: its head (mark, name, count, its one quiet link or button),
 * its rows, and the rest in place. A section a busy server left unread is
 * one line with Retry, which reads that section alone (R225); so is You
 * asked, once, under Answer, where questions show (R250).
 */
function SectionView({
  name,
  sec: read,
  unread,
  readAgain,
  reading,
  askedUnread,
  askedAgain,
  onAskedAgain,
  q,
  now,
  kindOf,
  requestOf,
  wholeOf,
  filtered,
  filterWords,
  fresh,
  onChanged,
  onClear,
  start,
  quiet,
  grouped,
  onEmptied,
}: {
  name: SectionName
  sec: NeedsSection
  /** Acknowledge emptied the section: the page keeps its line in the quiet tail. */
  onEmptied?: () => void
  /** Start here's row, when it is this section's: drawn once, on its card, and not counted here. */
  start?: OwedRow
  /** In the quiet tail, after the work. */
  quiet?: boolean
  /** By project: the rows are drawn in their projects; the section keeps its line for what it carries besides them. */
  grouped?: boolean
  /** The read left this section out: the server was busy. */
  unread: boolean
  /** Check or FYI as the page's automatic reads read it again. */
  readAgain?: NeedsSection
  /** Those reads still run: the section shows as loading, not yet as the warning. */
  reading: boolean
  /** Decide and Answer: the read left You asked out. */
  askedUnread: boolean
  /** You asked as Answer's Retry read it; each section shows its own part. */
  askedAgain: OwedRow[] | undefined
  onAskedAgain: (rows: OwedRow[]) => void
  q: NeedsQuery
  now: number
  kindOf: (h: string) => ReturnType<ReturnType<typeof useKinds>>
  requestOf: (id: string | undefined) => EnrolmentRequestRow | undefined
  wholeOf: (id: string | undefined) => EnrolmentRequestView | undefined
  filtered: boolean
  filterWords: string
  /** The rows that appeared at once, marked new for a moment. */
  fresh: ReadonlySet<string>
  onChanged: (said?: string) => void
  onClear: () => void
}) {
  // What Retry read: the section alone; You asked's is the page's. Before
  // Retry, what the page's automatic reads read. Each spell the section is
  // unread is its own: a page read that reads it drops what Retry read, and
  // what a Retry still running brings back after.
  const [retried, setAgain] = useState<NeedsSection>()
  const spell = useRef(0)
  useEffect(() => {
    spell.current++
    if (!unread) setAgain(undefined)
  }, [unread])
  const again = retried ?? readAgain
  const sec = unread && again ? again : read
  const isCheck = name === 'check' || name === 'fyi'
  const [rest, setRest] = useState<{ rows: OwedRow[]; checks: CheckRow[] }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [done, setDone] = useState<string>()
  const [askedOpen, setAskedOpen] = useState<boolean>()
  // Approve's quiet line opened in place (R406).
  const [quietOpen, setQuietOpen] = useState(false)
  const quietRows = name === 'approve' && <QuietRows open={quietOpen} now={now} kindOf={kindOf} onChanged={onChanged} />
  const toast = useToast()
  const startId = start ? owedId(start) : undefined
  const rows = (rest ? rest.rows : (sec.rows ?? [])).filter((r) => owedId(r) !== startId)
  // Start here's row past the first page is still in more.
  const beyond = startId && !(sec.rows ?? []).some((r) => owedId(r) === startId) ? 1 : 0
  // A row whose answer is held or just sent is off the list (R471), so it is
  // in no count; it stays mounted, and Undo or a refusal brings both back.
  const ip = useInPlace()
  const here = rows.filter((r) => !ip?.leaving.has(owedId(r)))
  const count = sec.count - (startId ? 1 : 0) - (rows.length - here.length)
  // An arc row's place is in the section's whole order, of its count as the
  // head shows it: unfiltered, the rows shown lead that order (Show more
  // reads it from the start); under a filter, the whole section's read.
  const whole = useNeedsSection(filtered && name === 'approve' ? 'approve' : null).data
  const order = filtered && name === 'approve' ? (whole?.rows ?? []) : rows
  const allChecks = rest ? rest.checks : (sec.checks ?? [])
  const checks = allChecks.filter((r) => !elsewhereRow(r))
  const elsewhere = allChecks.length - checks.length
  const listed = grouped ? 0 : isCheck ? allChecks.length : rows.length
  const more = rest || grouped ? 0 : Math.max(0, sec.more - beyond)
  // You asked: decisions under Decide, questions under Answer (ask-choices.html
  // question 1 B); Answer's one Retry reads both, and each section shows its own.
  const asked = name !== 'decide' && name !== 'answer' ? [] : askedUnread ? (askedAgain ?? []).filter((r) => (r.kind === 'question') === (name === 'answer')) : (sec.asked ?? [])
  // An answered question counts until the asker acts (R241): the fold says
  // so, and starts open.
  const answers = asked.filter((r) => r.kind === 'question' && r.state === 'answered').length
  const id = `needs-${name}`

  // Retry reads the one part the busy server left out, as many rows as the
  // whole read shows; the rest come with Show more.
  async function retry(part: 'section' | 'asked') {
    setBusy(true)
    setError(undefined)
    try {
      if (part === 'asked') {
        // As many as the whole read shows: 5 under Decide and 5 under Answer.
        const got = await needsSection({ ...q, section: 'asked', limit: 10 })
        onAskedAgain(got?.rows ?? [])
      } else {
        const mine = spell.current
        const got = await needsSection({ ...q, section: name, limit: name === 'fyi' ? 10 : 5 })
        if (got && spell.current === mine) setAgain(got)
      }
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  const retryButton = (part: 'section' | 'asked') => (
    <Button variant="link" size="sm" className={s.endBtn} busy={busy} onClick={() => void retry(part)} data-testid={part === 'asked' ? 'needs-asked-retry' : 'needs-retry'}>
      Retry
    </Button>
  )
  // One Retry, under Answer, where questions show; Decide draws none (R250).
  const askedLine = name === 'answer' && askedUnread && !askedAgain && (
    <p className={s.askedBusy} data-testid="needs-asked-unread">
      <b>You asked</b>
      {UNREAD_LINE}
      {retryButton('asked')}
    </p>
  )
  const open = askedOpen ?? answers > 0
  const fold = asked.length > 0 && (
    <>
      <button type="button" className={s.askedFold} aria-expanded={open} aria-controls={`${id}-asked`} onClick={() => setAskedOpen(!open)} data-testid="needs-asked">
        <Chevron size={14} />
        You asked <Count n={asked.length} tone={answers > 0 ? 'waiting' : 'quiet'} /> · {answers > 0 ? 'counted until you act' : 'not counted'}
      </button>
      {open && (
        <div className={cx(s.panel, s.asked)} id={`${id}-asked`}>
          <ul className={s.rows} aria-label={name === 'answer' ? 'Questions you asked of someone else' : 'Decisions you asked of someone else'}>
            {asked.map((r) => (
              <OwedRowView key={owedId(r)} r={r} now={now} kindOf={kindOf} onChanged={onChanged} testid="needs-asked-row" asked />
            ))}
          </ul>
        </div>
      )}
    </>
  )

  if (unread && !again) {
    return (
      <section className={cx(s.sec, s.collapsed)} aria-labelledby={`${id}-name`} data-testid="needs-section" data-section={name} data-unread="true">
        {/* Read again alone after 2 s, 5 s and 15 s, loading meanwhile; the warning and Retry once those reads failed. */}
        {reading ? (
          <ReadingSection nameId={`${id}-name`} name={SECTION_NAMES[name]} mark={MARKS[name]} />
        ) : (
          <UnreadSection nameId={`${id}-name`} name={SECTION_NAMES[name]} mark={MARKS[name]} busy={busy} onRetry={() => void retry('section')} />
        )}
        <ProblemNotice error={error} />
      </section>
    )
  }

  async function showMore() {
    setBusy(true)
    setError(undefined)
    try {
      const got: { rows: OwedRow[]; checks: CheckRow[] } = { rows: [], checks: [] }
      let cursor: string | undefined
      for (let i = 0; i < 10; i++) {
        const page = await needsSection({ ...q, section: name, limit: 50, cursor })
        got.rows.push(...(page?.rows ?? []))
        got.checks.push(...(page?.checks ?? []))
        cursor = page?.next_cursor
        if (!cursor) break
      }
      setRest(got)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  // Acknowledge these n, Dismiss these n: the marker moves past the last
  // row shown, never one past it (P-15); the count line for a workspace the
  // viewer is not in is a row shown (DC-G1).
  async function moveMarker() {
    setBusy(true)
    setError(undefined)
    try {
      let words: string
      if (name === 'check') {
        const m = checkMarker(allChecks)
        if (m) await call(() => api.POST('/v1/read-markers', { body: { scope: 'check', at: m.at, id: m.id } }))
        words = `Nothing to check. You acknowledged ${allChecks.length === 1 ? 'one' : allChecks.length} just now.`
      } else {
        for (const m of fyiMarkers(allChecks)) await call(() => api.POST('/v1/read-markers', { body: { scope: 'fyi', workspace: m.workspace, seq: m.seq } }))
        words = `Nothing new since you last looked. You dismissed ${allChecks.length === 1 ? 'one' : allChecks.length} just now.`
      }
      setDone(words)
      setRest(undefined)
      // The emptied section keeps its own line in the quiet tail, whose status says the words.
      onEmptied?.()
      onChanged()
    } catch (e) {
      setError(e)
      toast(name === 'check' ? 'Check could not be acknowledged.' : 'FYI could not be dismissed.', 'error')
    } finally {
      setBusy(false)
    }
  }

  // Empty: one line. A filter that empties a counted section says how many
  // others wait. Answer with only You asked is that line, then the fold
  // (ask-choices.html question 1 B).
  if (listed === 0 && (asked.length === 0 || name === 'answer')) {
    const others = !grouped && filtered && count > 0 ? count : 0
    return (
      <section className={cx(s.sec, s.collapsed, quiet && s.quietSec)} aria-labelledby={`${id}-name`} data-testid="needs-section" data-section={name} data-count={count} data-empty={grouped ? undefined : 'true'} data-grouped={grouped ? 'true' : undefined}>
        <p className={s.empty} role={done ? 'status' : undefined}>
          <span className={s.mark}>{MARKS[name]}</span>
          <b id={`${id}-name`}>{SECTION_NAMES[name]}</b>
          {grouped ? (
            <>
              {done}
              {isCheck && allChecks.length > 0 && (
                <Button size="sm" variant="secondary" className={s.endBtn} busy={busy} onClick={() => void moveMarker()} data-testid="needs-acknowledge">
                  Acknowledge {allChecks.length === 1 ? 'this one' : `these ${allChecks.length}`}
                </Button>
              )}
            </>
          ) : others > 0 ? (
            <>
              None {filterWords || 'matching'} here. {others} {others === 1 ? 'other waits' : 'others wait'}.
              <Button variant="link" size="sm" className={s.endBtn} onClick={onClear}>
                Show all
              </Button>
            </>
          ) : (
            (done ?? SECTION_EMPTY[name])
          )}
          {!others && <QuietLine sec={sec} inline open={quietOpen} onToggle={() => setQuietOpen(!quietOpen)} />}
          {name === 'decide' && !others && (
            <Link to={decisionsHref('?tab=decided')} className={s.endLink}>
              Decided <ArrowRight size={14} />
            </Link>
          )}
        </p>
        {!others && quietRows}
        {askedLine}
        {askedLine && <ProblemNotice error={error} />}
        {fold}
      </section>
    )
  }

  const tone = name === 'fyi' ? 'quiet' : 'waiting'
  // Nothing left but the held rows: out of sight with them.
  const emptied = here.length < rows.length && count === 0 && asked.length === 0 && !sec.others && !askedLine && !error
  return (
    <section hidden={emptied || undefined} className={cx(s.sec, quiet && s.quietSec)} aria-labelledby={`${id}-name`} data-testid="needs-section" data-section={name} data-count={count}>
      <div className={s.secHead} ref={headHeight}>
        <span className={s.mark}>{MARKS[name]}</span>
        <h2 className={s.h2} id={`${id}-name`} aria-label={`${SECTION_NAMES[name]}, ${count}`}>
          {SECTION_NAMES[name]}
        </h2>
        <Count n={count} tone={tone} testid="needs-section-count" aria-hidden="true" />
        {name === 'decide' && (
          <Link to={decisionsHref()} className={s.end}>
            All decisions
            <ArrowRight size={14} />
          </Link>
        )}
        {isCheck && allChecks.length > 0 && (
          <Button size="sm" variant={name === 'fyi' ? 'ghost' : 'secondary'} className={s.endBtn} busy={busy} onClick={() => void moveMarker()} data-testid={name === 'check' ? 'needs-acknowledge' : 'needs-dismiss'}>
            {name === 'check' ? 'Acknowledge' : 'Dismiss'} {allChecks.length === 1 ? 'this one' : `these ${allChecks.length}`}
          </Button>
        )}
        {WHAT[name] && <span className={s.what}>{WHAT[name]}</span>}
      </div>
      <ProblemNotice error={error} />
      {listed > 0 && (
        <div className={s.panel}>
          <ApproveSelected
            rows={name === 'approve' ? here : []}
            folded={more > 0}
            q={q}
            onChanged={() => {
              // The rows Show more read are read again from the first page.
              setRest(undefined)
              onChanged()
            }}
          >
          <ul className={s.rows} aria-label={SECTION_NAMES[name]}>
            {/* An arc row's place in its section, carried to the arc's page (plan-review-phone.html:188). */}
            <ArcRowSection.Provider value={name === 'fyi' || isCheck ? undefined : { words: VERBS[name], ids: order.map(owedId).filter((x) => !ip?.leaving.has(x)), of: count }}>
            {isCheck ?checks.map((r) => <CheckRowView key={checkLineKey(r)} r={r} now={now} fresh={fresh.has(checkId(r))} testid={name === 'fyi' ? 'needs-fyi-row' : 'needs-check-row'} onChanged={onChanged} />) : rows.map((r) => <OwedRowView key={owedId(r)} r={r} now={now} fresh={fresh.has(owedId(r))} kindOf={kindOf} onChanged={onChanged} request={r.kind === 'enrolment_request' ? requestOf(r.object) : undefined} requestWhole={r.kind === 'enrolment_request' ? wholeOf(r.object) : undefined} />)}
            </ArcRowSection.Provider>
          </ul>
          </ApproveSelected>
          {elsewhere > 0 && (
            <p className={cx(s.foot, s.muted)} data-testid="needs-elsewhere">
              And {elsewhere} in {elsewhere === 1 ? 'a workspace' : 'workspaces'} you are not in: counted, and acknowledged with these.
            </p>
          )}
          {more > 0 && (
            <p className={s.foot}>
              {filtered && <span className={s.muted}>{more} others wait.</span>}
              <Button variant="link" size="sm" busy={busy} icon={<ChevronDown size={14} />} onClick={() => void showMore()} data-testid="needs-more">
                Show {more} more
              </Button>
            </p>
          )}
          {filtered && !more && sec.count > listed && (
            <p className={s.foot}>
              <span className={s.muted}>
                {sec.count - listed} {sec.count - listed === 1 ? 'other waits' : 'others wait'}.
              </span>
              <Button variant="link" size="sm" onClick={onClear}>
                Show all
              </Button>
            </p>
          )}
        </div>
      )}
      <QuietLine sec={sec} open={quietOpen} onToggle={() => setQuietOpen(!quietOpen)} />
      {quietRows}
      {askedLine}
      {fold}
    </section>
  )
}
