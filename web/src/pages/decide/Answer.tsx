// An answer as it was given (design 8; I13): who answered, with their full
// identity, what they chose, and their words and comment exactly as stored,
// shown as plain text that keeps every line break and space. Nothing here
// renders an answer as markdown or rewrites it.
import type { DecisionAnswerBrief, DecisionAnswerView, DecisionOption } from '../../api/types'
import { KeyText } from '../../components/KeyText'
import { Check } from '../../icons'
import { Badge } from '../../ui/Badge'
import { CoordChip } from '../../ui/CoordChip'
import { actorLine, actorShort, dateTime } from '../../lib/format'
import { addresseeText, ANSWER_WORDS, STATE_WORDS, type ClosedAnswer } from '../../lib/decisions'
import { OWN_ANSWERS } from '../../lib/ownRecords'
import { DecisionEvidence } from './Evidence'
import s from './Decide.module.css'
import type { AttachmentInfo } from '../../lib/attachments'
import { QuotedPictures } from './AnswerPictures'

type AnyAnswer = DecisionAnswerView | DecisionAnswerBrief | ClosedAnswer

/**
 * A decision's state, drawn one way everywhere (round 1, R1-14): open or
 * delegated as a neutral outline (the accent is for what waits on the
 * viewer, and the urgency has its own mark), answered with its check in
 * the success tone, and the rest neutral.
 */
export function StateBadge({ state, testid, pending, own }: { state: string; testid?: string; pending?: boolean; own?: boolean }) {
  // An answer waiting for its ratification is not yet settled: no success
  // tone, and the wait in its words (round 2, R2-36). What an agent decided
  // without asking (own) waits on nobody (BAT-185).
  const settled = (state === 'answered' || state === 'defaulted') && !pending
  return (
    <Badge tone={settled ? 'success' : 'neutral'} outline={state === 'open' || state === 'delegated' || pending}>
      {settled && <Check size={12} />}
      <span data-testid={testid}>{own && state === 'answered' ? 'decided' : (STATE_WORDS[state] ?? state)}</span>
      {pending && (state === 'answered' || state === 'defaulted') ? (own ? ' · not confirmed yet' : ' · waiting for ratification') : ''}
    </Badge>
  )
}

/** "A: Discount first", or the key alone when the options are not at hand. */
export function optionText(key: string | undefined, options: readonly DecisionOption[] | null | undefined, label?: string): string {
  if (!key) return ''
  const o = (options ?? []).find((x) => x.key === key)
  const l = o?.label ?? label
  return l ? `${key}: ${l}` : key
}

/** Verbatim words: pre-wrapped plain text, never markdown. */
export function Verbatim({ text, testid, label }: { text: string; testid?: string; label?: string }) {
  return (
    <p className={s.verbatim} data-testid={testid} aria-label={label}>
      <KeyText text={text} />
    </p>
  )
}

export interface AnswerQuoteProps {
  a: AnyAnswer
  options?: readonly DecisionOption[] | null
  compact?: boolean
  testid?: string
  refs?: readonly AttachmentInfo[] | null
  /** An answer to what an agent decided without asking: a person confirmed or changed it. */
  record?: boolean
  /** Who decided and what is said right above: only why, and where it can be seen, are left. */
  said?: boolean
}

export function AnswerQuote({ a, options, compact, testid = 'answer', refs, record, said }: AnswerQuoteProps) {
  const kind = a.kind ?? 'option'
  const actor = 'by' in a && a.by ? (a.by as Parameters<typeof actorLine>[0]) : undefined
  // The full identity, or, in a compact row, who and where, the rest in its title.
  const by = actor ? (compact ? actorShort(actor) : actorLine(actor)) : ''
  const at = 'at' in a && a.at ? dateTime(a.at) : ''
  const label = 'label' in a ? a.label : undefined
  const choice = optionText(a.option, options, label)
  const view = a as DecisionAnswerView
  // An agent's record of what it decided (BAT-185): only a record has a source.
  const own = !!view.source && actor?.kind === 'agent'
  return (
    <div className={s.answer} data-testid={testid} data-kind={kind}>
      {!said && (
        <p className={s.answerHead}>
          {kind === 'default' ? (
            // Nobody answered: no "system (system)" as if someone had (audit F17).
            <>
              No answer came; the default applied
              {choice && (
                <>
                  : <strong>{choice}</strong>
                </>
              )}
            </>
          ) : (
            <>
              <span data-testid={`${testid}-who`} title={actor ? actorLine(actor) : undefined}>
                {by || 'Someone'}
              </span>{' '}
              {/* An answer a coordinator gave for people (BAT-D55 A). */}
              {view.coordinator && (
                <>
                  <CoordChip testid={`${testid}-coord`} />{' '}
                </>
              )}
              {own ? 'decided this without asking' : record && OWN_ANSWERS[kind] ? `${OWN_ANSWERS[kind]} it` : (ANSWER_WORDS[kind] ?? kind)}
              {choice && (
                <>
                  {' '}
                  <strong>{choice}</strong>
                </>
              )}
            </>
          )}
          {view.delegate_to && <> to {addresseeText(view.delegate_to)}</>}
          {at && (
            <span className={s.muted}>
              {' '}
              · <span className={s.nowrap}>{at}</span>
            </span>
          )}
          {/* One verb for handing on (round 3, R3-18). */}
          {kind === 'final' && <Badge className={s.inlineBadge}>handed on, then answered</Badge>}
          {'via_token' in a && a.via_token && (
            <Badge title="Given from a personal token: not human-backed" className={s.inlineBadge}>
              via token
            </Badge>
          )}
          {/* The identity line already says "(human, web)": the mark is drawn
              only where it adds something, an answer not given by a human on
              the web that a human backs (round 3, R3-55). */}
          {view.human_backed && actor?.kind !== 'human' && (
            <Badge outline title="A human gave or confirmed this answer, on the web" className={s.inlineBadge}>
              confirmed by a human
            </Badge>
          )}
        </p>
      )}
      {a.text && !said ? <Verbatim text={a.text} testid={`${testid}-text`} /> : null}
      {view.reasoning ? (
        <div className={s.answerPart}>
          <span className={s.partLabel}>{own ? 'Why' : 'Reasoning'}</span>
          <Verbatim text={view.reasoning} testid={`${testid}-reasoning`} />
        </div>
      ) : null}
      {a.comment ? (
        <div className={s.answerPart}>
          <span className={s.partLabel}>Comment</span>
          <Verbatim text={a.comment} testid={`${testid}-comment`} />
        </div>
      ) : null}
      {/* The answer's pictures under its comment (ruling 22). */}
      {!compact && <QuotedPictures images={view.images} refs={refs} who={actor ? actorShort(actor) : 'the'} testid={`${testid}-pictures`} />}
      {!compact && <DecisionEvidence refs={view.evidence ?? []} files={refs} testid={`${testid}-evidence`} />}
      {!compact && view.source && <div className={s.answerPart}>{own ? 'Source' : 'Decided elsewhere'}: {view.source}</div>}
      {a.truncated && <p className={s.muted}>Cut to fit; the decision's page shows it whole.</p>}
    </div>
  )
}
