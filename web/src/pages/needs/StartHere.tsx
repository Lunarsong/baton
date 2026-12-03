// Start here (R464, R469; d15c): the one item that stands out, above the
// rows in both groupings: its row as its section lists it, its one button,
// and why it stands out ("high urgency · blocks PA-6 · impl-1 waits on it").
// needs.get sends no start when nothing stands out, and then there is no card.
import { arcApprovalState, arcRowHref } from '../../lib/arcNeeds'
import { owedId, rowHref } from '../../lib/needs'
import { openKind } from '../../lib/needsOpen'
import { startVerb, startWhy, type NeedsStart } from '../../lib/needsGroup'
import { Button, ButtonLink } from '../../ui/Button'
import { useInPlace } from './inPlace'
import type { WhoKind } from '../../ui/Who'
import { OwedRowView } from './rows'
import s from './Needs.module.css'

export function StartHere({ start, now, kindOf, fresh, onChanged }: { start: NeedsStart; now: number; kindOf: (h: string) => WhoKind; fresh?: boolean; onChanged: (said?: string) => void }) {
  const r = start.row
  // The button opens what the row opens: an arc's plan or outcome its page.
  const href = arcRowHref(r, arcApprovalState(r)) ?? rowHref(r)
  // Its row opens in place, as every row does (R471): the button opens it
  // there, and gives way to the open item; once sent, the card is hidden.
  const ip = useInPlace()
  const id = owedId(r)
  const inPlace = !!ip && !!openKind(r)
  // A sent row stays mounted, hidden, while its send can be undone.
  const gone = inPlace && ip.leaving.has(id)
  return (
    <section hidden={gone || undefined} className={s.start} aria-labelledby="needs-start-name" data-testid="needs-start" data-why={start.why}>
      <h2 className={s.startName} id="needs-start-name">
        Start here
      </h2>
      <ul className={s.rows} aria-label="The item to start with">
        {/* Marked new as a section's row is, when it has just arrived. */}
        <OwedRowView r={r} now={now} kindOf={kindOf} fresh={fresh} onChanged={onChanged} testid="needs-start-row" />
      </ul>
      <p className={s.startGo}>
        {!inPlace ? (
          <ButtonLink variant="primary" to={href} data-testid="needs-start-go">
            {startVerb(r)}
          </ButtonLink>
        ) : ip.open !== id ? (
          <Button variant="primary" aria-controls={`needs-open-${id}`} aria-expanded={false} onClick={() => ip.toggle(id)} data-testid="needs-start-go">
            {startVerb(r)}
          </Button>
        ) : null}
        <span data-testid="needs-start-why">{startWhy(start, now).join(' · ')}</span>
      </p>
    </section>
  )
}
