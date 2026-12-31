// A ticket opened in place from the board (the owner's report F2): the
// kit's side panel over the board, a full-height sheet on a phone, while
// the board stays as it was under it (its scroll, lanes and selection).
// It is addressed in the URL as ?peek=KEY, so Back closes it and a shared
// link opens the board with it; Esc, × and a click on the board beside it
// close it, and focus goes back to the card.
//
// It is an overview with the common actions, made of the ticket page's own
// parts: the key, which links to the full page, and the title; the row of
// facts; the approval call when the ticket waits on the viewer, saying
// what the ticket page's says, with Review and approve then the panel's one
// primary action (R92; slice 2c plan, section 6); Move, Edit summary,
// Assign… and Add a note; the summary; the ticket page's Waits and Items
// (DC-G2); the decisions that block it; the open findings; and the latest
// entries with the composer under them. Review and approve opens the review
// step in the panel's place, at its width, in the same sheet; × and Esc go
// back to the panel, the focus on Review and approve. A move goes through
// the move's own flow, with the fields it needs, its refusals and the
// human-only floor as on the full page. Each action places the card on the
// board at once (onChanged), and the board's live feed keeps the panel live.
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { getEntry, useConfig, useMembers, useTicket } from '../../api/queries'
import type { CurrentView, EntryRow, EntryView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { archivedTitle, useArchivedHere } from '../../components/Archived'
import { Markdown } from '../../components/Markdown'
import { useMoveFlow, type MoveSubject } from '../../components/MoveFlow'
import { ProblemNotice } from '../../components/ProblemNotice'
import { ChevronDown, Clock, Flag, Note, OpenFull, Pencil, User } from '../../icons'
import { defaultAddressee } from '../../lib/addressees'
import { approvalMoves, approvalOwedWords, UNREAD } from '../../lib/approvalCall'
import { approvalWait } from '../../lib/review'
import { wsOfTicket } from '../../lib/current'
import { cx } from '../../lib/cx'
import { TYPE_LABELS } from '../../lib/entries'
import type { AttachmentInfo } from '../../lib/attachments'
import { claimBadges, quietNext } from '../../lib/claims'
import { ago, dateTime, dayClock, plural } from '../../lib/format'
import { useNow, useOverflow } from '../../lib/hooks'
import { conflictText } from '../../lib/problem'
import { useSession } from '../../session'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Key } from '../../ui/Key'
import { Panel } from '../../ui/Panel'
import { Skeleton } from '../../ui/Skeleton'
import { useToast } from '../../ui/Toast'
import { Who } from '../../ui/Who'
import { AddItemDialog, AddWaitDialog } from '../ticket/AddDialogs'
import { ApprovalCall } from '../ticket/ApprovalCall'
import { AssignDialog } from '../ticket/AssignDialog'
import { Composer, InlineComposer, useQuestionsToMe, type ComposerStart, type InlineComposerHandle } from '../ticket/Composer'
import { DecisionsBlock } from '../ticket/DecisionsBlock'
import { claimKey, useClaim } from '../ticket/HoldLine'
import { ClaimBadgeView } from './CardView'
import { ItemsBlock, itemsKey } from '../ticket/ItemsBlock'
import { questionName, StateBadge, TypeIcon, typeName } from '../ticket/Stream'
import { SummaryEditor } from '../ticket/SummaryEditor'
import { SummaryPanel } from '../ticket/SummaryPanel'
import { moveIsPrimary, TicketFacts } from '../ticket/TicketHeader'
import { WaitsBlock } from '../ticket/WaitsBlock'
import s from './TicketPeek.module.css'
import { pageTitle, setTitle } from '../../lib/title'
import { eitherStateLabel, stateLabel } from '../../lib/workflow'
import { useOnRedaction, useRedactions } from '../../lib/redacted'

/** How many of the newest entries the panel shows. */
const LATEST = 3

export interface TicketPeekProps {
  ticketKey: string
  /** An action here changed the ticket: the board places its card at once. */
  onChanged: (key: string) => void
  onClose: () => void
  /** The card, where focus goes back when the panel closes. */
  returnFocus: () => HTMLElement | null | undefined
}

