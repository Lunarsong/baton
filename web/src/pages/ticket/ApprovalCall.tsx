// The call to action at the top of a ticket that waits on the viewer's
// approval (slice 2c plan, section 6; ticket-2c.html's approval call, and
// the ticket panel's in board-2c.html): "Waiting for your approval", for
// how long the ticket has waited and who moved it there, and one primary,
// Review and approve, which opens the review step (ruling 27); Move steps
// back (R92). It sends nothing itself: the review step shows the work, and
// approving is its Approve. The blue button is only ever the forward move
// that approves; each move back (Reject, a send back) is a quiet button
// beside it, "Reject…", which opens the review step asking its reason. One
// who may make only the moves back (a reviewer who may reject) gets those
// alone, with no blue button, and is told who approves. The ticket page,
// the ticket panel and the Dashboard's row draw this one component (DC-G2).
import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import { api, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { useMembers } from '../../api/queries'
import type { CurrentApproval, MemberView, WaitBrief } from '../../api/types'
import type { PickerGroup } from '../../ui/picker/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { RedactedUnder } from '../../components/RedactedUnder'
import { leanBarText, leaningSummary, leanSame, namesViewer, partyWord, shareChoices, weighInCount, weighInShare } from '../../lib/share'
import { SharePanel } from '../decide/SharePanel'
import { TextArea } from '../../ui/TextField'
import { Shield } from '../../icons'
import type { ApprovalMoves } from '../../lib/approvalCall'
import { approvalHeading, viewerMoves, whoApproves } from '../../lib/approvalCall'
import { heldDraft, keeps, sendHeld, tookDraft, type Hold } from '../../lib/heldSend'
import { sendingText } from '../../lib/decisions'
import { UndoHeld, useUndoSend } from '../decide/SendBar'
import { backTo } from '../decide/useCard'
import { marked, redactedUnder } from '../../lib/redacted'
import { moveWord, waitedLine } from '../../lib/review'
import { useIdemKey } from '../../lib/useSubmit'
import type { Target } from '../../api/types'
import { Button } from '../../ui/Button'
import s from './ApprovalCall.module.css'
import { useDraft } from '../../lib/drafts'

/** "Review the work, then approve or reject it." */
function callLine(moves: ApprovalMoves): string {
  const words = viewerMoves(moves).map((t) => moveWord(t).toLowerCase())
  const line = `Review the work, then ${words.length === 1 ? words[0] : `${words.slice(0, -1).join(', ')} or ${words[words.length - 1]}`} it.`
  return moves.primary ? line : `${line} ${moveWord(moves.approve)} is for ${whoApproves(moves.approve)}.`
}

/** The primary's words: "Review and approve"; a move named otherwise, "Review and sign off". */
export function reviewWords(t: Pick<Target, 'label'>): string {
  const l = (t.label ?? '').trim()
  return `Review and ${l ? l.toLowerCase() : 'approve'}`
}

/** A move back's button: its own name, "Reject…"; an unnamed one, "Send back…". */
export function backWords(t: Pick<Target, 'label'>): string {
  const l = (t.label ?? '').trim()
  return `${l ? `${l.charAt(0).toUpperCase()}${l.slice(1)}` : 'Send back'}…`
}

/** The words of an approval leaning. */
const leanWord = (c: string) => (c === 'send_back' ? 'send back' : c)

/**
 * Who owes the approval, its shares and its leanings (R406 part 4): the
 * ticket's read carries them (the view's approval part); the wait is read
 * whole (wait.get) only when the view's budget cut the part, and the call
 * knows its ticket.
 */
export function useApprovalWait(key: string | undefined, id: string | undefined, held: CurrentApproval | undefined) {
  const whole = useApi(key && id && !held ? `wait.get:${key}:${id}` : null, () => call(() => api.GET('/v1/tickets/{key}/waits/{id}', { params: { path: { key: key!, id: id! } } })))
  return { w: held ?? whole.data?.wait, reload: whole.reload }
}

/**
 * The Share panel on an open approval, a ticket's or a project's (BAT-245):
 * whom to ask, to weigh in or to approve. people says that choices holds
 * people alone, so the panel names no role.
 */
export function ApprovalShare({ ticketKey, wait, choices, people, onCancel, onShared }: { ticketKey: string; wait: string | undefined; choices: PickerGroup[]; people?: boolean; onCancel: () => void; onShared: () => void }) {
  return (
    <SharePanel
      title={`Share ${ticketKey}'s approval`}
      choices={choices}
      people={people}
      levels={[
        { value: 'weigh_in', name: 'Weigh in', words: 'each leans to approve or send back with a line; you decide' },
        { value: 'approve', name: 'Approve', words: 'any of them may approve it' },
      ]}
      onCancel={onCancel}
      onShare={async (to, level) => {
        await call(() => api.POST('/v1/tickets/{key}/approval/share', { params: { path: { key: ticketKey } }, body: { to, level: level as 'approve' | 'weigh_in', idempotency_key: `share:${ticketKey}:${wait}:${level}:${to.join(',')}` } }))
        onShared()
      }}
      testid="approval-share-panel"
    />
  )
}

/** Who weighs in on an open approval, in a line, then each leaning with its words; nothing while nobody is asked. */
export function ApprovalLeanings({ w, members }: { w: Pick<CurrentApproval, 'shared' | 'leanings'> | undefined; members: readonly MemberView[] }) {
  const shared = (w?.shared ?? []).map((x) => ({ to: x.to, level: x.level, by: x.by }))
  const leanings = w?.leanings ?? []
  const line = leaningSummary(
    shared,
    leanings.map((l) => ({ by: l.by, choice: l.lean, line: l.line })),
    weighInCount(shared, members),
    leanWord,
  )
  if (!line) return null
  return (
    <div className={s.leanings} data-testid="approval-leanings">
      <p className={s.leanLine}>
        <strong>Weighing in</strong>: {line}
      </p>
      {leanings.map((l) => (
        <p key={l.by} className={s.leanBy} data-testid="approval-leaning">
          <strong>{l.by}</strong> leans {leanWord(l.lean)}
          {l.line ? `: “${l.line}”` : ''}
        </p>
      ))}
    </div>
  )
}

export interface ApprovalViewerLite {
  handle: string
  roles: string[]
}

/**
 * moves is undefined for one who may make no approving edge: the call is
 * then drawn only for one asked to weigh in, as their weigh-in card.
 * approval is the ticket view's approval part; onChanged reads the
 * ticket again after a share or a leaning. onReview opens the review
 * step, on the move back named when one is (rejectTo), to ask its reason.
 */
export function ApprovalCall({ moves, wait, approval, now, onReview, onChanged, ticketKey, viewer, hold }: { moves?: ApprovalMoves; wait?: WaitBrief; approval?: CurrentApproval; now: number; onReview: (rejectTo?: string) => void; onChanged?: () => void; ticketKey?: string; viewer?: ApprovalViewerLite; hold?: LeanHold }) {
  const titleId = useId()
  const since = waitedLine(wait, now)
  const held = approval && wait && approval.wait === wait.id ? approval : undefined
  const whole = useApprovalWait(ticketKey, wait?.id, held)
  const w = whole.w
  const reread = () => void (held && onChanged ? onChanged() : whole.reload())
  const ws = ticketKey?.split('-')[0]
  const [sharing, setSharing] = useState(false)
  const members = useMembers(ticketKey && (sharing || (w?.shared ?? []).length > 0) ? ws : undefined)
  const shared = (w?.shared ?? []).map((x) => ({ to: x.to, level: x.level, by: x.by }))
  const leanings = w?.leanings ?? []
  const mine = viewer ? weighInShare(shared, viewer) : undefined
  const owing = viewer && w ? [w.owed_by.party, ...(w.owed_by.parties ?? []), ...shared.filter((x) => x.level === 'approve').map((x) => x.to)].some((p) => namesViewer(p, viewer) || (w.owed_by.actors ?? []).includes(viewer.handle)) : false
  // Asked only to weigh in: a leaning, not the move (R406 part 4).
  if (mine && !owing && ticketKey) return <ApprovalLean ticketKey={ticketKey} by={mine.by} mine={leanings.find((l) => l.by === viewer?.handle)} onDone={reread} hold={hold} />
  if (!moves) return null
  return (
    <>
    {sharing && ticketKey && (
      <ApprovalShare
        ticketKey={ticketKey}
        wait={wait?.id}
        choices={shareChoices(members.data?.members ?? [], [])}
        onCancel={() => setSharing(false)}
        onShared={() => {
          setSharing(false)
          reread()
        }}
      />
    )}
    {/* The approval card. */}
    <section className={s.call} aria-labelledby={titleId} data-testid="approval-call" data-state={moves.state}>
      <span className={s.icon} aria-hidden="true">
        <Shield size={16} />
      </span>
      <div className={s.text}>
        <h2 className={s.title} id={titleId}>
          {moves.primary ? approvalHeading(moves.primary) : 'Waiting for approval'}
        </h2>
        <p className={s.where} data-testid="approval-line">
          {since ? `${since} ` : ''}
          {callLine(moves)}
        </p>
      </div>
      <div className={s.actions}>
        {ticketKey && wait && (
          <Button aria-pressed={sharing} onClick={() => setSharing(!sharing)} data-testid="approval-share">
            Share…
          </Button>
        )}
        {moves.others.map((o) => (
          <Button key={o.to} onClick={() => onReview(o.to)} aria-haspopup="dialog" data-testid="approval-send-back" data-to={o.to}>
            {backWords(o)}
          </Button>
        ))}
        {moves.primary && (
          <Button variant="primary" className={s.approve} onClick={() => onReview()} aria-haspopup="dialog" data-testid="approval-review" data-to={moves.primary.to}>
            {reviewWords(moves.primary)}
          </Button>
        )}
      </div>
      <ApprovalLeanings w={w} members={members.data?.members ?? []} />
    </section>
    </>
  )
}

/** An approval's leaning: approve or send back, and why in a line. */
type ApprovalLeaning = { lean: 'approve' | 'send_back'; line?: string }

/** A page that holds a leaning for the undo window before it goes, as a Dashboard row does (R471). */
export interface LeanHold {
  /** Hears whether the card holds a leaning not yet sent, so that a row closed with one keeps it. */
  drafted?: (has: boolean) => void
  /** Hears each leaning as it is held; the page has the line with its Undo. */
  held: (h: Hold) => void
}

/**
 * The weigh-in card on an approval (R406 part 4): who asked, approve or
 * send back, a line on why, and Send my leaning; the move stays theirs. The
 * saved leaning is shown with Change, and Send waits until the draft
 * differs from it, as on a decision's weigh-in card (BAT-209). It is sent
 * at once, unless the page holds it (the Dashboard); one held there shows
 * on the ticket's page too, with its Undo.
 */
function ApprovalLean({ ticketKey, by, mine, onDone, hold }: { ticketKey: string; by: string; mine?: ApprovalLeaning; onDone: () => void; hold?: LeanHold }) {
  const titleId = useId()
  // What this card last sent is the saved leaning until a read brings it.
  const [sent, setSent] = useState<ApprovalLeaning>()
  const [unchanged, setUnchanged] = useState(false)
  const saved = sent ?? mine
  // One that counts, or was undone or refused away from here: its words, over the saved ones.
  const id = `approval:${ticketKey}`
  const [last] = useState(() => heldDraft<ApprovalLeaning>(id))
  useEffect(() => tookDraft(id), [id])
  const [lean, setLean] = useState<ApprovalLeaning['lean'] | undefined>((last?.kept ?? saved)?.lean)
  const [line, setLine] = useState((last?.kept ?? saved)?.line ?? '')
  const [changing, setChanging] = useState(!!last && !!saved)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(last?.error)
  const idem = useIdemKey()
  const stored = (body: ApprovalLeaning, unchanged: boolean) => {
    setUnchanged(unchanged)
    setSent(body)
    setChanging(false)
  }
  const pressed = useRef<Hold>(undefined)
  const undo = useUndoSend(id, { sent: (h) => {
      stored(h.held.kept as ApprovalLeaning, !!(h.reply as { unchanged?: boolean }).unchanged)
      if (h !== pressed.current) onDone()
    }, refused: (h) => setError(h.error) }, !hold)
  const mineKey = mine ? `${mine.lean} ${mine.line ?? ''}` : ''
  const read = useRef(mine)
  const [redacted, setRedacted] = useState(false)
  useEffect(() => {
    const was = sent ?? read.current
    read.current = mine
    if (!mine) return
    if (changing) {
      // Its line was redacted while it is being changed: what nobody typed over lets go of the words.
      if (!was || !marked(mine.line) || mine.line === was.line) return
      const r = redactedUnder({ line: was.line ?? '' }, { line: mine.line ?? '' }, { line })
      setSent(undefined)
      setLine(r.draft.line)
      if (r.told) setRedacted(true)
      return
    }
    setRedacted(false)
    setSent(undefined)
    setLean(mine.lean)
    setLine(mine.line ?? '')
    // Only when a read brings another leaning.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mineKey])
  const draft = { mode: 'option' as const, option: lean ?? '', text: '', comment: line }
  const same = leanSame(saved && { option: saved.lean, line: saved.line }, draft)
  const held = undo.waiting || undo.busy
  useDraft(line.trim() !== '' && line !== (saved?.line ?? '') && !busy && !held)
  const locked = !!saved && !changing
  const canSend = !!lean && !busy && !held && !same
  const unsent = saved ? !same : !!lean || line.trim() !== ''
  const drafted = hold?.drafted
  useLayoutEffect(() => {
    if (!drafted || !unsent) return
    drafted(true)
    return () => drafted(false)
  }, [drafted, unsent])
  const post = async (body: ApprovalLeaning) => {
    const r = await idem.send(ticketKey, body, (b) => sendHeld(() => call(() => api.POST('/v1/tickets/{key}/approval/lean', { params: { path: { key: ticketKey } }, body: b, keepalive: keeps(b) }))))
    // Whatever page is open by now: the ticket and the Dashboard are read again.
    onDone()
    return r
  }
  async function sendNow(body: ApprovalLeaning) {
    setBusy(true)
    try {
      stored(body, !!(await post(body)).unchanged)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  function send() {
    if (!lean || !canSend) return
    const body: ApprovalLeaning = { lean, line: line.trim() || undefined }
    setError(undefined)
    if (!hold) return void sendNow(body)
    const h = undo.start(() => post(body), { what: `your leaning on ${ticketKey}, ${leanWord(lean)}`, keys: [ticketKey], body, back: backTo(ticketKey), kept: body, line: { what: 'leaning', key: ticketKey, chose: leanWord(lean) } })
    pressed.current = h
    if (h) hold.held(h)
  }
  const said = saved || lean ? leanBarText(saved && { option: leanWord(saved.lean), line: saved.line }, by, { mode: 'option', option: leanWord(lean ?? ''), comment: line }, { same, unchanged: unchanged && same }) : 'Choose approve or send back.'
  // Cmd or Ctrl+Enter sends the leaning, as on a decision's weigh-in card.
  function onKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.altKey) {
      e.preventDefault()
      send()
    }
  }
  return (
    <section className={s.call} aria-labelledby={titleId} data-testid="approval-weigh" onKeyDown={onKeyDown}>
      <span className={s.icon} aria-hidden="true">
        <Shield size={16} />
      </span>
      <div className={s.text}>
        <h2 className={s.title} id={titleId}>
          {by} asked your view
        </h2>
        <p className={s.where}>Lean to approve or send back and say why in a line; {partyWord(by)} decides.</p>
        <div className={s.leanChoices} role="radiogroup" aria-label="Your leaning">
          {(['approve', 'send_back'] as const).map((c) => (
            <Button key={c} aria-pressed={lean === c} disabled={locked || busy || held} onClick={() => setLean(c)} data-testid={`approval-lean-${c}`}>
              {c === 'approve' ? 'Approve' : 'Send back'}
            </Button>
          ))}
        </div>
        <TextArea label={`Why, in a line (${by} sees it with your name)`} value={line} onChange={(e) => setLine(e.target.value)} rows={2} maxLength={200} disabled={locked || busy || held} data-testid="approval-lean-line" />
        <RedactedUnder told={redacted && changing} />
        {error !== undefined && <ProblemNotice error={error} />}
        <div className={s.leanSend}>
          <strong data-testid="approval-lean-state" aria-hidden={undo.waiting || undefined}>
            {undo.waiting ? sendingText(undo.msLeft) : said}
          </strong>
          <span className={s.leanActs}>
            {undo.waiting && <UndoHeld undo={undo.undo} />}
            {locked && !undo.waiting && (
              <Button
                onClick={() => {
                  setUnchanged(false)
                  setChanging(true)
                }}
                data-testid="approval-lean-change"
              >
                Change
              </Button>
            )}
            <Button variant="primary" disabled={!canSend} data-testid="approval-lean-send" onClick={send}>
              Send my leaning
            </Button>
          </span>
        </div>
      </div>
    </section>
  )
}
