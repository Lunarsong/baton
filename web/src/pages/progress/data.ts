// What the Progress page reads (BAT-66): progress.get, a day and a part of
// it to a key, whether the board has projects at all, and the feed that
// reads a day again when a ticket is finished or reopened.
import { useEffect, useRef } from 'react'
import { ApiError, api, call } from '../../api/client'
import { useConfig } from '../../api/queries'
import type { FeedEvent } from '../../api/types'
import { TRUST_JUST_READ, TRUST_UNHEARD, useApi } from '../../api/useApi'
import { stopOnPageHide, watchNetwork } from '../../lib/feed'
import { ListFeed } from '../../lib/listFeed'
import { dayBounds, readOn, type ProgressPage } from '../../lib/progress'
import { openEventStream, readEventList } from '../../lib/stream'

export interface PartQuery {
  /** Only this project, or none: the tickets in no project. */
  arc?: string
  part?: 'rows' | 'technical'
  order?: 'pictures' | 'project'
}

/** Every read of one day starts with this key, so a day is read again alone. */
export const dayKey = (ws: string, day: number) => `progress.get:${ws}:${day}`

/** One part of a day up to want rows, reading on past an answer cut short; null reads nothing. While a longer or another order's read is on its way the one before it stays. */
export function useDayPart(ws: string, day: number, q: PartQuery, want: number | null) {
  const { arc, part = 'rows', order = 'pictures' } = q
  const read = useApi(
    want === null ? null : `${dayKey(ws, day)}:${part}:${order}:${arc ?? ''}:${want}`,
    async () => ({
      ...(await readOn((limit, cursor) => call(() => api.GET('/v1/workspaces/{ws}/progress', { params: { path: { ws }, query: { ...dayBounds(day), arc, part, order, limit, cursor } } })), want!)),
      order,
    }),
    { trust: TRUST_JUST_READ },
  )
  const kept = useRef<(ProgressPage & { order: string }) | undefined>(undefined)
  if (want === null) kept.current = undefined
  else if (read.data) kept.current = read.data
  return { ...read, data: kept.current, loading: want !== null && read.loading }
}

/** Whether the board has a project at all: one ticket of its project type, whatever its state, so the answer holds still as days load. */
export function useHasProjects(ws: string): boolean | undefined {
  const cfg = useConfig(ws).data
  const type = cfg && (cfg.config.arc_type || 'arc')
  const one = useApi(type ? `ticket.list:${ws}:one:${type}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { type: type!, limit: 1 } } })), { trust: TRUST_UNHEARD })
  return one.data ? (one.data.tickets ?? []).length > 0 : undefined
}

/** The tickets' events, whole: a move's payload says from where to where. */
const MOVES = { limit: 500, types: ['ticket.*'], full: true }

/** The page's live feed, as the board's: one stream from the first day's sequence number, its events gathered for a second; after a reset, onReset. */
export function useProgressFeed(ws: string, asOf: number | undefined, onEvents: (es: FeedEvent[]) => void, onReset: () => void): void {
  const to = useRef({ onEvents, onReset })
  to.current = { onEvents, onReset }
  useEffect(() => {
    if (asOf === undefined) return
    let timer: ReturnType<typeof setTimeout> | undefined
    let news: FeedEvent[] = []
    const f = new ListFeed({
      after: `${ws}:${asOf}`,
      ws,
      read: (after, signal, short) => readEventList(after, short, MOVES, signal),
      open: (after, resume, signal) => openEventStream(after, resume, MOVES, signal),
      onEvents: (all: FeedEvent[]) => {
        news.push(...all.filter((e) => e.workspace === ws))
        if (!news.length || timer) return
        timer = setTimeout(() => {
          timer = undefined
          const es = news
          news = []
          to.current.onEvents(es)
        }, 1000)
      },
      onReset: () => to.current.onReset(),
      fatal: (e) => e instanceof ApiError && [401, 403, 404].includes(e.status),
    })
    void f.run()
    const unlisten = stopOnPageHide(f)
    const unwatch = watchNetwork(f)
    return () => {
      unlisten()
      unwatch()
      f.stop()
      clearTimeout(timer)
    }
    // The feed starts once per workspace, at the first read's sequence number.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ws, asOf === undefined])
}