export function TicketPeek({ ticketKey: key, onChanged, onClose, returnFocus }: TicketPeekProps) {
  const ws = wsOfTicket(key) ?? ''
  const now = useNow()
  const toast = useToast()
  const { membership, me } = useSession()
  const ticket = useTicket(key)
  const config = useConfig(ws)
  const members = useMembers(ws)
  const cfg = config.data?.config
  const mship = membership(ws)
  const access = mship?.access
  const canWrite = access === 'admin' || access === 'member'
  const asker = useMemo(() => ({ handle: me?.person.handle ?? '', roles: mship?.roles ?? [], human: true }), [me, mship])
  const memberList = useMemo(() => members.data?.members ?? [], [members.data])
  const [editingSummary, setEditingSummary] = useState(false)
  const [assigning, setAssigning] = useState(false)
  // Waits' Add and Items' Add item open the ticket page's own dialogs over
  // the panel (board-2c.html's panel heads).
  const [adding, setAdding] = useState<'wait' | 'item'>()
  const [composer, setComposer] = useState<ComposerStart>()
  const [editorDirty, setEditorDirty] = useState(false)
  const [composerDirty, setComposerDirty] = useState(false)
  // The latest entries are read again after the panel's own post, as well
  // as whenever the ticket's view moves on.
  const [posted, setPosted] = useState(0)
  const inline = useRef<InlineComposerHandle>(undefined)

  const reload = ticket.reload
  const t = ticket.data?.ticket
  const cur = ticket.data?.current
  // The open questions to the viewer: the composer starts as an answer (R209 item 1).
  const toMe = useQuestionsToMe(canWrite ? ticket.data : undefined, asker)
  const targets = ticket.data?.next_transitions ?? []
  const subject: MoveSubject | undefined = t ? { key: t.key, version: t.version, from: t.state, title: t.title } : undefined
  // The approval the viewer is asked for (report F4): the ticket page's own rule.
  const approval = t && canWrite ? approvalMoves(cfg, t.state, targets, { human: asker.human, access, roles: mship?.roles ?? [] }) : undefined
  // A question starts at whoever works the ticket, the live claim's holder first (R306).
  const claim = useClaim(key, t?.changed?.seq).data
  const holder = claim?.active?.actor
  // A quiet ticket's mark, as its card draws it (BAT-D121).
  const quietNames = t && claim?.quiet ? { state: eitherStateLabel(config.data, t.state), backTo: claim.quiet.back_to && eitherStateLabel(config.data, claim.quiet.back_to), me: asker.handle } : undefined
  const quiet =
    claim?.quiet && quietNames ? claimBadges({ quiet: claim.quiet }, now, quietNames).filter((b) => b.kind === 'quiet') : []
  const defaultTo = defaultAddressee({ holder, assignees: t?.assignees ?? [], summaryBy: cur?.summary?.edited?.by, members: memberList, asker })

  // The panel's own change may end the claim (a hand-off's release or park,
  // a move that ends an agent's), so its read, trusted 10 s, is read again.
  const changed = useCallback(() => {
    void reload()
    invalidate(claimKey(key))
    onChanged(key)
  }, [reload, onChanged, key])

  // Back from the review step, the focus goes to Review and approve.
  const [fromReview, setFromReview] = useState(false)
  const move = useMoveFlow({
    config: cfg,
    inPeek: true,
    // A pick onto an approving edge opens the review step in the panel's
    // place (ruling 27); one that may approve waits for the workflow while
    // it is unread (review round 2, B1).
    approval: (sub) => (!canWrite ? undefined : cfg ? approvalMoves(cfg, sub.from, targets, { human: asker.human, access, roles: mship?.roles ?? [] }) : UNREAD),
    configRead: config,
    reviewFrom: { from: 'board', ws },
    onReviewClosed: () => setFromReview(true),
    onMoved: () => changed(),
    onConflict: (tt, p, kept) => {
      if (!kept) toast(conflictText(tt.key, p), 'error')
      changed()
    },
    // A move that needs a hand-off first opens the composer on one, as the ticket page does.
    onHandoff: (_t, to) => setComposer({ type: 'handoff', moveTo: to }),
  })

  // The window's title names the ticket while it is open, as its page does,
  // and says so in an archived workspace (R397).
  const archived = useArchivedHere()
  const docTitle = t ? archivedTitle(`${t.key} ${t.title}`, archived) : undefined
  useEffect(() => {
    if (!docTitle) return
    const before = pageTitle()
    setTitle(`${docTitle} · Baton`)
    return () => {
      setTitle(before)
    }
  }, [docTitle])

  // When the editor closes, focus goes back to Edit summary in the same
  // commit, as on the ticket's page, unless it was put somewhere already.
  const wasEditing = useRef(false)
  useLayoutEffect(() => {
    if (wasEditing.current && !editingSummary) {
      const lost = !document.activeElement || document.activeElement === document.body
      if (lost) document.querySelector<HTMLElement>('[data-testid="peek-edit-summary"]')?.focus()
    }
    wasEditing.current = editingSummary
  }, [editingSummary])

  const doneEditing = () => {
    setEditingSummary(false)
    changed()
  }
  const onEditorDirty = useCallback((d: boolean) => setEditorDirty(d), [])
  const onComposerDirty = useCallback((d: boolean) => setComposerDirty(d), [])
  const ticketPage = `/t/${key}`

  // The head (board-peek.html's .sheet-head): the key, which opens the
  // full page, over the ticket's title, which alone names the dialog.
  const keyLink = (
    <Link to={ticketPage} className={s.keyLink} data-testid="peek-key" title={`Open ${key} on its own page`}>
      <Key>{key}</Key>
      <OpenFull size={12} />
    </Link>
  )
  const title = (
    <span className={s.title} data-testid="peek-title">
      {/* As the ticket's page draws it: truncated says a part of the ticket was left out to fit, not that its title was cut. */}
      {t ? t.title : key}
    </span>
  )

  // The review step takes the panel's place, in the same sheet (DC-G2).
  if (move.reviewing) return <>{move.ui}</>

  const viewer = { handle: me?.person.handle ?? '', roles: mship?.roles ?? [], kindOf: (h: string) => memberList.find((m) => m.handle === h)?.kind, stateName: (st: string) => stateLabel(cfg, st) }
  return (
    <Dialog
      title={title}
      kicker={keyLink}
      side
      onClose={onClose}
      dirty={editorDirty || composerDirty}
      returnFocus={returnFocus}
      testid="ticket-peek"
      initialFocus={fromReview ? '[data-testid="approval-review"]' : undefined}
    >
      <div className={s.body} data-testid="peek-body">
        {ticket.error && !t ? (
          <ProblemNotice error={ticket.error} title={`${key} could not be read.`} />
        ) : !t ? (
          <Skeleton kind="rows" rows={4} what={`Loading ${key}`} testid="peek-skeleton" />
        ) : (
          <>
            {ticket.error ? <ProblemNotice error={ticket.error} /> : null}
            <TicketFacts t={t} cur={cur} members={memberList} now={now} faces={20} config={cfg} runBy={ticket.data?.assignee_responsible} />
            {quiet.length > 0 && (
              <div className={s.quiet} data-testid="peek-quiet">
                {quiet.map((b) => (
                  <ClaimBadgeView key={b.kind} b={b} />
                ))}
                {/* What happens next, which the card keeps in its mark's tip. A screen reader has it with the mark. */}
                {claim?.quiet && quietNames && (
                  <span className={s.muted} aria-hidden="true" data-testid="peek-quiet-next">
                    {quietNext(claim.quiet, quietNames, now)}
                  </span>
                )}
              </div>
            )}
            {canWrite ? (
              <div className={s.actions} data-testid="peek-actions">
                {/* Move is the panel's one primary action, unless an approval
                    waits on the viewer, whose Approve then is (R92). */}
                {/* One primary per view (R92): an approval waiting on the viewer takes it, and so does Save summary while the summary is edited. */}
                <Button variant={moveIsPrimary(!!approval, editingSummary) ? 'primary' : 'secondary'} size="sm" onClick={() => subject && move.pick(subject, targets)} data-testid="peek-move" aria-haspopup="dialog">
                  Move
                  <ChevronDown size={14} />
                </Button>
                {!editingSummary && (
                  <Button icon={<Pencil size={14} />} size="sm" onClick={() => setEditingSummary(true)} data-testid="peek-edit-summary">
                    Edit summary
                  </Button>
                )}
                <Button icon={<User size={14} />} size="sm" onClick={() => setAssigning(true)} data-testid="peek-assign" aria-haspopup="dialog">
                  Assign…
                </Button>
                <Button icon={<Note size={14} />} size="sm" onClick={() => inline.current?.focus()} data-testid="peek-add-note">
                  Add a note
                </Button>
              </div>
            ) : (
              access === 'viewer' && (
                <p className={s.muted} data-testid="peek-viewer-line">
                  You can view {ws}. Viewers can’t move, edit or answer.
                </p>
              )
            )}
            {t && (approval || (canWrite && approvalWait(cur))) && <ApprovalCall moves={approval} wait={approvalWait(cur)} approval={cur?.approval} now={now} ticketKey={t.key} viewer={asker} onReview={(rejectTo) => move.review({ key: t.key, from: 'board', ws, rejectTo })} onChanged={changed} />}
            <SummaryPanel
              ticket={t.key}
              cur={cur}
              now={now}
              canWrite={canWrite}
              onEdit={() => setEditingSummary(true)}
              editor={editingSummary ? <SummaryEditor ticket={t.key} latest={cur?.summary} onSaved={doneEditing} onCancel={() => setEditingSummary(false)} onDirty={onEditorDirty} /> : undefined}
            />
            <WaitsBlock ticket={t.key} waits={cur?.waits} viewer={viewer} now={now} canWrite={canWrite} onChanged={changed} onAdd={() => setAdding('wait')} approvalOwes={approvalOwedWords(cfg, t.state, targets, !!approval)} level={3} />
            <ItemsBlock ticket={t.key} canWrite={canWrite} kindOf={viewer.kindOf} members={memberList} onChanged={changed} onAdd={() => setAdding('item')} level={3} />
            <DecisionsBlock ticket={t.key} block={cur?.decisions} now={now} canWrite={canWrite} level={3} />
            <Findings cur={cur} ticketPage={ticketPage} />
            <Latest
              ticket={t.key}
              seq={ticket.data?.as_of_seq}
              posted={posted}
              total={cur?.activity.total}
              now={now}
              ticketPage={ticketPage}
              composer={
                canWrite ? (
                  <InlineComposer
                    ticket={t.key}
                    config={cfg}
                    members={memberList}
                    asker={asker}
                    defaultTo={defaultTo}
                    handle={(h) => (inline.current = h)}
                    onDirty={onComposerDirty}
                    onAdded={() => {
                      setPosted((n) => n + 1)
                      changed()
                    }}
                    questions={toMe.rows}
                    questionsAt={toMe.at}
                  />
                ) : undefined
              }
            />
          </>
        )}
      </div>
      {assigning && t && (
        <AssignDialog
          t={t}
          members={memberList}
          returnFocus={() => document.querySelector<HTMLElement>('[data-testid="peek-assign"]')}
          onCancel={() => setAssigning(false)}
          onReload={() => changed()}
          onDone={() => {
            setAssigning(false)
            changed()
          }}
        />
      )}
      {adding === 'wait' && t && (
        <AddWaitDialog
          ticket={t.key}
          members={memberList}
          me={viewer.handle}
          cur={cur}
          onClose={() => setAdding(undefined)}
          onDone={() => {
            setAdding(undefined)
            changed()
          }}
        />
      )}
      {adding === 'item' && t && (
        <AddItemDialog
          ticket={t.key}
          members={memberList}
          me={viewer.handle}
          onClose={() => setAdding(undefined)}
          onDone={() => {
            setAdding(undefined)
            invalidate(itemsKey(t.key))
            changed()
          }}
        />
      )}
      {composer && t && (
        <Composer
          ticket={t.key}
          start={composer}
          config={cfg}
          members={memberList}
          asker={asker}
          defaultTo={defaultTo}
          onClose={() => setComposer(undefined)}
          onAdded={() => {
            setComposer(undefined)
            setPosted((n) => n + 1)
            changed()
          }}
        />
      )}
      {move.ui}
    </Dialog>
  )
}

