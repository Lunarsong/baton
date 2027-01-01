// The ticket page as ticket.html draws it (the owner's report F3; slice 2a
// plan, section 6): breadcrumbs, the title with its actions and the facts
// in groups; when the ticket waits on the viewer's approval, the call to
// give it (report F4); then two columns: the summary and the activity (a
// timeline with the composer as its last item, and the ticket's history
// folded under it), and a side column of Decisions, At a glance and
// Details, which stays in view while it fits. Below 1,000 pixels the
// panels stack: summary, decisions, at a glance, activity, details,
// history. Everything stays live from one long-poll on the ticket's events: the panels and history update in place, new entries
// wait behind "n new entries", and a summary changed while it is being
// edited is said at once. The summary, side and activity components read
// nothing from the route, so the in-place ticket panel reuses them.
import { Fragment, useCallback, useContext, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { getEntry, keys, openQuestions, useConfig, useMembers, useTicket } from '../api/queries'
import type { Config, EntryRow, EntryView, FeedEvent, OwedRow, TicketView } from '../api/types'
import { heardOf, invalidate, TRUST_FEED } from '../api/useApi'
import { archivedTitle, useArchivedHere } from '../components/Archived'
import { useArcPage } from '../components/arcPage'
import { CheckList } from '../components/CheckList'
import { FieldInput } from '../components/FieldInputs'
import { Markdown } from '../components/Markdown'
import { useMoveFlow, type MoveSubject } from '../components/MoveFlow'
import { ProblemNotice } from '../components/ProblemNotice'
import { defaultAddressee } from '../lib/addressees'
import { AskContext } from '../lib/ask'
import { approvalMoves, approvalOwedWords, UNREAD } from '../lib/approvalCall'
import { approvalWait, openAction, type ReviewFrom } from '../lib/review'
import { wsOfTicket } from '../lib/current'
import { describeEvent, eventProposal, pendingGuards, skippedWaits, summaryChanges } from '../lib/events'
import { Feed, stopOnPageHide, watchNetwork, type FeedStatus } from '../lib/feed'
import { actorDetail, actorLine, actorShort, ago, dateTime, plural } from '../lib/format'
import { entryName } from '../lib/entries'
import { useMedia, useNow, usePhone } from '../lib/hooks'
import { conflictText, pendingText } from '../lib/problem'
import { useShortcuts } from '../lib/shortcuts'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { fieldsMissingWords, lastRemap } from '../lib/fieldsMissing'
import { emptyInput, fieldSpec, inputValue, states, stateLabel, valueText, type FieldInput as Value, type TableRows } from '../lib/workflow'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { Select } from '../ui/Select'
import { Skeleton } from '../ui/Skeleton'
import { ErrorState } from '../ui/ErrorState'
import { Dialog } from '../ui/Dialog'
import { Disclosure } from '../ui/Disclosure'
import { FieldText } from '../ui/FieldText'
import { LineField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import { memberGroups } from '../ui/picker/groups'
import { GroupedPicker } from '../ui/picker/Picker'
import f from './Forms.module.css'
import { AskedActions, askedReply, entryTarget, readAnswer, replyStart, useAskedHere } from './needs/asked'
import { AskedBars } from './ticket/AskedBar'
import { ApprovalCall } from './ticket/ApprovalCall'
import { changesQuestions, Composer, InlineComposer, useQuestionsToMe, type ComposerStart, type InlineComposerHandle } from './ticket/Composer'
import { entryCounts } from './ticket/counts'
import { AddItemDialog, AddLinkDialog, AddWaitDialog } from './ticket/AddDialogs'
import { DecisionsBlock, InPlaceCard, useDecisionsWaitingOnMe } from './ticket/DecisionsBlock'
import { ItemsBlock, itemsKey } from './ticket/ItemsBlock'
import { LinksLine } from './ticket/LinksLine'
import { ProposedBy } from './ticket/ProposedBy'
import { WaitsBlock } from './ticket/WaitsBlock'
import { EntryMenu } from './ticket/EntryMenu'
import { ProgressPanel } from './ticket/ProgressPanel'
import { DetailsPanel, TicketGlance } from './ticket/SidePanels'
import { Gallery, galleryKey } from './ticket/Gallery'
import { PagesPanel } from './ticket/PagesPanel'
import { DuplicateBanner, mergeable } from './ticket/Merge'
import { ranksOf, SimilarSection } from './ticket/SimilarSection'
import { Stream, type EntryMoveStart, type StreamHandle } from './ticket/Stream'
import { SummaryEditor } from './ticket/SummaryEditor'
import { ReadyLine } from './ticket/Handoff'
import { claimKey, HoldLine, useClaim } from './ticket/HoldLine'
import { SummaryPanel } from './ticket/SummaryPanel'
import { ApprovedByReview } from './ticket/ApprovedByReview'
import { planPlaceOf } from './ticket/FromPlan'
import { moveIsPrimary, TicketHeader } from './ticket/TicketHeader'
import { ArcCall, ArcDecisionCall, ArcDropDialog, ArcOutsideNow, useBuiltMove } from './arcs/ArcActions'
import { STORY_TYPES } from '../lib/arcStory'
import { useArcMoves } from './arcs/ArcMoves'
import { ArcNews, useArcNews } from './arcs/ArcNews'
import { rememberPlace } from '../lib/holdPlace'
import { ArcBrief, ArcDecisionsNone, ArcGoing, ArcMore, ArcPlan, ArcReadAgain, ArcStrip, ArcSummary, useArcSteps } from './arcs/ArcPage'
import { ArcDroppedBand } from './arcs/ArcRestore'
import { landOnStep, useFlowLanding } from './arcs/landing'
import { ArcPictures, namesPictures, picturesKey } from './arcs/ArcPictures'
import { quietShows } from '../lib/claims'
import { arcsLevel, arcWorkflowOf, hasBuilt } from '../lib/arcs'
import { arcPickTargets, dropTarget, moveOnLine } from '../lib/arcActions'
import { useArcLook, useShownSince } from './arcs/data'
import { arcPhase, decisionKeys, decisionsFact, planApproval, stateWords, waitsFact } from '../lib/arcPage'
import { blockRows } from '../lib/decisions'
import { needsPlace } from '../lib/arcNeeds'
import s from './Ticket.module.css'
import { RedactedUnder } from '../components/RedactedUnder'
import { afterRedaction, overRedacted, REDACTED, redactedUnder, saidRedacted, useOnRedaction } from '../lib/redacted'
import { setTitle } from '../lib/title'

/**
 * An arc's claim line and Progress panel, drawn while someone holds it (R309); an arc nobody holds shows neither.
 * Its line, which gives now, is drawn too while the arc is quiet (BAT-281), as the server says it is, never for one
 * being built.
 */
function ArcHeld({ ticket, now, children }: { ticket: string; now?: number; children: ReactNode }) {
  const c = useClaim(ticket).data
  return c?.active || (now !== undefined && quietShows(c?.quiet, now)) ? children : null
}

/** A corrected question read by a link, as the ticket's open questions have it: with the words that hold (BAT-325), which an answer names. */
async function corrected(ticket: string, e: EntryView): Promise<EntryRow | undefined> {
  return e.corrections?.length ? (await openQuestions(ticket).catch(() => [])).find((q) => q.id === e.id) : undefined
}

export function TicketPage() {
  const { key = '' } = useParams()
  // A new ticket is a new page: its editor, composer, stream and feed start afresh.
  return <Ticket key={key} ticketKey={key} />
}

function Ticket({ ticketKey: key }: { ticketKey: string }) {
  const ws = wsOfTicket(key)
  const toast = useToast()
  const now = useNow()
  const phone = usePhone()
  const oneColumn = useMedia('(max-width: 999px)')
  const { membership, me } = useSession()
  const [params, setParams] = useSearchParams()
  const ticket = useTicket(key, TRUST_FEED)
  const config = useConfig(ws)
  const members = useMembers(ws)
  const cfg = config.data?.config
  const [editing, setEditing] = useState(false)
  // Adding a wait, an item or a link, from its block (slice 2c plan, section 6).
  const [adding, setAdding] = useState<'wait' | 'item' | 'link'>()
  const [editingSummary, setEditingSummary] = useState(false)
  // A project's Drop… dialog, opened from its ⋯ menu (BAT-232).
  const [dropping, setDropping] = useState(false)
  const [composer, setComposer] = useState<ComposerStart>()
  const [menuFor, setMenuFor] = useState<{ row: EntryRow; start?: EntryMoveStart }>()
  const [newIds, setNewIds] = useState<string[]>([])
  const [changed, setChanged] = useState<{ id: string; seq: number }[]>([])
  const [rows, setRows] = useState<EntryRow[]>([])
  // The entries as the page first read them: what is new on a project since its reader looked is told from them.
  const [newest, setNewest] = useState<{ rows: EntryRow[]; more: boolean }>()
  // The answers that wait on the viewer, who asked: while the viewer's You
  // asked row offers Accept, Reply and Reopen, the page offers them under
  // the answer as the Dashboard does (R263), marks the answer and never collapses
  // it, and shows a bar for it under the header (R277). needs.get's asked
  // section is read only for a viewer an answer may wait on (useAskedHere).
  const { asked: askedHere, waiting, marks, settled: askedSettled } = useAskedHere(rows, me?.person.handle ?? '', ws, ticket.data?.ticket.key ?? key)
  const marked = useMemo(() => new Set(marks.keys()), [marks])
  const answerOf = (r: OwedRow) => [...marks].find(([, x]) => x === r)?.[0] ?? r.object ?? ''
  const rowIds = useRef(new Set<string>())
  const mine = useRef(new Set<string>())
  const stream = useRef<StreamHandle>(null)
  // A link to one entry, /t/<key>#entry-<id> (the quick view's time,
  // BAT-63; You asked's answer, R270), goes to it once the stream has its
  // rows, as the page's own links to an entry do, and opens it whole: a
  // collapsed entry expands; once for each navigation to it, so a second
  // press of the same link goes to it again. It waits for the
  // read of the answers that wait on the viewer, which the stream draws
  // whole rather than as a line (R277), so it lands on what stays drawn.
  // Entries that come while somebody writes take neither the page's place
  // nor their keys: the link is then left.
  const { hash, key: navKey, state: navState } = useLocation()
  const wentTo = useRef('')
  useEffect(() => {
    const m = /^#entry-(.+)$/.exec(hash)
    if (!m || rows.length === 0 || !askedSettled || wentTo.current === navKey) return
    wentTo.current = navKey
    if (document.activeElement instanceof HTMLTextAreaElement) return
    document.getElementById('entries')?.scrollIntoView({ block: 'start' })
    stream.current?.goTo(decodeURIComponent(m[1]), true)
  }, [hash, navKey, rows, askedSettled])
  const inline = useRef<InlineComposerHandle>(undefined)
  // When the editor closes, focus goes back to Edit summary at once, in
  // the commit, so that a key pressed next is not overtaken by it; unless
  // the user has already put it somewhere.
  const wasEditing = useRef(false)
  useLayoutEffect(() => {
    if (wasEditing.current && !editingSummary) {
      const lost = !document.activeElement || document.activeElement === document.body
      if (lost) document.querySelector<HTMLElement>('[data-testid="edit-summary"]')?.focus()
    }
    wasEditing.current = editingSummary
  }, [editingSummary])
  const mship = membership(ws)
  const access = mship?.access
  const canWrite = access === 'admin' || access === 'member'
  const viewer = { handle: me?.person.handle ?? '', access, roles: mship?.roles ?? [] }
  const asker = useMemo(() => ({ handle: me?.person.handle ?? '', roles: mship?.roles ?? [], human: true }), [me, mship])
  const memberList = useMemo(() => members.data?.members ?? [], [members.data])

  // ?ask opens the Ask dialog on this ticket once the page can write (the
  // raise form links here: rulings R94, R248).
  const { ask } = useContext(AskContext)
  const askParam = params.has('ask')
  useEffect(() => {
    if (!askParam || !canWrite) return
    ask(key)
    setParams((ps) => {
      ps.delete('ask')
      return ps
    }, { replace: true })
  }, [askParam, canWrite, setParams, ask, key])

  // ?reply=<entry> opens the reply composer on that question (the Dashboard's
  // Reply), once the page can write: an answer to a question asked of the
  // viewer; on the viewer's own question, answered (You asked), a note
  // to its answer (R268).
  const replyParam = params.get('reply')
  const meHandle = me?.person.handle ?? ''
  useEffect(() => {
    if (!replyParam || !canWrite || !meHandle) return
    // Not cancelled when the parameter is taken out below, which runs this
    // effect again before the entry is read.
    void getEntry(key, replyParam)
      .then(async (e) => {
        if (e.type === 'question' && e.state === 'answered' && e.created?.by?.handle === meHandle) {
          const a = await readAnswer(key, e.id)
          setComposer(replyStart(a && entryTarget(a)))
          return
        }
        setComposer({ type: 'answer', target: (await corrected(key, e)) ?? entryTarget(e) })
      })
      .catch(() => {
        // The question is gone or answered: the page shows the ticket as it is.
      })
    setParams(
      (ps) => {
        ps.delete('reply')
        return ps
      },
      { replace: true },
    )
  }, [replyParam, canWrite, meHandle, key, setParams])

  // ?answered=<question> opens the question's Mark answered… (the Dashboard's
  // row, R209 item 2), whether or not the stream has loaded it.
  const answeredParam = params.get('answered')
  useEffect(() => {
    if (!answeredParam || !canWrite) return
    // Not cancelled when the parameter is taken out below, which runs this
    // effect again before the entry is read.
    void getEntry(key, answeredParam)
      .then(async (e) => {
        const row = { correction: (await corrected(key, e))?.correction, id: e.id, type: e.type, state: e.state, version: e.version, number: e.number, seq: e.created?.seq ?? 0, author: e.created?.by?.handle ?? '', author_kind: e.created?.by?.kind, created_at: e.created?.at ?? 0, excerpt: e.body.slice(0, 200), addressee: e.fields?.addressee } as EntryRow
        setMenuFor({ row, start: 'answered' })
      })
      .catch(() => {
        // The question is gone or answered: the page shows the ticket as it is.
      })
    setParams(
      (ps) => {
        ps.delete('answered')
        return ps
      },
      { replace: true },
    )
  }, [answeredParam, canWrite, key, setParams])

  const reload = ticket.reload
  const t = ticket.data?.ticket
  // An arc's own page (the config's arc type, as arcProps below): the app bar marks Arcs current.
  useArcPage(t && ws && cfg && t.type === (cfg.arc_type || 'arc') ? t.key : undefined)
  // A project's or an effort's steps for the line under its title, "Project · 2 of 8 steps done" (R465).
  const headSteps = useArcSteps(ws, t)
  // Opening an arc's page is the viewer's look at it (R410): what changed since the last one, kept for the visit.
  const arcOpen = !!t && !!cfg && t.type === (cfg.arc_type || 'arc')
  const shownSince = useShownSince(key)
  const seen = useArcLook(arcOpen ? ws : undefined, arcOpen ? t?.key : undefined, arcOpen ? ticket : undefined, shownSince)
  const cur = ticket.data?.current
  // The open decisions that wait on the viewer, and the one whose card is
  // open over the ticket with words carried from the composer or a note
  // (R209, BAT-48).
  const waitingOnMe = useDecisionsWaitingOnMe(t?.key)
  // The open questions to the viewer: the composer starts as an answer (R209 item 1).
  // Read again only when the page's feed hears a question change (BAT-160).
  const [questionsHeard, setQuestionsHeard] = useState(0)
  const toMe = useQuestionsToMe(canWrite ? ticket.data : undefined, asker, questionsHeard)
  const [onCard, setOnCard] = useState<{ key: string; words: string; from: string }>()
  const targets = ticket.data?.next_transitions ?? []
  const subject: MoveSubject | undefined = t ? { key: t.key, version: t.version, from: t.state, title: t.title } : undefined
  const arcType = cfg ? cfg.arc_type || 'arc' : undefined
  const arcWf = t && t.type === arcType && ws && config.data ? arcWorkflowOf(config.data) : undefined
  // Drop… in the ⋯ menu wherever next_transitions lets this person drop the project, at the projects permission's edit level.
  const arcDrop = arcWf && canWrite ? dropTarget(arcWf, targets, { edit: arcsLevel(access, mship?.arcs) === 'edit', roles: mship?.roles ?? [] }) : undefined
  // The move picker (M) drops a project only as Drop… does, by its dialog, and lists the drop only where the menu offers Drop….
  const pickTargets = arcWf ? arcPickTargets(arcWf, targets, arcDrop) : targets
  // A move the project's call offers in its own dialog (Send back to shaping…): the call answers whether it took the pick.
  const arcAsks = useRef<(to: string) => boolean>(undefined)
  // The move a project being built is ready for once its every ticket is closed (BAT-283), and whether its call's press is being sent.
  const builtTo = useBuiltMove(t, arcWf, ticket.data?.rollup)
  const pressed = useRef(false)
  // The approval the viewer is asked for (the owner's report F4): only a
  // person signed in on the web, in a state that awaits a human, who may
  // make the move. Agents never see it.
  const approval = t && canWrite ? approvalMoves(cfg, t.state, targets, { human: asker.human, access, roles: mship?.roles ?? [] }) : undefined
  // Whom a question starts addressed to (R306): who works it, the live claim's holder (the hold line's read), first.
  const holder = useClaim(key).data?.active?.actor
  const defaultTo = defaultAddressee({ holder, assignees: t?.assignees ?? [], summaryBy: cur?.summary?.edited?.by, members: memberList, asker })
  // Why Automatic's line names whom it names: the claim, the summary (an agent's) or the one assignee.
  const summaryBy = cur?.summary?.edited?.by
  const onTicket = { holder, summaryBy: summaryBy?.kind === 'agent' ? summaryBy.handle : undefined, assignees: t?.assignees ?? [] }
  const counts = useMemo(() => entryCounts(cur?.entry_counts), [cur?.entry_counts])
  const side = useRef<HTMLElement>(null)
  const stick = useSticks(side, !oneColumn && !!ticket.data)

  useEffect(() => {
    rowIds.current = new Set(rows.map((r) => r.id))
    setNewIds((xs) => xs.filter((id) => !rowIds.current.has(id)))
  }, [rows])

  // A Not moved mark that appears live follows R175 (R183): it shows at
  // once only when the stream would show its news at once; otherwise it
  // waits, with the news, for "n new entries", so nothing moves under the
  // pointer. The page's first read, and a mark that clears, show at once.
  const behind = cur?.flags?.behind
  const latestBehind = useRef(behind)
  latestBehind.current = behind
  const [shownBehind, setShownBehind] = useState(behind)
  const shownRef = useRef(shownBehind)
  shownRef.current = shownBehind
  const readOnce = useRef(false)
  const waitingNews = newIds.length > 0
  useEffect(() => {
    if (!ticket.data) return
    const first = !readOnce.current
    readOnce.current = true
    if (!first && behind && !shownRef.current && (waitingNews || !!stream.current?.holds())) return
    setShownBehind(behind)
  }, [behind, ticket.data, waitingNews])
  const showNews = useCallback(() => {
    setNewIds([])
    setShownBehind(latestBehind.current)
  }, [])
  const headerCur = cur && cur.flags?.behind !== shownBehind ? { ...cur, flags: { ...cur.flags, behind: shownBehind } } : cur

  const onEvents = useCallback(
    (es: FeedEvent[]) => {
      // The ticket is read again for the batch, unless the page's own write
      // of its events already read it (R375).
      // A redaction's own reads follow the batch (lib/redacted).
      const heard = heardOf(ws, es)
      if (es.some((e) => e.type !== REDACTED)) invalidate(keys.ticket(key), heard)
      // The viewer's own new entries (an answer given in place, a move's
      // entry) show at once: nothing moves under them that they did not do
      // (round 2, R2-32). Others' wait behind "n new entries".
      const self = me?.person.handle
      const ownIds = es.filter((e) => e.type === 'entry.appended' && !!self && e.actor?.handle === self).map((e) => e.object)
      ownIds.forEach((id) => mine.current.add(id))
      if (ownIds.length) stream.current?.reload()
      const appended = es.filter((e) => e.type === 'entry.appended').map((e) => e.object)
      if (appended.length) setNewIds((xs) => [...new Set([...xs, ...appended.filter((id) => !rowIds.current.has(id) && !mine.current.has(id))])])
      // A move changes its entry; an append may supersede one, or answer a
      // question: each is re-read in place.
      const moved = es.flatMap((e) => {
        if (e.type === 'entry.state_set') return [{ id: e.object, seq: e.seq }]
        if (e.type !== 'entry.appended') return []
        const d = (e.data ?? {}) as { supersedes?: string; type?: string; fields?: { target?: string } }
        const ids = [d.supersedes, d.type === 'answer' ? d.fields?.target : undefined].filter((x): x is string => !!x)
        return ids.map((id) => ({ id, seq: e.seq }))
      })
      if (moved.length) setChanged((xs) => [...xs, ...moved].slice(-50))
      // The gallery's read is read again, once for the batch, only when its
      // events change what it shows; the activity's counts come with the
      // ticket's read above.
      if (es.some((e) => e.type.startsWith('attachment.'))) invalidate(galleryKey(key), heard)
      // A claim taken, renewed away, released, taken over or broken: the claim line reads it again.
      if (es.some((e) => e.type.startsWith('claim.'))) invalidate(claimKey(key), heard)
      // An arc's Pictures panel, only when the batch names what it shows (R383).
      if (namesPictures(es)) invalidate(picturesKey(key), heard)
      // The decisions waiting on the viewer, only when one changed (BAT-160).
      if (es.some((e) => e.type.startsWith('decision.'))) invalidate((k) => k.startsWith('decision.list:'), heard)
      // The open questions, only when the batch may ask, answer or close one (BAT-160).
      const asked = es.filter(changesQuestions)
      if (asked.length) setQuestionsHeard(Math.max(...asked.map((e) => e.seq)))
    },
    [ws, me, key],
  )
  // A project's Activity tells its moves too (BAT-82): its steps and its place in the focus are read with its history, which waits for
  // the config, since that names the type a project has here: so it is read once.
  const tells = !!t && (!!cfg || !!config.error) && t.type === (cfg?.arc_type || 'arc')
  const history = useHistory(ws, key, ticket.data?.as_of_seq, onEvents, () => stream.current?.reload(), cfg || config.error ? tells : null)
  const { moves, turns } = useArcMoves(tells ? ws : undefined, key, t?.state, arcWf, history, now, seen)
  // What is new since the reader's last look (BAT-82): the line comes in above a reader who is further down, who stays where they are.
  const layout = useRef<HTMLDivElement>(null)
  const place = useRef<() => void>(undefined)
  const begins = history.earlier && history.turns[0]?.seq
  const news = useArcNews({ ws: tells ? ws : undefined, key, visit: shownSince, since: seen, turns, begins, entries: newest, me: viewer.handle, members: members.data || members.error ? memberList : undefined }, () => (place.current = rememberPlace(layout.current?.children ?? [])))
  // An open reply, or an entry's open menu, quotes the entry: after a
  // redaction the quote is read again, or let go of. What the person typed
  // is theirs.
  useOnRedaction(() => {
    for (const id of new Set([composer?.target?.id, menuFor?.row.id])) {
      if (!id) continue
      const quote = (q: Pick<EntryRow, 'excerpt' | 'truncated'>) => {
        setComposer((c) => (c?.target?.id === id ? { ...c, target: { ...c.target, ...q } } : c))
        setMenuFor((m) => (m?.row.id === id ? { ...m, row: { ...m.row, ...q } } : m))
      }
      afterRedaction(() => getEntry(key, id)).then(
        (e) => quote({ excerpt: entryTarget(e).excerpt, truncated: entryTarget(e).truncated }),
        () => quote({ excerpt: '', truncated: true }),
      )
    }
  })

  const move = useMoveFlow({
    config: cfg,
    // A pick onto an approving edge opens the review step (ruling 27); one
    // that may approve waits for the workflow while it is unread (review
    // round 2, B1).
    approval: (sub) => (!canWrite ? undefined : cfg ? approvalMoves(cfg, sub.from, targets, { human: asker.human, access, roles: mship?.roles ?? [] }) : UNREAD),
    configRead: config,
    movesBy: arcWf && { workflow: arcWf },
    onMoved: () => {
      pressed.current = false
      void reload()
      if (ws) invalidate(`board.get:${ws}`)
    },
    onConflict: (tt, p, kept) => {
      if (!kept) toast(conflictText(tt.key, p), 'error')
      void reload()
    },
    onHandoff: (_t, to) => setComposer({ type: 'handoff', moveTo: to }),
    opens: (_t, to) => {
      if (arcDrop && to === arcDrop.to) {
        setDropping(true)
        return true
      }
      return arcAsks.current?.(to) ?? false
    },
  })
  useFlowLanding(key, pressed, move.busy || move.open)

  // ?review (an Approve row on the Dashboard or Decide) and ?move=<state> (a link
  // in a note) open the ticket's review step for its approving edge, and
  // send nothing (ruling 27); a move onto any other state opens the move
  // picker. ?from= names the list the review's Next follows.
  const reviewParam = params.has('review')
  const moveParam = params.get('move')
  const fromParam = params.get('from')
  const wsParam = params.get('ws') ?? undefined
  const opened = useRef(false)
  useEffect(() => {
    if ((!reviewParam && moveParam === null) || opened.current || !t || !cfg || !subject) return
    opened.current = true
    const act = openAction(approval, reviewParam ? null : moveParam)
    const from: ReviewFrom = fromParam === 'decide' || fromParam === 'board' ? fromParam : 'needs'
    if (act.kind === 'review') move.review({ key: t.key, from, ws: wsParam, rejectTo: act.start === 'reject' ? act.to : undefined })
    // The picker focuses the state the link names, else its title (review round 2, N3).
    else if (act.kind === 'pick') move.pick(subject, targets, moveParam ?? '')
    setParams(
      (ps) => {
        for (const k of ['review', 'move', 'from', 'ws']) ps.delete(k)
        return ps
      },
      { replace: true },
    )
    // Opened once, when the ticket, its workflow and the viewer's approval are read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reviewParam, moveParam, !!t, !!cfg, !!approval])

  useShortcuts((a) => {
    if (composer || menuFor) return false
    switch (a) {
      case 'move':
        if (subject && canWrite) move.pick(subject, pickTargets)
        return !!(subject && canWrite)
      case 'edit':
        if (canWrite && t) setEditingSummary(true)
        return canWrite
      case 'add':
        if (canWrite) inline.current?.focus()
        return canWrite
      case 'down':
        stream.current?.next()
        return true
      case 'up':
        stream.current?.prev()
        return true
      case 'expand':
        stream.current?.expand()
        return true
      case 'reply':
        return stream.current?.reply() ?? false
      case 'menu':
        return stream.current?.menu() ?? false
      default:
        return false
    }
  })

  // Failed, the ticket keeps the page frame its loaded page has (round 2, R2-08).
  if (ticket.error && !t) return <ErrorState page={key} error={ticket.error} what={key} onRetry={() => reload()} />
  if (!t) return <Skeleton kind="ticket" what={`Loading ${key}`} />

  const doneEditing = () => {
    setEditingSummary(false)
    void reload()
  }

  const showIn = (what: 'finding' | 'question' | 'evidence') => {
    stream.current?.show(what === 'finding' ? { types: ['finding'], state: 'open' } : what === 'question' ? { types: ['question', 'answer'], state: 'all' } : { types: ['evidence'], state: 'current' })
    document.getElementById('entries')?.scrollIntoView({ block: 'start' })
  }

  // An approval by review's banner: under the header's facts on a phone
  // (A-ticket-390), above the summary wider (A-ticket-1280).
  const byReview = ticket.data?.approval?.by === 'review' && (
    <ApprovedByReview ticket={t.key} title={t.title} version={t.version} approval={ticket.data.approval} targets={targets} cfg={cfg} ws={ws || mship?.name || ''} onDone={() => void reload()} />
  )
  const summaryPanel = (
    <div className={s.slot} data-testid="top-left">
      {!phone && byReview}
      <SummaryPanel
        ticket={t.key}
        cur={cur}
        now={now}
        canWrite={canWrite}
        onEdit={() => setEditingSummary(true)}
        plan={planPlaceOf(t, ticket.data?.arc?.key, arcType)}
        editor={editingSummary ? <SummaryEditor ticket={t.key} latest={cur?.summary} onSaved={doneEditing} onCancel={doneEditing} /> : undefined}
      />
    </div>
  )
  // The holder's progress notes under the summary (ticket-3.html).
  const progressPanel = <ProgressPanel ticket={t.key} now={now} />
  // The ticket's waits and items (slice 2c plan, section 6; ticket-2c.html):
  // Waits first in the side column, Items under the summary; below 1,000
  // pixels C4's phone order, the summary, Decisions, Waits and Items.
  // A state by its label, in the workflow the ticket moves by: an arc's is its own.
  const stateName = (st: string) => stateLabel(arcWf ? { workflow: arcWf } : cfg, st)
  const blockViewer = { handle: viewer.handle, roles: viewer.roles, kindOf: (h: string) => memberList.find((m) => m.handle === h)?.kind, stateName }
  const blockChanged = () => {
    void reload()
    if (ws) invalidate(`board.get:${ws}`)
  }
  const waitsBlock = (
    <WaitsBlock
      ticket={t.key}
      waits={cur?.waits}
      viewer={blockViewer}
      now={now}
      canWrite={canWrite}
      onChanged={blockChanged}
      onAdd={() => setAdding('wait')}
      approvalOwes={approvalOwedWords(cfg, t.state, targets, !!approval)}
    />
  )
  const itemsBlock = <ItemsBlock ticket={t.key} canWrite={canWrite} kindOf={blockViewer.kindOf} members={memberList} onChanged={blockChanged} onAdd={() => setAdding('item')} />
  // An arc's own decisions; with none, its line names the open ones under it (BAT-111).
  const isArc = !!cfg && t.type === (cfg.arc_type || 'arc')
  const decisionsBlock = <DecisionsBlock ticket={t.key} block={cur?.decisions} now={now} canWrite={canWrite} none={isArc ? <ArcDecisionsNone rollup={ticket.data?.rollup} /> : undefined} />
  const sideTop = (
    <div className={s.slotTop} data-testid="top-right">
      {!oneColumn && waitsBlock}
      {!oneColumn && decisionsBlock}
      <TicketGlance
        ticket={t.key}
        cur={cur}
        counts={{ answered: counts.answered }}
        now={now}
        onShow={showIn}
        onGoToEntry={(id) => {
          document.getElementById('entries')?.scrollIntoView({ block: 'start' })
          stream.current?.goTo(id)
        }}
      />
    </div>
  )
  const activity = (
    <div className={s.slot}>
      <Stream
        moves={moves}
        newSince={news && seen?.since_seq}
        onNewest={(rows, more) => setNewest((x) => x ?? { rows, more })}
        ticket={t.key}
        requestEntry={t.assign_request?.entry}
        canWrite={canWrite}
        phone={phone}
        newCount={newIds.length}
        collapsedCount={cur ? cur.activity.total - cur.activity.current : 0}
        counts={{ all: cur?.activity.total, ...counts.chips }}
        changed={changed}
        asked={toMe.open}
        onShownNew={() => showNews()}
        onReply={(r) => setComposer({ type: 'answer', target: r })}
        viewer={viewer.handle}
        members={memberList}
        onReplyTo={(r, writer) => setComposer(replyStart(r, writer))}
        onCorrect={(r) => setComposer({ type: 'correction', target: r })}
        onMenu={(r, start) => setMenuFor({ row: r, start })}
        onRows={setRows}
        waiting={marked}
        afterEntry={(r) => {
          const ready = cur && r.id === cur.last_handoff?.id ? <ReadyLine t={t} cur={cur} members={memberList} wsName={mship?.name} /> : null
          const asked = marks.get(r.id)
          if (!asked) return ready
          return (
            <>
              {ready}
              <div className={s.asked} data-testid="ticket-asked">
                <AskedActions
                  r={asked}
                  onChanged={() => undefined}
                  // A note to the answer (R268), its writer named by the asked
                  // row, since the entry's own may cut a long handle.
                  onReply={() => setComposer(replyStart(r, asked.answer?.by))}
                />
              </div>
            </>
          )
        }}
        handle={stream}
        composer={
          canWrite ? (
            <InlineComposer
              ticket={t.key}
              config={cfg}
              members={memberList}
              asker={asker}
              defaultTo={defaultTo}
              onTicket={onTicket}
              handle={(h) => (inline.current = h)}
              onAdded={(id) => {
                mine.current.add(id)
                stream.current?.reload()
                void reload()
                // An entry of the asker's ends their You asked row (R241, R267).
                void askedHere.reload()
              }}
              decisions={waitingOnMe.rows}
              decisionsCut={waitingOnMe.cut}
              onAnswerOnCard={(k, words) => setOnCard({ key: k, words, from: 'composer' })}
              questions={toMe.rows}
              questionsAt={toMe.at}
            />
          ) : undefined
        }
      />
    </div>
  )
  // The ticket's attachments, under the activity, so the summary and the
  // activity keep the first screen (S8; attach.md view 4).
  const gallery = (
    <div className={s.slot}>
      <Gallery
        ticket={t.key}
        canWrite={canWrite}
        admin={access === 'admin'}
        placeName={(place) => {
          const [object, id] = place.split(' ')
          if (object === 'entry') {
            const r = rows.find((x) => x.id === id)
            return r ? entryName(r, now) : 'an entry'
          }
          if (object === 'summary') return 'the summary'
          if (object === 'item') return 'an item'
          if (object === 'decision' || object === 'decision_answer') return 'a decision'
          return undefined
        }}
        onGoToEntry={(id) => {
          document.getElementById('entries')?.scrollIntoView({ block: 'start' })
          stream.current?.goTo(id)
        }}
      />
    </div>
  )
  const details = (
    <div className={s.slot}>
      <DetailsPanel t={t} arc={ticket.data?.arc?.key} cfg={cfg} wsName={mship?.name} now={now} canWrite={canWrite} onEdit={() => setEditing(true)} />
    </div>
  )
  // The ticket's own changes, folded under the activity (.fold): the
  // activity is what a person reads first (the owner's report F3).
  const historyFold = (
    <div className={s.slot}>
      <Disclosure summary={history.events.length ? `History · ${plural(history.events.length, 'change')}` : 'History'} className={s.history} testid="history">
        <History events={history.events} error={history.error} now={now} stateName={stateName} earlier={history.earlier} going={history.going} />
      </Disclosure>
    </div>
  )

  // The ticket's own Fields missing notice: a workflow save mapped it into
  // its state, which asks for fields it lacks (ticket-2d.html).
  const missing = cur?.flags?.fields_missing ?? []
  const remap = missing.length && cfg ? lastRemap(history.events, t.state) : undefined
  const fieldsMissing =
    remap &&
    fieldsMissingWords({
      key: t.key,
      stateLabel: stateLabel(cfg, t.state),
      missing,
      remap,
      fromLabel: states(cfg).some((x) => x.name === remap.from) ? stateLabel(cfg, remap.from) : undefined,
    })

  // The arc page (arcs plan section 6): the ticket route laid out for the
  // config's arc type, as arc-building.html draws it; a child's state reads
  // in the ticket workflow's words. Edit brief is offered outside the arc
  // workflow's approvers states and before Done, as the design's pages draw
  // it; who approved the plan comes from the arc's own events (BAT-D44).
  const arcProps = t.type === arcType && ws ? { t, ws, rollup: ticket.data?.rollup, me: viewer.handle, roles: viewer.roles, now, stateLabel: (st: string) => stateWords(cfg ? stateLabel(cfg, st) : st), phase: arcPhase(arcWf?.states ?? [], t.state), seen } : undefined
  const arcHead = arcProps ? { editBrief: !arcWf?.states?.find((x) => x.name === t.state)?.approvers && t.category !== 'done' && t.category !== 'closed', onDrop: arcDrop && (() => setDropping(true)) } : undefined
  const approved = arcWf ? planApproval(history.events, arcWf) : undefined
  // A project's side panels, folded into one row under its plan (R464, d15c B): Waits, Decisions, its own, then Details, each opening in place.
  const ownDecisions = blockRows(cur?.decisions)
  const arcMore = arcProps && (
    <ArcMore
      {...arcProps}
      approved={approved}
      head={[
        { id: 'waits', label: 'Waits', fact: waitsFact(cur?.waits), panel: waitsBlock },
        { id: 'decisions', label: 'Decisions', fact: decisionsFact(ownDecisions.rows.length + ownDecisions.more, decisionKeys(ticket.data?.rollup?.blocked).length), panel: decisionsBlock },
      ]}
      tail={[{ id: 'details', label: 'Details', panel: <DetailsPanel t={t} arc={ticket.data?.arc?.key} cfg={cfg} wsName={mship?.name} now={now} canWrite={canWrite} onEdit={() => setEditing(true)} /> }]}
    />
  )
  // A project's page opens with its brief, folded, in every phase (R468), and
  // in Shaping and Plan review the planner's summary under it (R279), before
  // the call. Edit brief opens its editor in the brief's place. The Design row
  // is the summary's last row in those phases, and the brief's after (R360).
  const summaryFirst = !!arcProps && (arcProps.phase === 'shaping' || arcProps.phase === 'plan-review')
  const briefDesign = arcProps && !summaryFirst ? arcProps.ws : undefined
  const arcTop = arcProps && (
    <div className={s.arcTop} data-testid="arc-top">
      {editingSummary ? summaryPanel : <ArcBrief t={t} summary={cur?.summary} design={briefDesign} built={hasBuilt(t.category, arcProps?.rollup)} />}
      {summaryFirst && <ArcSummary ws={arcProps.ws} arc={t.key} summary={cur?.summary} now={now} phase={arcProps.phase} />}
    </div>
  )
  // The arc's call, or the one move back made from its line: Send back to
  // shaping… and Reopen… end the project's line, above the brief (bat7 C),
  // until its every ticket is closed, when Building has a call (BAT-283).
  const sendBuilt = () => {
    if (!subject || !builtTo) return
    // Focus lands on the project's step once it reads the move's state (landing.ts).
    pressed.current = true
    landOnStep(t.key, builtTo.to)
    move.move(subject, builtTo.to)
  }
  const arcCall = arcProps && arcWf && <ArcCall t={t} ws={arcProps.ws} wf={arcWf} canWrite={canWrite} onMove={() => void reload()} asks={arcAsks} approval={{ approval: cur?.approval, wait: approvalWait(cur) }} now={now} built={builtTo && { move: builtTo, send: sendBuilt, busy: move.busy, holder }} />
  const onLine = !builtTo && moveOnLine(arcWf, t.state)
  // The claim line, under a ticket's facts or an arc's steps strip.
  const holdLine = (
    <HoldLine
      t={t}
      cur={cur}
      me={viewer.handle}
      canWrite={canWrite}
      timings={config.data?.config?.timings}
      members={memberList}
      roles={[...new Set(memberList.flatMap((m) => m.roles ?? []))]}
      stateName={stateName}
      project={!!arcProps}
      now={now}
      onHandoff={() => setComposer({ type: 'handoff' })}
    />
  )
  // A plain ticket's Similar section (R425, option B), under the description
  // in the main column and straight after the summary on a phone; never on a
  // merged duplicate. Only an open ticket, never a design document, is
  // merged: Mark as duplicate of… shows on one, rows or none.
  const similarSection =
    !t.duplicate_of && ws ? (
      <SimilarSection ticket={t.key} ws={ws} version={t.version} ranks={ranksOf(t)} cfg={cfg?.similar} canWrite={canWrite} admin={access === 'admin'} onMerged={mergeable(t, cfg) ? () => void reload() : undefined} />
    ) : null

  return (
    <div className={s.page} data-page-frame="" data-testid="ticket-page" data-call={approval ? '' : undefined}>
      <DocTitle text={`${t.key} ${t.title}`} />
      {ticket.error ? <ProblemNotice error={ticket.error} /> : null}
      {/* A duplicate's banner across the top (R425 option B, 6c). */}
      {t.duplicate_of && (
        <DuplicateBanner ticket={t.key} of={t.duplicate_of} version={t.version} events={history.events} now={now} cfg={cfg} canWrite={canWrite} onDone={() => void reload()} />
      )}
      <TicketHeader
        t={t}
        cur={headerCur}
        runBy={ticket.data?.assignee_responsible}
        requestAnswer={t.assign_request?.entry ? rows.find((r) => r.type === 'answer' && r.target === t.assign_request?.entry)?.id : undefined}
        wsName={mship?.name}
        members={memberList}
        now={now}
        canWrite={canWrite}
        // A call under the header holds the view's one primary: the approval's, or a waiting answer's Accept (R277).
        movePrimary={moveIsPrimary(!!approval || waiting.length > 0, editingSummary)}
        editing={editingSummary}
        live={history.status}
        viewOnly={access === 'viewer' ? `You can view ${ws}. Viewers can’t move, edit or answer.` : undefined}
        onAsk={() => ask(key)}
        onEdit={() => setEditingSummary(true)}
        onMove={() => subject && move.pick(subject, targets)}
        config={config.data?.config}
        arc={arcHead}
        steps={headSteps}
        // An arc opened from a the Dashboard row, on a phone: its place there, not the crumbs.
        back={phone && arcProps ? needsPlace(navState) : undefined}
        links={<LinksLine ticket={t.key} version={t.version} links={cur?.links} duplicateOf={t.duplicate_of} canWrite={canWrite} onAdd={() => setAdding('link')} onChanged={blockChanged} />}
        call={phone ? byReview : undefined}
        hold={holdLine}
      />
      {arcProps && arcWf && <ArcStrip {...arcProps} states={arcWf.states ?? []} asOf={ticket.data?.as_of_seq} onMove={() => void reload()} action={onLine && arcCall} approval={{ approval: cur?.approval, wait: approvalWait(cur) }} />}
      {arcProps && arcWf && <ArcDroppedBand t={t} ws={arcProps.ws} wf={arcWf} targets={targets} restoreTo={ticket.data?.restore_to} canWrite={canWrite} onMove={() => void reload()} />}
      {arcProps && <ArcOutsideNow t={t} ws={arcProps.ws} phase={arcProps.phase} />}
      {arcProps && <ArcHeld ticket={t.key} now={now}>{holdLine}</ArcHeld>}
      {arcTop}
      {arcProps && <ArcDecisionCall {...arcProps} />}
      {!onLine && arcCall}
      {dropping && arcProps && arcDrop && (
        <ArcDropDialog t={t} ws={arcProps.ws} move={arcDrop} idea={t.state === arcWf?.initial} onClose={() => setDropping(false)} onDone={() => (setDropping(false), void reload())} />
      )}
      {fieldsMissing && (
        <Alert
          tone="warning"
          testid="fields-missing"
          action={canWrite && cfg ? <Button size="sm" onClick={() => setEditing(true)} data-testid="fields-missing-fill">Fill them in</Button> : undefined}
        >
          <p>
            <b>Fields missing:</b> {fieldsMissing}
          </p>
          <p className={s.fixLine}>{canWrite ? 'Fill them in; the card shows “Fields missing” until you do.' : 'The card shows “Fields missing” until they are filled in.'}</p>
        </Alert>
      )}
      {/* One who may make no approving edge sees the call only when asked to weigh in (R406 part 4); a project's ArcCall draws that card itself. */}
      {t && !arcProps && (approval || (canWrite && approvalWait(cur))) && <ApprovalCall moves={approval} wait={approvalWait(cur)} approval={cur?.approval} now={now} ticketKey={t.key} viewer={asker} onReview={(rejectTo) => move.review({ key: t.key, from: 'needs', rejectTo })} onChanged={blockChanged} />}
      {/* The answers that wait on the viewer (R277): Reply opens a note to
          the answer (R268); Show answer goes to the answer as a link to it
          does, reached, opened whole and marked (R270). While the approval
          call shows, its Review is the page's one primary and every bar's
          Accept is a plain button. */}
      <AskedBars
        rows={waiting}
        primary={!approval}
        now={now}
        entryOf={answerOf}
        onReply={(r) => setComposer(askedReply(r, rows))}
        onShow={(r) => {
          document.getElementById('entries')?.scrollIntoView({ block: 'start' })
          stream.current?.goTo(answerOf(r), true)
        }}
      />

      {/* Two columns from 1,000 pixels; below, one, in the order a person
          reads it, which is also the order of the page for the keyboard
          and a screen reader: the summary, the decisions and at a glance,
          the activity, the details, then the history. */}
      {arcProps ? (
        // A project's page is one column at every width (R464, d15c): how it
        // is going, the plan full width, its side panels folded into one row
        // under it, then its pictures, pages, activity and history.
        <div ref={layout} className={s.arcLayout} data-testid="top-screen">
          <ArcReadAgain t={arcProps.t} ws={arcProps.ws} />
          {news && seen && <ArcNews parts={news} since={seen.since_at} now={now} onShow={() => stream.current?.toNew()} onDrawn={() => place.current?.()} />}
          <ArcGoing {...arcProps} />
          <ArcPlan {...arcProps} approved={approved} />
          {arcMore}
          <ArcPictures arc={t.key} count={ticket.data?.pictures_count} />
          <PagesPanel ticket={t.key} />
          <ArcHeld ticket={t.key}>{progressPanel}</ArcHeld>
          {activity}
          {gallery}
          {historyFold}
        </div>
      ) : oneColumn ? (
        <div className={s.layout} data-testid="top-screen">
          {summaryPanel}
          {similarSection}
          {progressPanel}
          {decisionsBlock}
          {waitsBlock}
          {itemsBlock}
          {sideTop}
          {activity}
          {/* A plain ticket's Pages, above its Attachments (R400). */}
          <PagesPanel ticket={t.key} />
          {gallery}
          {details}
          {historyFold}
        </div>
      ) : (
        <div className={s.layout} data-testid="top-screen">
          <div className={s.main}>
            {summaryPanel}
            {similarSection}
            {progressPanel}
            {itemsBlock}
            {activity}
            <PagesPanel ticket={t.key} />
            {gallery}
            {historyFold}
          </div>
          <aside ref={side} className={s.side} aria-label="Waits, decisions, at a glance and details" data-testid="ticket-side" data-stick={stick ? '' : undefined}>
            {sideTop}
            {details}
          </aside>
        </div>
      )}

      {/* Editing the details is the kit's dialog, as Ask and Reply are, so it
          opens where the person is looking (round 2, R2-30, R2-06). */}
      {editing && cfg && (
        <EditForm
          t={t}
          cfg={cfg}
          ws={ws!}
          onDone={() => {
            setEditing(false)
            void reload()
          }}
          onReload={() => void reload()}
          onCancel={() => setEditing(false)}
        />
      )}
      {composer && (
        <Composer
          ticket={t.key}
          start={composer}
          config={cfg}
          members={memberList}
          asker={asker}
          defaultTo={defaultTo}
          onTicket={onTicket}
          onClose={() => setComposer(undefined)}
          onAdded={(id) => {
            mine.current.add(id)
            setComposer(undefined)
            stream.current?.reload()
            void reload()
            void askedHere.reload()
          }}
        />
      )}
      {menuFor && (
        <EntryMenu
          ticket={t.key}
          row={menuFor.row}
          start={menuFor.start}
          viewer={viewer}
          onCorrect={
            canWrite
              ? () => {
                  setComposer({ type: 'correction', target: menuFor.row })
                  setMenuFor(undefined)
                }
              : undefined
          }
          rows={rows}
          onClose={() => setMenuFor(undefined)}
          onDone={() => {
            setMenuFor(undefined)
            stream.current?.reload()
            void reload()
          }}
          decisions={canWrite ? waitingOnMe.rows : []}
          onAnswerDecision={(k, words) => {
            setMenuFor(undefined)
            setOnCard({ key: k, words, from: menuFor.row.id })
          }}
        />
      )}
      {/* A decision's card over the ticket, with the words carried into
          its comment; the person still chooses an option (R209, BAT-48). */}
      {onCard && (
        <InPlaceCard
          key={onCard.key + onCard.from}
          decisionKey={onCard.key}
          purpose="answer"
          ticket={t.key}
          still={(cur?.decisions?.decisions ?? []).filter((d) => (d.state === 'open' || d.state === 'delegated') && d.key !== onCard.key).map((d) => d.key)}
          now={now}
          asDialog
          comment={onCard.words}
          returnFocus={() =>
            onCard.from === 'composer'
              ? document.querySelector<HTMLElement>('#composer-inline-form textarea')
              : document.querySelector<HTMLElement>(`[data-entry="${CSS.escape(onCard.from)}"] [data-testid="entry-menu"]`)
          }
          // Sent with the composer's words as its comment, the composer
          // empties: its words went to the card, so no draft is left behind
          // (R209 item 5's ruling). A comment emptied before Send took none
          // of them, and the composer keeps them, as it does what was typed
          // in it since.
          onSent={(sent) => {
            if (onCard.from === 'composer' && sent.trim() !== '') inline.current?.clear(sent, onCard.words)
          }}
          onClose={() => {
            setOnCard(undefined)
            void reload()
          }}
        />
      )}
      {adding === 'wait' && (
        <AddWaitDialog
          ticket={t.key}
          members={memberList}
          me={viewer.handle}
          cur={cur}
          onClose={() => setAdding(undefined)}
          onDone={() => {
            setAdding(undefined)
            blockChanged()
          }}
        />
      )}
      {adding === 'item' && (
        <AddItemDialog
          ticket={t.key}
          members={memberList}
          me={viewer.handle}
          onClose={() => setAdding(undefined)}
          onDone={() => {
            setAdding(undefined)
            invalidate(itemsKey(t.key))
            blockChanged()
          }}
        />
      )}
      {adding === 'link' && (
        <AddLinkDialog
          ticket={t.key}
          onClose={() => setAdding(undefined)}
          onDone={() => {
            setAdding(undefined)
            blockChanged()
          }}
        />
      )}
      {move.ui}
    </div>
  )
}

/**
 * Whether the side column stays in view while the page scrolls, as
 * ticket.html's does (.side-col): only while it fits under the app bar, so
 * a side column taller than the window scrolls with the page and none of
 * it is out of reach.
 */
function useSticks(ref: { current: HTMLElement | null }, on: boolean): boolean {
  const [fits, setFits] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!on || !el) return setFits(false)
    const check = () => {
      // The column's top when it sticks: the app bar and 16 pixels (Ticket.module.css).
      const bar = parseFloat(getComputedStyle(el).getPropertyValue('--appbar-h')) || 56
      setFits(bar + 16 + el.offsetHeight + 16 <= window.innerHeight)
    }
    check()
    const ro = new ResizeObserver(check)
    ro.observe(el)
    window.addEventListener('resize', check)
    return () => {
      ro.disconnect()
      window.removeEventListener('resize', check)
    }
  }, [ref, on])
  return fits
}

/** The tab's title, which says so in an archived workspace (R397). */
function DocTitle({ text }: { text: string }) {
  const archived = useArchivedHere()
  useEffect(() => {
    setTitle(`${archivedTitle(text, archived)} · Baton`)
  }, [text, archived])
  return null
}

/** A stored field value as the field's input holds it. */
function toInput(cfg: Config, name: string, v: unknown): Value {
  const sp = fieldSpec(cfg, name)
  if (sp.kind === 'table') {
    if (!Array.isArray(v) || v.length === 0) return emptyInput(sp)
    return v.map((r) => Object.fromEntries((sp.columns ?? []).map((c) => [c, valueText((r as Record<string, unknown>)[c])]))) as TableRows
  }
  return v === undefined || v === null ? '' : valueText(v)
}

function EditForm({ t: latest, cfg, ws, onDone, onReload, onCancel }: { t: TicketView; cfg: Config; ws: string; onDone: () => void; onReload: () => void; onCancel: () => void }) {
  // The ticket as it was when editing began: the save sends its version and
  // only what changed from it. The page reloads the ticket when the feed
  // says it changed, and a newer version must not slip under the user's
  // edits; the server refuses the stale one, and the form says who changed it.
  const [t, setT] = useState(latest)
  const changedUnder = latest.version !== t.version
  const members = useMembers(ws)
  const toast = useToast()
  const idem = useIdemKey()
  const [title, setTitle] = useState(t.title)
  const [type, setType] = useState(t.type)
  const [priority, setPriority] = useState(t.priority)
  const [labels, setLabels] = useState<string[]>(t.labels ?? [])
  const [assignees, setAssignees] = useState<string[]>(t.assignees ?? [])
  const names = Object.keys(cfg.fields ?? {})
  const initialFields = useRef(Object.fromEntries(names.map((n) => [n, toInput(cfg, n, (t.fields as Record<string, unknown>)?.[n])])))
  const [fields, setFields] = useState<Record<string, Value>>(initialFields.current)
  // A save refused because a text it writes over was redacted: the form sends
  // only what the person changed, so once told, the next save says it is seen.
  const [redacted, setRedacted] = useState(false)
  // The same version read again with other words was redacted: what nobody typed over follows it, and the rest is theirs.
  useEffect(() => {
    if (latest === t || latest.version !== t.version) return
    const was = initialFields.current
    const read = Object.fromEntries(names.map((n) => [n, toInput(cfg, n, (latest.fields as Record<string, unknown>)?.[n])]))
    for (const n of names) if (JSON.stringify(read[n]) === JSON.stringify(was[n])) read[n] = was[n]
    const under = redactedUnder<Record<string, Value>>(was, read, fields)
    const over = redactedUnder({ title: t.title }, { title: latest.title }, { title })
    initialFields.current = read
    setT(latest)
    setFields(under.draft)
    setTitle(over.draft.title)
    if (under.told || over.told) setRedacted(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a read that arrives does this, never what is typed
  }, [latest])

  const submit = useSubmit(async () => {
    const body: Record<string, unknown> = { expected_version: t.version }
    if (title.trim() !== t.title) body.title = title.trim()
    if (type !== t.type) body.type = type
    if (priority !== t.priority) body.priority = priority
    if (JSON.stringify([...labels].sort()) !== JSON.stringify([...(t.labels ?? [])].sort())) body.labels = labels
    if (JSON.stringify([...assignees].sort()) !== JSON.stringify([...(t.assignees ?? [])].sort())) body.assignees = assignees
    const changed: Record<string, unknown> = {}
    for (const n of names) {
      const sp = fieldSpec(cfg, n)
      const before = JSON.stringify(inputValue(sp, initialFields.current[n]))
      const after = inputValue(sp, fields[n])
      if (JSON.stringify(after) !== before) changed[n] = Array.isArray(after) && after.length === 0 ? null : after === '' ? null : after
    }
    if (Object.keys(changed).length) body.fields = changed
    if (Object.keys(body).length === 1) {
      onDone()
      return
    }
    if (redacted) body.over_redacted = true
    else Object.assign(body, overRedacted(body.title !== undefined && t.title, ...Object.keys(changed).map((n) => (t.fields as Record<string, unknown>)?.[n])))
    body.idempotency_key = idem.get()
    try {
      const r = await call(() => api.PATCH('/v1/tickets/{key}', { params: { path: { key: t.key } }, body }))
      idem.settle()
      toast(`${t.key} saved (version ${r.ticket.version}).`, 'success')
      invalidate(`board.get:${ws}`)
      onDone()
    } catch (e) {
      idem.settle(e)
      if (!saidRedacted(e)) throw e
      setRedacted(true)
    }
  })

  const conflict = submit.error instanceof ApiError && submit.error.code === 'version_conflict'
  const formId = useId()
  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (title.trim()) void submit.run()
  }
  const dirty =
    title !== t.title ||
    type !== t.type ||
    priority !== t.priority ||
    JSON.stringify(labels) !== JSON.stringify(t.labels ?? []) ||
    JSON.stringify([...assignees].sort()) !== JSON.stringify([...(t.assignees ?? [])].sort()) ||
    JSON.stringify(fields) !== JSON.stringify(initialFields.current)

  return (
    <Dialog
      title={`Edit ${t.key}`}
      onClose={onCancel}
      wide
      dirty={dirty && !submit.busy}
      initialFocus="[name=title]"
      returnFocus={() => document.querySelector<HTMLElement>('[data-testid="edit-ticket"]')}
      testid="edit-form"
      // Cancel and Save in the dialog's footer, which the kit pins at a
      // phone's bottom, so they stay in reach when Fields opens (round 3,
      // R3-11); Cancel asks first when something was changed.
      footer={
        <>
          <Button onClick={onCancel} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy}>
            Save
          </Button>
        </>
      }
    >
    <form id={formId} onSubmit={onSubmit} noValidate>
      <RedactedUnder told={redacted} />
      {conflict ? (
        <div role="alert" className={s.conflict}>
          <p>{conflictText(t.key, (submit.error as ApiError).problem)}</p>
          <Button
            onClick={() => {
              submit.setError(undefined)
              onReload()
              onCancel()
            }}
          >
            Reload {t.key}
          </Button>
        </div>
      ) : (
        <ProblemNotice error={submit.error} />
      )}
      {changedUnder && !conflict && (
        <p role="status" className={s.changedUnder} data-testid="changed-under">
          {t.key} changed while you were editing (now version {latest.version}, by {actorShort(latest.changed.by)}). Saving will be refused; reload it to edit the latest.
        </p>
      )}
      {/* It grows to show a long title whole (round 3, R3-31). */}
      <LineField label="Title" name="title" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required />
      <div className={f.row}>
        <Select label="Type" name="type" value={type} onChange={(e) => setType(e.target.value)} options={cfg.types ?? [t.type]} />
        <Select label="Priority" name="priority" value={priority} onChange={(e) => setPriority(e.target.value)} options={cfg.priorities ?? [t.priority]} hint="Only a human may change it after creation." />
      </div>
      <CheckList legend="Labels" items={[...new Set([...(cfg.labels ?? []), ...labels])].map((l) => ({ value: l, label: <span className={f.lab}>{l}</span> }))} value={labels} onChange={setLabels} empty="No labels declared." />
      {/* The grouped picker (BAT-226): Agents and People, each A to Z by
          handle; roles are not assignees. A viewer assigned now stays listed. */}
      <GroupedPicker
        label="Assignees"
        groups={memberGroups(members.data?.members ?? [], { kinds: ['agents', 'people'], canHold: (m) => m.access !== 'viewer', keep: t.assignees ?? [] })}
        multi
        value={assignees}
        onChange={setAssignees}
        placeholder="Search agents and people"
        testid="assignees-picker"
      />
      {names.length > 0 && (
        <Disclosure summary="Fields">
          {names.map((n) => {
            const sp = fieldSpec(cfg, n)
            return <FieldInput key={n} spec={sp} ws={ws} value={fields[n]} onChange={(v) => setFields((xs) => ({ ...xs, [n]: v }))} />
          })}
        </Disclosure>
      )}
    </form>
    </Dialog>
  )
}

