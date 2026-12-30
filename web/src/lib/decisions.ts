// Decisions as the Decide queue, the card, the decision page, the ticket's
// decisions block and the raise form show and send them (design 8;
// appendix A6, C4, C5; slice 2b plan, section 6; rulings R43 to R49):
// what a card's draft sends, byte for byte; the 10-second undo window and
// its test hook (R47); the queue's order and each row's cost of delay;
// where a lint refusal's matches fall in the words the user wrote; what a
// refusal means for a card; a batch's results by card; which actions a
// viewer is offered; the authority config's kinds, their order and who
// may answer each.
//
// A human's words are never trimmed, normalised or rewritten here: the
// draft's text, comment and reasoning go to the server exactly as the
// browser's text box holds them (I13).
import type { ProblemDoc } from '../api/client'
import type { Upload } from './uploads'
import type {
  AnswerKind,
  Config,
  CurrentDecisions,
  DecisionAnswerBatchResult,
  DecisionAnswerBody,
  DecisionAnswerItem,
  DecisionBrief,
  DecisionKind,
  DecisionLook,
  DecisionOption,
  DecisionRow,
  DecisionView,
  EvidenceRef,
  RaiseRules,
  Urgency,
  WhoCan,
} from '../api/types'
import type { DecisionImage } from './attachments'
import { clock } from './format'
import { guard } from './guard'

const noPreselect = guard('ui_no_preselect', 'a card opens with the recommended option already chosen, so Send answers it without a choice')
const verbatim = guard('ui_answer_verbatim', "an answer's words, comment and reasoning are trimmed before they are sent, instead of sent byte for byte")
const undoWait = guard('ui_undo_window', 'Send sends at once, with no window to undo it')
const hookBound = guard('ui_undo_hook_bound', "the browser tests' hook may lengthen Send's undo window past 10 s, or below nothing, instead of only shortening it")
const overdueFirst = guard('ui_overdue_first', 'the queue lists decisions as the server read them, not overdue first and then by the work they hold up')
const lintMarks = guard('ui_lint_highlight', 'a lint refusal lists its matches without marking each in the words the user wrote')
const codePoints = guard('ui_lint_code_points', 'a lint match is marked at UTF-16 offsets, so after an emoji the mark lands on the wrong characters')
const staleStops = guard('ui_amended_disables_send', 'a card whose decision was amended or answered since it was read can still be sent')
const byIndex = guard('ui_batch_by_index', "a batch's results are matched to the cards by their place in the reply, not by each result's index")
const actionsAllowed = guard('ui_decision_actions_allowed', "a decision's actions (Answer, Delegate, Ratify, Override, Reclassify, Withdraw, Amend, Reopen) are offered to everyone, also to those the server refuses")
const stricterOnly = guard('ui_kind_stricter_only', 'reclassifying or amending offers every kind, also the looser ones the server refuses')
const earliest = guard('ui_earliest_deadline', "the raise form sends a deadline before the kind's minimum, to be refused, instead of saying the earliest allowed")
const blockCap = guard('ui_decision_block_cap', "the ticket's decisions block shows every decision the view lists, past its cap of 3")
const everyFix = guard('ui_lint_every_fix', "a lint match inside another one is listed without its fix, since only the outer match gets a mark")
const tabKept = guard('ui_tab_kept_once_engaged', "Decide moves to another tab on its second read while a card is open or a batch is on screen, so a card just sent, and its Next, go from under the person")
const sentKeepsTools = guard('ui_sent_card_keeps_tools', "on a phone a card sent as its tab's last loses the search and Filters under it, as if the tab were empty, where decision-phone.html's second screen draws them")
const delegationShown = guard('ui_delegation_taken_back', 'an answered decision still reads "Delegated to" its delegate after a human took it back with a direct answer')

/** Send's undo window: 10 seconds (design 9; appendix C5; ruling R47). */
export const UNDO_MS = 10_000
/** The most answers one batch sends (ruling R46). */
export const BATCH_MAX = 50
/** An answer's text, comment and reasoning, and a request's context: 4,096 bytes each (ruling 7). */
export const TEXT_MAX_BYTES = 4096
/** The most tickets a request blocks (ruling R46). */
export const BLOCKS_MAX = 20
/** The urgencies, most urgent first. */
export const URGENCIES: Urgency[] = ['urgent', 'high', 'normal', 'low']

/** Bytes of UTF-8, as the server counts a text's limit. */
export function utf8Bytes(s: string): number {
  return new TextEncoder().encode(s).length
}

// ---------------------------------------------------------------------------
// The card's draft and what it sends.

/**
 * What a card is asking of the viewer: an answer (open, or delegated and
 * taken back by a human), a delegate's final choice, or a ratification.
 */
export type Purpose = 'answer' | 'final' | 'ratify'

/** How the draft answers: one of the answer kinds a card sends. */
export type CardMode = 'option' | 'change' | 'other' | 'delegate' | 'final' | 'ratify' | 'override'

export interface CardDraft {
  /** Nothing chosen yet is ''. */
  mode: CardMode | ''
  /** The option chosen, for option, change, final and override. */
  option: string
  /** change and other (and an override's words): exactly as typed. */
  text: string
  /** delegate: a member's handle or role:<label>. */
  delegateTo: string
  /** Any answer's comment: exactly as typed. */
  comment: string
  /** final: the reasoning, exactly as typed. */
  reasoning: string
  /** final: one evidence reference a line, a web address or an entry id. */
  evidence: string
  /** Pictures with the comment (slice 4, ruling 22): at most 4, stored before Send. */
  images?: DecisionImage[]
  /** How many of the answer's pictures are still uploading: Send waits for them. */
  uploading?: number
  /** Those pictures as the card holds them, for the one that takes up a held Send's draft; never sent. */
  files?: Upload[]
}

/** What a queue row or a decision asks of the viewer. */
export function purposeOf(d: { state: string; waiting_for?: string }): Purpose {
  if (d.waiting_for === 'ratify') return 'ratify'
  if (d.waiting_for === 'final') return 'final'
  return 'answer'
}

/**
 * A card's empty draft. The recommendation is marked on the card but never
 * chosen for the user (design 9; appendix C5): Send stays disabled until
 * the user picks.
 */
export function newDraft(d: { recommendation?: { option: string } | null }, purpose: Purpose = 'answer'): CardDraft {
  const empty: CardDraft = { mode: '', option: '', text: '', delegateTo: '', comment: '', reasoning: '', evidence: '' }
  if (purpose === 'ratify') return { ...empty, mode: 'ratify' }
  const rec = d.recommendation?.option ?? ''
  if (noPreselect.off() && rec) return { ...empty, mode: purpose === 'final' ? 'final' : 'option', option: rec }
  return empty
}

/**
 * Picks an option: the answer itself, or, while writing a change, the
 * option the change's words are tied to.
 */
export function pickOption(dr: CardDraft, key: string, purpose: Purpose = 'answer'): CardDraft {
  if (purpose === 'final') return { ...dr, mode: 'final', option: key }
  if (dr.mode === 'override') return { ...dr, option: key }
  if (dr.mode === 'change') return { ...dr, option: key }
  return { ...dr, mode: 'option', option: key }
}

/** Switches to Change…, Other…, Delegate… or Override, keeping what was typed. */
export function setMode(dr: CardDraft, mode: CardMode): CardDraft {
  return { ...dr, mode }
}

