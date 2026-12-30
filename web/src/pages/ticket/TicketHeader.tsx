import { ArchivedChip, useArchivedHere } from '../../components/Archived'
import type { ReactNode } from 'react'
// The ticket's header as ticket.html draws it (the owner's report F3):
// breadcrumbs (workspace › Board › key); the title at 28 / 34, with the
// actions at its right (Ask…, Edit and Move, Move the one primary action
// with its key, unless an approval waits on the viewer, whose Approve then
// is); and the facts in groups under both: the type's word leading the
// state's pill, then the priority (R465); the assignees (an agent tagged);
// when the summary was last updated, and the live mark. On a phone the facts
// come first, the actions on a row of their own under them. A project's or
// an effort's header has no facts: its type word leads its steps under the
// title.
import { Link } from 'react-router'
import { Crumbs } from '../../components/Crumbs'
import type { NeedsPlace } from '../../lib/arcNeeds'
import type { Config, CurrentView, MemberView, TicketView } from '../../api/types'
import { Behind, ChevronDown, ChevronLeft, Close, Copy, Dots, LinkIcon, Pencil, Question } from '../../icons'
import { api, call } from '../../api/client'
import { failureText } from '../../lib/problem'
import { Popover, PopoverItem } from '../../ui/Popover'
import { useToast } from '../../ui/Toast'
import { behindSaid, behindWords } from '../../lib/behind'
import { toDoOf, toDoTitle } from '../../lib/notMoved'
import { stateLabel } from '../../lib/workflow'
import { Badge } from '../../ui/Badge'
import type { FeedStatus } from '../../lib/feed'
import { ago } from '../../lib/format'
import { guard } from '../../lib/guard'
import { Button } from '../../ui/Button'
import { Level } from '../../ui/Level'
import { LiveMark } from '../../ui/LiveMark'
import { StateChip } from '../../ui/StateChip'
import { StepsLine, type Steps } from '../../ui/StepsLine'
import { Who, type AvatarSize } from '../../ui/Who'
import { useState } from 'react'
import { keys, useConnections } from '../../api/queries'
import { invalidate } from '../../api/useApi'
import { keepWhole } from '../../components/KeepWhole'
import { coordinatorHint, holderSessions, keepSeparators, readyState, requestLine, requestLink, roleHolders, stateName, ticketLine, type AssignRequest } from '../../lib/autoAssign'
import { wsOfTicket } from '../../lib/current'
import { reviewUnheldHint } from '../../lib/reviewUnheld'
import { useSession } from '../../session'
import { cx } from '../../lib/cx'
import type { AssignedView } from '../../ui/picker/types'
import { AssignDialog } from './AssignDialog'
import s from './TicketHeader.module.css'

const onePrimaryWhileEditing = guard('ui_summary_edit_one_primary', 'Move stays the primary while the summary is edited, so the ticket shows two primaries')

/**
 * Whether Move is the view's one primary action (R92): not while an
 * approval waits on the viewer, whose Approve takes it, and not while the
 * summary is edited, whose Save summary takes it.
 */
export function moveIsPrimary(approvalWaits: boolean, editingSummary: boolean): boolean {
  return !approvalWaits && (onePrimaryWhileEditing.off() || !editingSummary)
}

export interface TicketHeaderProps {
  t: TicketView
  cur: CurrentView | undefined
  /** ticket.get's agent assignees' responsible humans, by handle (R367). */
  runBy?: Readonly<Record<string, readonly string[] | null>>

