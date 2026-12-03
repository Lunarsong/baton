// An option on a decision card (design 9; R127, R132, R133;
// decision-pictures.html view 1): the label that chooses (its mark, label,
// explanation and whole trade-off); and, for an option with pictures or a
// look of its own, a card of two parts under one edge: above a hairline the
// option, which chooses, and under it, on the page's ground, its pictures
// as a strip (one Tab stop) and its "See A ↗". A picture opens the viewer
// and never chooses (ui_picture_never_answers): the strip sits outside the
// label, and its clicks go to the viewer alone. An option with no pictures
// and no look has no line.
import type { DecisionOption } from '../../api/types'
import { SeeLook } from '../../components/LookFirst'
import { Check, Star } from '../../icons'
import { cx } from '../../lib/cx'
import { guard } from '../../lib/guard'
import type { DecisionLook } from '../../api/types'
import { PictureStrip } from '../../ui/PictureStrip'
import type { Picture } from '../../ui/Thumbnail'
import s from './Decide.module.css'
import os from './Option.module.css'

const neverAnswers = guard('ui_picture_never_answers', "opening an option's picture chooses that option, so a picture answers")

export interface OptionCardProps {
  o: DecisionOption & { images_omitted?: number }
  n: number
  name: string
  chosen: boolean
  recommended: boolean
  /** The recommendation's reason, on the recommended option (R466). */
  reason?: string
  /** Who recommends it. */
  by?: string
  onPick: () => void
  /** The option's own look: "See A ↗". */
  look?: { look: DecisionLook; href: string }
  /** Its pictures, from the read's refs, in the raiser's order. */
  pictures: readonly Picture[]
  /** Opens the viewer at the option's picture i (i may stand past the shown ones: "+N"). */
  onOpen: (i: number) => void
}

export function OptionCard(p: OptionCardProps) {
  const button = <OptionButton o={p.o} n={p.n} name={p.name} chosen={p.chosen} recommended={p.recommended} reason={p.reason} by={p.by} onPick={p.onPick} />
  const omitted = p.o.images_omitted ?? 0
  if (!p.look && p.pictures.length === 0 && omitted === 0) return button
  const open = (i: number) => {
    if (neverAnswers.off()) p.onPick()
    p.onOpen(i)
  }
  return (
    <div className={cx(s.ocard, p.recommended && s.ocardRec)} data-testid="option-card" data-option={p.o.key}>
      {button}
      <div className={s.oshots}>
        {(p.pictures.length > 0 || omitted > 0) && <PictureStrip pictures={p.pictures} omitted={omitted} label={`Option ${p.o.key}’s pictures`} onOpen={open} testId="option-pictures" />}
        {p.look && <SeeLook optionKey={p.o.key} look={p.look.look} href={p.look.href} />}
      </div>
    </div>
  )
}

export function OptionButton({ o, n, name, chosen, recommended, reason, by, onPick }: { o: DecisionOption; n: number; name: string; chosen: boolean; recommended: boolean; reason?: string; by?: string; onPick: () => void }) {
  return (
    // The recommended option is outlined, its reason on it (R466).
    <label className={cx(s.option, recommended && s.optionRec, chosen && s.optionChosen, !(recommended && reason) && !o.explanation && !o.trade_off && os.labelOnly)} data-testid="option" data-option={o.key} data-chosen={chosen ? '' : undefined}>
      <input type="radio" name={name} className={s.optionInput} checked={chosen} onChange={onPick} aria-keyshortcuts={n <= 6 ? String(n) : undefined} />
      {/* One mark: the option's key, the check once chosen. The key keeps
          its place under the check, so choosing never narrows the mark,
          and a key of two to eight characters draws a pill of its own
          width on one line (the owner's finding F1 on BAT-1). The radio is
          named by the option's words, as its tile reads. */}
      <span className={s.optionMark} data-testid="option-mark" data-wide={o.key.length > 1 ? '' : undefined} aria-hidden="true">
        <span className={s.optionMarkKey}>{o.key}</span>
        <Check size={15} className={s.optionCheck} />
      </span>
      <span className={s.optionBody}>
        <span className={s.optionLabel} data-testid="option-label">
          {o.label}
          {/* A tag in words, never a fill, so it never looks chosen. */}
          {recommended && (
            <span className={s.recommended} data-testid="option-recommended">
              <Star size={12} />
              Recommended
            </span>
          )}
          {/* The key's number, shown on hover and keyboard focus (round 1, R1-71). */}
          {n <= 6 && (
            <kbd className={s.optionHint} title={`Press ${n}`} aria-hidden="true">
              {n}
            </kbd>
          )}
        </span>
        {recommended && reason && (
          <span className={s.recReason} data-testid="option-rec-reason">
            Why {by ? `${by} recommends` : 'it is recommended'} it: {reason}
          </span>
        )}
        {/* Each option's explanation shows under it (ruling R99). */}
        {o.explanation && (
          <span className={s.optionWhy} data-testid="option-explanation">
            {o.explanation}
            {o.truncated ? '…' : ''}
          </span>
        )}
        {/* Its trade-off, whole at every width (R127 #4). */}
        {o.trade_off && (
          <span className={s.tradeOff} data-testid="option-trade-off">
            {o.trade_off}
          </span>
        )}
      </span>
    </label>
  )
}
