// What an answer, and a press that marks a question answered, say of the
// question's words (BAT-326; lib/answerWords.ts has the rule).
import { cx } from '../lib/cx'
import { givenSays } from '../lib/answerWords'
import s from './AnswerWords.module.css'

/** Under an answer's head, or its line under its question: the words it was given to, once others hold. */
export function GivenTo({ words, under, className }: { words: Parameters<typeof givenSays>[0]; under?: boolean; className?: string }) {
  const says = givenSays(words, under)
  return says ? (
    <p className={cx(s.given, className)} data-testid="given-to">
      {says}
    </p>
  ) : null
}

/** Beside a press that was refused since the question's words changed: what they are now, and what the next press does. */
export function QuestionMoved({ moved, then, inRow }: { moved: { says: string; words?: string } | undefined; then: string; /** Among a row's buttons: under them, no wider than a column. */ inRow?: boolean }) {
  return (
    <div role="status" className={cx(s.live, inRow && s.inRow)}>
      {moved && (
        <p className={s.moved} data-testid="question-moved">
          {moved.says}
          {moved.words && ` It says now: “${moved.words}”`} {then}
        </p>
      )}
    </div>
  )
}