/** Whether a text shows something: white space and invisible characters alone do not (slice 2a's rule for required text). */
export function visible(s: string): boolean {
  return /[^\s\u200b-\u200f\u2028-\u202f\u205f-\u206f\ufeff\u00ad\u3164\u2800]/u.test(s)
}

/** One evidence reference a line: a web address, or an entry id (e_…). */
export function parseRefs(lines: string): EvidenceRef[] {
  return lines
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => (/^e_[A-Za-z0-9]+$/.test(l) ? { entry: l } : { url: l }))
}

/**
 * What stops a draft being sent, as the card says it; '' when it may be
 * sent. The server checks again; this only saves a round trip.
 */
export function draftProblem(dr: CardDraft, options: { key: string }[], purpose: Purpose = 'answer'): string {
  const known = (k: string) => options.some((o) => o.key === k)
  switch (dr.mode) {
    case '':
      return purpose === 'answer' ? 'Choose an option, or answer another way.' : 'Choose an option.'
    case 'option':
      if (!known(dr.option)) return 'Choose an option.'
      break
    case 'change':
      if (!known(dr.option)) return 'Choose the option your change is to.'
      if (!visible(dr.text)) return 'Write the change.'
      break
    case 'other':
      if (!visible(dr.text)) return 'Write your answer.'
      break
    case 'delegate':
      // One verb for handing a decision on, the newcomer's (F17; round 3, R3-18).
      if (!dr.delegateTo) return 'Choose who to hand it to.'
      break
    case 'final':
      if (!known(dr.option)) return 'Choose an option.'
      if (!visible(dr.reasoning)) return 'Write the reasoning.'
      if (parseRefs(dr.evidence).length === 0) return 'Give at least one piece of evidence: a web address or an entry id.'
      break
    case 'override':
      // One recorded without options is answered in words (BAT-185).
      if (options.length === 0) {
        if (!visible(dr.text)) return 'Write what you decide instead.'
      } else if (!known(dr.option)) return 'Choose the option that stands instead.'
      break
    case 'ratify':
      break
  }
  if (dr.uploading) return 'Waits for the upload to finish.'
  for (const [what, s] of [
    ['Your words are', dr.text],
    ['The comment is', dr.comment],
    ['The reasoning is', dr.reasoning],
  ] as const) {
    const over = utf8Bytes(s) - TEXT_MAX_BYTES
    if (over > 0) return `${what} ${over} bytes over the limit of 4,096 bytes.`
  }
  return ''
}

/**
 * The answer a draft sends (POST /v1/decisions/{key}/answers, or one item
 * of a batch): its kind and only that kind's members. Text, comment and
 * reasoning go exactly as typed; a comment left empty is not sent.
 */
export function answerBody(dr: CardDraft, expectedVersion: number): Omit<DecisionAnswerBody, 'idempotency_key'> {
  const words = (s: string) => (verbatim.off() ? s.trim() : s)
  const kind = (dr.mode || 'option') as AnswerKind
  const b: Omit<DecisionAnswerBody, 'idempotency_key'> = { kind, expected_version: expectedVersion }
  switch (dr.mode) {
    case 'option':
      b.option = dr.option
      break
    case 'change':
      b.option = dr.option
      b.text = words(dr.text)
      break
    case 'other':
      b.text = words(dr.text)
      break
    case 'delegate':
      b.delegate_to = dr.delegateTo
      break
    case 'final':
      b.option = dr.option
      b.reasoning = words(dr.reasoning)
      b.evidence = parseRefs(dr.evidence)
      break
    case 'override':
      if (dr.option) b.option = dr.option
      if (dr.text !== '') b.text = words(dr.text)
      break
  }
  if (dr.comment !== '') b.comment = words(dr.comment)
  // The answer's pictures sit beside the comment, which stays plain text (ruling 22).
  if (dr.images && dr.images.length > 0 && dr.mode !== 'ratify') b.images = dr.images
  return b
}

/** What the card's summary line says the draft will send. */
/**
 * What a sent card says it did, in one line (round 1, R1-09): "Sent · A:
 * Discount first · PA-7 no longer waits on this", "Ratified: coord-1's answer A stands.",
 * "Handed to rev-1".
 */
export function doneText(
  dr: CardDraft,
  options: DecisionOption[],
  ack: { decision: { ratification?: string | null; ratified_by?: string | null }; unblocked?: string[] | null; unblocked_count: number; resolved_delegation?: boolean },
  ratified?: { by?: string; option?: string; own?: boolean },
  here?: string,
  /** Name the tickets it unblocked; false when the caller draws them as links. */
  withUnblocked = true,
  /**
   * The other open decisions that still block here (the ticket's Decisions
   * block lists them): the ticket no longer waits on this one, but cannot
   * move while they stay open (round 3, R3-03).
   */
  hereStill: readonly string[] = [],
): string {
  const label = (k: string) => {
    const o = options.find((x) => x.key === k)
    return o ? `${o.key}: ${o.label}` : k
  }
  let what: string
  switch (dr.mode) {
    case 'ratify':
      what = ratified?.own ? `Confirmed: what ${ratified.by || 'the agent'} decided stands` : ratified?.by ? `Ratified: ${ratified.by}’s answer${ratified.option ? ` ${ratified.option}` : ''} stands` : 'Ratified: the answer stands'
      break
    case 'delegate':
      what = `Handed to ${dr.delegateTo.startsWith('role:') ? `role ${dr.delegateTo.slice(5)}` : dr.delegateTo}`
      break
    case 'other':
      what = 'Sent · your own answer'
      break
    case 'change':
      what = `Sent · ${label(dr.option)}, with your changes`
      break
    case 'override':
      what = dr.option ? `Overridden · now ${label(dr.option)}` : 'Changed · your words stand instead'
      break
    case 'final':
      what = `Decided · ${label(dr.option)}`
      break
    default:
      what = `Sent · ${label(dr.option)}`
  }
  const parts = [what]
  if (ack.decision.ratification === 'pending') parts.push(`to be ratified by ${ack.decision.ratified_by ? addresseeText(ack.decision.ratified_by) : 'its ratifier'}`)
  const unblocked = ack.unblocked ?? []
  const others = unblocked.filter((k) => k !== here)
  // The answer's "unblocked" means a ticket no longer waits on this
  // decision, whatever else holds it (internal/decision/answer.go): "can
  // move now" only when nothing else on its page blocks it (round 3, R3-03).
  if (here && unblocked.includes(here)) parts.push(hereStill.length === 0 ? `${here} can move now` : hereStill.length === 1 ? `${here} still waits on ${hereStill[0]}` : `${here} still waits on ${hereStill.length} more decisions`)
  if (others.length && withUnblocked) parts.push(`${others.join(', ')}${ack.unblocked_count > unblocked.length ? ` and ${ack.unblocked_count - unblocked.length} more` : ''} no longer ${others.length === 1 && ack.unblocked_count <= unblocked.length ? 'waits' : 'wait'} on this`)
  if (ack.resolved_delegation) parts.push('answered for the one who handed it on')
  return parts.join(' · ')
}

/** Whether a draft holds nothing the person chose or typed: news may re-read its card in place (round 1, R1-49). */
export function draftUntouched(dr: CardDraft): boolean {
  return (dr.mode === '' || dr.mode === 'ratify') && !dr.option && !dr.text && !dr.comment && !dr.reasoning && !dr.evidence && !dr.delegateTo
}

