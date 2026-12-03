// Decide's and Approve's quiet line (R406; design decision-audience,
// Option 1): what the viewer may still answer or approve that is asked of
// someone else, one line under the section that is never counted. Decide's
// Show opens Decide with those decisions (decision.list's others); Approve's
// opens its rows in place (QuietRows), read when it opens.
import { Link } from 'react-router'
import { useNeedsOthers } from '../../api/queries'
import type { NeedsSection } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { cx } from '../../lib/cx'
import { owedId, quietWords } from '../../lib/needs'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import type { WhoKind } from '../../ui/Who'
import { OwedRowView } from './rows'
import s from './Needs.module.css'
import { decisionsHref } from '../../lib/dashboard'

const quietId = 'needs-approve-others'

/** The line: its words and Show. Inline, it ends an empty section's one line. */
export function QuietLine({ sec, open, onToggle, inline }: { sec: NeedsSection; open: boolean; onToggle: () => void; inline?: boolean }) {
  const { me } = useSession()
  const name = sec.section === 'decide' ? 'decide' : sec.section === 'approve' ? 'approve' : undefined
  if (!name || !sec.others) return null
  // Show is described by the line's words, so it is not a bare "Show".
  const wordsId = `needs-quiet-words-${name}`
  const show =
    name === 'decide' ? (
      <Link to={decisionsHref('?others=1')} className={s.quietShow} aria-describedby={wordsId} data-testid="needs-quiet-show">
        Show
      </Link>
    ) : (
      <Button variant="link" size="sm" className={s.quietShow} aria-expanded={open} aria-controls={quietId} aria-describedby={wordsId} onClick={onToggle} data-testid="needs-quiet-show">
        {open ? 'Hide' : 'Show'}
      </Button>
    )
  const line = (
    <span className={cx(s.quiet, inline && s.quietInline)} data-testid="needs-quiet" data-section={name} data-others={sec.others}>
      <span id={wordsId}>{quietWords(name, sec.others, sec.others_of, me?.person.handle ?? '')}</span>
      {show}
    </span>
  )
  return inline ? line : <p className={s.quietLine}>{line}</p>
}

/** Approve's quiet rows, opened in place under its line; never counted. */
export function QuietRows({ open, now, kindOf, onChanged }: { open: boolean; now: number; kindOf: (h: string) => WhoKind; onChanged: () => void }) {
  const read = useNeedsOthers(open ? 'approve' : null)
  if (!open) return null
  const rows = read.data?.rows ?? []
  // It reads the first 50; past them, it says how many more there are.
  const more = read.data?.more ?? 0
  return (
    <div className={cx(s.panel, s.asked, s.quietRows)} id={quietId}>
      {rows.length > 0 && (
        <ul className={s.rows} aria-label="Approvals that wait on someone else">
          {rows.map((r) => (
            <OwedRowView key={owedId(r)} r={r} now={now} kindOf={kindOf} onChanged={onChanged} testid="needs-quiet-row" />
          ))}
        </ul>
      )}
      {more > 0 && (
        <p className={cx(s.foot, s.muted)} data-testid="needs-quiet-more">
          And {more} more.
        </p>
      )}
      {read.error !== undefined && <ProblemNotice error={read.error} title="These could not be read." />}
    </div>
  )
}
