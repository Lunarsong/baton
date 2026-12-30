// What happened to a project, between the entries of its Activity (BAT-82): one quiet line for each turn (arcTurns),
// from what its page reads anyway.
import { useMemo, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { components } from '../../api/schema'
import type { FeedEvent } from '../../api/types'
import { arcTurns, cutSaid, EARLIER, type Turn } from '../../lib/arcStory'
import { ago, dateTime, shortDate } from '../../lib/format'
import { Button } from '../../ui/Button'
import { useArcChildren, useArcItems } from './ArcPage'
import s from './ArcMoves.module.css'

export interface Move {
  id: string
  at: number
  /** Who did it; none when several did. */
  by?: string
  /** Later than the reader's last look. */
  fresh?: boolean
  draw: (whole: boolean, onWhole: () => void) => ReactNode
}

/** The project's history as its page read it (useHistory): earlier reads further back, and is there only when it is not read to its beginning. */
interface Told {
  turns: readonly FeedEvent[]
  earlier?: () => void
  going?: 'busy' | 'failed'
}

/**
 * The project's moves for its stream; none without a workspace, for a ticket that is no project, and until all they are
 * told from is read. A history that is not read to its beginning has a first line that says so and reads on. since is the
 * reader's last look; the turns are given back too, for what is new since (useArcNews).
 */
export function useArcMoves(ws: string | undefined, key: string, state: string | undefined, wf: components['schemas']['Workflow'] | undefined, { turns: events, earlier, going }: Told, now: number, since?: components['schemas']['ArcSinceSeen']): { moves?: Move[]; turns?: Turn[] } {
  const kids = useArcChildren(ws, key).data
  const plan = useArcItems(ws && key)
  const items = plan.data?.items ?? (plan.data || plan.error ? NO_ITEMS : undefined)
  const cut = !!earlier
  const seq = since?.since_seq
  const at = since?.since_at
  const turns = useMemo(
    () => (ws && wf && kids && items && events.length > 0 ? arcTurns(key, wf, events, kids, { state, cut, steps: new Map(items.map((i) => [i.id, i.text])), since: seq === undefined || at === undefined ? undefined : { seq, at } }) : undefined),
    [ws, wf, kids, items, events, key, state, cut, seq, at],
  )
  const moves = turns?.map((turn): Move => ({ id: turn.id, at: turn.at, by: turn.by, fresh: turn.fresh, draw: (whole, onWhole) => <MoveLine turn={turn} now={now} whole={whole} onWhole={onWhole} /> }))
  const from = events[0]?.at
  if (moves && earlier && from !== undefined) moves.unshift({ id: EARLIER, at: from, draw: () => <EarlierLine from={from} now={now} going={going} onMore={earlier} /> })
  return { moves, turns }
}

const NO_ITEMS: components['schemas']['ItemRow'][] = []

/** Where a story begins that is not read whole, and the way further back. */
function EarlierLine({ from, now, going, onMore }: { from: number; now: number; going?: 'busy' | 'failed'; onMore: () => void }) {
  return (
    <p className={s.move}>
      <span className={s.words}>
        {going === 'failed' ? 'Earlier changes could not be read.' : `Changes before ${shortDate(from, now)} are not shown.`}{' '}
        <Button variant="link" size="sm" onClick={onMore} aria-busy={going === 'busy'}>
          {going === 'busy' ? 'Reading earlier changes…' : going === 'failed' ? 'Try again' : 'Show earlier changes'}
        </Button>
      </span>
    </p>
  )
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
            <Link key={i} to={`/t/${x.ticket}`} title={x.title || undefined}>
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