/**
 * The next decision waiting on the viewer after the one just sent, in the
 * queue's order: answers first, then ratifications (round 1, R1-09).
 */
export function nextWaiting<T extends DecisionRow>(rows: readonly T[], sent: string, now: number, from?: string): T | undefined {
  // From Decide's list (its query, carried with the row): the next of that
  // list, its tab first, with its filters (round 3, R3-23). A search's
  // words are matched by the server, so a search keeps the plain queue.
  const f = new URLSearchParams(from ?? '')
  const filtered = f.get('q')
    ? rows
    : rows.filter((r) => (!f.get('ws') || r.workspace === f.get('ws')) && (!f.get('urgency') || r.urgency === f.get('urgency')) && (!f.get('kind') || r.kind === f.get('kind')))
  const q = splitQueue(orderQueue(filtered.filter((r) => r.key !== sent), now))
  return f.get('tab') === 'ratify' ? (q.ratify[0] ?? q.decide[0]) : (q.decide[0] ?? q.ratify[0])
}

export function draftSummary(dr: CardDraft, options: DecisionOption[]): string {
  const label = (k: string) => {
    const o = options.find((x) => x.key === k)
    return o ? `${o.key}: ${o.label}` : k
  }
  switch (dr.mode) {
    case '':
      return 'Nothing chosen yet.'
    case 'option':
      return `Answer ${label(dr.option)}.`
    case 'change':
      return `Change ${label(dr.option)}, in your words.`
    case 'other':
      return 'Another answer, in your words.'
    case 'delegate':
      return dr.delegateTo ? `Hand it to ${dr.delegateTo}.` : 'Hand it on.'
    case 'final':
      return `Final choice ${label(dr.option)}, with reasoning.`
    case 'ratify':
      return 'Ratify the answer.'
    case 'override':
      return dr.option || options.length ? `Override with ${label(dr.option)}.` : 'Change it, in your words.'
  }
}

// ---------------------------------------------------------------------------
// Send's undo window (ruling R47).

/** The window object the browser tests' hook is set on, before the page loads. */
interface HookHost {
  __BATON_UNDO_MS__?: unknown
}

/**
 * How long Send waits before it sends: 10 seconds. Only the browser tests
 * shorten it (ruling R47), through window.__BATON_UNDO_MS__ set before the
 * page loads; nothing can make it longer, and no server setting or user
 * preference changes it.
 */
export function undoWindowMs(hook: unknown = (globalThis as HookHost).__BATON_UNDO_MS__): number {
  if (undoWait.off()) return 0
  if (typeof hook !== 'number' || !Number.isFinite(hook)) return UNDO_MS
  if (hookBound.off()) return hook
  return Math.min(UNDO_MS, Math.max(0, Math.floor(hook)))
}

export interface Clock {
  now(): number
  set(fn: () => void, ms: number): unknown
  clear(t: unknown): void
}

const realClock: Clock = {
  now: () => Date.now(),
  set: (fn, ms) => setTimeout(fn, ms),
  clear: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
}

/**
 * One Send, held for the undo window: the request goes when the window
 * ends, unless undo() comes first. A window of 0 still sends from the
 * timer, never inside the click.
 */
export class PendingSend {
  private timer: unknown
  private until = 0
  private state: 'idle' | 'waiting' | 'sent' | 'undone' = 'idle'
  constructor(
    private readonly send: () => void,
    private readonly ms: number = undoWindowMs(),
    private readonly clock: Clock = realClock,
  ) {}

  start(): void {
    if (this.state === 'waiting') return
    this.state = 'waiting'
    this.until = this.clock.now() + this.ms
    this.timer = this.clock.set(() => {
      if (this.state !== 'waiting') return
      this.state = 'sent'
      this.send()
    }, this.ms)
  }

  /**
   * Sends at once, skipping the rest of the window (ruling R91's Send now),
   * and cancels the timer, so it sends once; true when it had not gone yet.
   */
  sendNow(): boolean {
    if (this.state !== 'waiting') return false
    this.clock.clear(this.timer)
    this.state = 'sent'
    this.send()
    return true
  }

  /** Stops the send; true when it had not gone yet. */
  undo(): boolean {
    if (this.state !== 'waiting') return false
    this.clock.clear(this.timer)
    this.state = 'undone'
    return true
  }

  get waiting(): boolean {
    return this.state === 'waiting'
  }

  /** Milliseconds left in the window. */
  left(now = this.clock.now()): number {
    return this.state === 'waiting' ? Math.max(0, this.until - now) : 0
  }
}

/** "Sending in 8 s". */
export function sendingText(msLeft: number): string {
  return `Sending in ${Math.max(0, Math.ceil(msLeft / 1000))} s`
}

// ---------------------------------------------------------------------------
// The queue: overdue first, then by the work held up, each row stating the
// cost of delay (appendix C5).

const urgencyRank: Record<string, number> = { urgent: 0, high: 1, normal: 2, low: 3 }

type Due = { overdue?: boolean; deadline?: number; state: string }

/** Past its deadline while it still waits for an answer. */
export function isOverdue(r: Due, now: number): boolean {
  if (r.overdue) return true
  return r.deadline !== undefined && r.deadline > 0 && r.deadline <= now && (r.state === 'open' || r.state === 'delegated')
}

function heldUp(r: Pick<DecisionRow, 'blocks' | 'blocks_count'>): number {
  return r.blocks_count ?? (r.blocks ?? []).length
}

/** The queue's order: overdue first, then the work held up, then urgency, deadline and age. */
export function orderQueue<T extends DecisionRow>(rows: T[], now: number): T[] {
  if (overdueFirst.off()) return rows
  return [...rows].sort(
    (a, b) =>
      Number(isOverdue(b, now)) - Number(isOverdue(a, now)) ||
      heldUp(b) - heldUp(a) ||
      (urgencyRank[a.urgency] ?? 2) - (urgencyRank[b.urgency] ?? 2) ||
      (a.deadline || Infinity) - (b.deadline || Infinity) ||
      a.raised_at - b.raised_at ||
      a.key.localeCompare(b.key),
  )
}

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']

