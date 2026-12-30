// The decision card (design 9; appendix C5; slice 2b plan, section 6), as
// the blend's decision.html and decision-phone.html draw it: its key, kind,
// urgency and what it blocks as badges; the question; who asked whom; the
// options, each with its label, explanation and whole trade-off, the
// recommendation marked but never chosen for the user; one row of Change…,
// Other… and Delegate…; a comment box; then what happens if it goes
// unanswered and what it blocks; and the context, open under "Why this is
// asked" or the raiser's own heading, with the recommendation and evidence
// (ruling R99), each link saying where it opens (R127). The card is
// controlled: its draft and result live with the page, so a batch holds
// many. It sends nothing itself; Send is the page's, with its undo window.
//
// What the card shows after a Send: sent; amended since read (Send disabled
// until read again); already answered (the answer verbatim, Override where
// allowed); refused by the lint, each match marked in the words as sent
// with its fix, the draft kept to edit; or refused, saying who can.
import { agentsOwn, changeNote, ownDecision } from '../../lib/ownRecords'
import { Fragment, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { Link } from 'react-router'
import type { DecisionAnswerOut, DecisionKind, DecisionOption, DecisionView } from '../../api/types'
import { KeyText } from '../../components/KeyText'
import { LookFirst } from '../../components/LookFirst'
import { ApiError, api, call } from '../../api/client'
import { useConfig, useMembers } from '../../api/queries'
import { wsOfTicket } from '../../lib/current'
import { eitherStateLabel } from '../../lib/workflow'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Check, ChevronDown, Clock, Pause, Warning } from '../../icons'
import { cx } from '../../lib/cx'
import {
  askedWhom,
  contextHeading,
  draftProblem,
  lintFixes,
  lintSegments,
  matchIsFor,
  ruleText,
  pickOption,
  sendBlocked,
  setMode,
  TEXT_MAX_BYTES,
  utf8Bytes,
  defaultNote,
  doneText,
  unansweredText,
  urgencyTone,
  wsOfDecision,
  whoAnswersText,
  choiceOf,
  linksNotIn,
  humanOnlyKind,
  SEED_KINDS,
  type Actions,
  type CardDraft,
  type CardMode,
  type LintMatch,
  type LiveMark,
  type Outcome,
  type Purpose,
  sendingText,
  sendingWhat,
} from '../../lib/decisions'
import { correctLeftWords, correctMinutesLeft, correction } from '../../lib/correct'
import { actorLine, ago, dayClock, limitText } from '../../lib/format'
import { optionLook } from '../../lib/looks'
import { keeps, sendHeld, type Hold } from '../../lib/heldSend'
import { usePhone } from '../../lib/hooks'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import { Button, ButtonLink } from '../../ui/Button'
import { ContextParts } from './ContextParts'
import { Avatar } from '../../ui/Who'
import { GroupedPicker } from '../../ui/picker/Picker'
import type { PickerGroup } from '../../ui/picker/types'
import { leanBarText, leanBody, leanDraft, leaningSummary, leanSame, savedLeaning, weighInCount, type SavedLeaning } from '../../lib/share'
import { OtherLeanings } from './OtherLeanings'
import { TextArea } from '../../ui/TextField'
import { DecisionEvidence } from './Evidence'
import { OptionCard } from './Option'
import { useDecisionPictures, type DecisionPictures } from './Pictures'
import { AnswerPictures, answerImages, answerPictures, SentPictures } from './AnswerPictures'
import { useUploads } from '../../lib/uploads'
import { ImageViewer } from '../../ui/ImageViewer'
import { AnswerQuote, optionText } from './Answer'
import { UndoHeld, useUndoSend } from './SendBar'
import { afterAnswer, backTo, leaningId, type KeptCard } from './useCard'
import s from './Decide.module.css'
import { Key } from '../../ui/Key'

/** A card's draft and what became of its last Send. */
export interface CardState {
  draft: CardDraft
  /** The draft is that of a Send that counts, or was undone or refused, away from this card: it is not started afresh. */
  resumed?: boolean
  outcome?: Outcome
  /** The draft as it was sent: a lint refusal's offsets refer to it. */
  sent?: CardDraft
  ack?: DecisionAnswerOut
  /** When the answer's reply came: Correct my answer's hour, until the answer's own time is read. */
  ackAt?: number
  mark?: LiveMark
  /** Which input the user opened with a key, to focus it. */
  focus?: 'text' | 'delegate' | 'reasoning' | 'comment'
}

export interface DecisionCardProps {
  d: DecisionView
  purpose: Purpose
  state: CardState
  onState: (s: CardState) => void
  actions: Pick<Actions, 'delegate' | 'override'>
  /** Whom a decision may be delegated to: Agents, People and Roles (useDelegates). */
  delegates: PickerGroup[]
  /** Send is waiting or running: the draft is as sent, and cannot change. */
  locked: boolean
  focused?: boolean
  /** What a card read with view=card cut, by part. */
  omitted?: Record<string, number>
  now: number
  /** Read the decision again: after an amendment, or an unknown outcome. */
  onReread: () => void
  /** Cmd or Ctrl+Enter in the card. */
  onSendKey?: () => void
  onFocus?: () => void
  /** Read the decision whole, when the card was cut. */
  onWhole?: () => void
  /** Override, from "already answered". */
  onOverride?: () => void
  /** A heading level for the question: 1 on the decision's own page. */
  level?: 1 | 2 | 3
  /**
   * The details title's level where the card draws no question heading of
   * its own (the ticket's in-place card, under the ticket's h1: 2), so the
   * outline has no gap (round 3, R3-51).
   */
  whyLevel?: 2 | 3 | 4
  /** The send bar, when the card has its own. */
  footer?: ReactNode
  /** More badges for the header: the decision's own page adds its state and markers. */
  badges?: ReactNode
  /** The Share panel, open over the options (R406 part 4; pair-2-share). */
  sharePanel?: ReactNode
  /**
   * The viewer is asked only to weigh in (pair-2-weigh): who asked, the
   * card a leaning (no Change or Delegate; the comment box is the line on
   * why; Other, after the options, takes their own words in its place,
   * R422); onSend sends it, as Cmd or Ctrl+Enter does.
   */
  weighIn?: { by: string; onSend?: () => void }
  /** Batch mode: the comment box waits behind "Add a comment" until wanted (audit F25). */
  foldComment?: boolean
  /** Once sent, the one next step: the next decision waiting, or back to Decide (round 1, R1-09). */
  after?: ReactNode
  /**
   * The one card on its page (a decision's own page, Decide's open card on a
   * phone): its details are named by their heading alone. Elsewhere, where
   * several cards may show, the name carries the decision's key (R1-76).
   */
  alone?: boolean
  /** A Send bar is docked under the card (decision.html): the card gives it its lower corners. */
  docked?: boolean
  /** The ticket whose page the card is on: unblocking it reads "PA-7 can move now", not a link to itself. */
  here?: string
  /** The other open decisions that still block here: "PA-7 still waits on PA-D2" (round 3, R3-03). */
  hereStill?: readonly string[]
  /**
   * Once sent, the result line is scrolled into view and takes focus, since
   * the card it replaces was much taller (round 3, R3-24); a batch, whose
   * cards all turn at once, leaves focus where it is.
   */
  focusResult?: boolean
  /** The workspace's decision kinds: the kind's badge says who may answer it. */
  kinds?: DecisionKind[]
  /**
   * On the decision's own page, whose header already names the key, the
   * question and the state (round 1, R1-10): the card leaves them out.
   */
  detail?: boolean
  /**
   * Opened in place under its own row (the ticket's Decisions block), which
   * already names its key, kind, urgency and question: the card starts at
   * who asked (round 2, R2-67).
   */
  underRow?: boolean
  /** Ratify-tab context: the card's "to ratify" badge would only repeat the tab (round 2, R2-71). */
  hideRatifyBadge?: boolean
}

