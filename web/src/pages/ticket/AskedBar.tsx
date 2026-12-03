// An answer that waits on its asker, at the top of the ticket (R277,
// asked-prominence.html B, with A): under the header, for the asker alone,
// while You asked counts the answer, "impl-2 answered your question", the
// question's first words and when the answer was written ("13:24" today,
// "Tue 14:24" within the week, else its day), then Accept, Reply, Reopen
// and Show answer. The page has one primary: the first bar's Accept; every
// other bar's Accept is a plain button, and every bar's while the approval
// call shows (its Review is the primary). Drawn as the approval call is (its
// module's frame); the three actions are You asked's own (AskedActions), so
// the calls, the toasts and the count are the same. Two bars show at most;
// "N more answers wait on you" opens the rest.
import { useId, useState } from 'react'
import type { OwedRow } from '../../api/types'
import { ChevronDown, ChevronUp, Reply } from '../../icons'
import { cx } from '../../lib/cx'
import { dayClock } from '../../lib/format'
import { Button } from '../../ui/Button'
import { AskedActions, barsOf, firstWords, moreWords } from '../needs/asked'
import c from './ApprovalCall.module.css'
import s from './AskedBar.module.css'

interface BarProps {
  r: OwedRow
  /** The answer's entry, for Show answer and the bar's mark. */
  entry: string
  /** Whether its Accept is the page's one primary: the first bar's alone. */
  primary: boolean
  now: number
  onReply: () => void
  onShow: () => void
}

function AskedBar({ r, entry, primary, now, onReply, onShow }: BarProps) {
  const titleId = useId()
  return (
    <section className={cx(c.call, s.bar)} aria-labelledby={titleId} data-testid="asked-bar" data-entry={entry} data-question={r.object}>
      <span className={c.icon} aria-hidden="true">
        <Reply size={16} />
      </span>
      <div className={c.text}>
        <h2 className={c.title} id={titleId}>
          {r.answer?.by ? `${r.answer.by} answered your question` : 'Your question is answered'}
        </h2>
        <p className={c.where} data-testid="asked-bar-line">
          “{firstWords(r.what, 80, r.truncated)}”{r.answer ? ` · ${dayClock(r.answer.written || r.answer.at, now)}` : ''}
        </p>
      </div>
      <AskedActions r={r} onChanged={() => undefined} onReply={onReply} onShow={onShow} primary={primary} className={cx(c.actions, s.acts)} />
    </section>
  )
}

/**
 * primary: whether the bars hold the page's one primary (the first bar's
 * Accept); false while the approval call shows. now: the clock each bar's
 * time is said against ("13:24" today, "Tue 14:24", "22 Oct").
 */
export function AskedBars({ rows, entryOf, onReply, onShow, primary = true, now = Date.now() }: { rows: readonly OwedRow[]; entryOf: (r: OwedRow) => string; onReply: (r: OwedRow) => void; onShow: (r: OwedRow) => void; primary?: boolean; now?: number }) {
  const [open, setOpen] = useState(false)
  const restId = useId()
  if (!rows.length) return null
  const { shown, rest } = barsOf(rows)
  const bar = (r: OwedRow, primary: boolean) => <AskedBar key={r.object ?? entryOf(r)} r={r} entry={entryOf(r)} primary={primary} now={now} onReply={() => onReply(r)} onShow={() => onShow(r)} />
  return (
    <div className={s.bars} data-testid="asked-bars">
      {shown.map((r, i) => bar(r, primary && i === 0))}
      {rest.length > 0 && (
        <>
          <Button
            variant="ghost"
            size="sm"
            className={s.more}
            icon={open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
            aria-expanded={open}
            aria-controls={restId}
            onClick={() => setOpen((o) => !o)}
            data-testid="asked-more"
          >
            {moreWords(rest.length)}
          </Button>
          <div id={restId} className={s.bars} hidden={!open}>
            {open && rest.map((r) => bar(r, false))}
          </div>
        </>
      )}
    </div>
  )
}
