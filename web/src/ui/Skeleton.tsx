import { cx } from '../lib/cx'
import { STILL_READING, useStillReading } from '../lib/longRead'
import s from './Skeleton.module.css'

/**
 * Placeholder shapes while a page loads (audit F26): blocks in --surface-2
 * where the content will be, so nothing jumps when it arrives. It says what
 * is loading once, to screen readers; the shapes are decoration. While a
 * busy server is asked again, the first on the page says so in words
 * (lib/longRead.ts).
 */
export function Skeleton({ what, kind, rows = 4, testid = 'skeleton' }: { what: string; kind: 'board' | 'ticket' | 'rows'; rows?: number; testid?: string }) {
  const still = useStillReading()
  return (
    <div className={cx(s.skeleton, s[kind])} role="status" data-testid={testid} data-kind={kind}>
      <span className="sr-only">{what}…</span>
      {still && (
        <p className={s.still} data-testid="still-reading">
          {STILL_READING}
        </p>
      )}
      {kind === 'board' ? <BoardBones /> : kind === 'ticket' ? <TicketBones /> : <RowBones n={rows} />}
    </div>
  )
}

function Bone({ className }: { className?: string }) {
  return <span className={cx(s.bone, className)} aria-hidden="true" />
}

/** Column heads, each over three card shapes. */
function BoardBones() {
  return (
    <div className={s.columns}>
      {[0, 1, 2, 3, 4].map((c) => (
        <div key={c} className={s.column}>
          <Bone className={s.head} />
          {[0, 1, 2].map((k) => (
            <Bone key={k} className={s.card} />
          ))}
        </div>
      ))}
    </div>
  )
}

/** The top screen: a title, a meta line, the summary's rows, and the side's blocks. */
function TicketBones() {
  return (
    <div className={s.top}>
      <div className={s.stack}>
        <Bone className={s.title} />
        <Bone className={s.meta} />
        {[0, 1, 2, 3].map((r) => (
          <Bone key={r} className={s.line} />
        ))}
      </div>
      <div className={s.stack}>
        {[0, 1, 2].map((r) => (
          <Bone key={r} className={s.block} />
        ))}
      </div>
    </div>
  )
}

/** A queue's rows. */
function RowBones({ n }: { n: number }) {
  return (
    <div className={s.stack}>
      {Array.from({ length: n }, (_, r) => r).map((r) => (
        <Bone key={r} className={s.row} />
      ))}
    </div>
  )
}
