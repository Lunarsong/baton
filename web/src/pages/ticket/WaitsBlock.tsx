// A ticket's waits (slice 2c plan, section 6; ticket-2c.html's Waits),
// first in the side column and under the summary in the ticket panel: a
// wait is one line, four then a count (C4): its kind, what it waits on (cut
// first), who owes it and since when (kept whole), and its action where the
// viewer has one. A row opens in place to its whole words (who added it,
// whom it is owed to, what closes it); the count names what the rest holds
// ("1 more: a question, owed by you") and opens it in place.
// A decision asked of someone else says "waiting on pat", the server's
// word (ruling 30); other waits say "owed by". On a phone who owes a wait
// takes a second line, with its verb. Each wait but an approval has a row
// menu, the kit's "…" (R161): Withdraw… on a wait the viewer added by hand,
// else Cancel…, each asking why in the kit's dialog, which the block
// renders once after its rows; a wait it ends hands focus to the next
// wait's "…" (undoFocus.ts).
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { needsKeys } from '../../api/queries'
import type { CurrentWaits, WaitBrief, WaitRow, WaitView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Chevron, ChevronDown, Close as CloseIcon, Dots, Pause, Plus, Undo } from '../../icons'
import { cx } from '../../lib/cx'
import { ago, dayClock, plural } from '../../lib/format'
import { conflictText } from '../../lib/problem'
import { hasWaitMenu, waitChoices, type WaitChoice } from '../../lib/undo'
import { newKey } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { Panel } from '../../ui/Panel'
import { Popover, PopoverItem } from '../../ui/Popover'
import { useToast } from '../../ui/Toast'
import s from './Blocks.module.css'
import { UndoDialog } from './UndoDialog'
import { useUndoFocus, type UndoParts } from './undoFocus'

/** Where Waits' rows, menus and Add are, for focus after a wait is ended. */
const WAIT_PARTS: UndoParts = {
  menu: '[data-testid="wait-menu"]',
  row: (id) => `[data-testid="wait-row"][data-id="${CSS.escape(id)}"]`,
  add: '[data-testid="waits-add"]',
  dialog: 'wait-undo',
}

export interface WaitViewer {
  handle: string
  roles: readonly string[]
  /** A member's kind, to call an actor wait's target a person or an agent. */
  kindOf?: (handle: string) => string | undefined
  /** How the page names a state, for the one an approval wait is in. */
  stateName?: (key: string) => string
}

/** A wait's kind, in a word: what it waits on. */
export function waitKindWord(w: Pick<WaitBrief, 'kind' | 'target'>, kindOf?: (h: string) => string | undefined): string {
  switch (w.kind) {
    case 'decision':
      return 'Decision'
    case 'ticket':
      return 'Ticket'
    case 'question':
      return 'Question'
    case 'approval':
      return 'Approval'
    case 'actor':
      return kindOf?.(w.target) === 'agent' ? 'Agent' : 'Person'
    case 'role':
      return 'Role'
    default:
      return 'Outside event'
  }
}

/** A party in words, to the viewer: "you", "role reviewer", "any person", a handle. */
export function partyWords(p: string | undefined, v: WaitViewer): string {
  if (!p) return 'no one yet'
  if (p === v.handle) return 'you'
  if (p === 'any_human') return 'any person'
  if (p.startsWith('role:')) return `role ${p.slice(5)}`
  return p
}

/**
 * Who owes a wait, in words, as its row says it: an approval names who
 * gives it from the config's approving edges, and one any person may give
 * is the viewer's, when they may write (board-2c.html's panel).
 */
export function whoOwes(w: Pick<WaitBrief, 'kind' | 'owed_by'>, v: WaitViewer, canWrite: boolean, approvalOwes?: string): string {
  if (w.kind === 'approval' && approvalOwes) return approvalOwes
  if (w.kind === 'approval' && w.owed_by === 'any_human' && canWrite) return 'you'
  return partyWords(w.owed_by, v)
}

/** Each kind word as the count line counts it: one, and several. */
const MORE_NOUNS: Record<string, readonly [string, string]> = {
  Decision: ['a decision', 'decisions'],
  Ticket: ['a ticket', 'tickets'],
  Question: ['a question', 'questions'],
  Approval: ['an approval', 'approvals'],
  Person: ['a person', 'people'],
  Agent: ['an agent', 'agents'],
  Role: ['a role', 'roles'],
  'Outside event': ['an outside event', 'outside events'],
}