/** The open findings, each with its number, severity, place and words; the rest counted. */
function Findings({ cur, ticketPage }: { cur: CurrentView | undefined; ticketPage: string }) {
  // Its id names its region by its title.
  const id = useId().replace(/:/g, '')
  const rows = cur?.open_findings ?? []
  const more = cur?.omitted?.open_findings ?? 0
  if (rows.length + more === 0) return null
  return (
    <Panel title="Open findings" icon={<Flag size={14} />} count={rows.length + more} testid="peek-findings" level={3} id={id}>
      <ul className={s.list}>
        {rows.map((r) => (
          <li key={r.id} className={s.finding} data-testid="peek-finding">
            <div className={s.findingHead}>
              <span className={s.findingType}>{typeName(r)}</span>
              {r.severity && <Badge>{r.severity}</Badge>}
              {r.at && <Key>{r.at}</Key>}
            </div>
            <div className={s.findingText}>
              <Markdown text={`${r.excerpt}${r.truncated ? '…' : ''}`} compact headingBase={4} place={`Finding ${r.number ?? ''}`.trim()} refs={cur?.refs} pictureChips />
            </div>
          </li>
        ))}
      </ul>
      {more > 0 && (
        <p className={s.panelFoot}>
          <Link to={ticketPage}>{plural(more, 'more open finding', 'more open findings')} on the ticket’s page</Link>
        </p>
      )}
    </Panel>
  )
}

