import { PriorityShape } from '../icons'
import { cx } from '../lib/cx'
import s from './Level.module.css'

/**
 * One mark for the one scale of four words, low, normal, high and urgent
 * (round 1, R1-61): a ticket's priority and a decision's urgency alike.
 * Bars that fill with the level and the word, the bars red only at urgent;
 * compact, the bars alone with the word in the title and the accessible
 * name (a board card). Quiet: no tinted box, since the bars and the word
 * say it.
 */
export function Level({ level, what = 'Priority', compact, testid }: { level: string; what?: 'Priority' | 'Urgency'; compact?: boolean; testid?: string }) {
  const name = `${what} ${level}`
  return (
    <span className={cx(s.level, level === 'urgent' && s.urgent)} title={name} data-testid={testid} data-level={level}>
      <PriorityShape priority={level} />
      {compact ? <span className="sr-only">{name}</span> : <span>{level}</span>}
    </span>
  )
}
