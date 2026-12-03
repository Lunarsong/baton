// A workspace and someone's place in it, as team.html's .ws-chip draws it
// (R121b): the workspace's tile, then a word ("admin", "implementer",
// "requested").
// The tile's key is read to a screen reader, so the chip says "PA admin";
// with no word, it is the tile alone.
import { cx } from '../../lib/cx'
import { WorkspaceTile } from '../../ui/WorkspaceTile'
import s from './Chip.module.css'

export function WorkspaceChip({ ws, text, title, className }: { ws: string; text?: string; title?: string; className?: string }) {
  // With no word, the tile alone, on no frame.
  if (!text) return <WorkspaceTile ws={ws} size="sm" spoken className={className} />
  return (
    <span className={cx(s.chip, className)} title={title} data-ws={ws}>
      <WorkspaceTile ws={ws} size="sm" spoken />
      {text && (
        <span className={s.text}>
          <span className="sr-only"> </span>
          {text}
        </span>
      )}
    </span>
  )
}