/** "Fri 17:00" within the coming or past week, else "2026-10-20 17:00". */
export function whenText(at: number, now: number): string {
  const d = new Date(at)
  if (Math.abs(at - now) < 6 * 86_400_000) return `${DAYS[d.getDay()]} ${clock(at)}`
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${clock(at)}`
}

/**
 * A decision's default as a sentence (audit F17): what happens if nobody
 * answers by its deadline. "If nobody answers by Mon 21:08: B applies."
 */
export function defaultText(option: string, deadline: number, onDeadline: string, now: number): string {
  // One sentence, naming an option only when it is what will happen (round
  // 1, R1-39): an escalation does not choose the proposed default.
  const by = `If nobody answers by ${whenText(deadline, now)}`
  if (onDeadline === 'apply_default') return `${by}, ${option} applies.`
  if (onDeadline === 'escalate') return `${by}, it goes to the role’s humans and the admins.`
  return `${by}, it keeps waiting.`
}

/**
 * The card's "If unanswered" fact, as decision.html says it beside its label
 * (R121b): what happens at the deadline, and when. It names an option only
 * when that option is what will happen (round 1, R1-39).
 */
export function unansweredText(option: string, deadline: number, onDeadline: string, now: number): string {
  const when = whenText(deadline, now)
  if (onDeadline === 'apply_default') return `${option} applies at ${when}`
  if (onDeadline === 'escalate') return `It goes to the role’s humans and the admins at ${when}`
  return `It keeps waiting after ${when}`
}

/**
 * What a Send in its undo window sends, on the bar's second line (R121b;
 * the overview's Send bar): the choice's key and name, "B: Code first,
 * then gift card", and "with a comment" when it has one.
 */
export function sendingWhat(dr: CardDraft, options: readonly DecisionOption[]): string {
  const name = (k: string) => {
    const label = options.find((x) => x.key === k)?.label
    return label ? `${k}: ${label}` : k
  }
  let what: string
  switch (dr.mode) {
    case 'option':
      what = name(dr.option)
      break
    case 'change':
      what = `${name(dr.option)}, with your changes`
      break
    case 'other':
      what = 'Your own answer'
      break
    case 'delegate':
      what = `Hand it to ${addresseeText(dr.delegateTo)}`
      break
    case 'final':
      what = `${name(dr.option)}, with your reasoning`
      break
    case 'ratify':
      what = 'Ratify the answer'
      break
    case 'override':
      what = dr.option || options.length ? `Override with ${name(dr.option)}` : 'Your change'
      break
    default:
      what = ''
  }
  return dr.comment.trim() ? [what, 'with a comment'].filter(Boolean).join(' · ') : what
}

/**
 * Whom a decision asks, as the card's raiser line says it ("impl-1 asked
 * you"): the viewer when it is addressed to them or to a role they hold;
 * otherwise the addressee in words. Asking several (R406), it names each,
 * the viewer's part first, a role by its label with its holders when
 * holders gives them: "you and designer (ines, omar, priya, theo)", "you,
 * as designer, and lead".
 */
export function askedWhom(
  addressees: string | readonly string[],
  viewer: { handle: string; roles: readonly string[] },
  holders?: (label: string) => readonly string[],
): string {
  const list = typeof addressees === 'string' ? [addressees] : addressees
  if (list.length < 2) {
    const addressee = list[0] ?? ''
    if (addressee && addressee === viewer.handle) return 'you'
    if (addressee.startsWith('role:') && viewer.roles.includes(addressee.slice(5))) return `you, as ${addressee.slice(5)}`
    return addresseeText(addressee)
  }
  // The viewer's part: their handle, else a role they hold.
  const mine = list.includes(viewer.handle) ? viewer.handle : list.find((a) => a.startsWith('role:') && viewer.roles.includes(a.slice(5)))
  const others = list
    .filter((a) => a !== mine)
    .map((a) => {
      if (!a.startsWith('role:')) return addresseeText(a)
      const label = a.slice(5)
      const who = holders?.(label) ?? []
      if (who.length === 0) return label
      return `${label} (${who.length > 5 ? `${who.slice(0, 4).join(', ')} and ${who.length - 4} more` : who.join(', ')})`
    })
  if (!mine) return andWords(others)
  const me = mine === viewer.handle ? 'you' : `you, as ${mine.slice(5)},`
  return mine === viewer.handle ? andWords(['you', ...others]) : `${me} and ${andWords(others)}`
}

/**
 * The "asked by you" badge's words on a row the viewer raised and is asked
 * (round 3, R3-63): to you, to your role, to any human; asking several
 * (R406), the viewer's own part.
 */
export function askedByYouTo(addressees: readonly string[], viewer: string): string {
  if (addressees.includes(viewer)) return 'to you'
  if (addressees.includes('any_human')) return 'to any human'
  return addressees.some((a) => a.startsWith('role:')) ? 'to your role' : 'to you'
}

/** Words joined as "a", "a and b", "a, b and c". */
export function andWords(words: readonly string[]): string {
  return words.length < 2 ? (words[0] ?? '') : `${words.slice(0, -1).join(', ')} and ${words[words.length - 1]}`
}

/** A decision's urgency as decision.html draws its badge: the warning tone at high, the danger tone at urgent. */
export function urgencyTone(urgency: string): 'neutral' | 'warning' | 'danger' {
  return urgency === 'urgent' ? 'danger' : urgency === 'high' ? 'warning' : 'neutral'
}

/**
 * The proposed default an escalation or a wait does not apply, for the
 * Default fact's title and the Facts list (round 1, R1-39).
 */
export function defaultNote(option: string, onDeadline: string, sentAs?: string): string {
  if (onDeadline === 'apply_default') return ''
  // In plain words, why the default is not chosen and what happens instead;
  // no API value (round 3, R3-36). The option's words are kept as given.
  const key = option.split(': ')[0]
  const what = onDeadline === 'escalate' ? 'it goes to the role’s humans and the admins' : 'it keeps waiting'
  const why = sentAs && sentAs !== onDeadline ? 'No agent may answer this decision, so at the deadline' : 'At the deadline'
  return `The asker suggested ${option} as the default. ${why} ${what} instead of choosing ${key}.`
}

/**
 * A row's cost of delay (appendix C5): "blocks PA-42, PA-50 · escalates
 * Fri 17:00".
 */
export function delayText(r: Pick<DecisionRow, 'blocks' | 'blocks_count' | 'deadline' | 'on_deadline' | 'overdue' | 'state'>, now: number): string {
  const parts: string[] = []
  const blocks = r.blocks ?? []
  const n = heldUp(r)
  // Only what holds work up or comes due: "blocks no ticket" and "no
  // deadline" take a row's room to say nothing (audit F22).
  if (n > 0) parts.push(`blocks ${blocks.join(', ')}${n > blocks.length ? `${blocks.length ? ' ' : ''}+${n - blocks.length}` : ''}`)
  const due = deadlineText(r, now)
  if (due) parts.push(due)
  return parts.join(' · ')
}

/**
 * A deadline in the words of what happens at it, the same on Decide and on
 * the ticket (round 3, R3-22): "escalates Mon 00:57", "default applies …",
 * "overdue since …, escalated", or "due …" when what happens is not known.
 */
export function deadlineText(r: Pick<DecisionRow, 'deadline' | 'on_deadline' | 'overdue' | 'state'>, now: number): string {
  if (!r.deadline) return ''
  const when = whenText(r.deadline, now)
  if (isOverdue(r, now)) return r.on_deadline === 'escalate' ? `overdue since ${when}, escalated` : `overdue since ${when}`
  if (r.on_deadline === 'escalate') return `escalates ${when}`
  if (r.on_deadline === 'apply_default') return `default applies ${when}`
  return `due ${when}`
}

/** The Decide and Ratify tabs of a waiting_on=me list. */
export function splitQueue<T extends Pick<DecisionRow, 'waiting_for'>>(rows: T[]): { decide: T[]; ratify: T[] } {
  return { decide: rows.filter((r) => r.waiting_for !== 'ratify'), ratify: rows.filter((r) => r.waiting_for === 'ratify') }
}

/**
 * Whether a waiting_on=me row asks the viewer's answer: one asked only
 * their view (lean; R406 part 4) is listed and counted, but answered from
 * its own page's weigh-in card, never in a batch or a card opened in place.
 */
export function asksAnswer(r: Pick<DecisionRow, 'waiting_for'>): boolean {
  return r.waiting_for !== 'lean'
}

/** A lean row's words, as the Dashboard's: "lead asks your view"; undefined for any other row. */
export function leanWords(r: Pick<DecisionRow, 'waiting_for' | 'shared_by'>): string | undefined {
  if (r.waiting_for !== 'lean') return undefined
  return r.shared_by ? `${r.shared_by} asks your view` : 'asks your view'
}

export type DecideTab = 'decide' | 'ratify' | 'approve'

/**
 * The tab /decide opens on (ruling R107): the first that holds items, in
 * the order Decide, Ratify, Approve; Decide when none does.
 */
export function firstTab(counts: Record<DecideTab, number>): DecideTab {
  return (['decide', 'ratify', 'approve'] as const).find((t) => counts[t] > 0) ?? 'decide'
}

/**
 * Where /decide moves after a read of its lists (ruling R107; R83d,
 * finding r-18), or undefined to stay. The first read after the page opened
 * is judged, and once more the next, when the tab it chose is empty and
 * another is not; never when the person chose the tab, nor once a card is
 * open on a phone or a batch is on screen: a card just sent stays where it
 * was, with its Next (the owner's next-card flow, R127).
 */
export function tabAfterRead(tab: DecideTab, counts: Record<DecideTab, number>, o: { stands: boolean; reads: number; engaged: boolean }): DecideTab | undefined {
  if (o.stands || o.reads >= 2 || counts[tab] > 0) return undefined
  if (o.reads >= 1 && o.engaged && !tabKept.off()) return undefined
  const first = firstTab(counts)
  return first === tab ? undefined : first
}

/**
 * Whether a phone's Decide shows its tab's empty state, which says only
 * where the work is (decision-phone.html's fifth screen): the Answer or
 * Ratify tab, read, with nothing listed and no card open. A card sent as
 * the tab's last stays open with its Next, and the search and Filters stay
 * under them (the second screen).
 */
export function emptyOnScreen(tab: DecideTab | 'decided', o: { known: boolean; listed: number; open: boolean }): boolean {
  return (tab === 'decide' || tab === 'ratify') && o.known && o.listed === 0 && (!o.open || sentKeepsTools.off())
}

/** What each of Decide's tabs holds and what acting there does, in one line (R107); Decided holds what is done (R104). */
export const TAB_WHY: Record<DecideTab | 'decided', string> = {
  decide: 'Decisions waiting for your answer. Your answer goes to whoever asked, and unblocks the work that waits on it.',
  ratify: 'Answers someone else, usually an agent, already gave, which need your sign-off before they count: ratify one, or override it with your own.',
  approve: 'Tickets waiting for your approval, agents asking to connect, and changes agents proposed. A ticket opens its work first; nothing is approved until you say so.',
  decided: 'Decisions answered, applied by default or withdrawn, newest first, each with its answer as given and who gave it.',
}

/** The Decide tab's line when it holds rows asking only the viewer's view (lean; R406 part 4): those alone, or with answers. */
const DECIDE_LEAN_WHY = {
  lean: 'Decisions that ask your view. Lean toward an option and say why in a line; whoever it asks decides.',
  both: 'Decisions waiting for your answer, and decisions that ask your view. Your answer goes to whoever asked, and unblocks the work that waits on it; where you are asked your view, lean toward an option and say why in a line.',
}

/**
 * A tab's line (TAB_WHY), true for what it holds: the Decide tab's says an answer, a lean, or both, as its
 * rows ask; one the viewer asked of someone else (You asked) asks them neither.
 */
export function tabWhy(tab: DecideTab | 'decided', rows: readonly Pick<DecisionRow, 'waiting_for' | 'asked'>[], own?: { records: number; ratify: number; waits?: boolean }): string {
  // What agents decided without asking needs no sign-off (BAT-185).
  if (tab === 'ratify' && own?.records) return own.ratify ? `${TAB_WHY.ratify} Under them, what agents decided without asking.` : own.waits ? 'Decisions agents made without asking you: confirm each, or change it.' : 'Decisions agents made without asking you. Each stands by itself: confirm it, or change it.'
  if (tab !== 'decide') return TAB_WHY[tab]
  const theirs = rows.filter((r) => !r.asked)
  if (!theirs.some((r) => !asksAnswer(r))) return TAB_WHY.decide
  return theirs.some(asksAnswer) ? DECIDE_LEAN_WHY.both : DECIDE_LEAN_WHY.lean
}

/**
 * Where the waiting work is, for an empty tab (R107): "1 answer waits for
 * your ratification", one entry per other tab that holds items.
 */
export function elsewhereText(tab: DecideTab | 'decided', counts: Record<DecideTab, number>): { tab: DecideTab; text: string }[] {
  const words: Record<DecideTab, (n: number) => string> = {
    decide: (n) => `${n} ${n === 1 ? 'decision waits' : 'decisions wait'} for your answer`,
    ratify: (n) => `${n} ${n === 1 ? 'answer waits' : 'answers wait'} for your ratification`,
    approve: (n) => `${n} ${n === 1 ? 'waits' : 'wait'} for your approval`,
  }
  return (['decide', 'ratify', 'approve'] as const).filter((t) => t !== tab && counts[t] > 0).map((t) => ({ tab: t, text: words[t](counts[t]) }))
}

// ---------------------------------------------------------------------------
// A redaction-lint refusal (appendix D4): each match marked in the words
// the user wrote, the draft kept. Offsets are Unicode code points.

export interface LintMatch {
  field: string
  start: number
  end: number
  rule: string
  match?: string
  fix?: string
}

export interface Segment {
  text: string
  match?: LintMatch
}

/** A refusal's lint matches, if it has any. */
export function lintMatches(p: ProblemDoc | undefined): LintMatch[] {
  const m = (p as Record<string, unknown> | undefined)?.matches
  return Array.isArray(m) ? (m as LintMatch[]) : []
}

/** Whether a match's field is the input named: "text", or a batch item's "answers[2].text". */
export function matchIsFor(m: LintMatch, field: string): boolean {
  return m.field === field || m.field.endsWith(`.${field}`) || m.field.endsWith(`]${field}`)
}

/**
 * The words of one input cut at its matches, each match its own segment,
 * so the card can mark it and say its fix. The words themselves are not
 * changed: the segments joined are the value.
 */
export function lintSegments(value: string, matches: LintMatch[], field: string): Segment[] {
  const mine = matches.filter((m) => matchIsFor(m, field)).sort((a, b) => a.start - b.start)
  if (lintMarks.off() || mine.length === 0) return [{ text: value }]
  const chars = codePoints.off() ? value.split('') : Array.from(value)
  const out: Segment[] = []
  let at = 0
  for (const m of mine) {
    const s = Math.min(Math.max(m.start, at), chars.length)
    const e = Math.min(Math.max(m.end, s), chars.length)
    if (s > at) out.push({ text: chars.slice(at, s).join('') })
    if (e > s) out.push({ text: chars.slice(s, e).join(''), match: m })
    at = e
  }
  if (at < chars.length) out.push({ text: chars.slice(at).join('') })
  return out
}

/**
 * Every lint match of one input, with the words it covers, in order: the
 * list of fixes. A match inside another (a user name inside a home path)
 * gets no mark of its own, since marks cannot nest, but its fix is listed.
 */
export function lintFixes(value: string, matches: LintMatch[], field: string): Segment[] {
  if (everyFix.off()) return lintSegments(value, matches, field).filter((x) => x.match)
  const chars = Array.from(value)
  return matches
    .filter((m) => matchIsFor(m, field))
    .sort((a, b) => a.start - b.start || b.end - a.end)
    .map((m) => {
      const s = Math.min(Math.max(m.start, 0), chars.length)
      return { text: chars.slice(s, Math.min(Math.max(m.end, s), chars.length)).join(''), match: m }
    })
}

/**
 * What the decision page says of a delegation: while delegated, to whom;
 * once answered, whether the delegate's final resolved it or a human took
 * it back with an answer of their own. Nothing when it was never
 * delegated.
 */
export function delegationText(d: Pick<DecisionView, 'state' | 'delegated_to' | 'effective_answer'>): string | undefined {
  if (!d.delegated_to) return undefined
  const to = addresseeText(d.delegated_to)
  if (delegationShown.off() || d.state === 'delegated') return to
  const a = d.effective_answer
  if (a?.kind === 'final') return `${to}, who answered it`
  if (a && a.kind !== 'default') return `${to}; taken back by ${a.by?.handle ?? 'a human'}, who answered directly`
  return `${to} until it was ${d.state}`
}

// ---------------------------------------------------------------------------
// What a refusal means for a card (appendix C5's results).

export interface ClosedAnswer {
  kind?: string
  option?: string
  label?: string
  text?: string
  comment?: string
  by?: { handle?: string; kind?: string; host_label?: string; credential?: string }
  at?: number
  truncated?: boolean
}

export type Outcome =
  | { kind: 'amended'; problem: ProblemDoc }
  | { kind: 'closed'; problem: ProblemDoc; answer?: ClosedAnswer }
  | { kind: 'lint'; problem: ProblemDoc; matches: LintMatch[] }
  | { kind: 'unknown'; problem: ProblemDoc }
  | { kind: 'refused'; problem: ProblemDoc }

export function outcomeOf(p: ProblemDoc): Outcome {
  switch (p.code) {
    case 'version_conflict':
      return { kind: 'amended', problem: p }
    case 'decision_closed': {
      const a = (p as Record<string, unknown>).answer
      return { kind: 'closed', problem: p, answer: a && typeof a === 'object' ? (a as ClosedAnswer) : undefined }
    }
    case 'redaction_lint':
      return { kind: 'lint', problem: p, matches: lintMatches(p) }
    case 'outcome_unknown':
    case 'network':
      return { kind: 'unknown', problem: p }
    default:
      return { kind: 'refused', problem: p }
  }
}

/** A feed event that makes an open card stale: its decision amended, answered or closed. */
export type LiveMark = 'amended' | 'answered' | 'closed'

const markOf: Record<string, LiveMark> = {
  'decision.amended': 'amended',
  'decision.answered': 'answered',
  'decision.recorded': 'answered',
  'decision.defaulted': 'answered',
  'decision.overridden': 'answered',
  'decision.withdrawn': 'closed',
  'decision.moot': 'closed',
  'decision.reclassified': 'amended',
  'decision.escalated': 'amended',
}

/** What a feed event says of an open card's decision, unless it is the viewer's own answer. */
export function liveMark(e: { type: string; object: string; actor?: { session?: string } }, key: string, mySession?: string): LiveMark | undefined {
  if (e.object !== key) return undefined
  if (mySession && e.actor?.session === mySession && e.type === 'decision.answered') return undefined
  return markOf[e.type]
}

/**
 * Whether a card may be sent: not while its decision was amended or
 * answered since it was read (a version conflict, or the feed's mark),
 * until the user reads it again (appendix C5).
 */
export function sendBlocked(c: { outcome?: Outcome; mark?: LiveMark }): boolean {
  if (staleStops.off()) return false
  return c.outcome?.kind === 'amended' || c.outcome?.kind === 'closed' || c.mark !== undefined
}

// ---------------------------------------------------------------------------
// Batches (ruling R45; appendix F20).

/** A batch request: its key (each item's own is it, # and the index) and its items. */
export function batchBody(items: { decision: string; body: Omit<DecisionAnswerBody, 'idempotency_key'> }[], key: string): { idempotency_key: string; answers: DecisionAnswerItem[] } {
  return { idempotency_key: key, answers: items.map(({ decision, body }) => ({ decision, ...body })) }
}

/** A batch's results, one per card in the order sent, by each result's index. */
export function resultsByCard(results: DecisionAnswerBatchResult[] | null | undefined, n: number): (DecisionAnswerBatchResult | undefined)[] {
  const out: (DecisionAnswerBatchResult | undefined)[] = new Array(n).fill(undefined)
  ;(results ?? []).forEach((r, i) => {
    const at = byIndex.off() ? i : r.index
    if (Number.isInteger(at) && at >= 0 && at < n) out[at] = r
  })
  return out
}

/** "3 sent, 1 amended since read, 1 refused". */
export function batchSummary(results: (DecisionAnswerBatchResult | undefined)[]): string {
  let sent = 0
  let amended = 0
  let closed = 0
  let lint = 0
  let other = 0
  for (const r of results) {
    if (!r) other++
    else if (r.status >= 200 && r.status < 300) sent++
    else if (r.problem?.code === 'version_conflict') amended++
    else if (r.problem?.code === 'decision_closed') closed++
    else if (r.problem?.code === 'redaction_lint') lint++
    else other++
  }
  const parts = [`${sent} sent`]
  if (amended) parts.push(`${amended} amended since read`)
  if (closed) parts.push(`${closed} already answered`)
  if (lint) parts.push(`${lint} not sent: words to change, kept as written`)
  if (other) parts.push(`${other} refused`)
  return parts.join(', ')
}

// ---------------------------------------------------------------------------
// Authority (design 8; appendix A6): the kinds, their order, who may answer.

/** Design 8's seed, which a workspace's config reads as when it names none (R36). */
export const SEED_KINDS: DecisionKind[] = [
  { name: 'reversal', answerable_by: ['human'], roles: ['owner'], delegable: false, auto_default: false },
  { name: 'product-direction', answerable_by: ['human'], roles: ['owner'], delegable: true, auto_default: false },
  { name: 'merge', answerable_by: ['human'], delegable: false, auto_default: false },
  { name: 'scope', answerable_by: ['human'], delegable: true, auto_default: false },
  { name: 'process', answerable_by: ['human', 'role:coordinator'], ratification: 'required', auto_default: true, min_deadline: 86_400 },
  { name: 'technical', answerable_by: ['any'], delegable: true, auto_default: true, min_deadline: 14_400, ratification: 'on_request' },
]

export const SEED_RAISE_RULES: RaiseRules = { agent_default_kind: 'scope', agent_kinds: ['technical', 'process'] }

export function kindsOf(cfg: Config | undefined): DecisionKind[] {
  return cfg?.decision_kinds?.length ? cfg.decision_kinds : SEED_KINDS
}

export function raiseRulesOf(cfg: Config | undefined): RaiseRules {
  return cfg?.raise_rules ?? SEED_RAISE_RULES
}

/** Only humans may answer the kind (answerable_by is human alone). */
export function humanOnlyKind(k: DecisionKind | undefined): boolean {
  const by = k?.answerable_by ?? []
  return by.length === 0 || by.every((a) => a === 'human')
}

/**
 * The kinds from strictest to loosest: human-only kinds before any kind
 * agents may answer, otherwise in the config's order (appendix A6).
 */
export function strictOrder(kinds: DecisionKind[]): DecisionKind[] {
  return kinds.map((k, i) => ({ k, i })).sort((a, b) => Number(!humanOnlyKind(a.k)) - Number(!humanOnlyKind(b.k)) || a.i - b.i).map((x) => x.k)
}

/** The kinds stricter than current, strictest first: what reclassify and amend may choose. */
export function stricterKinds(kinds: DecisionKind[], current: string): DecisionKind[] {
  const order = strictOrder(kinds)
  if (stricterOnly.off()) return order.filter((k) => k.name !== current)
  const at = order.findIndex((k) => k.name === current)
  return at < 0 ? [] : order.slice(0, at)
}

/** An addressee that makes any request human-only (appendix A6): a human, any_human or role owner. */
export function humanAddressee(addressee: string, humans: ReadonlySet<string>): boolean {
  return addressee === 'any_human' || addressee === 'role:owner' || humans.has(addressee)
}

/**
 * "Humans only: humans with role owner", "Any human member, or agents with
 * role coordinator". An addressee that is a human, any_human or role owner
 * makes any kind humans only; byAddressee names it.
 */
export function whoAnswersText(k: DecisionKind | undefined, byAddressee: string | readonly string[] | false = false): string {
  // One clause, which callers lead in ("Who can answer: …") and end; said
  // once, with no second colon (round 3, R3-48).
  if (!k) return 'whoever the workspace’s authority rules allow'
  const roles = k.roles ?? []
  const humans = roles.length ? `humans with role ${roles.join(' or ')}` : 'any human member'
  if (humanOnlyKind(k) || byAddressee) {
    // Asking several (R406), it names each.
    const to = typeof byAddressee === 'string' ? [byAddressee] : byAddressee || []
    const why = !humanOnlyKind(k) && to.length ? ` (it is addressed to ${andWords(to.map(addresseeText))})` : ''
    return roles.length ? `${humans} only${why}` : `humans only, any human member${why}`
  }
  const agentRoles = (k.answerable_by ?? []).filter((a) => a.startsWith('role:')).map((a) => a.slice(5))
  if ((k.answerable_by ?? []).includes('any')) return `${humans}, or an agent it is addressed to or that holds the role addressed`
  return `${humans}, or agents with role ${agentRoles.join(' or ')}`
}

export function cap(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1)
}

/** The earliest deadline the kind allows for a request raised now (appendix A6). */
export function earliestDeadline(k: DecisionKind | undefined, now: number): number {
  return now + (k?.min_deadline ?? 0) * 1000
}

/** Why a deadline cannot be sent; '' when it can. */
export function deadlineProblem(deadline: number | undefined, k: DecisionKind | undefined, now: number): string {
  if (deadline === undefined || Number.isNaN(deadline)) return 'Choose a deadline.'
  if (earliest.off()) return ''
  const min = earliestDeadline(k, now)
  if (deadline < min) return `${k?.name ?? 'This kind'} allows a deadline no earlier than ${whenText(min, now)} (${durationText((k?.min_deadline ?? 0) * 1000)} from now).`
  return ''
}

/** "4 h", "1 d", "30 min". */
export function durationText(ms: number): string {
  if (ms <= 0) return 'no time'
  if (ms % 86_400_000 === 0) return `${ms / 86_400_000} d`
  if (ms >= 3_600_000) return `${Math.round((ms / 3_600_000) * 10) / 10} h`
  if (ms >= 60_000) return `${Math.round(ms / 60_000)} min`
  return `${Math.round(ms / 1000)} s`
}

// ---------------------------------------------------------------------------
// The viewer and the actions each is offered (slice 2b plan, sections 4 and 6).

export interface Viewer {
  handle: string
  human: boolean
  /** The caller's access in the decision's workspace. */
  access?: string
  /** The caller's role labels in the decision's workspace. */
  roles: string[]
}

export interface Actions {
  answer: boolean
  delegate: boolean
  ratify: boolean
  override: boolean
  reclassify: boolean
  withdraw: boolean
  amend: boolean
  reopen: boolean
  raiseLater: boolean
}

function writes(v: Viewer): boolean {
  return v.access === 'admin' || v.access === 'member'
}

/** Whether a human viewer holds a kind's authority: its roles, any human where it names none. */
export function holdsKind(k: DecisionKind | undefined, v: Viewer): boolean {
  if (!v.human || !writes(v)) return false
  const roles = k?.roles ?? []
  return roles.length === 0 || roles.some((r) => v.roles.includes(r))
}

/** Whether a human viewer may answer this decision: the kind's authority, who_can, or, after escalation, an admin. */
export function holdsAuthority(d: Pick<DecisionView, 'kind' | 'who_can' | 'escalated_at'>, k: DecisionKind | undefined, v: Viewer): boolean {
  if (!v.human || !writes(v)) return false
  if (d.escalated_at && v.access === 'admin') return true
  const w: WhoCan | undefined = d.who_can
  if (w?.actors?.includes(v.handle)) return true
  if (k) return holdsKind(k, v)
  const roles = w?.roles ?? []
  return roles.length === 0 ? w?.kind !== 'agent' : roles.some((r) => v.roles.includes(r))
}

function ratifies(d: Pick<DecisionView, 'ratified_by'>, v: Viewer): boolean {
  const rb = d.ratified_by
  if (!rb) return v.human
  if (rb.startsWith('role:')) return v.roles.includes(rb.slice(5))
  return rb === v.handle
}

/** The actions a viewer is offered on a decision: each only to those allowed. */
export function decisionActions(d: DecisionView, v: Viewer, kinds: DecisionKind[]): Actions {
  if (actionsAllowed.off()) {
    return { answer: true, delegate: true, ratify: true, override: true, reclassify: true, withdraw: true, amend: true, reopen: true, raiseLater: true }
  }
  const k = kinds.find((x) => x.name === d.kind)
  const holds = holdsAuthority(d, k, v)
  const raiser = d.raised.by.handle === v.handle
  const waiting = d.state === 'open' || d.state === 'delegated'
  const settled = d.state === 'answered' || d.state === 'defaulted'
  const human = v.human && writes(v)
  const answer = human && waiting && holds
  return {
    answer,
    delegate: answer && d.state === 'open' && !!k?.delegable,
    ratify: human && d.ratification === 'pending' && ratifies(d, v),
    // Of an agent's own record the server says who may change it (BAT-185).
    override: human && settled && d.in_force && !d.human_backed && (d.own_record ? !!d.own_record.may_change : holds),
    reclassify: human && (d.state === 'open' || (settled && d.in_force && !d.human_backed)) && stricterKinds(kinds, d.kind).some((x) => holdsKind(x, v)),
    withdraw: writes(v) && waiting && (raiser || (v.human && d.addressee === v.handle)),
    amend: writes(v) && d.state === 'open' && raiser && (d.answers ?? []).length === 0,
    reopen: writes(v) && d.state === 'moot' && (raiser || v.human),
    raiseLater: writes(v) && settled && d.in_force,
  }
}

// ---------------------------------------------------------------------------
// The ticket's decisions block (appendix C4): 3 decisions, open requests
// first, then those in force, then "+n · +n superseded" on one line.

export function blockRows(cd: CurrentDecisions | undefined): { rows: DecisionBrief[]; more: number; moreKeys: string[]; superseded: number } {
  const all = cd?.decisions ?? []
  const rows = blockCap.off() ? all : all.slice(0, 3)
  const moreKeys = cd?.more ?? []
  const more = all.length - rows.length + moreKeys.length + (cd?.more_count ?? 0)
  return { rows, more, moreKeys, superseded: cd?.superseded ?? 0 }
}

/** "+2 · +1 superseded", or '' when nothing more. */
export function blockMoreText(more: number, superseded: number): string {
  const parts: string[] = []
  if (more > 0) parts.push(`+${more}`)
  if (superseded > 0) parts.push(`+${superseded} superseded`)
  return parts.join(' · ')
}

// ---------------------------------------------------------------------------
// Words for people.

// A state in plain words (round 1, R1-32): a hand-off reads "handed on",
// as the card's "handed to you" does; the API's state stays "delegated".
export const STATE_WORDS: Record<string, string> = {
  open: 'open',
  delegated: 'handed on',
  answered: 'answered',
  defaulted: 'default applied',
  withdrawn: 'withdrawn',
  moot: 'moot',
}

export const ANSWER_WORDS: Record<string, string> = {
  option: 'chose',
  change: 'changed',
  other: 'answered otherwise',
  delegate: 'handed it',
  final: 'decided on evidence',
  ratify: 'ratified',
  override: 'overrode',
  default: 'nobody answered; the default applied',
}

/** A lint rule as people read it (appendix D1). */
export const RULE_WORDS: Record<string, string> = {
  'home-path': 'a path in a home folder',
  'abs-path': 'a local path',
  'file-url': 'a file: address',
  'user-name': 'a user name',
  email: 'an email address',
  'url-credentials': 'a password in an address',
  'auth-header': 'an authorisation header',
  'token-baton': 'a Baton token',
  'private-key': 'a private key',
  jwt: 'a signed token',
  'secret-entropy': 'what looks like a secret',
}

export function ruleText(rule: string): string {
  return RULE_WORDS[rule] ?? rule.replace(/-/g, ' ')
}

/** A text the server cut, marked once: it may already end in an ellipsis. */
/**
 * A decision's context split for its card (ruling R99): the raiser's own
 * heading when the first line is a plain markdown heading ("## Why we ask"),
 * shown as the section's header, and the rest as its body. Anything else
 * leaves the context whole under "Why this is asked". The words are the
 * raiser's, byte for byte: only a plain heading line is lifted out.
 */
export function contextHeading(context: string): { heading?: string; body: string } {
  const m = /^[ \t]*#{1,6}[ \t]+([^*_`[\]<>#\n]+?)[ \t]*#*[ \t]*(?:\r?\n|$)/.exec(context)
  if (!m || !m[1].trim()) return { body: context }
  return { heading: m[1].trim(), body: context.slice(m[0].length).replace(/^(?:[ \t]*\r?\n)+/, '') }
}

