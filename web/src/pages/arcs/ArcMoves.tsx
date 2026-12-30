// What happened to a project, between the entries of its Activity (BAT-82): one quiet line for each turn (arcTurns),
// from what its page reads anyway.
import { useMemo, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { components } from '../../api/schema'
import type { FeedEvent } from '../../api/types'
import { arcTurns, cutSaid, type Turn } from '../../lib/arcStory'
import { ago, dateTime } from '../../lib/format'
import { Button } from '../../ui/Button'
import { useArcChildren } from './ArcPage'
import s from './ArcMoves.module.css'

export interface Move {
  id: string
  at: number
  draw: (whole: boolean, onWhole: () => void) => ReactNode
}

/** The project's moves for its stream; none without a workspace, for a ticket that is no project, and until all they are told from is read. */
export function useArcMoves(ws: string | undefined, key: string, wf: components['schemas']['Workflow'] | undefined, events: readonly FeedEvent[], now: number): Move[] | undefined {
  const kids = useArcChildren(ws, key).data
  const turns = useMemo(() => (ws && wf && kids && events.length > 0 ? arcTurns(key, wf, events, kids) : undefined), [ws, wf, kids, events, key])
  return turns?.map((turn) => ({ id: turn.id, at: turn.at, draw: (whole, onWhole) => <MoveLine turn={turn} now={now} whole={whole} onWhole={onWhole} /> }))
}

/** One turn: who did what, the reason in its writer's words, and when. A long reason is cut, and opens in place. */
function MoveLine({ turn, now, whole, onWhole }: { turn: Turn; now: number; whole: boolean; onWhole: () => void }) {
  const cut = turn.said === undefined ? undefined : cutSaid(turn.said)
  return (
    <p className={s.move}>
      <span className={s.words}>
        {turn.parts.map((x, i) =>
          typeof x === 'string' ? (
            x
          ) : 'by' in x ? (
            <b key={i}>{x.by}</b>
          ) : (
            <Link key={i} to={`/t/${x.ticket}`} title={x.title}>
              {x.ticket}
            </Link>
          ),
        )}
        {turn.said !== undefined && (
          <>
            : <span className={s.said}>“{cut && !whole ? cut : turn.said}”</span>
            {cut && (
              <>
                {' '}
                <Button variant="link" size="sm" onClick={onWhole} aria-expanded={whole}>
                  {whole ? 'Show less' : 'Show all'}
                </Button>
              </>
            )}
          </>
        )}
      </span>
      <time className={s.when} dateTime={new Date(turn.at).toISOString()} title={turn.by && !turn.parts.some((x) => typeof x !== 'string' && 'by' in x) ? `${dateTime(turn.at)}, by ${turn.by}` : dateTime(turn.at)}>
        {ago(turn.at, now)}
      </time>
    </p>
  )
}
