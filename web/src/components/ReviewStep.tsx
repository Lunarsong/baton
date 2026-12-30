// The review step (slice 2c plan, sections 0 and 6; ruling 27; R64, R92;
// ticket-2c.html's review frames, needs-phone.html's screens 3 to 5):
// approving a ticket opens its work first, and opening it sends nothing.
// A sheet over the page it opened from (in the ticket panel's place when
// opened from the panel), filling a phone's screen. Its head names the
// ticket, one tap away, and its workspace. It shows, in order, what was
// filled on entry, the review (what the one who moved it there last wrote),
// the open findings, the links with the pull request first, the latest
// evidence and hand-off, and what else blocks the move; when another wait
// holds it, a line over the bar says so in the warning's tone. Its one
// primary is Approve, which opens the move dialog when another wait holds
// the move; each other approving edge is a secondary under its own label,
// Reject…, which asks a reason that goes with the move. One who may make
// only those (a reviewer who may reject but not approve) gets them alone,
// and a line saying who approves. After the move one line says what the
// edge taken did, and Next follows the list it was opened from; over the
// board, Next shows the following card's ticket in the same step, and Back
// to the board closes it.
import { Fragment, useEffect, useMemo, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { prefetchTicket, useConfig, useTicket, wholeNeedsSection } from '../api/queries'
import type { Config, CurrentView, EntryRow, Target, TicketView, WaitBrief } from '../api/types'
import { andWords } from '../lib/decisions'
import { useApi } from '../api/useApi'
import { Check, Flag, Handoff, LinkIcon, OpenNew, Pause, Pencil, Shield } from '../icons'
import { approvalMoves, reviewOutcome, whoApproves, type ApprovalMoves } from '../lib/approvalCall'
import { wsOfTicket } from '../lib/current'
import { cx } from '../lib/cx'
import { ago, dayClock, fieldLabel } from '../lib/format'
import { useNow } from '../lib/hooks'
import { approvalWait, backTo, heldBy, linksPrFirst, moveWord as wordOf, reviewHref, toldLine, toldOf, waitedFor, type ReviewFrom } from '../lib/review'
import { evidenceWhere } from '../lib/where'
import { stateLabel, tableColumns, valueText } from '../lib/workflow'
import { useSession } from '../session'
import { conflictText } from '../lib/problem'
import { Alert } from '../ui/Alert'
import { Badge } from '../ui/Badge'
import { Button, ButtonLink } from '../ui/Button'
import { FieldText } from '../ui/FieldText'
import { Key } from '../ui/Key'
import { Skeleton } from '../ui/Skeleton'
import { Who, type WhoKind } from '../ui/Who'
import { WorkspaceTile } from '../ui/WorkspaceTile'
import { Markdown } from './Markdown'
import { OutsideLink } from './OutsideLink'
import { ProblemNotice } from './ProblemNotice'
import { ASKS, asksOf, asListed, StillToDo, useOwnLines, type AsksDraft } from './StillToDo'
import s from './ReviewStep.module.css'

/** A review step opened on a ticket: which edge it starts on, and the list it came from. */
export interface ReviewOpen {
  key: string
  /** A secondary edge to start on (Reject…), asking its reason at once. */
  rejectTo?: string
  from: ReviewFrom
  /** The list's workspace filter (Decide's, or the board's workspace). */
  ws?: string
  /** What was ticked and written as still to do, when the step opens again after a dialog over it. */
  asks?: AsksDraft
}

/** After the move: what the edge taken did, its label, and whom it is addressed to besides the viewer. */
export interface ReviewDone {
  outcome: 'approved' | 'rejected' | 'moved'
  to: string
  label?: string
  told?: string[]
  /** How many things the approval left to do. */
  toDo?: number
}

/** What a move sent from the review step is, by its edge: Approve's, or another approving edge's. */
export type ReviewOutcome = 'approved' | 'rejected'

export interface ReviewContentProps {
  open: ReviewOpen
  busy: boolean
  done?: ReviewDone
  problem?: unknown
  /** Back to the list closes the step, as × does: the list is the page under it (the board). */
  backCloses?: boolean
  /** Sends the move onto target, with the reason a secondary edge asks for, whom it is addressed to, and what the approver still wants. */
  onSend: (t: TicketView, target: Target, outcome: ReviewOutcome, reason: string | undefined, told: string[], asks?: AsksDraft) => void
  onClose: () => void
}

/** The step's head, body and bar: a sheet of its own or the ticket panel draws them. */
export interface ReviewParts {
  kicker: ReactNode
  title: ReactNode
  body: ReactNode
  footer?: ReactNode
  dirty: boolean
}

export function useReviewParts({ open, busy, done, problem, backCloses, onSend, onClose }: ReviewContentProps): ReviewParts {
  const ws = wsOfTicket(open.key) ?? ''
  const now = useNow()
  const ticket = useTicket(open.key)
  const config = useConfig(ws)
  const { membership, me } = useSession()
  const cfg = config.data?.config
  const mship = membership(ws)
  const t = ticket.data?.ticket
  const cur = ticket.data?.current
  const targets = ticket.data?.next_transitions ?? []
  const moves = t && (mship?.access === 'admin' || mship?.access === 'member') ? approvalMoves(cfg, t.state, targets, { human: true, access: mship?.access, roles: mship?.roles ?? [] }) : undefined
  const reject = open.rejectTo ? moves?.others.find((o) => o.to === open.rejectTo) : undefined
  const [rejecting, setRejecting] = useState<Target | undefined>(undefined)
  const [reason, setReason] = useState('')
  const [draft, setDraft] = useState<AsksDraft>(open.asks ?? NO_ASKS)
  const [lineOpen, setLineOpen] = useState(!!open.asks?.text)
  const own = useOwnLines(open.key, !done && !!ticket.data?.to_do_owner, now, problem)
  const order = useOpenOrder(open)
  // Next shows the following ticket in the same step: it starts afresh,
  // with no reason asked (review round 3, B1).
  const [shown, setShown] = useState(open.key)
  if (shown !== open.key) {
    setShown(open.key)
    setRejecting(undefined)
    setReason('')
    setDraft(NO_ASKS)
    setLineOpen(false)
  }
  useEffect(() => {
    if (reject) setRejecting(reject)
    // The edge to start on is set once, as the step opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [!!reject])
  const name = mship?.name ?? ws
  const stateName = (key: string) => stateLabel(cfg, key)
  const moveWord = (m: Target) => wordOf(m, stateName)
  const wait = approvalWait(cur)
  const held = heldBy(cur)
  const told = toldOf(t?.assignees, wait?.owed_to, me?.person.handle ?? '')

  const kicker = (
    <span className={s.kick}>
      <Link to={`/t/${open.key}`} className={s.openFull} onClick={onClose} data-testid="review-open-ticket">
        <Key>{open.key}</Key>
        Open the ticket
        <OpenNew size={12} />
      </Link>
      <span className={s.ws}>
        <WorkspaceTile ws={ws} size="sm" />
        {name}
      </span>
    </span>
  )
  const title = <span data-testid="review-title">{t ? t.title : open.key}</span>

  if (done) {
    return {
      kicker,
      title,
      dirty: false,
      body: <ReviewDoneBody open={open} order={order} done={done} stateName={stateName} t={t} onBack={backCloses ? onClose : undefined} />,
    }
  }
  if (ticket.error && !t) {
    return { kicker, title, dirty: false, body: <ProblemNotice error={ticket.error} title={`${open.key} could not be read.`} /> }
  }
  // Without the workflow, which edges approve cannot be told: the step offers nothing (review round 2, B1).
  if (config.error && !cfg && !config.loading) {
    return { kicker, title, dirty: false, body: <ProblemNotice error={config.error} title={`${name}'s workflow could not be read, so what approves ${open.key} cannot be told.`} /> }
  }
  if (!t || !cfg) {
    return { kicker, title, dirty: false, body: <Skeleton kind="rows" rows={4} what={`Loading ${open.key}`} /> }
  }
  if (!moves) {
    return {
      kicker,
      title,
      dirty: false,
      body: (
        <p className={s.what} data-testid="review-nothing">
          {open.key} does not wait for your approval: it is in {stateName(t.state)}. Open the ticket to see it.
        </p>
      ),
    }
  }
  const primary = moves.primary
  const others = moves.others
  // The edge a send takes is what it did: Approve's, or another's (S1).
  const outcomeOf = (target: Target): ReviewOutcome => (reviewOutcome(moves, target.to) === 'approved' ? 'approved' : 'rejected')
  const firstHeld = held.waits[0]
  // Only where the approval leaves the ticket to be closed later does the server say whose the rest is.
  const toDoOwner = primary && !rejecting ? ticket.data?.to_do_owner : undefined
  const asked = asListed(draft, own)
  // The field stays from the first letter on, whatever becomes of the lines over it.
  const write = (d: AsksDraft) => {
    setDraft(d)
    if (d.text) setLineOpen(true)
  }
  const asks = toDoOwner ? asksOf(asked) : undefined
  // Where the count may change under a finger, Approve is as wide from the
  // start as with the most asks, so no tick, no letter and no line that
  // comes late moves a button or a row: else a quick second tap lands on
  // what took the first one's place.
  const most = toDoOwner && (!own.ready || own.lines.length > 0 || lineOpen) ? ASKS : undefined
  const othersWords = others.map((o) => moveWord(o).toLowerCase()).join(' or ')
  const body = (
    <div className={s.body} data-testid="review-step" data-state={t.state}>
      <p className={s.what} data-testid="review-what">
        {primary
          ? `${moveWord(primary)} moves ${t.key} from ${stateName(t.state)} to ${stateName(primary.to)}.`
          : `${moveWord(moves.approve)} is for ${whoApproves(moves.approve)}; you may ${othersWords} it, with a reason.`}
        {wait ? ` It has waited ${waitedFor(wait.since, now)}${wait.owed_to ? `; ${wait.owed_to} moved it here` : ''}.` : ''}
      </p>
      <Filled t={t} cfg={cfg} />
      <TheReview ticket={t.key} mover={wait?.owed_to} now={now} />
      <Findings cur={cur} />
      <Links cur={cur} />
      <Latest cur={cur} now={now} />
      <section className={s.sec} aria-labelledby="rv-blocks">
        <h3 className={s.h3} id="rv-blocks">
          <Pause size={14} />
          What blocks the move
        </h3>
        {held.waits.length === 0 ? (
          <p className={s.none} data-testid="review-held-none">
            <Check size={16} />
            {/* One who may only reject is not the approver (review round 2, N2). */}
            {primary ? 'Nothing. Your approval is the only wait.' : 'Nothing else holds it.'}
          </p>
        ) : (
          <ul className={s.waits} data-testid="review-held">
            {held.waits.map((w) => (
              <li key={w.id} className={s.wait}>
                <span className={s.kind}>{KIND_WORDS[w.kind] ?? w.kind}</span>
                {w.target && <WaitTarget w={w} />}
                <span className={s.muted}>
                  {w.kind === 'decision' ? 'waiting on' : 'owed by'} {owedName(w, cur)} · since {waitedFor(w.since, now)}
                </span>
              </li>
            ))}
            {held.more > 0 && <li className={cx(s.wait, s.muted)}>and {held.more} more</li>}
          </ul>
        )}
      </section>
    </div>
  )

  const footer = (
    <div className={s.bar} data-testid="review-bar">
      {problem instanceof ApiError && problem.problem.code === 'version_conflict' ? (
        <Alert tone="warning" role="alert" testid="review-conflict">
          {conflictText(t.key, problem.problem)} It was not moved. Check it here as it is now, then choose again.
        </Alert>
      ) : (
        problem !== undefined && <ProblemNotice error={problem} />
      )}
      {!rejecting && firstHeld && (
        <div className={s.held} data-testid="review-held-line">
          <Pause size={16} />
          <p>
            <b>
              {firstHeld.target || KIND_WORDS[firstHeld.kind]} also {held.waits.length + held.more > 1 ? 'hold' : 'holds'} this move
              {held.waits.length + held.more > 1 ? `, with ${held.waits.length + held.more - 1} more` : ''}:
            </b>{' '}
            {HELD_WORDS[firstHeld.kind] ?? 'a wait'}, {firstHeld.kind === 'decision' ? 'waiting on' : 'owed by'} {owedName(firstHeld, cur)} for {waitedFor(firstHeld.since, now)}. {moveWord(primary ?? others[0])} lists it first; moving past it is recorded.
          </p>
        </div>
      )}
      {rejecting && (
        <label className={s.reason}>
          <span className={s.label}>Why {moveWord(rejecting).toLowerCase()} it?</span>
          <textarea className={s.textarea} rows={3} value={reason} onChange={(e) => setReason(e.target.value)} data-testid="review-reason" autoFocus />
          <span className={s.hint}>Required: {moveWord(rejecting)} waits for it. It goes with the move, so whoever works on it reads why.</span>
        </label>
      )}
      {toDoOwner && <StillToDo key={t.key} owner={toDoOwner} own={own} draft={asked} onChange={write} opened={lineOpen} onOpen={() => setLineOpen(true)} now={now} />}
      <div className={s.row}>
        <div className={s.sendText} data-testid="review-send-text">
          <b>
            {rejecting || primary ? `${moveWord((rejecting ?? primary)!)} ${t.key}` : `Review ${t.key}`}
          </b>
          <span>{rejecting ? `Moves it back to ${stateName(rejecting.to)}` : primary ? `Moves it to ${stateName(primary.to)}` : `${moveWord(moves.approve)} is for ${whoApproves(moves.approve)}`}</span>
        </div>
        <div className={s.sends}>
          {rejecting ? (
            <>
              <Button
                onClick={() => {
                  setRejecting(undefined)
                  setReason('')
                }}
                data-testid="review-cancel-reject"
              >
                Cancel
              </Button>
              <Button variant="danger" busy={busy} disabled={!reason.trim()} onClick={() => onSend(t, rejecting, outcomeOf(rejecting), reason.trim(), told)} data-testid="review-reject-send">
                {moveWord(rejecting)}
              </Button>
            </>
          ) : (
            <>
              {others.map((o) => (
                <Button key={o.to} aria-haspopup="true" onClick={() => setRejecting(o)} data-testid="review-reject" data-to={o.to}>
                  {moveWord(o)}…
                </Button>
              ))}
              {primary && (
                <Button variant="primary" busy={busy} aria-haspopup={firstHeld ? 'dialog' : undefined} onClick={() => onSend(t, primary, outcomeOf(primary), undefined, told, asks && asked)} data-testid="review-approve" data-to={primary.to}>
                  <span className={s.approve} data-most={most && `${moveWord(primary)}, ${most} to do`}>
                    {moveWord(primary)}
                    {asks && `, ${asks.length} to do`}
                  </span>
                </Button>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  )
  return { kicker, title, body, footer, dirty: (!!rejecting && reason.trim() !== '') || (!busy && !!ticket.data?.to_do_owner && draft.text.trim() !== '') }
}

const NO_ASKS: AsksDraft = { ticked: [], text: '' }

const KIND_WORDS: Record<string, string> = {
  decision: 'Decision',
  ticket: 'Ticket',
  question: 'Question',
  approval: 'Approval',
  actor: 'Waits on',
  role: 'Role',
  external: 'Outside event',
}

/** A held wait's kind in the held line: "a decision, waiting on pat". */
const HELD_WORDS: Record<string, string> = {
  decision: 'a decision',
  ticket: 'a ticket',
  question: 'a question',
  actor: 'a wait on a member',
  role: 'a wait on a role',
  external: 'an outside event',
}

/** A party as words: a handle, "role reviewer", "any person". */
function partyName(p: string | undefined): string {
  if (!p) return 'no one yet'
  if (p === 'any_human') return 'any person'
  if (p.startsWith('role:')) return `role ${p.slice(5)}`
  return p
}

/**
 * Whom a wait is owed by, in words; an open decision asking several names
 * each, as the view's brief of it lists them (R406): "lead and role designer".
 */
export function owedName(w: Pick<WaitBrief, 'kind' | 'target' | 'owed_by'>, cur: Pick<CurrentView, 'decisions'> | undefined): string {
  const asked = w.kind === 'decision' ? cur?.decisions?.decisions?.find((d) => d.key === w.target && d.state === 'open')?.addressees : undefined
  return asked && asked.length > 1 ? andWords(asked.map(partyName)) : partyName(w.owed_by)
}

/** What a wait waits on: a decision's or a ticket's key as a link, else the words. */
function WaitTarget({ w }: { w: WaitBrief }) {
  if (w.kind === 'decision') return <Link to={`/d/${w.target}`} className={s.key}>{w.target}</Link>
  if (w.kind === 'ticket') return <Link to={`/t/${w.target}`} className={s.key}>{w.target}</Link>
  return <span className={s.target}>{w.target}</span>
}

/** What was filled on entry: the workflow's fields the ticket holds. */
function Filled({ t, cfg }: { t: TicketView; cfg: Config }) {
  const fields = Object.entries(t.fields ?? {}).filter(([, v]) => v !== null && v !== undefined && v !== '')
  if (fields.length === 0) return null
  return (
    <section className={s.sec} aria-labelledby="rv-filled">
      <h3 className={s.h3} id="rv-filled">
        <Pencil size={14} />
        Filled on entry
      </h3>
      <dl className={s.dl} data-testid="review-filled">
        {fields.map(([name, v]) => (
          <div key={name} className={s.dlRow}>
            <dt>{fieldLabel(name)}</dt>
            <dd>{Array.isArray(v) ? <TableValue rows={v as Record<string, unknown>[]} columns={cfg.fields?.[name]?.columns ?? undefined} /> : <FieldText text={valueText(v)} className={/revision/.test(name) ? s.mono : undefined} />}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

/** A table field's rows as a list, a row's columns on one line: "unit tests · pass · go test ./... ok". */
function TableValue({ rows, columns }: { rows: Record<string, unknown>[]; columns?: readonly string[] | null }) {
  const cols = tableColumns(columns, rows)
  return (
    <ul className={s.rows}>
      {rows.map((r, i) => (
        <li key={i}>
          {cols
            .map((c) => valueText(r[c]))
            .filter(Boolean)
            .map((text, j) => (
              <Fragment key={j}>
                {j > 0 && ' · '}
                <FieldText text={text} />
              </Fragment>
            ))}
        </li>
      ))}
    </ul>
  )
}

/**
 * The review: what the one who moved the ticket into its waiting state
 * wrote last there, a note or a status. Until slice 3 brings reviews of
 * their own, that is the reviewer's word on the work.
 */
function TheReview({ ticket, mover, now }: { ticket: string; mover?: string; now: number }) {
  const list = useApi(mover ? `entry.list:${ticket}:review:${mover}` : null, () => call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key: ticket }, query: { limit: 20 } } })))
  const entry: EntryRow | undefined = (list.data?.entries ?? []).find((e) => e.author === mover && (e.type === 'note' || e.type === 'status'))
  if (!mover || !entry) return null
  return (
    <section className={s.sec} aria-labelledby="rv-review">
      <h3 className={s.h3} id="rv-review">
        <Shield size={14} />
        The review
      </h3>
      <div className={s.box} data-testid="review-verdict">
        <div className={s.by}>
          <Who handle={entry.author} kind={entry.author_kind as WhoKind} />
          <span>{ago(entry.created_at, now)}</span>
        </div>
        <Markdown text={`${entry.excerpt}${entry.truncated ? '…' : ''}`} compact headingBase={4} place="The review" refs={list.data?.refs} pictureChips />
      </div>
    </section>
  )
}

/** The open findings, each with its number, severity and words. */
export function Findings({ cur }: { cur: CurrentView | undefined }) {
  const rows = cur?.open_findings ?? []
  const more = cur?.omitted?.open_findings ?? 0
  const n = rows.length + more
  return (
    <section className={s.sec} aria-labelledby="rv-findings">
      <h3 className={s.h3} id="rv-findings">
        <Flag size={14} />
        Open findings{n > 0 ? ` · ${n}` : ''}
      </h3>
      {n === 0 ? (
        <p className={s.none}>
          <Check size={16} />
          None open.
        </p>
      ) : (
        <>
          {rows.map((r) => (
            <div key={r.id} className={s.find} data-testid="review-finding">
              <div className={s.findHead}>
                <b>{r.number}</b>
                {r.severity && <Badge>{r.severity}</Badge>}
                <span className={s.muted}>
                  {r.author} · {dayClock(r.created_at, Date.now())}
                </span>
              </div>
              <Markdown text={`${r.excerpt}${r.truncated ? '…' : ''}`} compact headingBase={4} place={`Finding ${r.number ?? ''}`.trim()} refs={cur?.refs} pictureChips />
            </div>
          ))}
          {more > 0 && <p className={s.muted}>and {more} more on the ticket</p>}
        </>
      )}
    </section>
  )
}

const URL_KIND_WORDS: Record<string, string> = { pull_request: 'Pull request', commit: 'Commit', branch: 'Branch', build: 'Build', ci_run: 'Build' }

/** The ticket's outside links, a pull request first, each saying where it opens. */
function Links({ cur }: { cur: CurrentView | undefined }) {
  const links = linksPrFirst(cur?.links?.links)
  if (links.length === 0) return null
  return (
    <section className={s.sec} aria-labelledby="rv-links">
      <h3 className={s.h3} id="rv-links">
        <LinkIcon size={14} />
        Links
      </h3>
      <ul className={s.links} data-testid="review-links">
        {links.map((l) => (
          <li key={l.id}>
            {URL_KIND_WORDS[l.url_kind ?? ''] ?? 'Link'}{' '}
            <OutsideLink href={l.url!} className={s.link} noteClassName={s.muted}>
              <span className={s.where}>{evidenceWhere(l.url!)}</span>
              <OpenNew size={14} />
            </OutsideLink>
          </li>
        ))}
      </ul>
    </section>
  )
}

/** The latest evidence and the last hand-off. */
function Latest({ cur, now }: { cur: CurrentView | undefined; now: number }) {
  const ev = (cur?.latest_evidence ?? [])[0]
  const h = cur?.last_handoff
  if (!ev && !h) return null
  return (
    <section className={s.sec} aria-labelledby="rv-latest">
      <h3 className={s.h3} id="rv-latest">
        <Handoff size={14} />
        Latest evidence and hand-off
      </h3>
      {ev && (
        <div className={s.box} data-testid="review-evidence">
          <div className={s.by}>
            <Who handle={ev.author} kind={ev.author_kind as WhoKind} />
            <span>
              Evidence{ev.evidence_key ? ' · ' : ''}
              {ev.evidence_key && <span className={s.mono}>{ev.evidence_key}</span>} · {ago(ev.created_at, now)}
            </span>
          </div>
          <Markdown text={`${ev.excerpt}${ev.truncated ? '…' : ''}`} compact headingBase={4} place="The latest evidence" />
        </div>
      )}
      {h && (
        <div className={s.box} data-testid="review-handoff">
          <div className={s.by}>
            <Who handle={h.by.handle ?? ''} kind={h.by.kind as WhoKind} />
            <span>Hand-off · {ago(h.created_at, now)}</span>
          </div>
          <p>
            {h.stopped_at && (
              <>
                <b>Stopped at</b> {h.stopped_at}{' '}
              </>
            )}
            {(h.next ?? []).length > 0 && (
              <>
                <b>Next:</b> {(h.next ?? []).join('; ')}
              </>
            )}
          </p>
        </div>
      )}
    </section>
  )
}

/**
 * After the move: one line saying what was done, then Next, the following
 * approval from the list the step was opened from, with how many remain;
 * at the list's end, one line saying so and how many wait elsewhere, and
 * Back to the list the one primary.
 */
function ReviewDoneBody({ open, order, done, stateName, t, onBack }: { open: ReviewOpen; order: OpenOrder; done: ReviewDone; stateName: (key: string) => string; t: TicketView | undefined; onBack?: () => void }) {
  const next = useNextApproval(open, order)
  const back = backTo(open.from, open.ws)
  // Back to the page already under the step closes the step; a click that
  // opens the link elsewhere (a new tab or window) is the browser's.
  const backClick = onBack
    ? (e: MouseEvent<HTMLAnchorElement>) => {
        if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
        e.preventDefault()
        onBack()
      }
    : undefined
  // What the edge did, then whom the move is addressed to (ticket-2c.html's sent line; review round 2, N4).
  const what = [doneWords(open.key, done, stateName), toldLine(done.told)].filter(Boolean).join(' ')
  return (
    <div className={s.done} data-testid="review-done" data-outcome={done.outcome}>
      <p className={s.sentLine} role="status" tabIndex={-1}>
        <Check size={14} />
        <span>{what}</span>
      </p>
      {next.loading ? (
        <Skeleton kind="rows" rows={1} what="Finding the next approval" />
      ) : next.next ? (
        <>
          <div className={s.sentNext}>
            <ButtonLink variant="primary" to={reviewHref(next.next.key, open.from, open.ws)} className={s.next} title={`Next: ${next.next.key} · ${next.next.title}`} data-testid="review-next">
              <span className={s.nextLabel}>
                Next: {next.next.key} · {next.more === 0 ? 'the last to approve' : `${next.more} more to approve`}
              </span>
              <span aria-hidden="true">→</span>
            </ButtonLink>
          </div>
          <Link to={back.to} className={s.back} onClick={backClick} data-testid="review-back">
            {back.label}
          </Link>
        </>
      ) : (
        <>
          <p className={s.end} data-testid="review-end">
            {t ? `${t.key} was the last ticket waiting for your approval in this list.` : 'That was the last ticket waiting for your approval in this list.'}
            {next.elsewhere > 0 ? ` ${next.elsewhere} ${next.elsewhere === 1 ? 'waits' : 'wait'} elsewhere.` : ''}
          </p>
          <div className={s.sentNext}>
            <ButtonLink variant="primary" to={back.to} onClick={backClick} data-testid="review-back">
              {back.label}
            </ButtonLink>
          </div>
        </>
      )}
    </div>
  )
}

/**
 * What the edge taken did, in one line: "Approved · PA-7 moved to
 * Approved.", "Rejected · PA-7 moved back to In review, with your reason.";
 * an edge named otherwise says its own name. stateName names a state.
 */
export function doneWords(key: string, done: ReviewDone, stateName: (key: string) => string = (k) => k): string {
  const word = done.label ? wordOf({ label: done.label, to: done.to }) : ''
  const to = stateName(done.to)
  if (done.outcome === 'approved') return `${!word || /^approve$/i.test(done.label ?? '') ? 'Approved' : word} · ${key} moved to ${to}${done.toDo ? `, with ${done.toDo} to do` : ''}.`
  if (done.outcome === 'rejected') {
    if (/^reject$/i.test(done.label ?? '')) return `Rejected · ${key} moved back to ${to}, with your reason.`
    return `${word || `Moved to ${to}`} · ${key} moved to ${to}, with your reason.`
  }
  return `${key} moved to ${to}.`
}

/**
 * The next approval in the list the step came from: The Dashboard's Approve, or
 * Decide's with its workspace filter (both the Approve source), or the
 * board's cards that wait for the viewer's approval, in the board's order.
 * Next is the first one after the ticket just reviewed, in the order the
 * list had when the step opened, else the first left (slice-2c-plan.md:302).
 *
 * The step mounts this once the move is made. The next ticket's read starts
 * at once, on the guess the open order gives, and again for the true next
 * when the list read after the move names another.
 */
function useNextApproval(open: ReviewOpen, order: OpenOrder): { loading: boolean; next?: { key: string; title: string }; more: number; elsewhere: number } {
  const [state, setState] = useState<{ loading: boolean; next?: { key: string; title: string }; more: number; elsewhere: number }>({ loading: true, more: 0, elsewhere: 0 })
  useEffect(() => {
    let live = true
    const opened = order.current ?? Promise.resolve([])
    let guess: string | undefined
    void opened.then((o) => {
      if (!live) return
      guess = nextAfter(
        o,
        o.filter((k) => k !== open.key).map((key) => ({ key })),
        open.key,
      )?.key
      if (guess) prefetchTicket(guess)
    })
    void Promise.all([opened, listApprovals(open)])
      .then(([o, { list, elsewhere }]) => {
        if (!live) return
        const left = list.filter((x) => x.key !== open.key)
        const next = nextAfter(o, left, open.key)
        if (next && next.key !== guess) prefetchTicket(next.key)
        setState({ loading: false, next, more: Math.max(0, left.length - 1), elsewhere })
      })
      .catch(() => live && setState({ loading: false, more: 0, elsewhere: 0 }))
    return () => {
      live = false
    }
    // The list is read once, after the move.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open.key, open.from, open.ws])
  return state
}

/** The first of left after key in the open order (a ticket the order does not hold came later), else the first of left. */
function nextAfter<T extends { key: string }>(order: string[], left: T[], key: string): T | undefined {
  const at = order.indexOf(key)
  const after = at >= 0 ? left.find((x) => order.indexOf(x.key) > at || order.indexOf(x.key) < 0) : undefined
  return after ?? left[0]
}

/** The list's order as the step opened: the keys, read once per ticket the step opens on. */
type OpenOrder = { readonly current: Promise<string[]> | undefined }

/**
 * Reads the list's order when the step opens, before the move: the
 * reviewed ticket leaves the list once it is approved, so a read after the
 * move could not place it.
 */
function useOpenOrder(open: ReviewOpen): OpenOrder {
  const order = useRef<Promise<string[]> | undefined>(undefined)
  useEffect(() => {
    order.current = listApprovals(open, false)
      .then(({ list }) => list.map((x) => x.key))
      .catch(() => [])
    // Read once per ticket the step opens on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open.key, open.from, open.ws])
  return order
}

/**
 * The approvals of a list, in its order, and, when asked, how many wait
 * outside its filter: the Approve source read whole, every page of it, so
 * Next's count is the app bar's (review round 3, S2). The two reads run
 * side by side.
 */
async function listApprovals(open: ReviewOpen, withElsewhere = true): Promise<{ list: { key: string; title: string }[]; elsewhere: number }> {
  if (open.from === 'board') {
    const ws = open.ws ?? wsOfTicket(open.key) ?? ''
    const [b, all] = await Promise.all([
      call(() => api.GET('/v1/workspaces/{ws}/board', { params: { path: { ws } } })),
      withElsewhere ? wholeNeedsSection({ section: 'approve', limit: 50 }) : undefined,
    ])
    const list = (b.columns ?? []).flatMap((c) => (c.cards ?? []).filter((k) => k.owed_by_me === 'approve').map((k) => ({ key: k.key, title: k.title })))
    const elsewhere = (all?.rows ?? []).filter((r) => r.kind === 'approval' && r.workspace !== ws).length
    return { list, elsewhere }
  }
  const [sec, all] = await Promise.all([
    wholeNeedsSection({ section: 'approve', limit: 50, workspace: open.ws || undefined }),
    withElsewhere && open.ws ? wholeNeedsSection({ section: 'approve', limit: 50 }) : undefined,
  ])
  const list = (sec.rows ?? []).filter((r) => r.kind === 'approval' && r.ticket).map((r) => ({ key: r.ticket!, title: r.what }))
  const elsewhere = (all?.rows ?? []).filter((r) => r.kind === 'approval' && r.workspace !== open.ws).length
  return { list, elsewhere }
}

/** The approval's moves, for a caller that needs them before the step reads the ticket. */
export type { ApprovalMoves }

/** Memoised moves for a page that has the ticket's targets (the board's drop). */
export function useApprovalMoves(cfg: Config | undefined, state: string | undefined, targets: readonly Target[], ws: string | undefined): ApprovalMoves | undefined {
  const { membership } = useSession()
  const m = membership(ws)
  return useMemo(
    () => (state && (m?.access === 'admin' || m?.access === 'member') ? approvalMoves(cfg, state, targets, { human: true, access: m?.access, roles: m?.roles ?? [] }) : undefined),
    [cfg, state, targets, m],
  )
}