/**
 * An entry's words in the quick view, two lines of them (BAT-63). Where the
 * two lines cut it, by the clamp or because its row's excerpt was cut, More
 * shows it whole in place, read with entry.get when the excerpt was cut, and
 * Less cuts it to two lines again.
 */
export function PeekText({ ticket, row: r, refs }: { ticket: string; row: EntryRow; refs: AttachmentInfo[] | undefined }) {
  const [open, setOpen] = useState(false)
  const [read, setRead] = useState<EntryView>()
  // A read that fails is said, never hidden (BAT-175), until Retry's read answers.
  const [failed, setFailed] = useState(false)
  const [tries, setTries] = useState(0)
  const box = useRef<HTMLDivElement>(null)
  // The entry as read, while it is the version the row names.
  const whole = read && read.version === r.version ? read : undefined
  const cut = useOverflow(box, [open, whole, r.excerpt])
  // A redaction leaves the version as it was: what was read before it goes.
  useOnRedaction(() => setRead(undefined))
  useEffect(() => {
    if (!open || !r.truncated || whole) return
    let live = true
    void getEntry(ticket, r.id).then(
      (e) => {
        if (!live) return
        setRead(e)
        setFailed(false)
      },
      () => live && setFailed(true),
    )
    return () => {
      live = false
    }
  }, [open, r.truncated, whole, ticket, r.id, tries])
  // A hand-off's row carries its stopped_at, so its whole is that field.
  // A corrected question's words are those that hold (BAT-325).
  const full = whole && (r.type === 'handoff' ? whole.fields?.stopped_at : whole.body)
  const text = r.correction ? `${r.correction.excerpt}${r.correction.truncated ? '…' : ''}` : open && full ? full : `${r.excerpt}${r.truncated ? '…' : ''}`
  return (
    <>
      <div ref={box} className={cx(s.excerpt, open && s.excerptOpen)} data-testid="peek-entry-text">
        <Markdown text={text} compact headingBase={4} place={`${TYPE_LABELS[r.type] ?? r.type} of ${dayClock(r.created_at, Date.now())}`} refs={open && whole ? whole.refs : refs} pictureChips />
      </div>
      {open && failed && !whole && (
        <p className={s.muted} data-testid="peek-entry-unread">
          The rest of this {(TYPE_LABELS[r.type] ?? 'entry').toLowerCase()} couldn’t be read.{' '}
          <Button variant="link" size="sm" onClick={() => setTries((n) => n + 1)} data-testid="peek-entry-retry">
            Retry
          </Button>
        </p>
      )}
      {(cut || r.truncated || open) && (
        <Button variant="link" size="sm" className={s.more} onClick={() => setOpen((o) => !o)} aria-expanded={open} data-testid="peek-entry-more">
          {open ? 'Less' : 'More'}
        </Button>
      )}
    </>
  )
}