  /** The workspace's name, for the first crumb ("Project A"); its key when unknown. */
  wsName?: string
  members: readonly MemberView[]
  now: number
  canWrite: boolean
  /** Whether Move is the view's one primary action; an approval waiting on the viewer takes it (R92). */
  movePrimary: boolean
  /** The summary editor is open: Edit is not offered twice. */
  editing: boolean
  live?: FeedStatus
  /** For a viewer, why there is no Move, Edit or Ask (round 1, R1-68). */
  viewOnly?: string
  onAsk: () => void
  onEdit: () => void
  onMove: () => void
  /** The ticket's links in one line under its facts (slice 2c plan, section 6). */
  links?: ReactNode
  /** The workspace's config: the state by its label (R31). */
  config?: Config
  /** On a phone, an approval by review's banner under the facts, above the claim's line (BAT-249, A-ticket-390). */
  call?: ReactNode
  /** The claim's line under the facts, above 2d's Not moved (ticket-3.html). */
  hold?: ReactNode
  /**
   * The arc page's header (arc-building.html): the crumbs through Arcs, the
   * title and Edit brief where the brief is still the arc's to change; the
   * steps strip under it carries the arc's line and the live mark, so the
   * ticket's facts, hold and Move are not drawn. With onDrop, the ⋯ menu
   * ends with Drop…, which opens the project's drop dialog.
   */
  arc?: { editBrief: boolean; onDrop?: () => void }
  /**
   * A project's or an effort's plan, its steps done of its steps: with arc,
   * "Project · 2 of 8 steps done" under the title (R465); no line without it.
   */
  steps?: Steps
  /**
   * Opened from the Dashboard on a phone: "‹ Dashboard" and the row's place, "1 of
   * 2 to approve", in place of the crumbs (plan-review-phone.html:188).
   */
  back?: NeedsPlace
  /** The answer to the board's request to assign the ticket (assign_request's question), from the stream's rows. */
  requestAnswer?: string
}

export function TicketHeader(p: TicketHeaderProps) {
  const { t } = p
  const ws = t.key.slice(0, t.key.lastIndexOf('-'))
  // In an archived workspace the Archived chip follows the crumbs (R397).
  const archived = useArchivedHere()
  return (
    <>
      {p.back ? (
        <nav className={s.back} aria-label="Back" data-testid="ticket-back">
          <Link to="/">
            <ChevronLeft size={16} />
            Dashboard
          </Link>
          <span className={s.backPlace} data-testid="ticket-back-place">
            {p.back.n} of {p.back.of} {p.back.words}
          </span>
        </nav>
      ) : (
      <Crumbs
        testid="ticket-crumbs"
        items={[
          { label: p.wsName || ws, to: `/w/${ws}/board` },
          p.arc ? { label: 'Projects', to: `/w/${ws}/arcs` } : { label: 'Board', to: `/w/${ws}/board` },
          { label: t.key },
        ]}
        tail={archived && <ArchivedChip />}
      />
      )}
      {p.arc ? (
        <header className={s.head} data-block="header" data-testid="ticket-head" data-steps={p.steps ? '' : undefined}>
          <h1 className={s.title} data-testid="ticket-title" title={t.title}>
            {t.title}
            {t.truncated ? '…' : ''}
          </h1>
          <div className={`${s.actions} ${s.arcActions}`} data-testid="ticket-actions">
            {p.canWrite && p.arc.editBrief && !p.editing && (
              <Button icon={<Pencil size={14} />} onClick={p.onEdit} data-testid="edit-brief" aria-keyshortcuts="e" keyHint="E">
                Edit brief
              </Button>
            )}
            <TicketMenu ticket={t.key} drop={p.arc.onDrop} />
          </div>
          {p.steps && <StepsLine word={typeWord(t, p.config?.arc_type)} steps={p.steps} className={s.steps} testid="ticket-steps" />}
          {p.viewOnly && (
            <p className={s.viewOnly} data-testid="viewer-line">
              {p.viewOnly}
            </p>
          )}
        </header>
      ) : (
      <header className={s.head} data-block="header" data-testid="ticket-head" data-links={p.links ? '' : undefined}>
        {/* The title alone, as ticket.html's heading is: the key is the
            crumbs' last item, and the page's title in the browser. */}
        <h1 className={s.title} data-testid="ticket-title" title={t.title}>
          {t.title}
          {t.truncated ? '…' : ''}
        </h1>
        <div className={s.actions} data-testid="ticket-actions">
          {p.canWrite && (
            <>
            <Button icon={<Question size={14} />} onClick={p.onAsk} data-testid="ask-question" title="Ask a person, an agent or a role a question on this ticket">
              Ask…
            </Button>
            {!p.editing && (
              <Button icon={<Pencil size={14} />} onClick={p.onEdit} data-testid="edit-summary" aria-keyshortcuts="e" aria-label="Edit summary" keyHint="E">
                Edit
              </Button>
            )}
            <Button variant={p.movePrimary ? 'primary' : 'secondary'} onClick={p.onMove} data-testid="move-ticket" aria-keyshortcuts="m" aria-haspopup="dialog" keyHint="M">
              Move
              <ChevronDown size={14} />
            </Button>
            </>
          )}
          <TicketMenu ticket={t.key} />
        </div>
        <TicketFacts t={t} cur={p.cur} members={p.members} now={p.now} live={p.live} config={p.config} runBy={p.runBy} />
        {p.links && <div className={s.linksRow}>{p.links}</div>}
        {t.assign_request?.entry ? (
          <RequestedLine t={t} r={t.assign_request} v={t.auto_assigned} members={p.members} now={p.now} answer={p.requestAnswer} />
        ) : (
          t.auto_assigned && <AutoAssignedLine t={t} v={t.auto_assigned} members={p.members} config={p.config} canWrite={p.canWrite} />
        )}
        {p.call}
        {p.hold}
        <NotMoved cur={p.cur} state={stateLabel(p.config, t.state)} toDo={toDoOf(p.config, t, p.cur?.items?.count)} />
        <ReviewUnheld t={t} roles={p.cur?.flags?.review_unheld} more={p.cur?.omitted?.['flags.review_unheld']} />
        {p.viewOnly && (
          <p className={s.viewOnly} data-testid="viewer-line">
            {p.viewOnly}
          </p>
        )}
      </header>
      )}
    </>
  )
}

