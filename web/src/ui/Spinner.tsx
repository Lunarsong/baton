import { Skeleton } from './Skeleton'
import s from './Spinner.module.css'

/** A spinning ring. With a label it is announced; with label "" it is decoration. */
export function Spinner({ size = 16, label = 'Loading' }: { size?: number; label?: string }) {
  return (
    <span className={s.wrap} role={label ? 'status' : undefined}>
      <svg className={s.ring} width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" focusable="false">
        <circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" strokeOpacity="0.25" strokeWidth="2" />
        <path d="M8 2a6 6 0 0 1 6 6" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
      </svg>
      {label && <span className="sr-only">{label}</span>}
    </span>
  )
}

/**
 * A list or block that is loading: the kit's skeleton rows, the one look
 * every page's loading has (round 3, R3-04); the words say what loads, to
 * screen readers. The spinner itself is for a busy button.
 */
export function Loading({ what = 'Loading', rows }: { what?: string; rows?: number }) {
  return <Skeleton kind="rows" what={what} rows={rows} />
}