/**
 * The latest entries, oldest of them first so the newest sits above the
 * composer, as the ticket's timeline draws them; then the composer, and a
 * link to every entry on the ticket's page.
 */
function Latest({ ticket, seq, posted, total, now, ticketPage, composer }: { ticket: string; seq: number | undefined; posted: number; total: number | undefined; now: number; ticketPage: string; composer?: ReactNode }) {
  const id = useId().replace(/:/g, '')
  const [rows, setRows] = useState<EntryRow[]>()
  const [refs, setRefs] = useState<AttachmentInfo[]>()
  const [error, setError] = useState<unknown>()
  const redactions = useRedactions()
  useEffect(() => {
    if (seq === undefined) return
    let live = true
    call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key: ticket }, query: { state: 'all', limit: LATEST } } })).then(
      (r) => {
        if (!live) return
        setRows(r.entries ?? [])
        setRefs(r.refs ?? [])
        setError(undefined)
      },
      (e) => live && setError(e),
    )
    return () => {
      live = false
    }
  }, [ticket, seq, posted, redactions])
  const shown = rows ? [...rows].reverse() : []
  return (
    <Panel title="Latest activity" icon={<Clock size={14} />} testid="peek-latest" level={3} id={id}>
      <ProblemNotice error={error} title="The entries could not be read." />
      {!rows && !error && <Skeleton kind="rows" rows={2} what="Loading the latest entries" />}
      {rows && rows.length === 0 && <p className={cx(s.muted, s.pad)}>No entries yet.</p>}
      {shown.length > 0 && (
        <ol className={s.list} aria-label="The latest entries, oldest first">
          {shown.map((r) => (
            <li key={r.id} className={s.item} data-testid="peek-entry" data-type={r.type}>
              <div className={s.itemHead}>
                <span className={s.itemIcon} aria-hidden="true">
                  <TypeIcon type={r.type} />
                </span>
                <Who handle={r.author} kind={r.author_kind} />
                <span className={s.itemType}>{r.type === 'answer' || r.type === 'correction' ? TYPE_LABELS[r.type] ?? r.type : typeName(r)}</span>
                {/* An answer says whose question it answers, as on the ticket's page (R121b). */}
                {r.type === 'answer' && r.target && <span data-testid="peek-answer-to">to {questionName(shown.find((x) => x.id === r.target))}</span>}
                <StateBadge row={r} />
                {/* The time goes to the entry on the ticket's page (BAT-63). */}
                <Link to={`${ticketPage}#entry-${r.id}`} className={s.when} data-testid="peek-entry-time" title={`${dateTime(r.created_at)}: this entry on the ticket’s page`}>
                  <time dateTime={new Date(r.created_at).toISOString()}>{ago(r.created_at, now)}</time>
                </Link>
              </div>
              {r.excerpt && <PeekText ticket={ticket} row={r} refs={refs} />}
            </li>
          ))}
        </ol>
      )}
      {total !== undefined && total > shown.length && (
        <p className={s.panelFoot}>
          <Link to={ticketPage} data-testid="peek-all-entries">
            All {plural(total, 'entry', 'entries')} on the ticket’s page
          </Link>
        </p>
      )}
      {composer && <div className={s.composer}>{composer}</div>}
    </Panel>
  )
}