/** How many pages of the history one read goes back at most. */
const BACK = 10

/**
 * The ticket's history: its own events and the summary's (ticket.* and
 * summary.*), oldest first; entries are in the stream. It is read from its
 * end, so that a long one that is not read whole has its last events;
 * earlier then reads further back, and going says that it is under way or
 * failed. Then one long-poll on every event of the ticket from the read the
 * page began with, which keeps the history, the top screen and the stream
 * live. project says that the ticket is one, whose steps and place in the
 * focus are read too; null, that it is not known yet, and nothing is read.
 */
export function useHistory(ws: string | undefined, key: string, startAfter: number | undefined, onEvents: (es: FeedEvent[]) => void, onReset?: () => void, project: boolean | null = false) {
  const [events, setEvents] = useState<FeedEvent[]>([])
  /** Before which event the history goes on; undefined once it is read to its beginning. */
  const [before, setBefore] = useState<number>()
  const [going, setGoing] = useState<'busy' | 'failed'>()
  const further = useRef<() => void>(undefined)
  const [status, setStatus] = useState<FeedStatus>({ state: 'connecting' })
  const [error, setError] = useState<unknown>()
  const onEventsRef = useRef(onEvents)
  onEventsRef.current = onEvents
  const onResetRef = useRef(onReset)
  onResetRef.current = onReset
  const started = startAfter !== undefined && project !== null
  const startRef = useRef(startAfter)
  if (startRef.current === undefined) startRef.current = startAfter
  // The history as read, titles and reasons in it, is read again after a redaction.
  const historyAgain = useRef<() => void>(undefined)
  useOnRedaction(() => historyAgain.current?.())

  const read = useCallback(
    // The history's reads are retried quietly when busy; the feed's keep the feed's own back-off.
    (place: { after?: number; mark?: string; order?: 'newest'; before?: number }, wait: number, own: boolean, signal?: AbortSignal, feed = false) =>
      call(
        () =>
          api.GET('/v1/workspaces/{ws}/events', {
            params: { path: { ws: ws! }, query: { ...place, wait, limit: 200, ticket: key, full: true, types: own ? [project ? ['ticket.*,summary.*', ...STORY_TYPES].join() : 'ticket.*,summary.*'] : undefined } },
            signal,
          }),
        { feed },
      ),
    [ws, key, project],
  )

  useEffect(() => {
    if (!ws || !started) return
    let feed: Feed | undefined
    let unlisten = () => {}
    let live = true
    setEvents([])
    setBefore(undefined)
    setGoing(undefined)
    setError(undefined)
    const own = (e: FeedEvent) => ownEvent(e) || (project && STORY_TYPES.includes(e.type))
    /** The ticket's own events the feed brings while the history is read. */
    let heard: FeedEvent[] | undefined
    let turn = 0
    /** How many pages are shown: as many are read again after a redaction. */
    let shown = BACK
    /** Reads the history back from before, or from its end, pages at most: its events oldest first, where it goes on, and the place newer ones follow. */
    const back = async (pages: number, before?: number) => {
      const all: FeedEvent[] = []
      let end: { after: number; mark?: string } | undefined
      for (let i = 0; i < pages; i++) {
        const page = await read({ order: 'newest', before }, 0, true)
        end ??= { after: page.next_after, mark: page.next_mark }
        all.push(...(page.events ?? []))
        before = page.has_more ? page.next_before : undefined
        if (before === undefined) break
      }
      return { all: all.reverse(), before, ...end! }
    }
    /** Reads and shows the history, in place of the one shown; its last sequence and that one's mark. */
    const history = async () => {
      const mine = ++turn
      heard = []
      const { all, before, after, mark } = await back(shown)
      if (live && mine === turn) {
        setEvents([...all, ...(heard ?? []).filter((e) => e.seq > after)])
        setBefore(before)
        setGoing(undefined)
        heard = undefined
        goOn(before)
      }
      return { after, mark }
    }
    /** Lets earlier read on from before, once at a time, and not while the history itself is read again. */
    const goOn = (before?: number) => {
      let busy = false
      further.current = () => {
        if (busy || heard) return
        const mine = turn
        busy = true
        setGoing('busy')
        back(BACK, before).then(
          (more) => {
            if (!live || mine !== turn) return
            shown += BACK
            setEvents((xs) => [...more.all, ...xs])
            setBefore(more.before)
            setGoing(undefined)
            goOn(more.before)
          },
          () => {
            busy = false
            if (live && mine === turn) setGoing('failed')
          },
        )
      }
    }
    historyAgain.current = () => void afterRedaction(history).catch((e) => live && setError(e))
    ;(async () => {
      const last = await history()
      if (!live) return
      const start = startRef.current ?? last.after
      // The history's read just answered: the feed is live as of it and
      // goes straight to its long-poll, the page's one (BAT-160).
      feed = new Feed({
        answered: Date.now(),
        after: start,
        mark: start === last.after ? last.mark : undefined,
        read: (after, signal, wait, mark) => read({ after, mark }, wait ? 25 : 0, false, signal, true),
        onEvents: (es) => {
          heard?.push(...es.filter(own))
          setEvents((xs) => [...xs, ...es.filter((e) => own(e) && !xs.some((x) => x.seq === e.seq))])
          onEventsRef.current(es)
        },
        onReset: () => {
          onResetRef.current?.()
          historyAgain.current?.()
        },
        onStatus: setStatus,
        fatal: (e) => e instanceof ApiError && [401, 403, 404].includes(e.status),
      })
      void feed.run()
      const unhide = stopOnPageHide(feed)
      const unwatch = watchNetwork(feed)
      unlisten = () => {
        unhide()
        unwatch()
      }
    })().catch((e) => live && setError(e))
    return () => {
      live = false
      unlisten()
      feed?.stop()
    }
  }, [ws, key, read, started])

  // The history lists the ticket's own; a project's steps and its place in the focus are its Activity's to tell.
  return { events: useMemo(() => events.filter(ownEvent), [events]), turns: events, status, error, earlier: before === undefined ? undefined : further.current, going }
}

