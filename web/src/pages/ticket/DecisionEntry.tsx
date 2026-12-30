// A decision entry (design 8; I13; slice 2b plan, section 3): Baton writes
// it on every ticket a decision concerns when the decision is answered. It
// holds the answer's words, comment and reasoning byte for byte, shown here
// as plain text that keeps every line break, never as markdown; the
// decision's key opens its page, a 32-pixel target with a mouse and 44 on
// touch (R121c, R129).
import { Link } from 'react-router'
import type { EntryView } from '../../api/types'
import { Badge } from '../../ui/Badge'
import { ANSWER_WORDS } from '../../lib/decisions'
import { OWN_ANSWERS } from '../../lib/ownRecords'
import s from '../decide/Decide.module.css'
import { QuotedPictures } from '../decide/AnswerPictures'

export function DecisionEntry({ entry: e }: { entry: EntryView }) {
  const f = e.decision
  return (
    <div data-testid="decision-entry" data-decision={f?.decision}>
      {f && (
        <p className={s.answerHead}>
          <Link to={`/d/${f.decision}`} className={s.keyLink}>
            {f.decision}
          </Link> {(f.own && OWN_ANSWERS[f.answer_kind]) || (ANSWER_WORDS[f.answer_kind] ?? f.answer_kind)}
          {f.option ? <strong> {f.option}</strong> : null}
          <Badge className={s.inlineBadge}>{f.kind}</Badge>
          {/* A human confirming an agent's answer is the case the mark is
              for; the entry's author line says who wrote the rest. Drawn as
              the decision page draws it, a neutral outline (round 3, R3-55). */}
          {f.human_backed && f.answer_kind === 'ratify' && (
            <Badge outline className={s.inlineBadge} title="A human gave or confirmed this answer, on the web">
              confirmed by a human
            </Badge>
          )}
          {f.supersedes && <span className={s.muted}> · supersedes {f.supersedes}</span>}
        </p>
      )}
      {e.body && (
        <p className={s.verbatim} data-testid="decision-entry-text">
          {e.body}
        </p>
      )}
      {f?.reasoning && (
        <div className={s.answerPart}>
          <span className={s.partLabel}>{f.own ? 'Why' : 'Reasoning'}</span>
          <p className={s.verbatim} data-testid="decision-entry-reasoning">
            {f.reasoning}
          </p>
        </div>
      )}
      {f?.comment && (
        <div className={s.answerPart}>
          <span className={s.partLabel}>Comment</span>
          <p className={s.verbatim} data-testid="decision-entry-comment">
            {f.comment}
          </p>
        </div>
      )}
      {/* The answer's pictures, copied with it (I13). */}
      <QuotedPictures images={f?.images} refs={e.refs} who={e.created?.by?.handle ?? 'the'} testid="decision-entry-pictures" />
    </div>
  )
}
