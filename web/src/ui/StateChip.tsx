import { CategoryShape } from '../icons'
import { cx } from '../lib/cx'
import s from './StateChip.module.css'

/**
 * A ticket's state as the blend draws it in a header (.state): the
 * category's shape and the state's name, as the workflow names it, in a
 * pill on --surface-2. The shape is never the only sign: the
 * name is beside it, and the category is in its title.
 */
export function StateChip({ state, category, testid, className, title }: { state: string; category: string; testid?: string; className?: string; title?: string }) {
  return (
    <span className={cx(s.state, className)} data-testid={testid} title={title ?? `category: ${category}`}>
      <CategoryShape category={category} />
      {state}
    </span>
  )
}
