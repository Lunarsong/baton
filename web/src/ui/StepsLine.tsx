import { cx } from '../lib/cx'
import s from './StepsLine.module.css'

/** A project's or an effort's plan: how many of its steps are done, dropped ones left out. */
export interface Steps {
  done: number
  total: number
}

export interface StepsLineProps {
  /** The type's label: Project, Effort, or a ticket type's label (Task). */
  word: string
  /** A project's or an effort's steps: the bar and "2 of 8 steps done". */
  steps?: Steps
  /** A ticket's state, by its label ("in-progress"), when it has no steps. */
  state?: string
  /** normal under a page's title (14px, its word 13px, 12×7 segments); small on a card or a row (12px, 8×6, "1 of 5 steps"). */
  size?: 'normal' | 'small'
  className?: string
  testid?: string
}

/** Past this many steps the bar is one track, filled in proportion, so a long plan keeps the line short. */
export const SEGMENTS_MAX = 12

/** "2 of 8 steps done", "1 of 1 step done"; small leaves out "done"; a plan with no step "no steps yet". */
export function stepsWords({ done, total }: Steps, size: StepsLineProps['size'] = 'normal'): string {
  if (total <= 0) return 'no steps yet'
  return `${done} of ${total} ${total === 1 ? 'step' : 'steps'}${size === 'small' ? '' : ' done'}`
}

/**
 * The line under a title that says what an item is and how far along it is
 * (R465; d17b C4): a small grey type word and a dot, then a project's or an
 * effort's steps bar with its words, or a ticket's state. No badge, no fill
 * but the bar's: the words carry it for a screen reader, and the bar is
 * hidden from one.
 */
export function StepsLine({ word, steps, state, size = 'normal', className, testid = 'steps-line' }: StepsLineProps) {
  const done = steps ? Math.max(0, Math.min(steps.done, steps.total)) : 0
  return (
    <span className={cx(s.line, size === 'small' && s.small, className)} data-testid={testid}>
      {/* The spaces between the parts are for the words read out and copied; the flex gap lays them out. */}
      <span className={s.word}>{word} ·</span>{' '}
      {steps ? (
        <>
          {steps.total > 0 &&
            (steps.total <= SEGMENTS_MAX ? (
              <span className={s.bar} aria-hidden="true" data-bar="segments">
                {Array.from({ length: steps.total }, (_, i) => (
                  <i key={i} className={cx(s.seg, i < done && s.on)} />
                ))}
              </span>
            ) : (
              <span className={s.track} aria-hidden="true" data-bar="track">
                <i className={s.fill} style={{ width: `${Math.round((done / steps.total) * 100)}%` }} />
              </span>
            ))}
          <span className={s.words}>{stepsWords({ done, total: steps.total }, size)}</span>
        </>
      ) : (
        state && <span className={s.words}>{state}</span>
      )}
    </span>
  )
}