/**
 * The count line's words (ticket-2c.html's Waits): how many more, and what
 * they are, each kind and who owes it as its row words them: "1 more: a
 * question, owed by you". Several of one kind owed by one party are counted
 * together ("2 more: 2 questions, owed by you"); others are named in turn,
 * in their rows' order ("3 more: 2 people, owed by you; a role, owed by role
 * reviewer").
 */
export function moreWaitsWords(hidden: readonly Pick<WaitBrief, 'kind' | 'target' | 'owed_by'>[], v: WaitViewer, canWrite: boolean, approvalOwes?: string): string {
  const groups: { kind: string; who: string; n: number }[] = []
  for (const w of hidden) {
    const kind = waitKindWord(w, v.kindOf)
    const who = `${w.kind === 'decision' ? 'waiting on' : 'owed by'} ${whoOwes(w, v, canWrite, approvalOwes)}`
    const same = groups.find((g) => g.kind === kind && g.who === who)
    if (same) same.n++
    else groups.push({ kind, who, n: 1 })
  }
  const what = groups.map(({ kind, who, n }) => {
    const [one, many] = MORE_NOUNS[kind] ?? [`a ${kind.toLowerCase()}`, `${kind.toLowerCase()}s`]
    return `${n === 1 ? one : `${n} ${many}`}, ${who}`
  })
  return `${hidden.length} more: ${what.join('; ')}`
}

/** "12 min", "1 h", "2 d": how long a wait has stood. */
export function shortSince(since: number, now: number): string {
  return ago(since, now).replace(/ ago$/, '').replace(/^just now$/, 'now')
}

/** Whether the viewer may close a wait by hand: a party to an actor or role wait, or to an outside one (R83h). */
export function mayClose(w: Pick<WaitBrief, 'kind' | 'owed_by' | 'owed_to'>, v: WaitViewer): boolean {
  if (w.kind !== 'actor' && w.kind !== 'role' && w.kind !== 'external') return false
  if (w.owed_to === v.handle || w.owed_by === v.handle) return true
  return w.owed_by.startsWith('role:') && v.roles.includes(w.owed_by.slice(5))
}

