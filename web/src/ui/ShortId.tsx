// An id people may need to quote but seldom read (round 1, R1-31): the
// short form in the monospace face at 0.92em, the whole id in its title.
// Every place shortId() is shown as an id uses it, so ids look one way.
import { cx } from '../lib/cx'
import { shortId } from '../lib/format'
import s from './ShortId.module.css'

export function ShortId({ id, label, className }: { id: string | undefined; label?: string; className?: string }) {
  if (!id) return null
  return (
    <span className={cx(s.id, className)} title={label ? `${label} ${id}` : id}>
      {shortId(id)}
    </span>
  )
}
