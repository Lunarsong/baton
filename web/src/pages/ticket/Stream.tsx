// The ticket's activity as ticket.html draws it (the owner's report F3;
// R121b; slice 2a plan, section 6; appendix C5): a timeline on a rail,
// oldest first, so the newest entry sits by the composer, the timeline's
// last item. Each item's round mark on the rail says its type; each entry
// is a card with its author (an agent tagged), its type, its state's badge,
// its time and its "…"; a reply, and an answer, is an item of its own at its
// time that says what it answers, and under that entry stands a line for each
// of its replies (BAT-78, ReplyLines); a finding's
// place and an entry's evidence are small link rows; an open question
// carries Reply, an open finding Resolve and Decline. Chips with counts
// choose what shows (All, Notes, Questions, Findings, Evidence), and the
// author, state and confidence filters wait behind one quiet Filter.
// Collapsed entries are one-line rows on a small mark (runs of three or
// more as one), and older entries load at the top. New ones load at once
// when nothing would move under the reader: the stream shows nothing, the
// tab was hidden since the last read, or neither the pointer nor the focus
// is in the timeline (its composer among it) and no entry's action is in
// flight; they are marked new for a moment. Otherwise they wait behind "n
// new entries" at the end (R175; the overview's timeline items). j and k move between entries, x expands one,
// r replies (an open question's answer, else a note to the entry's writer,
// as Reply beside the "…"), . opens its menu. It reads nothing from the
// route, so the in-place ticket panel can show it.
import { useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type Ref } from 'react'
import { api, ApiError, busyDelays, call } from '../../api/client'
import { getEntry, useConfig } from '../../api/queries'
import type { EntryRow, EntryView, EvidenceRef, MemberView } from '../../api/types'
import { AttachmentRef } from '../../components/AttachmentRef'
import { Markdown } from '../../components/Markdown'
import { mergeRefs, refsById, type AttachmentInfo } from '../../lib/attachments'
import { OutsideLink } from '../../components/OutsideLink'
import { DecisionEntry } from './DecisionEntry'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Check, Clock, Dots, Filter, Flag, Fork, Handoff, LinkIcon, Note, Pencil, Pulse, Question, Reply, Shield, Warning } from '../../icons'
import { showAtOnce, stillnessOf, useAtOnce, useFresh } from '../../lib/atOnce'
import { wsOfTicket } from '../../lib/current'
import { stateLabel } from '../../lib/workflow'
import { cx } from '../../lib/cx'
import { askedAutomatically } from '../../lib/autoAssign'
import { ACTIVITY_CHIPS, answeredBy, answeredQuestions, authorOf, chipOf, drawnCollapsed, entryName, entryTitle, evidenceName, filterQuery, filtersOn, groupStream, NO_FILTERS, repliesTo, runText, STATE_CHOICES, TYPE_LABELS, whyText, wordsNow, writerOf, type EntryFilters, type StreamItem } from '../../lib/entries'
import { EARLIER, NEW_MARK, weave } from '../../lib/arcStory'
import { ago, agoTight, dateTime, dayClock, plural, shortId } from '../../lib/format'
import { rememberFocus, rememberPlace } from '../../lib/holdPlace'
import { useOverflow } from '../../lib/hooks'
import { plainText } from '../../lib/markdown'
import { allPages } from '../../lib/pages'
import { afterRedaction, useOnRedaction, useRedactions } from '../../lib/redacted'
import { limiter } from '../../lib/queue'
import { answeredLine, answersTo, learn, lineOf, NO_REPLIES, relearn, renewed, repliesOf, repliesText, type KnownReplies } from '../../lib/replies'
import { Badge, stateLook } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Chips } from '../../ui/Chips'
import { Dialog } from '../../ui/Dialog'
import { FeedButton } from '../../ui/FeedButton'
import { Select } from '../../ui/Select'
import { ShortId } from '../../ui/ShortId'
import { Spinner } from '../../ui/Spinner'
import { Skeleton } from '../../ui/Skeleton'
import { Who } from '../../ui/Who'
import { EntryWhole } from './EntryWhole'
import { HostMarksNote } from './HostMarksNote'
import { ReplyingTo, ReplyLines } from './ReplyLines'
import { GivenTo } from '../../components/AnswerWords'
import s from './Stream.module.css'

const readWhole = limiter(3)

/** After a redaction: how long words it may have taken out stay while their entry is read again, and how soon a read that was refused is made again. */
const LET_GO_MS = 1000
const AGAIN_MS = 3000

/**
 * Whether an entry read whole shows an attachment its text only names: its
 * row says when a file it cites was redacted, never one it names.
 */
function namesFile(e: EntryView): boolean {
  if (!e.refs?.length) return false
  const own = JSON.stringify([e.body, e.evidence, e.fields, e.decision])
  return e.refs.some((r) => !own.includes(`attachment:${r.id}`) && !own.includes(`"attachment":"${r.id}"`))
}

/** The entries read whole for their fields, or for the evidence they cite. */
const READ_WHOLE: readonly string[] = ['handoff', 'decision', 'finding', 'evidence', 'status']

/**
 * An entry read whole for its card. call() sends a busy read again quietly
 * (R394); a read refused for the rate (429) is sent once more here, after
 * its retry_after (within 250 ms to 2.5 s).
 */
async function readEntryWhole(ticket: string, id: string): Promise<EntryView> {
  try {
    return await getEntry(ticket, id)
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 429) throw e
    await new Promise((ok) => setTimeout(ok, busyDelays(e.problem.retry_after_ms)[0]))
    return getEntry(ticket, id)
  }
}

/** "n earlier replies": every reply to an entry, read alone; it adds them to what is known. */
async function earlierReplies(ticket: string, id: string, members?: readonly MemberView[]): Promise<(k: KnownReplies) => KnownReplies> {
  const r = await allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key: ticket }, query: { replies_to: id, state: 'all', limit: 200, cursor } } })), 'entries')
  return (k) => learn(k, { as_of_seq: r.as_of_seq, replies: [{ entry: id, total: r.total, lines: (r.entries ?? []).map((x) => (k.lines.get(x.id)?.redacted ? k.lines.get(x.id)! : lineOf(x, members))) }] })
}

export interface StreamHandle {
  next(): void
  prev(): void
  expand(): void
  reply(): boolean
  menu(): boolean
  /** Shows an entry; whole opens it too and brings it to the top (a link to it, R270). */
  goTo(id: string, whole?: boolean): void
  /** Whether news would wait behind "n new entries" now: something could move under the pointer (R175). */
  holds(): boolean
  show(f: Partial<EntryFilters>): void
  /** Goes to the mark where what is new to the reader begins: a filter is cleared for it, and older entries load up to it. */
  toNew(): void
  reload(): void
}

/** How many entries each chip holds; a count not yet read is "–" (audit F01). */
export type ChipCounts = Partial<Record<'all' | 'note' | 'question' | 'finding' | 'evidence', number>>

export type EntryMoveStart = 'resolved' | 'declined' | 'answered'