/**
 * What the page's head says you choose between (R466): the options, who
 * asked and which they recommend; nothing for fewer than two options.
 */
export function choiceOf(d: Pick<DecisionView, 'options' | 'recommendation' | 'raised'>): { options: DecisionOption[]; by: string; rec?: string } | undefined {
  const options = d.options ?? []
  if (options.length < 2) return undefined
  return { options, by: d.raised.by.handle || d.raised.by.kind || '', rec: d.recommendation?.option }
}

/**
 * The decision's links below its options (R467), each once: a link the
 * context already names is not repeated, unless it has a picture or says why
 * to look at it, which the context's link does not. i is the look's own index, which its
 * picture's key ("look-i") keeps.
 */
export function linksNotIn(looks: readonly DecisionLook[] | null | undefined, text: string): { look: DecisionLook; i: number }[] {
  return (looks ?? []).map((look, i) => ({ look, i })).filter(({ look }) => look.image || look.why || !namesLink(text, look.url))
}

/** The text names this address, not a longer one it starts: pull/12 is not pull/123. */
function namesLink(text: string, url: string): boolean {
  return text.split(url).slice(1).some((after) => !/^[\w/#%=&~+@$?-]/.test(after))
}

export function cutText(text: string, truncated: boolean | undefined): string {
  return truncated && !/(…|\.\.\.)$/.test(text) ? `${text}…` : text
}

/** "role:owner" as people read it: "role owner"; any_human: "any human". */
export function addresseeText(a: string | undefined): string {
  if (!a) return 'nobody yet'
  if (a === 'any_human') return 'any human'
  if (a.startsWith('role:')) return `role ${a.slice(5)}`
  return a
}

/** A decision key: PA-D7. */
export const DECISION_KEY = /\b[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}\b/

export function isDecisionKey(s: string): boolean {
  return new RegExp(`^${DECISION_KEY.source}$`).test(s)
}

/** The workspace of a decision key: "PA" of "PA-D7". */
export function wsOfDecision(key: string): string | undefined {
  const m = key.match(/^([A-Z][A-Z0-9]{1,9})-D[1-9][0-9]*$/)
  return m?.[1]
}

/** A time as a datetime-local input holds it, in local time: "2026-10-16T17:00". */
export function toLocalInput(ms: number): string {
  const d = new Date(ms)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}

/** A datetime-local input's value as UTC milliseconds; undefined when empty or unreadable. */
export function fromLocalInput(s: string): number | undefined {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/.exec(s)
  if (!m) return undefined
  const t = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), Number(m[4]), Number(m[5]), Number(m[6] ?? 0)).getTime()
  return Number.isNaN(t) ? undefined : t
}