const ownEvent = (e: FeedEvent) => e.type.startsWith('ticket.') || e.type.startsWith('summary.')

function History({ events, error, now, stateName, earlier, going }: { events: FeedEvent[]; error: unknown; now: number; stateName: (key: string) => string; earlier?: () => void; going?: 'busy' | 'failed' }) {
  // One verb for a failed read on every page (round 3, R3-53).
  if (error) return <ProblemNotice error={error} title="The history could not be read." />
  return (
    <>
      {/* No second live mark: the header's reports the same feed (round 3, R3-54). */}
      {events.length === 0 ? (
        <p className={f.muted}>No history yet.</p>
      ) : (
        <ol className={s.activity} data-testid="activity">
          {[...events].reverse().map((e) => {
            const pending = pendingGuards(e)
            const skipped = skippedWaits(e)
            const revision = e.type === 'summary.updated' || e.type === 'ticket.created' ? summaryChanges(e) : []
            const proposal = eventProposal(e)
            return (
              <li key={e.seq} className={s.event} data-type={e.type}>
                <div className={s.eventWhat}>
                  {describeEvent(e, stateName)}
                  {proposal && <ProposedBy proposal={proposal} />}
                  {/* What a Move anyway skipped, each decision linked (round 3, R3-21). */}
                  {(skipped.decisions.length > 0 || skipped.others > 0) && (
                    <>
                      , skipping{' '}
                      {skipped.decisions.map((k, i) => (
                        <Fragment key={k}>
                          {i > 0 && ', '}
                          <Link to={`/d/${k}`}>{k}</Link>
                        </Fragment>
                      ))}
                      {skipped.others > 0 && `${skipped.decisions.length ? ' and ' : ''}${skipped.others === 1 ? '1 other open wait' : `${skipped.others} other open waits`}`}
                    </>
                  )}
                </div>
                {revision.length > 0 && (
                  <dl className={s.revision} data-testid="summary-revision">
                    {revision.map((c) => (
                      <div key={c.field}>
                        <dt>{c.label}</dt>
                        <dd>{c.text ? c.field === 'status_confidence' || c.field === 'status_evidence' ? <FieldText text={c.text} /> : <Markdown text={c.text} inline={c.field !== 'notes'} place={e.version ? `History, summary v${e.version}` : `History, change ${e.seq}`} /> : <span className={f.muted}>emptied</span>}</dd>
                      </div>
                    ))}
                  </dl>
                )}
                <div className={s.eventWho} title={actorDetail(e.actor)} data-testid="identity-line">
                  {actorLine(e.actor)}
                </div>
                <div className={s.eventWhen}>
                  <time dateTime={new Date(e.at).toISOString()} title={dateTime(e.at)}>
                    {ago(e.at, now)}
                  </time>{' '}
                  · #{e.seq}
                  {e.type === 'summary.updated' && e.version ? <> · summary version {e.version}</> : null}
                  {pending.length > 0 && <> · not checked yet: {pendingText(pending)}</>}
                </div>
              </li>
            )
          })}
        </ol>
      )}
      {earlier && (
        <Button variant="link" size="sm" onClick={earlier} aria-busy={going === 'busy'} data-testid="history-earlier">
          {going === 'busy' ? 'Reading earlier changes…' : going === 'failed' ? 'Earlier changes could not be read. Try again' : 'Show earlier changes'}
        </Button>
      )}
    </>
  )
}