export interface StreamProps {
  /** What stands between the entries by time, oldest first: a project's moves (BAT-82). whole says that x opened it. */
  moves?: readonly { id: string; at: number; by?: string; fresh?: boolean; draw: (whole: boolean, onWhole: () => void) => ReactNode }[]
  /** The reader's last look, by the workspace's sequence, when something is new to them since: a mark stands where that begins. */
  newSince?: number
  ticket: string
  canWrite: boolean
  phone: boolean
  /** Entries the feed reported that this page has not shown: "n new entries". */
  newCount: number
  /** How many of the ticket's entries are collapsed to one line, for the count's title. */
  collapsedCount?: number
  /** The chips' counts. */
  counts?: ChipCounts
  /** The ticket's open questions, each with its newest correction, once read (useQuestionsToMe). */
  asked?: EntryRow[]
  /** Entries whose state the feed reported changed, re-read in place. */
  changed: { id: string; seq: number }[]
  onShownNew: () => void
  /** An open question's Reply, which answers it. */
  onReply: (r: EntryRow) => void
  /** Any other entry's Reply: a note to it, which tells its writer, by their whole handle (BAT-78). */
  onReplyTo?: (r: EntryRow, writer: string) => void
  /** Whose view it is, and the workspace's members: whom a Reply can tell. */
  viewer?: string
  members?: readonly MemberView[]
  onCorrect: (r: EntryRow) => void
  /** The entry's menu; with a move, opened on it (a finding's Resolve and Decline). */
  onMenu: (r: EntryRow, start?: EntryMoveStart) => void
  /** The newest entries, each time they are read with no filter, and whether there are older ones. */
  onNewest?: (rows: EntryRow[], more: boolean) => void
  /** The stream's rows as loaded, for the menu's supersede choices. */
  onRows?: (rows: EntryRow[]) => void
  /** The composer, the timeline's last item. */
  composer?: ReactNode
  /** A line under an entry's card: who picks the ticket up, under its newest hand-off. */
  afterEntry?: (r: EntryRow) => ReactNode
  /** The answers that wait on the viewer (R277): each drawn whole, never collapsed, and marked "Waits on you". */
  waiting?: ReadonlySet<string>
  /** The ticket's assign_request question, captioned "asked automatically". */
  requestEntry?: string
  handle?: Ref<StreamHandle>
}

/** How many older entries a link loads to reach its own in place (reach); a page holds up to 20. */
const REACH_ROWS = 200