/** Ticket keys typed in a box: separated by commas, spaces or lines, each upper-cased, duplicates dropped. */
export function parseTicketKeys(s: string): string[] {
  return [...new Set(s.split(/[\s,]+/).map((x) => x.trim().toUpperCase()).filter(Boolean))]
}

/** The most decisions unrelated_to lists (the API's cap). */
export const UNRELATED_MAX = 20

/**
 * The answered decisions known to be in force on a raise's tickets (R202
 * F3): those the refusals for the same tickets named (in_force), gathered
 * across refusals, since each names only those the raise left unnamed. A
 * key typed in Leaves in force counts only once a refusal named it.
 */
export function gatherInForce(known: { blocks: string; keys: readonly string[] }, blocks: string, named: readonly string[]): { blocks: string; keys: string[] } {
  return { blocks, keys: [...new Set([...(known.blocks === blocks ? known.keys : []), ...named])] }
}

/**
 * Whether a raise sends unrelated_to_all (R198): the answered decisions in
 * force on its tickets (gatherInForce) are more than unrelated_to lists,
 * and the form supersedes none of them.
 */
export function leavesAllInForce(inForce: readonly string[], supersedes: string): boolean {
  const all = new Set(inForce)
  return all.size > UNRELATED_MAX && !all.has(supersedes.trim().toUpperCase())
}

/**
 * The chain fields a raise sends besides supersedes (R202 F3): either
 * unrelated_to_all, which leaves every decision in force, or the keys
 * Leaves in force lists, never both.
 */
export function unrelatedFields(named: readonly string[], leaveAll: boolean): { unrelated_to?: string[]; unrelated_to_all?: true } {
  if (leaveAll) return { unrelated_to_all: true }
  return named.length ? { unrelated_to: [...named] } : {}
}

/** What the Raise form says when it sends unrelated_to_all. */
export function allInForceNote(inForce: readonly string[]): string {
  const n = new Set(inForce).size
  return `The tickets it blocks carry ${n} answered decisions, more than Leaves in force lists (${UNRELATED_MAX}). Asking leaves every one of them in force, and the decision names each.`
}
