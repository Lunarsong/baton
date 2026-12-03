import { Grid } from '../icons'
import { cx } from '../lib/cx'
import s from './WorkspaceTile.module.css'

/**
 * A workspace's tile, as the blend draws it (.ws-tile; R121b): its key on
 * the palette's tile square, or, for every workspace at once, a quiet
 * square with a grid. sm is the 18-pixel tile (a workspace chip on Team's
 * "Workspaces and access", the account page's previews).
 * The words beside it usually name the workspace, so the tile is hidden
 * from screen readers; spoken keeps its key for them where nothing else
 * says it.
 */
export function WorkspaceTile({ ws, all, quiet, size, spoken, className }: { ws?: string; all?: boolean; quiet?: boolean; size?: 'sm'; spoken?: boolean; className?: string }) {
  return (
    <span className={cx(s.tile, (all || !ws) && s.all, quiet && s.quiet, size === 'sm' && s.sm, className)} aria-hidden={spoken && ws ? undefined : 'true'} data-ws={ws}>
      {all || !ws ? <Grid size={14} /> : ws}
    </span>
  )
}
