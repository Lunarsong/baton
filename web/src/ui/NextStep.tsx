import { ButtonLink } from './Button'
import s from './NextStep.module.css'

/**
 * The step after acting (round 3, R3-02): "Next: PA-D2 · Which rounding
 * mode? →" after a Send, a Ratify or an approval, or the way back. A long
 * question or title is cut to the card's width with an ellipsis, never
 * running past it or widening a phone's page; the whole of it is in the
 * title. Full width on a phone.
 */
export function NextStep({ to, state, lead, label, primary = true, testid }: { to: string; state?: unknown; lead?: string; label: string; primary?: boolean; testid?: string }) {
  const whole = lead ? `${lead}${label}` : label
  return (
    <ButtonLink variant={primary ? 'primary' : 'secondary'} to={to} state={state} className={s.next} title={whole} data-testid={testid}>
      <span className={s.label}>{whole}</span>
      {primary && <span aria-hidden="true">→</span>}
    </ButtonLink>
  )
}
