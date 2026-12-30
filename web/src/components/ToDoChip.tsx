// "1 to do": what is still to do on a ticket that was approved and is not
// closed, its open items (BAT-187; board-b.png). The board's card, the
// ticket page and the board's panel draw it alike.
import { Badge } from '../ui/Badge'
import s from './ToDoChip.module.css'

export function ToDoChip({ n, testid }: { n: number | undefined; testid: string }) {
  if (!n) return null
  return (
    <Badge tone="warning" className={s.chip} title={`Approved, with ${n} open ${n === 1 ? 'item' : 'items'} to do before it is closed`} testid={testid}>
      {n} to do
    </Badge>
  )
}