export function Stream(p: StreamProps) {
  const [filters, setFilters] = useState<EntryFilters>(NO_FILTERS)
  const [read, setRows] = useState<EntryRow[]>([])
  // An open question's correction, as the ticket's open questions were last read: that read follows each correction. Any other's is its own row's.
  const { asked } = p
  const rows = useMemo(() => {
    const open = new Map(asked?.map((q) => [q.id, q]))
    return open.size ? read.map((r) => (open.has(r.id) ? { ...r, correction: open.get(r.id)?.correction } : r)) : read
  }, [read, asked])
  // The list's refs: the attachments its pages' entries cite (slice 4).
  // What the reads said of replies: the lines under each entry, and what each reply answers.
  const [known, setKnown] = useState(NO_REPLIES)
  const [listRefs, setListRefs] = useState<AttachmentInfo[]>([])
  const [cursor, setCursor] = useState<string>()
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<unknown>()
  const [focused, setFocused] = useState<string>()
  const [open, setOpen] = useState<Set<string>>(new Set())
  const [linked, setLinked] = useState<string>()
  // An entry a page loaded for goTo, gone to once the stream draws it.
  const [reaching, setReaching] = useState<{ id: string; whole: boolean }>()
  // The card a link asked for whole (R270): it opens once its height cuts
  // it, which may be only when its whole text arrives after the arrival.
  const [wholeFor, setWholeFor] = useState<string>()
  const [filtering, setFiltering] = useState(false)
  const list = useRef<HTMLOListElement>(null)
  const gen = useRef(0)
  const rowsRef = useRef(rows)
  rowsRef.current = rows
  // Where the older entries go on from, and the filters the rows were read with.
  const older = useRef<string>(undefined)
  const readWith = useRef<EntryFilters>(undefined)
  // The entry being read stays where it is when lines come in above it.
  const place = useRef<() => void>(undefined)
  // A redaction took words out since the rows were read: none of them is kept, nor a line under one.
  const gone = useRef(false)
  const again = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(again.current), [])
  const knownRef = useRef(known)
  knownRef.current = known
  const membersRef = useRef(p.members)
  membersRef.current = p.members
  // The moves come after the entries, and by themselves: they are drawn once it is remembered where the reader is, at an
  // entry a link opened, in the composer, or at what is in view.
  const [told, setTold] = useState<ReadonlySet<string>>(() => new Set())
  const moveIds = [...(p.moves ?? []).map((m) => m.id), ...(p.newSince === undefined ? [] : [NEW_MARK])].join()
  useLayoutEffect(() => {
    place.current?.()
    place.current = undefined
    // The line that read the rest of a long story goes with its button once there is no more: the reader goes on at what it brought.
    const next = moveIds.split(',')[0]
    if (focused === EARLIER && next && next !== EARLIER && document.activeElement === document.body) focusItem(next)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rows, told])
  useLayoutEffect(() => {
    const box = list.current
    place.current = box?.contains(document.activeElement) ? rememberFocus(box) : rememberPlace(box?.children ?? [])
    setTold(new Set(moveIds ? moveIds.split(',') : []))
  }, [moveIds])

  const onNewest = useRef(p.onNewest)
  onNewest.current = p.onNewest
  const load = useCallback(
    async (f: EntryFilters, after?: string) => {
      const g = after ? gen.current : ++gen.current
      if (!after) clearTimeout(again.current)
      setLoading(true)
      setError(undefined)
      try {
        const send = gone.current ? afterRedaction : <T,>(read: () => Promise<T>) => read()
        const read = (cursor?: string) => send(() => call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key: p.ticket }, query: filterQuery(f, cursor) } })))
        let r = await read(after)
        if (g !== gen.current) return
        const got = r.entries ?? []
        const xs = rowsRef.current
        let refs = r.refs ?? []
        const afresh = !after && gone.current
        if (afresh) {
          // As many as the reader had, and the lines they had opened, before
          // any is swapped: nothing they read goes and comes back.
          let said = learn(NO_REPLIES, r)
          while (readWith.current === f && got.length < xs.length && r.next_cursor) {
            const more = await read(r.next_cursor).catch(() => undefined)
            if (g !== gen.current) return
            // Those read are shown, and the reader loads on from there.
            if (!more) break
            r = more
            got.push(...(r.entries ?? []))
            refs = mergeRefs(refs, r.refs)
            said = learn(said, r)
          }
          for (const [id, lines] of knownRef.current.under) {
            if (lines.size <= (said.under.get(id)?.size ?? 0) || !got.some((x) => x.id === id)) continue
            const all = await send(() => earlierReplies(p.ticket, id, membersRef.current)).catch(() => undefined)
            if (g !== gen.current) return
            if (all) said = all(said)
          }
          gone.current = false
          setKnown(said)
        }
        // The newest page read again leaves the older entries the reader has
        // loaded, while it joins on to them and no filter chooses them.
        const joined = after || afresh || readWith.current !== f || filtersOn(f) ? undefined : renewed(xs, got)
        // The first read has nothing being read yet: the list holds the composer alone.
        if (!after && xs.length > 0) place.current = rememberPlace(list.current?.children ?? [])
        rowsRef.current = after ? [...xs, ...got.filter((x) => !xs.some((y) => y.id === x.id))] : (joined ?? got)
        if (!joined) older.current = r.next_cursor || undefined
        readWith.current = f
        // Somebody may write in the composer before the first entries come in above it.
        if (!after && xs.length === 0) place.current = rememberFocus(list.current)
        setRows(rowsRef.current)
        if (!afresh) setKnown((k) => learn(after || joined ? k : NO_REPLIES, r))
        setListRefs((had) => (after || joined ? mergeRefs(had, refs) : refs))
        setCursor(older.current)
        setTotal(r.total)
        if (!after && !filtersOn(f)) onNewest.current?.(rowsRef.current, !!older.current)
        return { entries: got, next: older.current }
      } catch (e) {
        if (g !== gen.current) return
        setError(e)
        // Rows read before a redaction may hold its words: they are read again until the server answers.
        clearTimeout(again.current)
        if (gone.current) again.current = setTimeout(() => void load(f), AGAIN_MS)
      } finally {
        if (g === gen.current) setLoading(false)
      }
    },
    [p.ticket],
  )

  useEffect(() => {
    void load(filters)
  }, [load, filters])
  useOnRedaction(() => {
    gone.current = true
    void load(filters)
  })

  const onRows = p.onRows
  useEffect(() => onRows?.(rows), [rows, onRows])

  // A state change the feed reported: the row, and the entry's line under
  // what it answers, is re-read and changed in place, never moved.
  const lastChanged = useRef(0)
  useEffect(() => {
    const fresh = p.changed.filter((c) => c.seq > lastChanged.current)
    if (fresh.length === 0) return
    lastChanged.current = Math.max(...fresh.map((c) => c.seq))
    for (const c of fresh) {
      if (!rows.some((r) => r.id === c.id) && !knownRef.current.lines.has(c.id)) continue
      void getEntry(p.ticket, c.id)
        .then((e) => {
          setRows((xs) => xs.map((r) => (r.id === e.id ? { ...r, state: e.state, version: e.version, why: e.why, correction: e.correction } : r)))
          setKnown((k) => relearn(k, e))
        })
        .catch(() => {})
    }
  }, [p.changed, p.ticket, rows])

  /** Whom Reply on an entry writes to, its button and the key r alike; undefined where it offers none. */
  const replyTo = (r: EntryRow, whole?: EntryView) => {
    const writer = writerOf(r, whole)
    return p.canWrite && repliesTo(r, writer, p.viewer, p.members) ? writer : undefined
  }
  // Each entry's replies, whichever page or filter leaves them out (lib/replies).
  const replies = repliesOf(rows, known, p.members)
  // An answer that waits on the viewer is never a collapsed line (R277).
  const drawnShut = (r: EntryRow) => drawnCollapsed(r, replies, p.waiting)
  // The timeline is oldest first, so the newest entry sits by the composer (R121b).
  // A run of collapsed ones divides where what is new to the reader begins.
  const asc = [...rows].reverse()
  const isNew = (r: EntryRow) => r.seq > p.newSince! && authorOf(r, p.members) !== p.viewer
  const firstNew = p.newSince === undefined ? -1 : asc.findIndex(isNew)
  const items = firstNew > 0 ? [...groupStream(asc.slice(0, firstNew), drawnShut), ...groupStream(asc.slice(firstNew), drawnShut)] : groupStream(asc, drawnShut)
  const on = filtersOn(filters)
  // The moves stand between the entries that are drawn: none under a filter, and none older than the entries still to load.
  const from = cursor ? Math.min(...rows.map((r) => r.created_at)) : 0
  const moves = on || (loading && rows.length === 0) ? [] : (p.moves ?? []).filter((m) => m.at >= from && told.has(m.id))
  const woven = weave(items, (it) => (it.kind === 'entry' ? it.row : it.rows[0]!).created_at, moves, (id) => open.has(id), on || !told.has(NEW_MARK) || p.newSince === undefined ? undefined : { item: (it) => (it.kind === 'entry' ? [it.row] : it.rows).some(isNew), move: (m) => !!m.fresh && m.by !== p.viewer })
  /** The focusable items in order: an entry, a collapsed line, a run, a move, or a long run of moves' line. */
  const order = woven.flatMap((w) => {
    if (w.kind === 'move') return [w.move.id]
    if (w.kind === 'more') return [w.id]
    if (w.kind === 'new') return [NEW_MARK]
    const it = w.item
    return it.kind === 'entry' ? [it.row.id] : open.has(it.id) ? [it.id, ...it.rows.map((r) => r.id)] : [it.id]
  })

  function focusItem(id: string, block: ScrollLogicalPosition = 'nearest') {
    setFocused(id)
    const el = list.current?.querySelector<HTMLElement>(`[data-item="${CSS.escape(id)}"]`)
    el?.focus({ preventScroll: true })
    el?.scrollIntoView({ block })
  }
  function step(d: 1 | -1) {
    if (order.length === 0) return
    const i = focused ? order.indexOf(focused) : -1
    focusItem(order[Math.max(0, Math.min(order.length - 1, i < 0 ? 0 : i + d))])
  }
  function toggle(id: string) {
    // The reader's own Show all or Show less settles it: a link's ask lapses.
    setWholeFor(undefined)
    setOpen((xs) => {
      const n = new Set(xs)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  }
  const focusedRow = rows.find((r) => r.id === focused)

  /**
   * Shows an entry a line names: focused when loaded (its group opened),
   * else in a dialog. whole, for a link to the entry (#entry-<id>), opens
   * the entry itself too, a collapsed line or a card its height cuts, and
   * brings it to the top of the view, so it is read whole there (R270); a
   * link's entry older than the pages loaded is reached in place (reach).
   * One that a filter leaves out opens in the dialog at once.
   */
  function goTo(id: string, whole = false) {
    const row = rows.find((r) => r.id === id)
    const line = known.lines.get(id)
    if (!row && line && ((filters.types.length > 0 && !(filters.types as string[]).includes(line.type)) || (filters.author_kind && filters.author_kind !== line.author_kind))) return setLinked(id)
    if (row) {
      const run = items.find((it): it is Extract<StreamItem, { kind: 'run' }> => it.kind === 'run' && it.rows.some((r) => r.id === id))
      const opens = (ids: string[]) => setOpen((xs) => new Set([...xs, ...ids]))
      if (run && !open.has(run.id)) opens([run.id])
      if (whole && drawnShut(row)) opens([id])
      // A card opens only when its height cuts it (a whole one would only
      // gain Show less): the card itself says when, as its text arrives.
      else if (whole && !open.has(id)) setWholeFor(id)
      setTimeout(() => focusItem(id, whole ? 'start' : 'nearest'), 0)
    } else if (p.newCount > 0) {
      // "a later entry" that waits in the news: the news is shown, and the
      // entry focused, rather than a dialog over the stream (round 2, R2-32).
      p.onShownNew()
      void load(filters).then((r) => {
        if (r?.entries.some((e) => e.id === id)) setReaching({ id, whole })
        else if (r && whole) void reach(id, r.next)
        else setLinked(id)
      })
    } else if (whole) void reach(id, cursor)
    else setLinked(id)
  }

  /**
   * A link's entry older than the pages loaded (R270): older pages load,
   * one at a time, until one holds it, and it is gone to in place, whole
   * and marked, as a recent one. It opens in the dialog only when still out
   * of reach: past REACH_ROWS entries, where a link would pull hundreds more
   * into the page and keep the reader waiting on them; past the
   * oldest page, an id the stream does not hold; or on a filtered stream
   * that leaves it out. A load the reader's own filters overtake ends it.
   */
  async function reach(id: string, after: string | undefined) {
    const g = gen.current
    for (let n = 0; after && n < REACH_ROWS; ) {
      const r = await load(filters, after)
      if (!r) break
      if (r.entries.some((e) => e.id === id)) return setReaching({ id, whole: true })
      n += Math.max(1, r.entries.length)
      after = r.next
    }
    if (g === gen.current) setLinked(id)
  }
  // The entry reached is gone to once the stream holds it, by that render's goTo.
  const goToNow = useRef(goTo)
  goToNow.current = goTo
  useEffect(() => {
    if (!reaching || !rows.some((r) => r.id === reaching.id)) return
    setReaching(undefined)
    goToNow.current(reaching.id, reaching.whole)
  }, [rows, reaching])

  // Gone to once the rows are those of no filter and reach back to the look, or as far as a link's would.
  const [toNew, setToNew] = useState(false)
  useEffect(() => {
    if (!toNew || loading) return
    if (!error && readWith.current !== filters) return
    if (!error && cursor && rows.length < REACH_ROWS && rows.every((r) => r.seq > (p.newSince ?? 0))) return void load(filters, cursor)
    setToNew(false)
    focusItem(NEW_MARK, 'start')
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [toNew, loading, error, rows, cursor, filters])

  useImperativeHandle(p.handle, () => ({
    next: () => step(1),
    prev: () => step(-1),
    expand: () => focused && toggle(focused),
    reply: () => {
      const r = focusedRow
      if (r?.type === 'question' && r.state === 'open' && p.canWrite) {
        p.onReply(r)
        return true
      }
      const note = (whole?: EntryView) => {
        const to = r && replyTo(r, whole)
        if (to) p.onReplyTo?.(r!, to)
        return !!to
      }
      if (!r || !p.canWrite || writerOf(r)) return note()
      // Its row may have cut the writer's handle: the entry says it whole.
      void getEntry(p.ticket, r.id).then(note, () => undefined)
      return true
    },
    menu: () => {
      if (focusedRow && p.canWrite) {
        p.onMenu(focusedRow)
        return true
      }
      return false
    },
    goTo,
    holds: () => filtersOn(filters) > 0 || !showAtOnce({ empty: rows.length === 0, hidden: document.visibilityState === 'hidden', ...stillnessOf([list.current]) }),
    show: (f) => setFilters({ ...NO_FILTERS, ...f }),
    toNew: () => {
      if (on) setFilters(NO_FILTERS)
      setToNew(true)
    },
    reload: () => void load(filters),
  }))

  // The quiet filters: author, state and confidence (the chips are the types).
  const quiet = (filters.state !== 'all' ? 1 : 0) + (filters.author_kind ? 1 : 0) + (filters.confidence ? 1 : 0)

  // News loads at once when nothing would move under the person (R175;
  // round 2, R2-32): the entries it adds are marked new for a moment. It is
  // asked once for each rise in the count, at the read that brings it, as
  // The Dashboard and Decide ask: once held, news stays behind "n new
  // entries" until the reader shows it or more arrives, so the page moving
  // its own layout (the AskedBar drawn above) never shows it under them.
  const onShownNew = p.onShownNew
  const atOnce = useAtOnce(() => [list.current])
  const { fresh, arrived, mark } = useFresh()
  const before = useRef<Set<string> | null>(null)
  // The count the hold was last asked at and held; 0 once the news is shown.
  // A count that falls lowers it, to 0 or to what is left (a reload that
  // already holds some of the news), so the next rise is asked again.
  const held = useRef(0)
  useEffect(() => {
    if (p.newCount < held.current) held.current = p.newCount
    if (p.newCount <= held.current || on || loading || error) return
    if (!atOnce(rowsRef.current.length === 0)) {
      held.current = p.newCount
      return
    }
    before.current = new Set(rowsRef.current.map((r) => r.id))
    onShownNew()
    void load(filters)
  }, [p.newCount, rows.length, on, loading, error, onShownNew, load, filters, atOnce])
  useEffect(() => {
    const had = before.current
    if (!had || loading) return
    before.current = null
    mark(rows.filter((r) => !had.has(r.id)).map((r) => r.id))
  }, [rows, loading, mark])
  // A collapsed row names the entry it points at by type and time, when the
  // stream holds it, not by its id (audit F16).
  const byId = new Map(rows.map((r) => [r.id, r]))
  const answeredOf = answeredQuestions(rows)
  const nameOf = (id: string) => {
    const t = byId.get(id)
    return t ? entryName(t, Date.now()) : undefined
  }
  const evidenceOf = (id: string) => {
    const t = byId.get(id)
    return t ? evidenceName(t, Date.now()) : undefined
  }
  const empty = on === 0 && !loading && total === 0 && rows.length === 0
  const shownAll = !cursor && rows.length >= total
  // No count over nothing (round 1, R1-16): the empty state says it.
  const countText = (loading && rows.length === 0) || (empty && p.newCount === 0) ? '' : shownAll && !on ? plural(total + p.newCount, 'entry', 'entries') : `Showing ${rows.length} of ${plural(total + (on ? 0 : p.newCount), 'entry', 'entries')}${on ? ' matching' : ''}`

  const chip = chipOf(filters.types)
  const chips = ACTIVITY_CHIPS.map((c) => ({ id: c.id, label: c.label, count: p.counts ? (p.counts[c.id as keyof ChipCounts] ?? '–') : undefined }))
  const selects = <QuietFilters value={filters} onChange={setFilters} />

  async function readEarlier(id: string) {
    setKnown(await earlierReplies(p.ticket, id, p.members))
  }
  /** An entry's two ends (BAT-78): what it answers, and the lines of its replies. Each leads to the whole entry there. */
  const ends = (r: EntryRow) => {
    const to = answersTo(r)
    const under = replies.get(r.id)
    return {
      top: to && <ReplyingTo id={to} answer={r.type === 'answer'} to={answeredLine(r, known, (id) => byId.get(id), p.members)} viewer={p.viewer} onGo={(id) => goTo(id, true)} />,
      foot: under && <ReplyLines replies={under} writer={authorOf(r, p.members)} now={Date.now()} onEarlier={() => readEarlier(r.id)} onGo={(id) => goTo(id, true)} />,
      count: under && repliesText(under),
    }
  }

  const card = (r: EntryRow) => (
    <EntryCard
      key={r.id}
      ticket={p.ticket}
      row={r}
      requestEntry={p.requestEntry}
      after={p.afterEntry?.(r)}
      waits={p.waiting?.has(r.id)}
      {...ends(r)}
      answered={r.type !== 'answer' ? answeredOf.get(r.id) : undefined}
      canWrite={p.canWrite}
      focused={focused === r.id}
      showAll={open.has(r.id)}
      onShowAll={() => toggle(r.id)}
      openWhenCut={wholeFor === r.id}
      onOpenWhole={() => {
        setWholeFor(undefined)
        setOpen((xs) => new Set([...xs, r.id]))
      }}
      onFocus={() => setFocused(r.id)}
      onReply={() => p.onReply(r)}
      replyTo={(whole) => replyTo(r, whole)}
      onReplyTo={(writer) => p.onReplyTo?.(r, writer)}
      onMenu={(start) => p.onMenu(r, start)}
      onGo={(id) => goTo(id)}
      nameOf={nameOf}
      evidenceOf={evidenceOf}
      listRefs={listRefs}
      fresh={fresh.has(r.id)}
    />
  )

  return (
    <section className={s.activity} id="entries" aria-labelledby="entries-title" data-testid="stream" data-block="activity">
      <div className={s.head} data-testid="stream-head">
        <h2 id="entries-title" className={s.title}>
          Activity
        </h2>
        {/* How many show, the word "collapsed" explained in its title (round 2, R2-25). */}
        <span className={s.count} role="status" data-testid="stream-count" data-loading={loading && rows.length === 0 ? '' : undefined} title={COLLAPSED_WHY}>
          {countText}
          {!on && p.newCount > 0 && !loading ? ` · ${p.newCount} new` : ''}
        </span>
        {/* How many entries loaded at once, said once to a screen reader. */}
        <span className="sr-only" aria-live="polite" data-testid="stream-arrived">
          {arrived > 0 ? `${plural(arrived, 'new entry', 'new entries')} shown` : ''}
        </span>
        {!empty && (
          <div className={s.tools} data-testid="stream-tools">
            <Chips
              chips={chips}
              value={chip}
              onChange={(id) => setFilters((f) => ({ ...f, types: [...(ACTIVITY_CHIPS.find((c) => c.id === id)?.types ?? [])] }))}
              label="Show"
              className={s.chips}
              testid="filters-chips"
            />
            <Button size="sm" variant="ghost" icon={<Filter size={14} />} onClick={() => setFiltering(!filtering)} aria-expanded={p.phone ? undefined : filtering} data-testid="filters-open">
              Filter{quiet ? ` · ${quiet}` : ''}
            </Button>
          </div>
        )}
      </div>
      {!p.phone && filtering && (
        <div className={s.quiet}>
          {selects}
          {on > 0 && (
            <Button size="sm" variant="ghost" onClick={() => setFilters(NO_FILTERS)} data-testid="filters-clear">
              Clear filters
            </Button>
          )}
        </div>
      )}
      <ProblemNotice error={error} />
      {loading && rows.length === 0 && !error && <Skeleton kind="rows" what="Loading the entries" rows={3} testid="stream-skeleton" />}
      {!loading && rows.length === 0 && !error && !(p.newCount > 0 && !on) && moves.length === 0 && (
        <p className={s.empty} data-testid="stream-empty">
          {on ? 'No entries match these filters.' : p.canWrite ? 'No entries yet. Write the first below: a note, a status, a question, evidence, a finding or a hand-off.' : 'No entries yet.'}
        </p>
      )}
      <ol ref={list} className={s.feed} aria-label="Entries, oldest first">
        {/* Older entries load at the top of the timeline (.feed-row, .feed-btn). */}
        {cursor && (
          <li className={s.feedRow}>
            <FeedButton onClick={() => void load(filters, cursor)} disabled={loading} data-testid="load-older">
              {loading ? <Spinner size={12} label="" /> : null}
              Show older entries
            </FeedButton>
          </li>
        )}
        {woven.map((w) => {
          if (w.kind === 'move') {
            const { id, draw } = w.move
            return (
              <li key={id} className={cx(s.entry, s.move, w.after && s.moveAfter)}>
                <span className={s.dot} aria-hidden="true" />
                <div className={cx(s.moveLine, focused === id && s.focused)} tabIndex={-1} data-item={id} data-testid="stream-move" onFocus={() => setFocused(id)}>
                  {draw(open.has(id), () => toggle(id))}
                </div>
              </li>
            )
          }
          if (w.kind === 'more')
            return (
              <li key={w.id} className={cx(s.entry, s.move)}>
                <span className={s.dot} aria-hidden="true" />
                <div className={cx(s.moveLine, focused === w.id && s.focused)} tabIndex={-1} data-item={w.id} data-testid="stream-moves-more" onFocus={() => setFocused(w.id)}>
                  <Button variant="link" size="sm" onClick={() => toggle(w.id)} aria-expanded={w.open}>
                    {w.open ? 'Hide' : 'Show'} {plural(w.n, 'earlier change')}
                  </Button>
                </div>
              </li>
            )
          if (w.kind === 'new')
            return (
              <li key={NEW_MARK} className={cx(s.entry, s.move)}>
                <span className={s.dot} aria-hidden="true" />
                <div className={cx(s.newMark, focused === NEW_MARK && s.focused)} tabIndex={-1} data-item={NEW_MARK} data-testid="stream-new" onFocus={() => setFocused(NEW_MARK)}>
                  New since you looked
                </div>
              </li>
            )
          const it = w.item
          return it.kind === 'entry' ? (
            drawnShut(it.row) ? (
              <CollapsedLine key={it.row.id} ticket={p.ticket} row={it.row} open={open.has(it.row.id)} focused={focused === it.row.id} fresh={fresh.has(it.row.id)} onToggle={() => toggle(it.row.id)} onFocus={() => setFocused(it.row.id)} onGo={(id) => goTo(id)} nameOf={nameOf} rowOf={(id) => byId.get(id)} {...ends(it.row)} />
            ) : (
              card(it.row)
            )
          ) : (
            <li key={it.id} className={s.entry}>
              <span className={s.dot} aria-hidden="true" />
              <div className={s.runBox}>
                <div className={cx(s.run, focused === it.id && s.focused)} tabIndex={-1} data-item={it.id} data-testid="collapsed-run" onFocus={() => setFocused(it.id)}>
                  <span>
                    {plural(it.rows.length, 'collapsed entry', 'collapsed entries')}: {runText(it.rows)}
                  </span>
                  <Button variant="link" size="sm" onClick={() => toggle(it.id)} aria-expanded={open.has(it.id)}>
                    {open.has(it.id) ? 'Hide' : 'Expand'}
                  </Button>
                </div>
                {open.has(it.id) && (
                  <ol className={s.runList}>
                    {it.rows.map((r) => (
                      <CollapsedLine key={r.id} ticket={p.ticket} row={r} open={open.has(r.id)} focused={focused === r.id} onToggle={() => toggle(r.id)} onFocus={() => setFocused(r.id)} onGo={(id) => goTo(id)} nameOf={nameOf} rowOf={(id) => byId.get(id)} {...ends(r)} bare />
                    ))}
                  </ol>
                )}
              </div>
            </li>
          )
        })}
        {/* New entries wait at the end, above the composer (.feed-btn.new). */}
        {p.newCount > 0 && (
          <li className={s.feedRow}>
            <FeedButton
              news
              data-testid="new-entries"
              onClick={() => {
                p.onShownNew()
                void load(filters)
              }}
            >
              {plural(p.newCount, 'new entry', 'new entries')}: show
            </FeedButton>
          </li>
        )}
        {/* The composer, the timeline's last item, on its pencil mark. */}
        {p.composer && (
          <li className={s.entry} data-testid="composer-item">
            <span className={s.icon} aria-hidden="true">
              <Pencil size={14} />
            </span>
            <div className={s.composer}>{p.composer}</div>
          </li>
        )}
      </ol>
      {loading && rows.length > 0 && !cursor && <Spinner size={14} label="Loading entries" />}
      {p.phone && filtering && (
        <Dialog
          title="Filter entries"
          fill
          onClose={() => setFiltering(false)}
          footer={
            <>
              {on > 0 && (
                <Button onClick={() => setFilters(NO_FILTERS)} data-testid="filters-clear">
                  Clear filters
                </Button>
              )}
              <Button variant="primary" onClick={() => setFiltering(false)}>
                Show entries
              </Button>
            </>
          }
        >
          {selects}
        </Dialog>
      )}
      {linked && <LinkedEntry ticket={p.ticket} id={linked} onClose={() => setLinked(undefined)} />}
    </section>
  )
}

/** What "collapsed" means, for the count's title (round 2, R2-25). */
const COLLAPSED_WHY = 'An entry collapses to one line once it is answered, resolved, superseded or corrected, or once it is older than the last hand-off or 14 days. The Entry state filter shows them.'

/** The quiet filters behind Filter: state, author kind and confidence. */
function QuietFilters({ value: f, onChange }: { value: EntryFilters; onChange: (f: EntryFilters) => void }) {
  // Values that name themselves, their labels for screen readers only, as
  // Decide's filters do (round 3, R3-42).
  return (
    <div className={s.selects} data-testid="filters">
      <Select label="Entry state" hideLabel name="state" value={f.state} onChange={(e) => onChange({ ...f, state: e.target.value as EntryFilters['state'] })} options={STATE_CHOICES.map((c) => (c.value === 'all' ? { ...c, label: 'Every state' } : c))} />
      <Select
        label="Author"
        hideLabel
        name="author_kind"
        value={f.author_kind}
        onChange={(e) => onChange({ ...f, author_kind: e.target.value as EntryFilters['author_kind'] })}
        options={[
          { value: '', label: 'Any author' },
          { value: 'human', label: 'By humans' },
          { value: 'agent', label: 'By agents' },
        ]}
      />
      <Select
        label="Confidence"
        hideLabel
        name="confidence"
        value={f.confidence}
        onChange={(e) => onChange({ ...f, confidence: e.target.value as EntryFilters['confidence'] })}
        options={[{ value: '', label: 'Any confidence' }, { value: 'verified', label: 'Verified' }, { value: 'inferred', label: 'Inferred' }, { value: 'assumed', label: 'Assumed' }]}
      />
    </div>
  )
}

/** The rail's icon for an entry's type. */
export function TypeIcon({ type }: { type: string }) {
  const p = { size: 14 }
  switch (type) {
    case 'question':
      return <Question {...p} />
    case 'answer':
      return <Reply {...p} />
    case 'finding':
      return <Flag {...p} />
    case 'evidence':
      return <Shield {...p} />
    case 'handoff':
      return <Handoff {...p} />
    case 'status':
      return <Pulse {...p} />
    case 'correction':
      return <Pencil {...p} />
    case 'decision':
      return <Fork {...p} />
    default:
      return <Note {...p} />
  }
}

/** An entry's type as its head names it: "Finding F1", "Evidence checkout-runs", "Question". */
export function typeName(r: EntryRow): ReactNode {
  const word = TYPE_LABELS[r.type] ?? r.type
  if (r.type === 'finding' && r.number) return `${word} ${r.number}`
  if (r.type === 'evidence' && r.evidence_key) {
    return (
      <>
        {word} <span className={s.mono}>{r.evidence_key}</span>
      </>
    )
  }
  return word
}

/** The question an answer is to, by its asker and time: "impl-1’s question of 10:31", or "an earlier question" when it is not loaded. */
export function questionName(q: Pick<EntryRow, 'author' | 'created_at'> | undefined): string {
  return q ? `${q.author}’s question of ${dayClock(q.created_at, Date.now())}` : 'an earlier question'
}

/** An entry's state, when it is not current: an open finding in the warning tone, a settled one with its tick. */
export function StateBadge({ row, testid }: { row: EntryRow; testid?: string }) {
  if (row.state === 'current') return null
  // An open finding waits on someone: the warning tone and its mark, as
  // ticket.html draws it; an answered question, the settled tick.
  if (row.type === 'finding' && row.state === 'open') {
    return (
      <Badge tone="warning" testid={testid}>
        <Warning size={12} />
        open
      </Badge>
    )
  }
  const look = stateLook(row.state)
  return (
    <Badge {...look} testid={testid}>
      {look.tone === 'success' && <Check size={12} />}
      {/* A question closed with its ticket (R209) says so. */}
      {row.state === 'closed' ? 'closed with the ticket' : row.state}
    </Badge>
  )
}

export interface CardProps {
  ticket: string
  row: EntryRow
  /** The question the board asked to have the ticket assigned (assign_request's entry): captioned "asked automatically". */
  requestEntry?: string
  /** It loaded at once from the live feed: marked new for a moment (R175). */
  fresh?: boolean
  /** What a reply or an answer answers, under its head (ReplyingTo). */
  top?: ReactNode
  /** The lines of its replies, under its links (ReplyLines). */
  foot?: ReactNode
  /** The question an entry other than an answer answered, when the stream holds it: "answers lead’s question of 13:20". */
  answered?: EntryRow
  canWrite: boolean
  focused: boolean
  showAll: boolean
  onShowAll: () => void
  /** A link asked for it whole: it opens as soon as its height cuts it (R270). */
  openWhenCut?: boolean
  onOpenWhole?: () => void
  onFocus: () => void
  onReply: () => void
  /** Whom Reply beside the "…" writes to, once the entry read whole says it where its row can't. */
  replyTo?: (whole?: EntryView) => string | undefined
  onReplyTo?: (writer: string) => void
  onMenu: (start?: EntryMoveStart) => void
  onGo: (id: string) => void
  /** The entry an id names, in words, when the stream holds it. */
  nameOf: (id: string) => string | undefined
  /** A piece of evidence an id names, by its key and time. */
  evidenceOf: (id: string) => string | undefined
  /** The list's refs, for an excerpt; an entry read whole brings its own. */
  listRefs: readonly AttachmentInfo[]
  /** A line at the card's foot (the ready line). */
  after?: ReactNode
  /** An answer that waits on the viewer (R277): the accent rail, border and tint, and "Waits on you" above its foot. */
  waits?: boolean
}

/** An entry in the timeline: its rail icon and its card, clamped to 8 lines with "Show all". */
export function EntryCard(p: CardProps) {
  const r = p.row
  // A row's excerpt is one line, cut to fit the list's budget. A cut one,
  // or one that joined the body's lines (BAT-80), is read whole, so the
  // card keeps its paragraphs. A hand-off and a decision's entry are read
  // for their fields; a finding, evidence and a status for the evidence
  // they cite. An answer that waits on the viewer is read whole too, as its
  // collapsed line would open (R277).
  // A row that says all of its entry has no use for a whole one, as once its
  // words are redacted: one read before is let go of. A redaction leaves the
  // version as it was, so the row says it was redacted, and is read again
  // after each one: that one may be of it.
  const readIt = r.truncated || r.joined || p.waits || READ_WHOLE.includes(r.type)
  const [read, setRead] = useState<EntryView>()
  const whole = readIt ? read : undefined
  const redactions = useRedactions()
  const again = r.redacted ? redactions + 1 : 0
  const readAt = useRef<number>(undefined)
  const body = useRef<HTMLDivElement>(null)
  const cut = useOverflow(body, [whole, p.showAll, r.excerpt])
  // A link asked for it whole: open it once cut, when the excerpt or the
  // entry read whole (which may arrive later) is taller than the clamp.
  const { openWhenCut, onOpenWhole } = p
  useEffect(() => {
    if (openWhenCut && cut) onOpenWhole?.()
  }, [openWhenCut, cut, onOpenWhole])
  // A read that still fails is never hidden (BAT-175): Retry reads it again,
  // and the failure stays said until a read answers.
  const [failed, setFailed] = useState(false)
  const [retrying, setRetrying] = useState(false)
  const [tries, setTries] = useState(0)
  const line = useRef<HTMLParagraphElement>(null)
  useOnRedaction(() => {
    if (!read || !namesFile(read)) return
    readAt.current = -1
    setTries((n) => n + 1)
  })
  useEffect(() => {
    if (!readIt) return
    let live = true
    // Read before a redaction, it may hold the words: they are not kept while a busy server is slow to answer, nor once it refuses.
    const due = readAt.current !== undefined && readAt.current !== again
    const timers: ReturnType<typeof setTimeout>[] = []
    if (due) timers.push(setTimeout(() => setRead(undefined), LET_GO_MS))
    const get = () => readWhole(() => readEntryWhole(p.ticket, r.id))
    void (due ? afterRedaction(get) : get()).then(
      (e) => {
        if (!live) return
        // Retry goes with its line: a keyboard's focus stays on the card (WCAG 2.4.3).
        if (line.current?.contains(document.activeElement)) line.current.closest('article')?.focus({ preventScroll: true })
        timers.forEach(clearTimeout)
        readAt.current = again
        setRead(e)
        setFailed(false)
        setRetrying(false)
      },
      () => {
        if (!live) return
        if (due) {
          setRead(undefined)
          timers.push(setTimeout(() => setTries((n) => n + 1), AGAIN_MS))
        }
        setFailed(true)
        setRetrying(false)
      },
    )
    return () => {
      live = false
      timers.forEach(clearTimeout)
    }
  }, [p.ticket, r.id, readIt, r.version, tries, again])
  // What a failed read leaves out: the rest of a cut body, a hand-off's or a
  // decision's fields, or the line breaks of a body its excerpt set on one
  // line (BAT-80). The excerpt stays an excerpt, its "…" and all.
  const unread = failed && !whole && (r.truncated || r.joined || r.type === 'handoff' || r.type === 'decision')
  const label = (TYPE_LABELS[r.type] ?? 'entry').toLowerCase()
  const unreadWhat = r.type === 'handoff' ? 'This hand-off' : r.joined && r.type !== 'decision' ? `This ${label}’s line breaks` : `The rest of this ${label}`
  const text = whole?.body ?? (r.type === 'handoff' ? '' : r.excerpt + (r.truncated ? '…' : ''))
  const openFinding = r.type === 'finding' && r.state === 'open'
  const openQuestion = r.type === 'question' && r.state === 'open'
  const evidence = (whole?.evidence ?? []) as EvidenceRef[]
  // The pictures its text and evidence cite: from the read that gave the text.
  const refs = whole ? whole.refs : p.listRefs
  // A correction names its entry, and a review's finding its review, in the link row; what a reply answers stands at its top.
  const target = answersTo(r) ? undefined : r.target
  const linkRow = (r.type === 'question' && r.addressee) || r.at || target || evidence.length > 0
  const actions = p.canWrite && (openQuestion || openFinding)
  // An answer that waits on the viewer has its Reply under it.
  const replyTo = p.waits ? undefined : p.replyTo?.(whole)
  const article = (
    <article
      className={cx(s.card, p.focused && s.focused)}
      data-fresh={p.fresh ? '' : undefined}
      data-waits={p.waits ? '' : undefined}
      tabIndex={-1}
      data-item={r.id}
      data-entry={r.id}
      data-type={r.type}
      data-state={r.state}
      data-testid="entry"
      id={`entry-${r.id}`}
      aria-label={`${entryTitle(r)} by ${r.author}`}
      onFocus={p.onFocus}
    >
      <header className={s.cardHead}>
        <span className={s.headMain}>
          <Who handle={r.author} kind={r.author_kind} tone="strong" />
          <span className={s.type} data-testid="entry-type">
            {typeName(r)}
          </span>
          {p.answered && (
            <span data-testid="entry-answers">
              answers{' '}
              <a
                className={s.headLink}
                href={`#entry-${p.answered.id}`}
                title={p.answered.id}
                onClick={(e) => {
                  e.preventDefault()
                  p.onGo(p.answered!.id)
                }}
              >
                {questionName(p.answered)}
              </a>
            </span>
          )}
          <StateBadge row={r} testid="entry-state" />
          {r.verdict && (
            <Badge tone={r.verdict === 'READY' ? 'success' : 'danger'} testid="entry-verdict">
              {r.verdict === 'READY' ? 'Ready' : 'Not ready'}
            </Badge>
          )}
          {r.severity && <Badge testid="entry-severity">{r.severity}</Badge>}
          {r.confidence && <Badge tone={r.confidence === 'verified' ? 'success' : 'neutral'}>{r.confidence}</Badge>}
        </span>
        {/* The time at the right, and the "…" after it, on the first line
            whatever wraps at the left. */}
        <span className={cx(s.headEnd, replyTo && s.withReply)}>
          <time className={s.when} dateTime={new Date(r.created_at).toISOString()} title={dateTime(r.created_at)}>
            <span className={s.long}>{ago(r.created_at, Date.now())}</span>
            {replyTo && <span className={s.short}>{agoTight(r.created_at, Date.now())}</span>}
          </time>
          {replyTo && (
            <Button size="sm" variant="ghost" className={s.reply} onClick={() => p.onReplyTo?.(replyTo)} aria-label={`Reply to ${replyTo}`} title="Reply" aria-keyshortcuts="r" data-testid="entry-reply-to" icon={<Reply size={14} />} />
          )}
          {p.canWrite && (
            // Correct is in the "…" menu, as "Correct this entry…" (round 1, R1-17).
            <Button size="sm" variant="ghost" className={s.menu} onClick={() => p.onMenu()} aria-label={`More for ${menuSubject(r)} of ${ago(r.created_at, Date.now())}`} aria-keyshortcuts="." data-testid="entry-menu" icon={<Dots size={14} />} />
          )}
        </span>
      </header>
      {p.top}
      {/* An answer given to words of its question that hold no more (BAT-326). */}
      <GivenTo words={r.given_to} className={s.givenTo} />
      {/* A corrected question (BAT-325), answered ones too: the words that hold, then those it was asked in. */}
      {r.correction && (
        <div className={s.corrected} data-testid="entry-corrected">
          <p>
            <b>Corrected {dayClock(r.correction.created_at, Date.now())}:</b> {wordsNow(r)}{' '}
            <a
              href={`#entry-${r.correction.id}`}
              onClick={(e) => {
                e.preventDefault()
                p.onGo(r.correction!.id)
              }}
            >
              Go to the correction
            </a>
          </p>
          <p className={s.askedAs}>As it was asked:</p>
        </div>
      )}
      {text && r.type !== 'decision' && (
        <div ref={body} className={cx(s.body, !p.showAll && s.clamped)} data-cut={cut && !p.showAll ? 'true' : undefined} data-testid="entry-body">
          <Markdown text={text} headingBase={4} place={`${entryTitle(r)} of ${dayClock(r.created_at, Date.now())}`} refs={refs} pictureSet={p.ticket} mentions={wsOfTicket(p.ticket)} />
        </div>
      )}
      {r.type === 'decision' && (
        <div ref={body} className={cx(s.body, !!whole?.decision && s.keyed, !p.showAll && s.clamped)} data-cut={cut && !p.showAll ? 'true' : undefined} data-testid="entry-body">
          {whole?.decision ? <DecisionEntry entry={whole} /> : <p className={s.verbatim}>{text}</p>}
        </div>
      )}
      {/* Show all right under the words it opens, above whatever the card
          ends with ("Waits on you", an answer's actions). */}
      {(cut || p.showAll) && (
        <Button variant="link" size="sm" className={s.showAll} onClick={p.onShowAll} aria-expanded={p.showAll} data-testid="show-all">
          {p.showAll ? 'Show less' : 'Show all'}
        </Button>
      )}
      {text && r.type !== 'decision' && <HostMarksNote text={text} author={r.author} ticket={p.ticket} />}
      {whole && r.type === 'handoff' && <EntryWhole entry={whole} showBody={false} />}
      {unread && (
        <p ref={line} className={s.unread} data-testid="entry-unread">
          {unreadWhat} couldn’t be read.
          <Button
            variant="link"
            size="sm"
            busy={retrying}
            onClick={() => {
              if (retrying) return
              setRetrying(true)
              setTries((n) => n + 1)
            }}
            data-testid="entry-retry"
          >
            Retry
          </Button>
        </p>
      )}
      {p.waits && (
        <p className={s.waitsOn} data-testid="waits-on">
          <Clock size={14} />
          Waits on you
        </p>
      )}
      {p.after}
      {linkRow && (
        <div className={s.refs} data-testid="entry-refs">
          {r.type === 'question' && r.addressee && <span data-testid="entry-to">to {r.addressee === 'any_human' ? 'any human' : r.addressee}</span>}
          {r.type === 'question' && askedAutomatically(r.id, whole?.fields, p.requestEntry) && <span data-testid="entry-asked-auto">asked automatically</span>}
          {r.at && (
            <span className={s.ref} data-testid="entry-at">
              <LinkIcon size={12} />
              <span className={s.mono}>{r.at}</span>
            </span>
          )}
          {target && (
            <span>
              {/* A review's finding points at its review; a correction at what it corrects. */}
              {r.type === 'finding' ? 'from' : 'corrects'}{' '}
              {/* The entry it points at by its type, author and time, its
                  id only in the title (round 1, R1-31). */}
              <a
                href={`#entry-${target}`}
                title={target}
                onClick={(e) => {
                  e.preventDefault()
                  p.onGo(target)
                }}
              >
                {p.nameOf(target) ?? (r.type === 'finding' ? 'an earlier review' : 'an earlier entry')}
              </a>
            </span>
          )}
          {evidence.map((ev, i) =>
            ev.attachment ? <AttachmentRef key={i} id={ev.attachment} info={refsById(refs).get(ev.attachment)} /> : <EvidenceLink key={i} ev={ev} nameOf={p.evidenceOf} onGo={p.onGo} />,
          )}
        </div>
      )}
      {p.foot}
      {actions && (
        <div className={s.actions} data-testid="entry-actions">
          {openQuestion && (
            <Button size="sm" onClick={p.onReply} aria-keyshortcuts="r" data-testid="entry-reply">
              Reply
            </Button>
          )}
          {openFinding && (
            <>
              <Button size="sm" onClick={() => p.onMenu('resolved')} data-testid="entry-resolve">
                Resolve
              </Button>
              <Button size="sm" variant="ghost" onClick={() => p.onMenu('declined')} data-testid="entry-decline">
                Decline…
              </Button>
            </>
          )}
        </div>
      )}
    </article>
  )
  return (
    <li className={cx(s.entry, openFinding && s.findingOpen, p.waits && s.onAsker)}>
      <span className={s.icon} aria-hidden="true">
        <TypeIcon type={r.type} />
      </span>
      {article}
    </li>
  )
}

/** What an entry's "…" is for, as ticket.html names it: "the question", "finding F1". */
function menuSubject(r: EntryRow): string {
  if (r.type === 'finding' && r.number) return `finding ${r.number}`
  return `the ${(TYPE_LABELS[r.type] ?? r.type).toLowerCase()}`
}

/**
 * A piece of evidence an entry cites, as a small link row: an entry of the
 * ticket, or an outside address as ticket.html draws it, its host and path
 * ("ci.example.org/runs/9120"), saying where it opens (R129).
 */
function EvidenceLink({ ev, nameOf, onGo }: { ev: EvidenceRef; nameOf: (id: string) => string | undefined; onGo: (id: string) => void }) {
  if (ev.entry) {
    return (
      <a
        className={s.ref}
        href={`#entry-${ev.entry}`}
        title={ev.entry}
        onClick={(e) => {
          e.preventDefault()
          onGo(ev.entry!)
        }}
      >
        <Shield size={12} />
        Evidence: {nameOf(ev.entry) ?? <span className={s.mono}>{shortId(ev.entry)}</span>}
      </a>
    )
  }
  if (!ev.url || !/^https?:\/\//i.test(ev.url)) return <span className={s.ref}>{ev.url}</span>
  let shown = ev.url
  try {
    const u = new URL(ev.url)
    shown = `${u.host}${u.pathname === '/' ? '' : u.pathname}`
  } catch {
    // Shown as written.
  }
  return (
    <span className={s.refWhere} data-testid="entry-evidence">
      <OutsideLink href={ev.url} className={s.ref}>
        <LinkIcon size={12} />
        {ev.url_kind ? `${ev.url_kind.replace(/_/g, ' ')}: ` : ''}
        {shown}
      </OutsideLink>
    </span>
  )
}

/** A collapsed entry: one line on a small mark, saying why, with Expand to read it whole. */
function CollapsedLine({ ticket, row: r, open, focused, onToggle, onFocus, onGo, nameOf, rowOf, bare, fresh, top, foot, count }: { top?: ReactNode; foot?: ReactNode; count?: string; ticket: string; row: EntryRow; open: boolean; focused: boolean; onToggle: () => void; onFocus: () => void; onGo: (id: string) => void; nameOf: (id: string) => string | undefined; rowOf: (id: string) => EntryRow | undefined; bare?: boolean; fresh?: boolean }) {
  // An answered question names what answered it and who marked it (replies-mark.html).
  const answered = answeredBy(r, r.why?.by ? rowOf(r.why.by) : undefined)
  const [whole, setWhole] = useState<EntryView>()
  const [error, setError] = useState<unknown>()
  // Shut, it lets go of what it read before a redaction; open, it reads it again.
  const redactions = useRedactions()
  const readAt = useRef(redactions)
  useEffect(() => {
    if (whole && readAt.current === redactions) return
    if (!open) return setWhole(undefined)
    let live = true
    readAt.current = redactions
    ;(whole ? afterRedaction(() => getEntry(ticket, r.id)) : getEntry(ticket, r.id)).then(
      (e) => live && setWhole(e),
      (e: unknown) => live && (setWhole(undefined), setError(e)),
    )
    return () => {
      live = false
    }
    // Its own answer is no reason to read again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, ticket, r.id, redactions])
  const line = (
    <>
      <div
        className={cx(s.collapsed, focused && s.focused)}
        data-fresh={fresh ? '' : undefined}
        tabIndex={-1}
        data-item={r.id}
        data-entry={r.id}
        data-type={r.type}
        data-state={r.state}
        data-testid="collapsed-entry"
        id={`entry-${r.id}`}
        onFocus={onFocus}
      >
        {/* The overview's collapsed line (.cline): who, the type, the words, then why. */}
        <Who handle={r.author} kind={r.author_kind} size={20} tag={false} className={s.clineWho} />
        <span className={s.collapsedText}>
          <span className={s.type}>{typeName(r)}</span> {r.correction && 'corrected: '}
          {wordsNow(r)}
          {(r.correction ?? r).truncated ? '…' : ''}
        </span>
        {count && (
          <span className={s.replyCount} data-testid="collapsed-replies">
            <Reply size={12} />
            {count}
          </span>
        )}
        <span className={s.why} data-testid="collapsed-why" data-reason={r.why?.reason}>
          <WhyWords ticket={ticket} row={r} />{' '}
          {r.why?.by && (
            <a
              href={`#entry-${r.why.by}`}
              title={r.why.by}
              onClick={(e) => {
                e.preventDefault()
                onGo(r.why!.by!)
              }}
            >
              {answered.name ?? nameOf(r.why.by) ?? 'a later entry'}
            </a>
          )}
          {answered.marked && <span data-testid="collapsed-marked"> · {answered.marked}</span>}
        </span>
        <Button variant="link" size="sm" className={s.expand} onClick={onToggle} aria-expanded={open} data-testid="expand">
          {open ? 'Hide' : 'Expand'}
        </Button>
      </div>
      {open && (
        <div className={s.expanded}>
          {top}
          {whole ? <EntryWhole entry={whole} /> : error ? <ProblemNotice error={error} /> : <Spinner size={14} label="Loading the entry" />}
          {foot}
        </div>
      )}
    </>
  )
  if (bare) return <li>{line}</li>
  return (
    <li className={s.entry}>
      <span className={s.dot} aria-hidden="true" />
      <div className={s.stack}>{line}</div>
    </li>
  )
}

/** Why an entry collapsed (whyText), a ticket's state by its label. */
function WhyWords({ ticket, row }: { ticket: string; row: Pick<EntryRow, 'why'> }) {
  const cfg = useConfig(row.why?.state ? wsOfTicket(ticket) : undefined).data?.config
  return <>{whyText(row, undefined, (key) => stateLabel(cfg, key))}</>
}

/** An entry a line links to that the stream has not loaded. */
function LinkedEntry({ ticket, id, onClose }: { ticket: string; id: string; onClose: () => void }) {
  const [e, setE] = useState<EntryView>()
  const [error, setError] = useState<unknown>()
  const redactions = useRedactions()
  useEffect(() => {
    let live = true
    getEntry(ticket, id).then(
      (x) => live && setE(x),
      (x: unknown) => live && (setE(undefined), setError(x)),
    )
    return () => {
      live = false
    }
  }, [ticket, id, redactions])
  return (
    <Dialog title={e ? `${entryTitle({ type: e.type, number: e.number, severity: e.fields?.severity, addressee: e.fields?.addressee, evidence_key: e.fields?.evidence_key })}` : `Entry ${shortId(id)}`} onClose={onClose} wide>
      {e ? (
        <>
          {e.why && <p className={s.muted}>Collapsed: <WhyWords ticket={ticket} row={e} /> <ShortId id={e.why.by} /></p>}
          <EntryWhole entry={e} />
        </>
      ) : error ? (
        <ProblemNotice error={error} />
      ) : (
        <Spinner size={14} label="Loading the entry" />
      )}
    </Dialog>
  )
}
