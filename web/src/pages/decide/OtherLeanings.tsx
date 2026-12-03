import type { components } from '../../api/schema'
import { Fold } from '../../ui/Fold'
import { Avatar } from '../../ui/Who'
import s from './Decide.module.css'

type Leaning = NonNullable<components['schemas']['DecisionView']['leanings']>[number]

/**
 * Under the options, those who lean toward Other (R422): "omar suggests
 * something else", then their words whole, kept as written, folded behind
 * Show all past four lines.
 */
export function OtherLeanings({ leanings }: { leanings: readonly Leaning[] }) {
  const others = leanings.filter((l) => l.other)
  if (others.length === 0) return null
  return (
    <div className={s.otherLeaners} data-testid="leaners-other">
      {others.map((l) => (
        <div key={l.by} className={s.otherLeaner}>
          <p className={s.leanersHead}>
            <Avatar handle={l.by} />
            <strong>{l.by} suggests something else</strong>
          </p>
          <Fold what={`${l.by}’s words`} lines={4} className={s.leanerWords} testid="leaner-words">
            {l.other}
          </Fold>
        </div>
      ))}
    </div>
  )
}