export function DecisionCard(p: DecisionCardProps) {
  const { d, state, purpose } = p
  const dr = state.draft
  const set = (draft: CardDraft, focus?: CardState['focus']) => p.onState({ ...state, draft, focus })
  const opts = d.options ?? []
  const rec = d.recommendation?.option
  const blocked = sendBlocked(state)
  const problem = draftProblem(dr, opts, purpose)
  // The result line in view and focused once the card turns into it (R3-24).
  const resultRef = useRef<HTMLParagraphElement>(null)
  const resultShown = state.ack !== undefined && !state.outcome
  useEffect(() => {
    if (!resultShown || p.focusResult === false) return
    const el = resultRef.current
    if (!el) return
    el.scrollIntoView?.({ block: 'nearest' })
    el.focus({ preventScroll: true })
    // A column that stopped sticking as the card grew (the ticket's side
    // column, Waits above Decisions) moves the line once laid out again:
    // it is brought into view once more after that.
    let inner = 0
    const outer = requestAnimationFrame(() => {
      inner = requestAnimationFrame(() => el.scrollIntoView?.({ block: 'nearest' }))
    })
    return () => {
      cancelAnimationFrame(outer)
      cancelAnimationFrame(inner)
    }
    // Only when it first shows.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [resultShown])
  // A lint refusal's marks go under the words they are in (I13).
  const lint = state.outcome?.kind === 'lint' ? state.outcome.matches : []
  const marks = (field: 'text' | 'comment' | 'reasoning') => {
    const v = state.sent?.[field] ?? ''
    return v && lint.some((m) => matchIsFor(m, field)) ? <LintMarked field={field} value={v} matches={lint} lead={field === lintFirst} /> : null
  }
  const textRef = useRef<HTMLDivElement>(null)
  const reasonRef = useRef<HTMLDivElement>(null)
  const commentRef = useRef<HTMLDivElement>(null)
  const [commentWanted, setCommentWanted] = useState(false)
  const [detailsOpen, setDetailsOpen] = useState(true)
  const phone = usePhone()
  // The comment box is open, as decision.html's card draws it, on a phone too
  // (R121b); a batch keeps each card's behind "Add a comment" (audit F25).
  const showComment = !p.foldComment || commentWanted || !!dr.comment || !!dr.files?.length
  const { me, membership } = useSession()
  // Asking several with a role among them (R406), the asked line names the
  // role's holders, read from the workspace's members.
  const asks = d.addressees?.length ? d.addressees : [d.addressee]
  const members = useMembers((asks.length > 1 && asks.some((a) => a.startsWith('role:'))) || (d.shared ?? []).some((x) => x.to.startsWith('role:')) ? wsOfDecision(d.key) : undefined)
  const holders = (label: string) => (members.data?.members ?? []).filter((m) => m.roles?.includes(label)).map((m) => m.handle)
  const delegateRef = useRef<HTMLDivElement>(null)
  const name = useId()
  const H = (`h${p.level ?? 2}` as 'h1' | 'h2' | 'h3')
  // On the decision's own page the card has no question heading of its
  // own, so its details title is a section of the page, at the card's level
  // (round 2, R2-27): h2 under the page's h1; h3 in a batch card under its h2.
  const H2 = (p.whyLevel ? `h${p.whyLevel}` : p.detail ? `h${p.level ?? 2}` : `h${(p.level ?? 2) + 1}`) as 'h2' | 'h3' | 'h4'
  // R99: the context opens by default, under the raiser's own heading when
  // its first line is one, else "Why this is asked".
  const why = contextHeading(d.context ?? '')
  // The decision's pictures, its viewer and Compare (slice 4; R133).
  const own = ownDecision(d)
  const pics = useDecisionPictures(d, { answering: purpose !== 'ratify' && !(state.ack !== undefined && !state.outcome) })
  // An answer's pictures upload to a ticket the decision blocks or is about
  // (rulings 18 and 22); Send waits for them, and leaving unsent withdraws them.
  const answerTicket = (d.blocks ?? [])[0] ?? (d.about ?? [])[0]
  // Those of a held Send are its own: they stay as its card goes, and the card that takes it up has them.
  const answerUploads = useUploads(answerTicket, { start: dr.files, keep: !!p.locked && !p.weighIn })
  const [answerView, setAnswerView] = useState<number>()
  const answerPics = answerPictures(answerUploads.uploads)
  const imagesKey = answerImages(answerUploads.uploads)
    .map((x) => x.image)
    .join(',')
  const uploadingNow = answerUploads.uploads.filter((u) => u.state === 'uploading' || u.state === 'checking').length
  useEffect(() => {
    const images = answerImages(answerUploads.uploads)
    if ((dr.images ?? []).map((x) => x.image).join(',') === imagesKey && (dr.uploading ?? 0) === uploadingNow) return
    set({ ...dr, images, uploading: uploadingNow, files: answerUploads.uploads })
    // Only when the uploads change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [imagesKey, uploadingNow])
  // Sent: the pictures are the answer's now, and stay.
  useEffect(() => {
    if (state.ack) answerUploads.markSent()
  }, [state.ack, answerUploads])
  const answerViewer =
    answerView !== undefined && answerPics[answerView] ? (
      <ImageViewer pictures={answerPics} index={answerView} setName={(_p, i, n) => `Your answer’s pictures · ${i + 1} of ${n}`} title={(x) => x.alt} backLabel="Card" onClose={() => setAnswerView(undefined)} />
    ) : null
  // A context with a body shows above the options, the Links below them
  // (R416, R467); one that is only a heading titles the details below (R423).
  const contextAbove = !!why.body
  const titled = !!why.heading && !contextAbove
  // "This card was cut to fit": where the card view cut the context, at
  // the context's end above the options, else in the details (R423).
  const cutNote = (d.truncated || Object.keys(p.omitted ?? {}).length > 0) && !!p.onWhole
  const cutAbove = cutNote && contextAbove && (p.omitted?.context ?? 0) > 0
  const cutLine = (
    <p className={s.muted} data-testid="card-cut">
      This card was cut to fit.{' '}
      <Button variant="link" onClick={p.onWhole}>
        Show it whole
      </Button>
    </p>
  )
  const openContext = contextOpener(pics)

  // A key that opened an input (c, o, d) puts the cursor in it.
  useEffect(() => {
    const box = state.focus === 'text' ? textRef : state.focus === 'reasoning' ? reasonRef : state.focus === 'delegate' ? delegateRef : undefined
    box?.current?.querySelector<HTMLElement>('textarea, select, [data-testid="picker-open"]')?.focus()
  }, [state.focus, dr.mode])

  function onKeyDown(e: KeyboardEvent<HTMLElement>) {
    // A key pressed in a dialog the card opened (a picture viewer, Compare,
    // or a page's or a text file's viewer on the document's body) is the
    // dialog's: none of them answers. A card shown in a dialog of its own
    // still takes its keys.
    const dialog = e.target instanceof Element ? e.target.closest('dialog[open]') : null
    if (dialog && !dialog.contains(e.currentTarget)) return
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.altKey) {
      e.preventDefault()
      sendKeyAction(p)?.()
    }
  }

  const mode = (m: CardMode) => {
    if (p.locked) return
    set(dr.mode === m ? { ...dr, mode: dr.option ? 'option' : '' } : setMode(dr, m), m === 'delegate' ? 'delegate' : 'text')
  }

  const humanOnly = d.human_only
  const answering = purpose !== 'ratify'
  // The decider's line over the options (pair-2-lean): who weighs in, how
  // many have leaned, and how.
  const leanLine = leaningSummary(
    (d.shared ?? []).map((x) => ({ to: x.to, level: x.level, by: x.by })),
    (d.leanings ?? []).map((l) => ({ by: l.by, choice: l.option ?? '', line: l.line, other: !!l.other })),
    weighInCount(d.shared, members.data?.members ?? []),
  )
  const sent = state.ack !== undefined && !state.outcome
  const kind = (p.kinds ?? []).find((k) => k.name === d.kind)
  const kindTitle = `${d.kind}: ${whoAnswersText(kind, humanOnly && kind && !humanOnlyKind(kind) ? (d.addressees?.length ? d.addressees : d.addressee) : false)}`
  // A lint refusal is said once, at the first field it marks (round 1, R1-20).
  const lintFirst = (['text', 'reasoning', 'comment'] as const).find((f) => !!state.sent?.[f] && lint.some((m) => matchIsFor(m, f)))
  // The context's header: the raiser's own heading, else "Why this is asked".
  const whyTitle = why.heading ?? 'Why this is asked'
  const details = (
    <>
      {d.recommendation && (
        <p className={s.whyRec} data-testid="card-recommended">
          {/* "Recommended: B, On the account page." (round 1, R1-71). The
              reason is on the recommended option where the card lists the
              options (R466), so it shows here only where they are not. */}
          <strong>Recommended: {recommendedText(d.recommendation.option, opts)}.</strong> {answering && opts.some((o) => o.key === rec) ? null : d.recommendation.reason && <KeyText text={d.recommendation.reason} />}
        </p>
      )}
      {/* Under each option while answering; here when the options are not listed. */}
      {!answering && opts.some((o) => o.explanation) && (
        <dl className={s.explanations}>
          {opts.map((o) =>
            o.explanation ? (
              <div key={o.key}>
                <dt>{optionText(o.key, opts)}</dt>
                <dd>
                  {o.explanation}
                  {o.truncated ? '…' : ''}
                </dd>
              </div>
            ) : null,
          )}
        </dl>
      )}
      <DecisionEvidence refs={d.evidence ?? []} files={d.refs} />
      {cutNote && !cutAbove && cutLine}
    </>
  )

  const head = (
    <header className={cx(s.cardHead, p.detail && s.cardHeadQuiet)}>
      {!p.detail && (
        <Link to={`/d/${d.key}`} className={s.cardKey} data-testid="card-key">
          <Key>{d.key}</Key>
        </Link>
      )}
      {/* The kind says who may answer it, in its title (round 1, R1-32). */}
      <Badge title={kindTitle}>
        {d.kind}
        {humanOnly ? ' · humans only' : ''}
      </Badge>
      {/* Urgency as a badge: the word, the warning tone at high and the
          danger tone at urgent. */}
      <Badge tone={urgencyTone(d.urgency)} title={`Urgency ${d.urgency}`}>
        <span data-testid="card-urgency" data-urgency={d.urgency}>
          {d.urgency}
        </span>
      </Badge>
      {/* What waits on it, in the accent: work held up until it is answered. */}
      {d.blocks_count > 0 && (
        <Badge tone="accent" title={`Blocks ${blocksText(d.blocks ?? [], d.blocks_count)}`}>
          <Pause size={12} />
          <span data-testid="card-blocks-chip">blocks {blocksText((d.blocks ?? []).slice(0, 1), d.blocks_count)}</span>
        </Badge>
      )}
      {d.overdue && (
        <Badge tone="danger">
          <Clock size={12} /> overdue
        </Badge>
      )}
      {/* Waiting on the viewer is the accent's meaning, not the warning's (round 2, R2-50). */}
      {purpose === 'ratify' && !own && !p.hideRatifyBadge && <Badge tone="accent">to ratify</Badge>}
      {purpose === 'final' && <Badge tone="accent">handed to you: decide on evidence</Badge>}
      {d.state !== 'open' && purpose === 'answer' && !p.badges && !p.detail && <Badge>{d.state}</Badge>}
      {p.badges}
    </header>
  )
  const question = p.detail || p.underRow ? null : (
    <H className={s.question} data-testid="card-question">
      <KeyText text={d.question} />
    </H>
  )

  // Sent: the form gives way to what was done, in one line, and the one
  // next step (round 1, R1-09). Undo has already passed.
  // Correct my answer: a person's own answer, for an hour by its server
  // time (the reply's, until the decision is read again with it).
  const sentDraft = state.sent ?? dr
  const answeredAt = (d.answers ?? []).find((a) => a.id === state.ack?.answer)?.at ?? state.ackAt
  const fixLeft = sent && purpose !== 'ratify' && sentDraft.mode !== 'delegate' && me ? correctMinutesLeft(answeredAt, p.now) : 0
  const fix =
    fixLeft > 0 && me
      ? correction({ key: d.key, handle: me.person.handle, roles: membership(wsOfDecision(d.key))?.roles ?? [], kinds: p.kinds ?? SEED_KINDS, blocked: state.ack?.unblocked ?? [] })
      : undefined
  if (sent && state.ack) {
    const eff = d.effective_answer
    return (
      <article className={s.card} data-testid="decision-card" data-key={d.key} data-version={d.version} data-state="sent" aria-label={`Decision ${d.key}`}>
        {!p.underRow && head}
        {question}
        <p ref={resultRef} className={s.done} role="status" tabIndex={-1} data-testid="card-result" data-outcome="sent">
          <Check size={14} />
          <span>
            {doneText(state.sent ?? dr, opts, state.ack, purpose === 'ratify' ? { by: eff?.by?.handle ?? undefined, option: eff?.option ?? undefined, own } : undefined, p.here, false, p.hereStill)}
            {/* The tickets that no longer wait on it are the next step's way there (round 2, R2-38; round 3, R3-03). */}
            {unblockedLinks(state.ack, p.here)}
            {/* The tickets it is about carry the answer, and wait on nothing (R105). */}
            {(d.about ?? []).length > 0 && <> · written on {andList((d.about ?? []).filter((k) => k !== p.here).concat((d.about ?? []).includes(p.here ?? '') ? ['this ticket'] : []))}</>}
          </span>
        </p>
        {(state.sent ?? dr).text && (dr.mode === 'change' || dr.mode === 'other' || dr.mode === 'override') ? <p className={cx(s.verbatim, s.doneComment)}>{(state.sent ?? dr).text}</p> : null}
        {(state.sent ?? dr).comment ? <p className={cx(s.verbatim, s.doneComment)} data-testid="sent-comment">{(state.sent ?? dr).comment}</p> : null}
        {/* The comment as written, its pictures under it (ruling 22). */}
        <SentPictures pictures={answerPics} onOpen={setAnswerView} />
        {answerViewer}
        {p.after && (
          <div className={s.doneNext} data-testid="sent-next">
            {p.after}
          </div>
        )}
        {/* For an hour, under Next: the answer corrected by a new decision
            that supersedes it, saying first who would answer it. */}
        {pics.ui}
        {fix && (
          <p className={s.correct} data-testid="correct">
            <ButtonLink size="sm" to={fix.href} data-testid="correct-open">
              Correct my answer…
            </ButtonLink>
            <span className={s.correctWords} data-testid="correct-words">
              {correctLeftWords(fixLeft)} {fix.words}
            </span>
          </p>
        )}
      </article>
    )
  }

  return (
    <article
      className={cx(s.card, p.docked && s.cardDocked, p.focused && s.cardFocused, blocked && s.cardStale)}
      data-testid="decision-card"
      data-key={d.key}
      data-version={d.version}
      data-state={sent ? 'sent' : (state.outcome?.kind ?? (state.mark ? `marked-${state.mark}` : 'draft'))}
      aria-label={`Decision ${d.key}`}
      onKeyDown={onKeyDown}
      onFocus={p.onFocus}
    >
      {!p.underRow && !p.detail && head}
      {question}
      {/* What you choose between, under the question (R466); on the page it
          sits under the page's own question, outside the card. */}
      {!p.detail && answering && d.state === 'open' && <ChoiceLine d={d} weighIn={!!p.weighIn} />}
      {/* Who asked whom: "impl-1 asked you · 12 min ago", the asker's face
          first; the whole identity in its title. On the page it is one
          quiet line with the kind, the urgency and what it blocks under it
          (R466). */}
      <p className={cx(s.raiser, p.detail && s.raiserQuiet)} data-testid="card-asked">
        <Avatar handle={d.raised.by.handle || d.raised.by.kind || '?'} kind={d.raised.by.kind === 'agent' ? 'agent' : 'human'} />
        <span>
          <span className={s.raiserName} data-testid="card-raiser" title={actorLine(d.raised.by)}>
            {d.raised.by.handle || d.raised.by.kind}
          </span>{' '}
          {agentsOwn(d) ? 'decided this without asking' : `asked ${askedWhom(asks, { handle: me?.person.handle ?? '', roles: membership(wsOfDecision(d.key))?.roles ?? [] }, holders)}`} · {ago(d.raised.at, p.now)}
          {d.taken_by && d.taken_until && d.taken_until > p.now ? <> · being answered by {d.taken_by}</> : null}
        </span>
      </p>
      {p.detail && head}

      {/* Shared (R406 part 4): the Share panel; the decider's line of who
          weighs in and how they lean; a weigh-in's "lead asked your view". */}
      {p.sharePanel}
      {p.weighIn ? (
        <p className={s.weighAsk} data-testid="weigh-ask">
          <strong>{p.weighIn.by} asked your view.</strong> Lean toward an option and say why in a line, or choose Other and say it in your own words;{' '}
          {askedWhom(asks, { handle: me?.person.handle ?? '', roles: membership(wsOfDecision(d.key))?.roles ?? [] }, holders)}{' '}
          {asks.length > 1 ? 'decide' : 'decides'}.
        </p>
      ) : (
        leanLine && (
          <p className={s.leanLine} data-testid="lean-summary">
            <strong>Weighing in</strong>: {leanLine}
          </p>
        )
      )}

      {/* The context, open under a clear header above the options (R99,
          R416), named with the decision's key where several cards may show
          (round 1, R1-76). A long context reads as its summary, its
          labelled parts and its pictures in a row (R466); a word with no
          spaces wraps inside the card (F02). Each link says where it opens
          (R127 #6); a picture in the text is a one-line chip. */}
      {contextAbove && (
        <section className={s.why} aria-label={p.alone ? whyTitle : `${whyTitle}: ${d.key}`} data-testid="card-context-above">
          <ContextParts body={why.body} title={whyTitle} H={H2} refs={d.refs} pictureSet={d.key} pictures={pics.pictures} openContext={openContext} phone={phone} after={cutAbove ? cutLine : undefined} />
        </section>
      )}

      {/* A result that already says so (amended, or answered first) needs no second notice. */}
      {state.mark && state.outcome?.kind !== 'amended' && state.outcome?.kind !== 'closed' && (
        <div className={s.markNote} role="status" data-testid="card-mark">
          <Warning size={14} />
          <span>{state.mark === 'amended' ? `${d.key} was amended since you read it.` : state.mark === 'answered' ? `${d.key} was ${agentsOwn(d) ? 'confirmed or changed' : 'answered'} since you read it.` : `${d.key} was closed since you read it.`} Read it again before sending.</span>
          <Button size="sm" onClick={p.onReread}>
            Read it again
          </Button>
        </div>
      )}

      {purpose === 'ratify' && d.effective_answer && (
        <div className={s.toRatify}>
          <AnswerQuote a={d.effective_answer} options={opts} testid="ratify-answer" refs={d.refs} said={own && d.effective_answer.text === d.question} />
        </div>
      )}

      {answering && (
        <fieldset className={s.options} disabled={p.locked}>
          <legend className="sr-only">Options</legend>
          {opts.length > 0 && pics.pictures.some((x) => x.place === 'option') && (
            <p className={s.optionCount} data-testid="options-count">
              {opts.length} options
            </p>
          )}
          {opts.map((o, i) => (
            // An option's pictures, and a look of its own (See A), sit under
            // its words in the card the two share, outside what chooses (R127, R133).
            <Fragment key={o.key}>
            <OptionCard
              o={o}
              n={i + 1}
              name={name}
              chosen={dr.option === o.key && dr.mode !== 'other' && dr.mode !== 'delegate' && dr.mode !== ''}
              recommended={o.key === rec}
              reason={o.key === rec ? d.recommendation?.reason : undefined}
              by={d.raised.by.handle || d.raised.by.kind}
              onPick={() => set(pickOption(dr, o.key, purpose === 'final' ? 'final' : 'answer'))}
              look={optionLook(o, d.looks ?? [])}
              pictures={pics.pictures.filter((x) => x.place === 'option' && x.option === o.key)}
              onOpen={(n) => pics.open(`option-${o.key}-${n}`)}
            />
            {!p.weighIn && <OptionLeanings leanings={(d.leanings ?? []).filter((l) => l.option === o.key)} option={o.key} />}
            </Fragment>
          ))}
        </fieldset>
      )}
      {/* Those who lean toward Other, by name, their words whole (R422). */}
      {!p.weighIn && <OtherLeanings leanings={d.leanings ?? []} />}

      {/* Links (R467; R127, R133): below the options, never folded, each
          once: a link the context already names is not repeated, unless
          it has a picture or says why to look at it. A card the budget
          cut says how many more. */}
      <LookFirst
        looks={d.looks}
        items={linksNotIn(d.looks, d.context ?? '')}
        omitted={d.looks_omitted}
        decisionKey={d.key}
        onPage={p.detail}
        level={H2 === 'h2' ? 2 : H2 === 'h3' ? 3 : 4}
        pictures={(d.looks ?? []).map((_, i) => pics.pictures.find((x) => x.key === `look-${i}`))}
        onPicture={(i) => pics.open(`look-${i}`)}
      />

      {dr.mode === 'override' && d.effective_answer && (
        <section className={s.toRatify} aria-label={own ? 'What you change' : 'The answer you override'}>
          <p className={s.muted}>{own ? changeNote({ ticket: (d.about ?? [])[0], raised_by: d.raised.by.handle ?? 'its agent' }) : 'Overriding replaces this answer; its entries collapse as overridden and holders are told.'}</p>
          <AnswerQuote a={d.effective_answer} options={opts} testid="overridden-answer" refs={d.refs} />
        </section>
      )}

      {/* The other ways to answer: one row of three buttons under the
          options, sharing the card's width, a pressed one keeping the kit's
          fill and check. Each one's title says it in full. */}
      {answering && purpose === 'answer' && dr.mode !== 'override' && !p.weighIn && (
        <div className={s.ways} role="group" aria-label="Answer another way" data-testid="card-modes">
          <Button aria-pressed={dr.mode === 'change'} onClick={() => mode('change')} disabled={p.locked} aria-keyshortcuts="c" title="Answer with changes to the option you chose" data-testid="mode-change">
            Change…
          </Button>
          <Button aria-pressed={dr.mode === 'other'} onClick={() => mode('other')} disabled={p.locked} aria-keyshortcuts="o" title="Answer in your own words, with none of the options" data-testid="mode-other">
            Other…
          </Button>
          {p.actions.delegate && (
            <Button aria-pressed={dr.mode === 'delegate'} onClick={() => mode('delegate')} disabled={p.locked} aria-keyshortcuts="d" title="Hand the choice to an agent, a person or a role" data-testid="mode-delegate">
              Delegate…
            </Button>
          )}
        </div>
      )}
      {/* A weigh-in leans another way too: Other, the person's own words in
          place of the line on why (R422). */}
      {p.weighIn && (
        <div className={cx(s.ways, s.leanWays)} role="group" aria-label="Lean another way" data-testid="lean-modes">
          <Button aria-pressed={dr.mode === 'other'} onClick={() => mode('other')} disabled={p.locked} aria-keyshortcuts="o" title="Suggest something else, in your own words, with none of the options" data-testid="mode-other">
            Other…
          </Button>
        </div>
      )}

      {dr.mode === 'change' && (
        <WordsBox
          boxRef={textRef}
          label={dr.option ? `Your change to ${optionText(dr.option, opts)}` : 'Your change (choose the option it changes above)'}
          value={dr.text}
          onChange={(text) => set({ ...dr, text })}
          locked={p.locked}
          testid="change-text"
          hint="Your words are kept exactly as you write them."
        />
      )}
      {dr.mode === 'override' && (
        <WordsBox boxRef={textRef} label={opts.length ? 'Your words (optional)' : 'What you decide instead'} value={dr.text} onChange={(text) => set({ ...dr, text })} locked={p.locked} testid="override-text" hint="Kept exactly as you write them." />
      )}
      {dr.mode === 'other' && (
        <WordsBox
          boxRef={textRef}
          label={p.weighIn ? `Your own words (${p.weighIn.by} sees them with your name)` : 'Your answer'}
          value={dr.text}
          onChange={(text) => set({ ...dr, text })}
          locked={p.locked}
          testid="other-text"
          hint={p.weighIn ? 'Something none of the options says; kept exactly as you write it.' : 'An answer none of the options gives; kept exactly as you write it.'}
        />
      )}
      {/* A lint refusal's marks, under the box whose words they are in. */}
      {(dr.mode === 'change' || dr.mode === 'other' || dr.mode === 'override') && marks('text')}
      {dr.mode === 'delegate' && (
        <div ref={delegateRef}>
          <GroupedPicker
            label="Hand to"
            groups={p.delegates}
            multi={false}
            value={dr.delegateTo ? [dr.delegateTo] : []}
            onChange={(vs) => set({ ...dr, delegateTo: vs[0] ?? '' })}
            disabled={p.locked}
            empty="Choose an agent, a person or a role"
            hint="They decide on evidence and record the final choice with their reasoning; you see what they chose."
            testid="delegate-to"
          />
        </div>
      )}
      {purpose === 'final' && (
        <>
          <WordsBox boxRef={reasonRef} label="Reasoning" value={dr.reasoning} onChange={(reasoning) => set({ ...dr, reasoning })} locked={p.locked} testid="final-reasoning" hint="Why this option, on the evidence." />
          {marks('reasoning')}
          <TextArea
            label="Evidence"
            value={dr.evidence}
            onChange={(e) => set({ ...dr, evidence: e.target.value })}
            disabled={p.locked}
            rows={2}
            data-testid="final-evidence"
            hint="One per line: a web address, or an entry’s id (Copy id in its … menu); at least one."
          />
        </>
      )}

      {p.weighIn && dr.mode === 'other' ? null : showComment ? (
        <div
          // An image pasted into the comment goes with the answer's pictures (ruling 22).
          onPaste={(e) => {
            const files = [...(e.clipboardData?.files ?? [])].filter((f) => f.type.startsWith('image/'))
            if (files.length === 0 || !answerTicket || p.locked || purpose === 'ratify') return
            e.preventDefault()
            for (const f of files) void answerUploads.add(f, { source: 'paste' })
          }}
        >
        <WordsBox
          boxRef={commentRef}
          label={p.weighIn ? `Why, in a line (${p.weighIn.by} sees it with your name)` : 'Comment (optional)'}
          value={dr.comment}
          onChange={(comment) => set({ ...dr, comment })}
          locked={p.locked}
          testid="comment"
          rows={2}
          grow
          className={s.comment}
          // decision.html's page and a ratification say so; Decide's open
          // card on a phone leaves the label alone (decision-phone.html).
          hint={purpose === 'ratify' || p.detail ? 'Optional; kept exactly as you write it.' : undefined}
        />
        {purpose !== 'ratify' && answerTicket && <AnswerPictures uploads={answerUploads} locked={p.locked} onOpen={setAnswerView} />}
        {answerViewer}
        </div>
      ) : (
        // An optional part of the card, in the quiet ghost look (round 3, R3-39).
        <p className={s.addComment}>
          <Button
            variant="ghost"
            size="sm"
            className={s.way}
            disabled={p.locked}
            onClick={() => {
              setCommentWanted(true)
              // The box takes the cursor once it is there.
              requestAnimationFrame(() => commentRef.current?.querySelector('textarea')?.focus())
            }}
            data-testid="add-comment"
          >
            Add a comment
          </Button>
        </p>
      )}
      {marks('comment')}

      <Facts d={d} now={p.now} here={p.here} />
      {pics.ui}

      {(titled || d.recommendation || (d.evidence ?? []).length > 0 || (!answering && opts.some((o) => o.explanation)) || (cutNote && !cutAbove)) &&
        (titled ? (
          // A context that is only a heading titles the details (R99, R423).
          // Where several cards may show, named with the decision's key
          // (round 1, R1-76); the one card on its page, by its heading alone.
          <section className={s.why} aria-labelledby={p.alone ? `${name}-why` : undefined} aria-label={p.alone ? undefined : `${whyTitle}: ${d.key}`} data-testid="card-details">
            <H2 id={`${name}-why`} className={s.whyTitle}>
              {whyTitle}
            </H2>
            {details}
          </section>
        ) : (
          // The recommendation, the evidence and the option notes under a
          // disclosure, open by default, the context being above the options
          // (decision-phone.html's ratify card, R99, R416).
          <div className={s.detailsFold} data-testid="card-details">
            <button type="button" className={s.disclose} aria-expanded={detailsOpen} onClick={() => setDetailsOpen((o) => !o)} data-testid="card-details-toggle">
              <ChevronDown size={14} className={cx(s.discloseChevron, !detailsOpen && s.discloseShut)} />
              Details
              {!p.alone && <span className="sr-only"> of {d.key}</span>}
            </button>
            {detailsOpen && details}
          </div>
        ))}

      <Result {...p} problem={problem} />
      {p.footer}
    </article>
  )
}

/** "· unblocked PA-7, PA-9": each a link to the ticket that can move now, but the one the card is on. */
/**
 * What Cmd or Ctrl+Enter in a card sends: on a weigh-in card the leaning
 * (weighIn.onSend), never the answer, which one asked only to weigh in may
 * not give (403 weigh_in_only); else the card's own send.
 */
/**
 * What the person chooses between, under the question (R466): "You choose:
 * (A) … or (B) … · impl-2 recommends A"; for one asked to weigh in, "The
 * choices:". Nothing with fewer than two options.
 */
export function ChoiceLine({ d, weighIn }: { d: Pick<DecisionView, 'options' | 'recommendation' | 'raised'>; weighIn?: boolean }) {
  const c = choiceOf(d)
  if (!c) return null
  const last = c.options.length - 1
  return (
    <p className={s.choiceLine} data-testid="choice-line">
      <span className={s.choiceLead}>{weighIn ? 'The choices:' : 'You choose:'}</span>{' '}
      {c.options.map((o, i) => (
        <Fragment key={o.key}>
          {i > 0 && (i === last ? ' or ' : ', ')}
          <span className={s.choiceKey}>{o.key}</span> <strong className={s.choiceLabel}>{o.label}</strong>
        </Fragment>
      ))}
      {c.rec && c.by && (
        <span className={s.choiceRec} data-testid="choice-rec">
          {' '}
          · {c.by} recommends {c.rec}
        </span>
      )}
    </p>
  )
}

/** A weigh-in's leaning, for any host of the card (R406 part 4; BAT-209; R471). */
export interface Leaning {
  /** What the person last sent, read from the decision's leanings. */
  saved?: SavedLeaning
  /** The card shows the saved leaning until Change. */
  locked: boolean
  canSend: boolean
  busy: boolean
  error?: unknown
  /** The bar's words. */
  text: string
  /** It waits out the undo window (one sent from the Dashboard does), and Undo stops it. */
  waiting: boolean
  msLeft: number
  undo: () => boolean
  /** Sends the draft; one that a page holds, once the undo window is over. */
  send: () => Promise<void>
  change: () => void
}

/**
 * The person's leaning on a decision they weigh in on (BAT-209): the saved
 * one read from d.leanings starts the card's draft and locks it, Change
 * unlocks it, and Send waits while the draft says what is saved. A retry
 * of the same words keeps its idempotency key; new words get a new one. A
 * reply that recorded nothing says "Already sent". on is false where the
 * viewer is not asked to weigh in. onHeld is a page that holds the Send
 * for the undo window with a line of its own, and hears it held.
 */
export function useLeaning(d: DecisionView | undefined, card: { state: CardState; setState: (s: CardState) => void; rest?: (on: boolean) => void }, viewerHandle: string, by: string, reread: () => Promise<unknown> | void, on = true, onHeld?: (h: Hold) => void): Leaning {
  const saved = useMemo(() => (on && d ? savedLeaning(d.leanings, viewerHandle) : undefined), [on, d, viewerHandle])
  const [changing, setChanging] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [unchanged, setUnchanged] = useState(false)
  // What this hook last sent, kept to its decision: a host that moves the
  // hook to another decision (a row in the Dashboard) starts that one afresh.
  const last = useRef<{ decision: string; body: string; key: string; sent: ReturnType<typeof leanBody> }>(undefined)
  const lastHere = () => (d && last.current?.decision === d.key ? last.current : undefined)
  const seeded = useRef('')
  const stored = (unchanged: boolean) => {
    if (last.current) last.current = { ...last.current, key: '' }
    setUnchanged(unchanged)
    setChanging(false)
    return reread()
  }
  const hold = useUndoSend(on && d ? leaningId(d.key) : undefined, { sent: (h) => void stored(!!(h.reply as { unchanged?: boolean }).unchanged), refused: (h) => setError(h.error) }, !onHeld)
  const savedKey = saved ? JSON.stringify(saved) : ''
  const dr = card.state.draft
  // The card starts at the saved leaning, and again when a read brings a new one.
  useEffect(() => {
    if (!d || !saved || changing || seeded.current === `${d.key}:${savedKey}`) return
    seeded.current = `${d.key}:${savedKey}`
    // A new leaning taken up from its Send: it stays, over the saved one.
    if (card.state.resumed) return setChanging(true)
    card.setState({ ...card.state, draft: leanDraft(saved, card.state.draft) })
    // Only when the saved leaning changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.key, savedKey, changing])
  const body = leanBody(dr)
  const same = leanSame(saved, dr, lastHere()?.sent)
  const rests = hold.waiting || hold.busy || same
  const { rest } = card
  useLayoutEffect(() => {
    rest?.(rests)
    return () => rest?.(false)
  }, [rest, rests])
  const send = async () => {
    if (!d || !body || busy || hold.waiting || hold.busy || same) return
    const json = JSON.stringify(body)
    // A retry keeps its key; a Send that went through spends it, so the same words sent again are a new intent.
    const prev = lastHere()
    const cur = prev?.body === json && prev.key ? prev : { decision: d.key, body: json, key: `lean:${d.key}:${Date.now().toString(36)}`, sent: body }
    last.current = cur
    const request = { ...body, idempotency_key: cur.key }
    const post = async () => {
      const r = await sendHeld(() => call(() => api.POST('/v1/decisions/{key}/lean', { params: { path: { key: d.key } }, body: request, keepalive: keeps(request) })))
      afterAnswer(d.key)
      return r
    }
    setError(undefined)
    if (onHeld) {
      const chose = sendingWhat(dr, d.options ?? [])
      const kept: KeptCard = { draft: dr, version: d.version, state: d.state }
      const h = hold.start(post, { what: `your leaning on ${d.key}, ${chose}`, keys: [d.key], body: request, back: backTo(d.key), kept, line: { what: 'leaning', key: d.key, chose } })
      if (h) onHeld(h)
      return
    }
    setBusy(true)
    try {
      await stored(!!(await post()).unchanged)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return {
    saved,
    locked: (!!saved && !changing) || hold.waiting,
    canSend: !!body && !busy && !hold.waiting && !hold.busy && !same,
    busy: busy || hold.busy,
    waiting: hold.waiting,
    msLeft: hold.msLeft,
    undo: hold.undo,
    error,
    text: leanBarText(saved, by, dr, { same, unchanged: unchanged && same }),
    send,
    change: () => {
      setUnchanged(false)
      setChanging(true)
    },
  }
}

/** A weigh-in's bar under the card: the leaning, Change while it is saved, and Send my leaning. */
export function LeanBar({ lean }: { lean: Leaning }) {
  if (lean.waiting)
    return (
      <div className={s.leanBar} data-testid="lean-bar" data-state="waiting">
        <strong aria-hidden="true">{sendingText(lean.msLeft)}</strong>
        <span className={s.leanActs}>
          <UndoHeld undo={lean.undo} />
        </span>
      </div>
    )
  return (
    <div className={s.leanBar} data-testid="lean-bar" data-saved={lean.saved ? (lean.locked ? 'shown' : 'changing') : undefined}>
      <strong>{lean.text}</strong>
      {lean.error !== undefined && <ProblemNotice error={lean.error} />}
      <span className={s.leanActs}>
        {lean.locked && (
          <Button onClick={lean.change} data-testid="lean-change">
            Change
          </Button>
        )}
        <Button variant="primary" disabled={!lean.canSend} data-testid="lean-send" onClick={() => void lean.send()}>
          Send my leaning
        </Button>
      </span>
    </div>
  )
}

/**
 * Opens the decision's viewer at a context picture, by its attachment id:
 * a chip, a thumbnail or a picture's Full screen shows the decision's whole
 * set, options and links included.
 */
export function contextOpener(pics: Pick<DecisionPictures, 'pictures' | 'open'>): (id: string) => void {
  return (id) => {
    const k = pics.pictures.find((x) => x.place === 'context' && x.id === id)?.key
    if (k) pics.open(k)
  }
}

export function sendKeyAction(p: Pick<DecisionCardProps, 'weighIn' | 'onSendKey'>): (() => void) | undefined {
  return p.weighIn ? p.weighIn.onSend : p.onSendKey
}

function unblockedLinks(ack: { unblocked?: string[] | null; unblocked_count: number }, here?: string): ReactNode {
  const unblocked = ack.unblocked ?? []
  const others = unblocked.filter((k) => k !== here)
  if (others.length === 0) return null
  // The server's meaning: these no longer wait on this decision, whatever
  // else may hold them, so no claim that they can move (round 3, R3-03).
  const more = ack.unblocked_count > unblocked.length ? ack.unblocked_count - unblocked.length : 0
  if (others.length === 1 && !more)
    return (
      <>
        {' · '}
        <Link to={`/t/${others[0]}`} className={s.phraseLink}>
          {others[0]} no longer waits on this →
        </Link>
      </>
    )
  return (
    <>
      {' · '}
      {others.map((k, i) => (
        <span key={k}>
          {i > 0 ? ', ' : ''}
          <Link to={`/t/${k}`} className={s.keyLink}>
            {k}
          </Link>
        </span>
      ))}
      {more ? ` and ${more} more` : ''} no longer wait on this
    </>
  )
}

interface WordsBoxProps {
  boxRef?: RefObject<HTMLDivElement | null>
  label: string
  value: string
  onChange: (v: string) => void
  locked: boolean
  testid: string
  hint?: string
  rows?: number
  /** Grows with what is typed, from its rows (the comment). */
  grow?: boolean
  className?: string
}

/** A text box for a human's words: no trimming, the bytes left counted as the server counts them. */
function WordsBox({ boxRef, label, value, onChange, locked, testid, hint, rows = 3, grow, className }: WordsBoxProps) {
  const used = utf8Bytes(value)
  const left = TEXT_MAX_BYTES - used
  return (
    <div ref={boxRef} className={className}>
    <TextArea
      label={label}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      disabled={locked}
      rows={grow ? Math.max(rows, Math.min(8, value.split('\n').length + 1)) : rows}
      className={grow ? s.growBox : undefined}
      data-testid={testid}
      spellCheck
      hint={
        <>
          {hint ? `${hint} ` : ''}
          {left < 400 ? <span className={left < 0 ? s.over : undefined}>{limitText(left, TEXT_MAX_BYTES, 'bytes')}</span> : null}
        </>
      }
      error={left < 0 ? `At most 4,096 bytes; ${-left} over.` : undefined}
    />
    </div>
  )
}

/** "the answer is written on each; neither waits": what being about a ticket means (R105). */
export function aboutWords(n: number, own = false): string {
  const what = own ? 'this' : 'the answer'
  if (n === 1) return `${what} is written on it; it does not wait`
  return `${what} is written on each; ${n === 2 ? 'neither waits' : 'none of them waits'}`
}

/** "PA-19 and PA-26", "PA-1, PA-2 and PA-3". */
function andList(xs: readonly string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}

/** What happens if it goes unanswered, then what it blocks, in the card's box of facts. */
/** Under an option, who leans toward it and their lines (pair-2-lean): "3 lean B : omar, priya, theo". */
function OptionLeanings({ leanings, option }: { leanings: NonNullable<DecisionView['leanings']>; option: string }) {
  if (leanings.length === 0) return null
  return (
    <div className={s.leaners} data-testid={`leaners-${option}`}>
      <p className={s.leanersHead}>
        {leanings.map((l) => (
          <Avatar key={l.by} handle={l.by} />
        ))}
        <strong>
          {leanings.length} {leanings.length === 1 ? 'leans' : 'lean'} {option}
        </strong>
        <span> : {leanings.map((l) => l.by).join(', ')}</span>
      </p>
      {leanings
        .filter((l) => l.line)
        .map((l) => (
          <p key={l.by} className={s.leanerLine} data-testid="leaner-line">
            {l.by}: “{l.line}”
          </p>
        ))}
    </div>
  )
}

export function Facts({ d, now, here }: { d: DecisionView; now: number; here?: string }) {
  const blocks = d.blocks ?? []
  const def = d.default
  const pending = d.state === 'open' || d.state === 'delegated'
  // Nothing to list (an answer to ratify that blocks nothing): no empty
  // list and no hairline over it.
  const about = d.about ?? []
  if (!pending && blocks.length === 0 && !d.escalated_at && about.length === 0) return null
  return (
    <dl className={cx(s.facts, s.cardFacts)} data-testid="card-facts">
      {pending && (
      <div>
        <dt>If unanswered</dt>
        <dd
          data-testid="card-default"
          // The proposed default that will not apply, and what the server
          // changed, is a detail for whoever looks (audit F17; round 1, R1-39).
          title={def ? defaultNote(optionText(def.option, d.options), def.on_deadline, d.on_deadline_sent ?? undefined) || undefined : undefined}
        >
          {def ? unansweredText(optionText(def.option, d.options), def.deadline, def.on_deadline, now) : 'It waits for an answer'}
        </dd>
      </div>
      )}
      {/* A row that would say "no ticket" says nothing (round 2, R2-59). */}
      {blocks.length > 0 && (
      <div>
        <dt>Blocks</dt>
        <dd data-testid="card-blocks">
          {blocks.map((k, i) => (
                <span key={k}>
                  {i > 0 ? ', ' : ''}
                  {k === here ? <span>{k} (this ticket)</span> : (
                    <Link to={`/t/${k}`} className={s.keyLink}>
                      {k}
                    </Link>
                  )}
                  {/* The move it waits on (decision-2c.html: "PA-21 leaving Backlog"). */}
                  {d.blocks_leaving?.[k] && <Leaving ticket={k} state={d.blocks_leaving[k]} />}
                </span>
              ))}
          {d.blocks_count > blocks.length ? ` and ${d.blocks_count - blocks.length} more` : ''}
        </dd>
      </div>
      )}
      {/* The tickets it concerns, with no wait: the answer is written on each (R105). */}
      {about.length > 0 && (
        <div>
          <dt>About</dt>
          <dd data-testid="card-about">
            {about.map((k, i) => (
              <span key={k}>
                {i > 0 ? ', ' : ''}
                {k === here ? (
                  <span>{k} (this ticket)</span>
                ) : (
                  <Link to={`/t/${k}`} className={s.keyLink}>
                    {k}
                  </Link>
                )}
              </span>
            ))}{' '}
            · {aboutWords(about.length, agentsOwn(d))}
          </dd>
        </div>
      )}
      {d.escalated_at ? (
        <div>
          <dt>Escalated</dt>
          <dd>{dayClock(d.escalated_at, now)}: the role’s humans and the admins may answer it</dd>
        </div>
      ) : null}
    </dl>
  )
}

/** What became of the last Send, or why Send waits. */
function Result(p: DecisionCardProps & { problem: string }) {
  const { state, d } = p
  const o = state.outcome
  if (!o) return null
  switch (o.kind) {
    case 'amended': {
      const cur = (o.problem.current ?? {}) as { version?: number; question?: string; options?: { key: string; label: string }[] }
      return (
        <Alert
          tone="warning"
          role="alert"
          testid="card-result"
          data-outcome="amended"
          title={`Amended since you read it${cur.version ? ` (now version ${cur.version})` : ''}.`}
          action={
            <Button size="sm" onClick={p.onReread} data-testid="reread">
              Read it again
            </Button>
          }
        >
          <p>Nothing was sent. Read it again, then answer.</p>
          {cur.question && <p className={s.verbatim}><KeyText text={cur.question} /></p>}
          {(cur.options ?? []).length > 0 && <p className={s.muted}>Options now: {(cur.options ?? []).map((x) => `${x.key}: ${x.label}`).join('; ')}</p>}
        </Alert>
      )
    }
    case 'closed':
      return (
        <Alert
          tone="warning"
          role="alert"
          testid="card-result"
          data-outcome="closed"
          title="Already answered."
          action={
            p.actions.override && p.onOverride ? (
              <Button size="sm" onClick={p.onOverride} data-testid="override-open">
                Override
              </Button>
            ) : undefined
          }
        >
          <p>Nothing to do: your answer was not sent.</p>
          {o.answer && <AnswerQuote a={o.answer} options={d.options} testid="closed-answer" refs={d.refs} />}
        </Alert>
      )
    case 'lint': {
      // Said once, at the field it marks (LintMarked's lead); here only a
      // match in no field of the card (round 1, R1-20).
      const elsewhere = o.matches.some((m) => !['text', 'comment', 'reasoning'].some((f) => matchIsFor(m, f)))
      const marked = (['text', 'reasoning', 'comment'] as const).some((f) => !!state.sent?.[f] && o.matches.some((m) => matchIsFor(m, f)))
      return (
        <div data-testid="card-result" data-outcome="lint">
          {!marked && (
            <Alert tone="danger" role="alert" title="Not sent.">
              <p>{LINT_WORDS}</p>
            </Alert>
          )}
          {elsewhere && <ProblemNotice error={new ApiError(o.problem)} showDetail={false} />}
        </div>
      )
    }
    case 'unknown':
      return (
        <Alert
          tone="warning"
          role="alert"
          testid="card-result"
          data-outcome="unknown"
          title="It may or may not have been stored."
          action={
            <Button size="sm" onClick={p.onReread} data-testid="reread">
              Read it again
            </Button>
          }
        >
          <p>Read the decision again before sending again.</p>
        </Alert>
      )
    case 'refused':
      return (
        <div data-testid="card-result" data-outcome="refused">
          <ProblemNotice error={new ApiError(o.problem)} />
        </div>
      )
  }
}

const FIELD_WORDS: Record<string, string> = { text: 'Your words, as sent', comment: 'Your comment, as sent', reasoning: 'Your reasoning, as sent' }

/** Why words were not sent, for someone who has never met the lint (round 1, R1-20). */
export const LINT_WORDS = 'Your words contain something others can’t open or shouldn’t see (marked below). Nothing was stored; your draft is kept. Edit the marked words and send again.'

/**
 * The words as sent, each lint match marked, then each match's fix: one
 * danger notice right under the field, the first one carrying why nothing
 * was sent (round 1, R1-20).
 */
export function LintMarked({ field, value, matches, lead }: { field: string; value: string; matches: LintMatch[]; lead?: boolean }) {
  const segs = lintSegments(value, matches, field)
  const marked = lintFixes(value, matches, field)
  return (
    <Alert tone="danger" role={lead ? 'alert' : 'none'} className={s.lintBlock} testid={`lint-${field}`} title={lead ? 'Not sent.' : undefined}>
      {lead && <p>{LINT_WORDS}</p>}
      <span className={s.partLabel}>{FIELD_WORDS[field] ?? field}</span>
      <p className={s.verbatim}>
        {segs.map((x, i) =>
          x.match ? (
            <mark key={i} className={s.lintMark} data-testid="lint-mark" data-rule={x.match.rule}>
              {x.text}
            </mark>
          ) : (
            <span key={i}>{x.text}</span>
          ),
        )}
      </p>
      <ol className={s.lintFixes}>
        {marked.map((x, i) => (
          <li key={i} data-testid="lint-fix">
            <mark className={s.lintMark}>{x.text}</mark> is {ruleText(x.match!.rule)}.{x.match!.fix ? <> {x.match!.fix}</> : null}
          </li>
        ))}
      </ol>
    </Alert>
  )
}

/** "B, On the account page": one mark between the letter and the label (round 1, R1-71). */
function recommendedText(key: string, options: DecisionOption[]): string {
  const o = options.find((x) => x.key === key)
  return o ? `${o.key}, ${o.label}` : key
}

/** "PA-7", "PA-7 +2": the first tickets it blocks and how many more. */
function blocksText(keys: readonly string[], count: number): string {
  const more = count - keys.length
  return `${keys.join(', ')}${more > 0 ? `${keys.length ? ' ' : ''}+${more}` : ''}`
}

/** " leaving Backlog": the state a blocked ticket's move out of waits on the decision, by its label, a project's by its own workflow's. */
export function Leaving({ ticket, state }: { ticket: string; state: string }) {
  return <> leaving {eitherStateLabel(useConfig(wsOfTicket(ticket)).data, state)}</>
}