/**
 * Whom the board assigned the ticket to, and why (BAT-225), from
 * auto_assigned: "Assigned automatically to impl-2 · worked on 3 similar
 * tickets: PA-7, PA-9, PA-10 · Change", the keys links and Change the
 * Assign dialog; or, when it picked nobody, why and what happens instead.
 * The server drops the record once someone changes the assignees.
 */
function AutoAssignedLine({ t, v, members, config, canWrite }: { t: TicketView; v: AssignedView; members: readonly MemberView[]; config?: Config; canWrite: boolean }) {
  const [changing, setChanging] = useState(false)
  const ready = readyState(config)
  const { me, isAdmin } = useSession()
  const ws = wsOfTicket(t.key)
  const request = t.assign_request
  const viewer = me?.person?.handle
  // An admin where nobody holds the unsure_to role: who to give it to, under
  // the no-fit line, which then leaves out its own sentence saying nobody does.
  const hint = v.sure && v.to ? undefined : coordinatorHint(request, { admin: isAdmin(ws), members })
  const line = ticketLine(v, { type: t.type ?? '', inReady: !!ready && t.state === ready, ready: ready ? stateName(config, ready) : 'Ready', request: hint ? undefined : request, viewer, creator: t.created_by?.handle })
  const done = () => {
    setChanging(false)
    invalidate(keys.ticket(t.key))
  }
  return (
    <div className={s.auto} data-testid="auto-assigned" data-sure={line.sure ? '' : undefined}>
      <span className={cx(s.autoDot, line.sure && s.autoSure)} aria-hidden="true" />
      {line.sure ? (
        <p className={s.autoWords}>
          <b>Assigned automatically to {keepWhole(line.to)}</b> · {keepWhole(line.why)}
          {line.tickets.length > 0 && ': '}
          {line.tickets.map((k, i) => (
            <span key={k}>
              {i > 0 && ', '}
              <Link to={`/t/${k}`}>{k}</Link>
            </span>
          ))}
          {canWrite && (
            <>
              {' · '}
              <button type="button" className={s.autoChange} onClick={() => setChanging(true)} data-testid="auto-change" aria-haspopup="dialog">
                Change
              </button>
            </>
          )}
        </p>
      ) : (
        <p className={s.autoWords}>
          <b>{keepWhole(line.words.slice(0, line.words.indexOf(':') + 1))}</b>
          {keepWhole(line.words.slice(line.words.indexOf(':') + 1))}
          {canWrite && (
            <>
              {' '}
              <button type="button" className={s.autoChange} onClick={() => setChanging(true)} data-testid="auto-change" aria-haspopup="dialog">
                Change
              </button>
            </>
          )}
          {hint && (
            <span className={s.autoHint} data-testid="auto-coordinator-hint">
              {hint} <Link to={`/team?ws=${ws}&chip=agents`}>Team › Agents</Link>
            </span>
          )}
        </p>
      )}
      {changing && <AssignDialog t={t} members={members} returnFocus={() => document.querySelector<HTMLElement>('[data-testid="auto-change"]')} onCancel={() => setChanging(false)} onReload={() => invalidate(keys.ticket(t.key))} onDone={done} />}
    </div>
  )
}