export function WaitsBlock({
  ticket,
  waits,
  viewer,
  now,
  canWrite,
  onChanged,
  onAdd,
  approvalOwes,
  level = 2,
}: {
  ticket: string
  waits: CurrentWaits | undefined
  viewer: WaitViewer
  now: number
  canWrite: boolean
  onChanged: () => void
  onAdd?: () => void
  /** Who owes the ticket's approval wait, in words, from the config's approving edges: "you", or every role of their union. */
  approvalOwes?: string
  level?: 2 | 3
}) {
  const shown = waits?.waits ?? []
  const count = waits?.count ?? shown.length
  const [rest, setRest] = useState<WaitRow[]>()
  // Whether the count line has opened the rest in place.
  const [opened, setOpened] = useState(false)
  const [restError, setRestError] = useState<unknown>()
  const [busy, setBusy] = useState(false)
  // The wait a row's menu chose to undo, and how: its dialog is the block's,
  // after the rows, so a row that moves leaves it modal.
  const [undo, setUndo] = useState<Undoing>()
  const toast = useToast()
  const blockRef = useRef<HTMLElement>(null)
  // The rest, once opened, less any the view now shows among its first: a
  // wait ended from the first rows brings the next one up into them.
  const restShown = opened ? (rest ?? []).filter((w) => !shown.some((x) => x.id === w.id)) : []
  const focus = useUndoFocus(blockRef, WAIT_PARTS, [...shown, ...restShown].map((w) => w.id).join(' '))
  const undoRow = (u: Undoing) => {
    focus.opening(u.whole.id)
    setUndo(u)
  }
  const more = Math.max(0, count - shown.length)
  // The open waits the view leaves out.
  async function readRest(): Promise<WaitRow[]> {
    const r = await call(() => api.GET('/v1/tickets/{key}/waits', { params: { path: { key: ticket }, query: { state: 'open', limit: 50 } } }))
    const have = new Set(shown.map((w) => w.id))
    return (r.waits ?? []).filter((w) => !have.has(w.id))
  }
  // The rest is read as soon as the view leaves some out, and again when the
  // view changes, so the count line names what it holds; a read that fails
  // leaves the line its count, and opening it reads again.
  const viewed = `${count}:${shown.map((w) => w.id).join(' ')}`
  useEffect(() => {
    if (more === 0) return
    let live = true
    readRest().then(
      (r) => live && setRest(r),
      () => undefined,
    )
    return () => {
      live = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the view's ids and count stand for shown and more
  }, [ticket, viewed])
  if (count === 0 && !onAdd) return null
  async function showRest() {
    if (rest) return setOpened(true)
    setBusy(true)
    setRestError(undefined)
    try {
      setRest(await readRest())
      setOpened(true)
    } catch (e) {
      setRestError(e)
    } finally {
      setBusy(false)
    }
  }
  // What the rest holds, once read and matching the view's count.
  const moreWords = rest && rest.length === more ? moreWaitsWords(rest, viewer, canWrite, approvalOwes) : plural(more, 'more wait', 'more waits')
  return (
    <Panel
      title="Waits"
      icon={<Pause size={14} />}
      count={count}
      level={level}
      testid="waits-block"
      ref={blockRef}
      // With nothing to show, the head alone, its Add the way in.
      className={count === 0 ? s.bare : undefined}
      action={
        canWrite && onAdd ? (
          <Button variant="ghost" size="sm" icon={<Plus size={14} />} onClick={onAdd} aria-haspopup="dialog" data-testid="waits-add">
            Add
          </Button>
        ) : undefined
      }
    >
      {count > 0 && (
        <ul className={s.wlist} aria-label="What this ticket waits on">
          {shown.map((w) => (
            <WaitLine key={w.id} ticket={ticket} w={w} viewer={viewer} now={now} canWrite={canWrite} onChanged={onChanged} approvalOwes={approvalOwes} onUndo={undoRow} />
          ))}
          {restShown.map((w) => (
            <WaitLine key={w.id} ticket={ticket} w={{ ...w, owed_by: w.owed_by }} viewer={viewer} now={now} canWrite={canWrite} onChanged={onChanged} approvalOwes={approvalOwes} onUndo={undoRow} />
          ))}
        </ul>
      )}
      <ProblemNotice error={restError} />
      {more > 0 && !opened && (
        <p className={s.wmore}>
          <Button variant="link" size="sm" className={s.wmoreLink} busy={busy} icon={<ChevronDown size={14} />} onClick={() => void showRest()} aria-expanded={false} data-testid="waits-more">
            {moreWords}
          </Button>
        </p>
      )}
      {undo && (
        <UndoDialog
          key={`${undo.whole.id}:${undo.choice}`}
          {...undoWords(ticket, undo, viewer)}
          testid="wait-undo"
          returnFocus={focus.returnFocus}
          onClose={() => setUndo(undefined)}
          onSend={async (reason, key) => {
            const path = { key: ticket, id: undo.whole.id }
            if (undo.choice === 'cancel') await call(() => api.POST('/v1/tickets/{key}/waits/{id}/cancel', { params: { path }, body: { expected_version: undo.whole.version, reason, idempotency_key: key } }))
            else await call(() => api.POST('/v1/tickets/{key}/waits/{id}/withdraw', { params: { path }, body: { reason, idempotency_key: key } }))
            toast(`The wait on ${undo.on} is ${undo.choice === 'cancel' ? 'cancelled' : 'withdrawn'}.`, 'success')
            focus.sent()
            setUndo(undefined)
            if (rest) setRest(rest.filter((r) => r.id !== undo.whole.id))
            invalidate(needsKeys.all)
            onChanged()
          }}
          // Changed while the dialog was open: read again, and say what happened (review round 3, N1).
          onRefused={async (e) => {
            const fresh = (await call(() => api.GET('/v1/tickets/{key}/waits/{id}', { params: { path: { key: ticket, id: undo.whole.id } } }))).wait
            if (fresh.state !== 'open') {
              if (rest) setRest(rest.filter((r) => r.id !== fresh.id))
              invalidate(needsKeys.all)
              onChanged()
              return { gone: true, words: closedWords(fresh, viewer, undo.choice) }
            }
            setUndo({ ...undo, whole: fresh })
            return { gone: false, words: `${conflictText(`The wait on ${undo.on}`, e.problem)} ${undo.choice === 'cancel' ? 'Cancel the wait' : 'Withdraw the wait'} ends it as it is now.` }
          }}
        />
      )}
    </Panel>
  )
}

/** A wait a row's menu chose to undo: the wait whole, how, and what it waits on in words. */
interface Undoing {
  whole: WaitView
  choice: WaitChoice
  /** What it waits on, as the dialog names it: "PA-11", "role reviewer", "you". */
  on: string
  /** The row's line: "PA-11", or "you: confirm the rounding rule for the cap". */
  line: string
}

/** How a wait closed while its dialog was open: "impl-1 withdrew this wait meanwhile, so there is nothing to cancel." */
export function closedWords(w: Pick<WaitView, 'state' | 'closed' | 'added' | 'closed_why'>, v: WaitViewer, choice: WaitChoice): string {
  // A question wait closed with its question, closed with the ticket
  // (R209): never as answered, nor as closed by whoever moved the ticket.
  if (w.closed_why) return `This wait closed meanwhile: ${w.closed_why}, so there is nothing to ${choice === 'cancel' ? 'cancel' : 'withdraw'}.`
  const by = w.closed?.by?.handle
  const who = !by ? 'Someone' : by === v.handle ? 'You' : by
  const verb = w.state === 'satisfied' ? 'closed' : by && by === w.added?.by?.handle ? 'withdrew' : 'cancelled'
  return `${who} ${verb} this wait meanwhile, so there is nothing to ${choice === 'cancel' ? 'cancel' : 'withdraw'}.`
}

/** Who owes a wait whole, in words: "impl-1 and rev-1", "role reviewer", "you". */
function owesWords(w: WaitView, v: WaitViewer): string {
  const party = w.owed_by.party
  const actors = (w.owed_by.actors ?? []).map((a) => (a === v.handle ? 'you' : a))
  if (party.startsWith('role:') || actors.length === 0) return partyWords(party, v)
  return actors.length === 1 ? actors[0] : `${actors.slice(0, -1).join(', ')} and ${actors[actors.length - 1]}`
}

/** The undo dialog's words for a wait (ticket-2c.html's Cancel… and Withdraw…). */
function undoWords(ticket: string, u: Undoing, v: WaitViewer) {
  const w = u.whole
  const reason = w.reason ?? ''
  const subject = w.kind === 'actor' || w.kind === 'role' ? u.line : `${ticket} waits on ${u.on}${reason ? ` · ${reason}` : ''}`
  if (u.choice === 'withdraw') {
    return {
      title: `Withdraw your wait on ${u.on}?`,
      subject,
      what: 'You added it. Withdrawing ends it for everyone.',
      reasonLabel: 'Why withdraw it?',
      keptWith: 'the wait',
      keep: 'Keep the wait',
      act: 'Withdraw the wait',
    }
  }
  const adder = w.added?.by?.handle
  const by = adder ? `Added by ${adder === v.handle ? 'you' : adder} · owed by ${owesWords(w, v)}.` : `Owed by ${owesWords(w, v)}.`
  return {
    title: `Cancel the wait on ${u.on}?`,
    subject,
    what: `${by} Cancelling ends it for everyone${w.kind === 'ticket' ? `: ${ticket} no longer waits on ${w.target}.` : '.'}`,
    reasonLabel: 'Why cancel it?',
    keptWith: 'the wait',
    keep: 'Keep the wait',
    act: 'Cancel the wait',
  }
}

/** One wait on one line; opened, its whole words under it. */
function WaitLine({ ticket, w, viewer, now, canWrite, onChanged, approvalOwes, onUndo }: { ticket: string; w: Pick<WaitBrief, 'id' | 'kind' | 'target' | 'reason' | 'owed_by' | 'owed_to' | 'since' | 'truncated'>; viewer: WaitViewer; now: number; canWrite: boolean; onChanged: () => void; approvalOwes?: string; onUndo: (u: Undoing) => void }) {
  const [open, setOpen] = useState(false)
  const [whole, setWhole] = useState<WaitView>()
  const [error, setError] = useState<unknown>()
  const [closing, setClosing] = useState(false)
  const toast = useToast()
  const kind = waitKindWord(w, viewer.kindOf)
  const verb = w.kind === 'decision' ? 'waiting on' : 'owed by'
  // An approval any person may give is the viewer's to give, when they may
  // write (board-2c.html's panel); one several roles owe names them all,
  // from the config's approving edges, since the row names only the first.
  const owes = whoOwes(w, viewer, canWrite, approvalOwes)
  const what = targetWords(w, viewer)
  // A person's or a role's wait says why after whom, as ticket-2c.html draws
  // it: "you: confirm the rounding rule for the cap".
  const line = w.reason && (w.kind === 'actor' || w.kind === 'role') ? `${what}: ${reasonWords(w)}` : what
  // What it waits on, as a dialog names it.
  const on = w.kind === 'role' ? `role ${what}` : what
  // The wait whole, read once: its whole words, and who added it, which
  // tells the menu's Withdraw… from its Cancel….
  const reading = useRef<Promise<void> | undefined>(undefined)
  function readWhole(): Promise<void> {
    if (whole) return Promise.resolve()
    reading.current ??= call(() => api.GET('/v1/tickets/{key}/waits/{id}', { params: { path: { key: ticket, id: w.id } } })).then(
      (r) => setWhole(r.wait),
      (e) => {
        reading.current = undefined
        setError(e)
      },
    )
    return reading.current
  }
  async function toggle() {
    const next = !open
    setOpen(next)
    if (next) await readWhole()
  }
  async function close() {
    setClosing(true)
    setError(undefined)
    try {
      const got = whole ?? (await call(() => api.GET('/v1/tickets/{key}/waits/{id}', { params: { path: { key: ticket, id: w.id } } }))).wait
      await call(() => api.POST('/v1/tickets/{key}/waits/{id}/close', { params: { path: { key: ticket, id: w.id } }, body: { expected_version: got.version, idempotency_key: newKey() } }))
      toast(`The wait on ${what} is closed.`, 'success')
      invalidate(needsKeys.all)
      onChanged()
    } catch (e) {
      setError(e)
    } finally {
      setClosing(false)
    }
  }
  return (
    <li className={s.wrow} data-testid="wait-row" data-kind={w.kind} data-id={w.id}>
      <button type="button" className={s.wopen} aria-expanded={open} aria-label={`The ${kind.toLowerCase()} wait on ${what}: ${open ? 'show less' : 'show all of it'}`} onClick={() => void toggle()}>
        <Chevron size={12} />
      </button>
      <span className={s.kind}>{kind}</span>
      {w.kind === 'decision' || w.kind === 'ticket' ? (
        <Link className={s.key} to={w.kind === 'decision' ? `/d/${w.target}` : `/t/${w.target}`}>
          {w.target}
        </Link>
      ) : (
        <span className={s.wt}>{line}</span>
      )}
      <span className={s.wby} data-testid="wait-owed">
        <span className={s.wverb}>{verb} </span>
        {owes} · {shortSince(w.since, now)}
      </span>
      {canWrite && mayClose(w, viewer) && (
        <Button size="sm" className={s.wact} busy={closing} onClick={() => void close()} data-testid="wait-close">
          Close<span className="sr-only"> the wait on {what}</span>
        </Button>
      )}
      {hasWaitMenu(w.kind, canWrite) && (
        // Read on the way to it, so the menu is ready when it opens.
        <span className={s.rmenu} onPointerEnter={() => void readWhole()} onFocusCapture={() => void readWhole()}>
          <Popover label={`More for the ${kind.toLowerCase()} wait on ${what}`} text={null} icon={<Dots size={14} />} variant="ghost" size="sm" className={s.rmenuButton} panelClassName={s.menuPanel} fixed testid="wait-menu">
            {(close) => (
              <WaitMenu
                kind={w.kind}
                whole={whole}
                failed={error !== undefined && !whole}
                viewer={viewer}
                canWrite={canWrite}
                read={readWhole}
                onPick={(choice) => {
                  close()
                  if (whole) onUndo({ whole, choice, on, line: w.kind === 'actor' || w.kind === 'role' ? `${what}: ${whole.reason ?? reasonWords(w)}` : line })
                }}
              />
            )}
          </Popover>
        </span>
      )}
      {open && (
        <p className={s.wfull} data-testid="wait-full">
          {whole ? <WholeWords w={whole} viewer={viewer} now={now} /> : error ? null : 'Reading…'}
        </p>
      )}
      {error !== undefined && <ProblemNotice error={error} />}
    </li>
  )
}

/**
 * A wait's row menu (R161; ticket-2c.html's "A wait's menu"): Withdraw… on
 * a wait the viewer added by hand, else Cancel…, once the wait is read
 * whole, since only wait.get says who added it.
 */
function WaitMenu({ kind, whole, failed, viewer, canWrite, read, onPick }: { kind: WaitBrief['kind']; whole?: WaitView; failed: boolean; viewer: WaitViewer; canWrite: boolean; read: () => Promise<void>; onPick: (c: WaitChoice) => void }) {
  useEffect(() => {
    if (!whole) void read()
    // Once, as the menu opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  if (!whole) return <p className={s.reading}>{failed ? 'The wait could not be read; the row says why.' : 'Reading…'}</p>
  return (
    <>
      {waitChoices(kind, whole.added?.by?.handle, viewer.handle, canWrite).map((c) => (
        <PopoverItem key={c} icon={c === 'withdraw' ? <Undo size={14} /> : <CloseIcon size={14} />} onClick={() => onPick(c)} testid={`wait-${c}`}>
          <span className={s.mi}>
            <span>{c === 'withdraw' ? 'Withdraw…' : 'Cancel…'}</span>
            <span className={s.miHint}>{c === 'withdraw' ? 'Take back the wait you added, saying why' : 'End it for everyone, saying why'}</span>
          </span>
        </PopoverItem>
      ))}
    </>
  )
}

/** A wait's reason as the view gives it, marked where the view cut it. */
function reasonWords(w: Pick<WaitBrief, 'reason' | 'truncated'>): string {
  const r = w.reason ?? ''
  return w.truncated && [...r].length >= REASON_CUT ? `${r}…` : r
}

/** What the current-state view keeps of a wait's reason, in characters. */
const REASON_CUT = 40

/** What a wait waits on, in words, for its one line. */
export function targetWords(w: Pick<WaitBrief, 'kind' | 'target' | 'truncated'>, v: WaitViewer): string {
  const t = `${w.target}${w.truncated ? '…' : ''}`
  switch (w.kind) {
    case 'actor':
      return w.target === v.handle ? 'you' : t
    case 'question':
      return 'a question'
    case 'approval':
      return `to leave ${v.stateName ? v.stateName(w.target) : t}`
    case 'role':
      return t.replace(/^role:/, '')
    case 'external':
      return t || 'an outside event'
    default:
      return t
  }
}

/** The wait whole: why, who owes it, who added it and whom it is owed to, what closes it, since when. */
export function WholeWords({ w, viewer, now }: { w: WaitView; viewer: WaitViewer; now: number }) {
  const why = w.reason || (w.condition ? [w.condition.ref, w.condition.event, w.condition.status].filter(Boolean).join(' ') : '')
  const added = w.added?.by?.handle
  const owedTo = w.owed_to
  const parts = [
    `Owed by ${partyWords(w.owed_by.party, viewer)}${w.owed_by.actors?.length && w.owed_by.party.startsWith('role:') ? ` (${w.owed_by.actors.join(', ')})` : ''}`,
    added ? `added by ${added === viewer.handle ? 'you' : added}${owedTo && owedTo === added ? ', which it is owed to' : owedTo ? `, owed to ${owedTo === viewer.handle ? 'you' : owedTo}` : ''}` : owedTo ? `owed to ${owedTo === viewer.handle ? 'you' : owedTo}` : '',
    w.closes_when ?? '',
    w.added ? `since ${dayClock(w.added.at, now)}, ${ago(w.added.at, now)}` : '',
  ].filter(Boolean)
  // Whoever owes it has a list of all they owe: a role's page, or a person's or agent's.
  const ws = w.ticket.split('-')[0]
  const party = w.owed_by.party
  const list = party.startsWith('role:') ? `/w/${ws}/role/${encodeURIComponent(party.slice(5))}` : party && !party.includes(':') && party !== viewer.handle ? `/owed?party=actor:${encodeURIComponent(party)}&ws=${ws}` : ''
  return (
    <>
      {why && <b className={cx(s.strong)}>{why.endsWith('.') ? why : `${why}.`} </b>}
      {parts.join(' · ')}
      {list && (
        <>
          {' · '}
          <Link to={list} data-testid="wait-owed-list">
            all {party.startsWith('role:') ? `role ${party.slice(5)}` : party} owes
          </Link>
        </>
      )}
    </>
  )
}