/**
 * The ticket's line once the board asked the unsure_to role to assign it
 * (BAT-225 step 2), from assign_request: "Not sure who fits (best match
 * impl-1, 1 similar ticket) · Waiting for the coordinator to assign it ·
 * plan-1", or, while the server says the role's holders are away
 * (holders_away), "plan-1 assigns it when it next starts a session" (an
 * admin also reads when it was last used); then "Assigned to impl-1 by plan-1", its answer linked, or the
 * request itself while the stream has not loaded the answer. An admin's
 * sessions are read only while the request is open and its holders away.
 */
function RequestedLine({ t, r, v, members, now, answer }: { t: TicketView; r: AssignRequest; v?: AssignedView; members: readonly MemberView[]; now: number; answer?: string }) {
  const { isAdmin } = useSession()
  const ws = wsOfTicket(t.key)
  const holders = roleHolders(members, r.to).map((m) => m.handle)
  // When an away holder was last used: read only by an admin, who may list its connections.
  const conns = useConnections(r.state === 'open' && r.holders_away && holders.length > 0 && isAdmin(ws) ? ws : undefined)
  const sessions = conns.data ? holderSessions(holders, conns.data.connections ?? []) : undefined
  const line = requestLine(r, v, { type: t.type ?? '', holders, admin: isAdmin(ws), now, assignees: t.assignees ?? [], sessions })
  const link = requestLink(r, line, answer)
  return (
    <div className={s.auto} data-testid="auto-assigned" data-request={line.state}>
      <span className={cx(s.autoDot, line.state === 'assigned' ? s.autoSure : s.autoAsked)} aria-hidden="true" />
      <p className={s.autoWords}>
        <b>{keepWhole(line.head, link && !line.words ? '\u00a0·' : undefined)}</b>
        {keepWhole(keepSeparators(line.words), link && line.words ? '\u00a0·' : undefined)}
        {link && (
          <>
            {' '}
            <Link to={`#entry-${link.entry}`} data-testid="auto-answer" aria-label={link.aria}>
              {link.label}
            </Link>
          </>
        )}
      </p>
    </div>
  )
}

/**
 * The ticket's menu (ticket-2d.html, "the ticket menu's Copy agent
 * snapshot"): Copy link, and Copy agent snapshot, which copies what
 * snapshot.get returns at its default size, as text to paste into an
 * agent's session; the toast says how much and as of which event. On a
 * project, Drop… comes last where the page hands it a drop. The text
 * is handed to the clipboard as a promise in the press itself, so a browser
 * that ties a copy to the gesture (Safari) still takes it.
 */
export function TicketMenu({ ticket, drop }: { ticket: string; drop?: () => void }) {
  const toast = useToast()
  const copyLink = async () => {
    const url = `${location.origin}/t/${ticket}`
    try {
      await navigator.clipboard.writeText(url)
      toast(`Copied the link to ${ticket}.`, 'success')
    } catch {
      toast(`Copy it from here: ${url}`, 'info')
    }
  }
  const copySnapshot = async () => {
    const snap = call(() => api.GET('/v1/tickets/{key}/snapshot', { params: { path: { key: ticket } } }))
    const text = snap.then((x) => JSON.stringify(x))
    try {
      if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) await navigator.clipboard.write([new ClipboardItem({ 'text/plain': text.then((x) => new Blob([x], { type: 'text/plain' })) })])
      else await navigator.clipboard.writeText(await text)
      const x = await snap
      toast(`Copied ${ticket}’s agent snapshot: ${(x.used_bytes / 1024).toFixed(1)} KB of ${Math.round(x.budget / 1024)}, as of event ${x.as_of_seq}.`, 'success')
    } catch (e) {
      toast(`${ticket}’s agent snapshot was not copied: ${failureText(e)}`, 'error')
    }
  }
  return (
    <Popover label={`More for ${ticket}`} text={null} icon={<Dots size={16} />} testid="ticket-menu">
      {(close) => (
        <>
      <PopoverItem icon={<LinkIcon size={14} />} onClick={() => (close(), void copyLink())} testid="ticket-copy-link">
        Copy link
      </PopoverItem>
      <PopoverItem icon={<Copy size={14} />} onClick={() => (close(), void copySnapshot())} testid="ticket-copy-snapshot">
        <span className={s.menuItem}>
          <span>Copy agent snapshot</span>
          <span className={s.menuHint}>What an agent reads to pick it up</span>
        </span>
      </PopoverItem>
      {drop && (
        <PopoverItem icon={<Close size={14} />} onClick={() => (close(), drop())} testid="ticket-drop">
          Drop…
        </PopoverItem>
      )}
        </>
      )}
    </Popover>
  )
}

/**
 * What a ticket's type is called on a page or a card (R465): the arc type
 * is a project, or an effort when it sits in one; any other type is its own
 * name, capitalised ("Task").
 */
export function typeWord(t: Pick<TicketView, 'type' | 'parent'>, arcType?: string): string {
  if (t.type === (arcType || 'arc')) return t.parent ? 'Effort' : 'Project'
  return (t.type ?? '').charAt(0).toUpperCase() + (t.type ?? '').slice(1)
}

/**
 * The ticket's facts in groups, a hairline between groups (ticket.html's
 * .facts): the type's word leading the state's pill (R465; d17b C4), and
 * the priority; the assignees (an
 * agent tagged with its responsible humans from runBy, "pat’s agent", or
 * "Agent" with none known); when the summary was last updated, and the live mark when
 * given. The ticket page's header and the board's in-place ticket panel
 * (board-peek.html) draw the same row, the panel's faces at 20 pixels. A group that starts a line has its
 * hairline clipped off, so no hairline ever starts or ends a line. Each
 * fact keeps its words; a row that cannot hold them all wraps rather than
 * clipping one (WCAG 1.4.12).
 */
export function TicketFacts({ t, cur, members, now, live, faces = 24, config, runBy }: { t: TicketView; cur: CurrentView | undefined; members: readonly MemberView[]; now: number; live?: FeedStatus; faces?: AvatarSize; config?: Config; runBy?: Readonly<Record<string, readonly string[] | null>> }) {
  const sum = cur?.summary
  const kindOf = (h: string) => members.find((m) => m.handle === h)?.kind
  const assignees = t.assignees ?? []
  const toDo = toDoOf(config, t, cur?.items?.count)
  return (
    <div className={s.factsRow} data-testid="facts-row">
      <div className={s.facts} data-testid="header-meta">
        <span className={s.fgrp} data-fgrp="">
          {t.type && <StepsLine word={typeWord(t, config?.arc_type)} testid="ticket-type" />}
          <StateChip state={stateLabel(config, t.state)} category={t.category} testid="ticket-state" title={`${stateLabel(config, t.state)} (key ${t.state})`} />
          {/* Approved, with something still to do before it is closed, as its card says (BAT-187). */}
          {toDo > 0 && (
            <Badge tone="warning" title={toDoTitle(toDo)} testid="ticket-to-do">
              {toDo} to do
            </Badge>
          )}
          <Level level={t.priority} testid="ticket-priority" />
        </span>
        {cur?.flags?.behind && (
          <span className={s.fgrp} data-fgrp="">
            <Badge tone="warning" className={s.behindMark} testid="ticket-not-moved">
              <Behind size={12} />
              Not moved
            </Badge>
          </span>
        )}
        {assignees.length > 0 && (
          <span className={s.fgrp} data-fgrp="" title={`Assigned to ${assignees.join(', ')}`} data-testid="header-assignees">
            <span className="sr-only">Assigned to </span>
            {assignees.map((h) => (
              <Who key={h} handle={h} kind={kindOf(h)} size={faces} runBy={runBy?.[h]} />
            ))}
          </span>
        )}
        <span className={s.fgrp} data-fgrp="">
          <span className={s.faint} data-testid="summary-age">
            {sum ? (sum.edited ? `Summary updated ${ago(sum.edited.at, now)}` : 'Summary not written yet') : ''}
          </span>
          {live && <LiveMark status={live} now={now} testid="ticket-live" />}
        </span>
      </div>
    </div>
  )
}

/**
 * An admin's line on a ticket whose review reaches no one (BAT-167): the
 * roles its review waits on that no member able to submit it holds, whom
 * to give one, and a link to Team; more counts those the flags leave out.
 * Nothing for anyone else.
 */
function ReviewUnheld({ t, roles, more }: { t: TicketView; roles: readonly string[] | null | undefined; more?: number }) {
  const { isAdmin } = useSession()
  const ws = wsOfTicket(t.key)
  const words = reviewUnheldHint(roles, isAdmin(ws), more)
  if (!words) return null
  return (
    <div className={s.auto} data-testid="review-unheld">
      <span className={cx(s.autoDot, s.autoAsked)} aria-hidden="true" />
      <p className={s.autoWords}>
        {words} <Link to={`/team?ws=${ws}`}>Team</Link>
      </p>
    </div>
  )
}

/**
 * R106's mark on the ticket (ticket-2d.html): a notice under the header
 * that says why the ticket is Not moved, each reason in words, and how it
 * clears. The agent sees it in its digest's behind part; after a day the
 * person responsible gets a Check row. It names who made the newest change
 * (R386): with one reason, in that reason's words and the ticket's state;
 * with several, after them, since the flag does not say which is newest.
 */
export function NotMoved({ cur, state, toDo = 0 }: { cur: CurrentView | undefined; state?: string; toDo?: number }) {
  const reasons = cur?.flags?.behind?.reasons ?? []
  if (!reasons.length) return null
  const by = cur?.flags?.behind?.by
  const last = behindWords(reasons[reasons.length - 1], toDo)
  return (
    <div className={s.notMoved} role="status" data-testid="ticket-not-moved-notice">
      <Behind size={16} />
      <div>
        <p>
          <b>Not moved:</b>{' '}
          {reasons.length === 1 ? behindSaid(reasons[0], by, state, toDo) : reasons.map((r) => behindWords(r, toDo).full).join('; ')}.
          {reasons.length > 1 && by ? ` The newest change is ${by}'s.` : ''}
        </p>
        <p className={s.notMovedFix}>{last.clears} After a day, the person responsible for the agent gets a Check row on the Dashboard.</p>
      </div>
    </div>
  )
}
