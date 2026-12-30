// What is new on a project since its reader last looked (BAT-82): one line near the top of its page, there for one visit,
// since opening the page is a look. Show goes to where the new part begins in its Activity.
import { Fragment, useEffect, useLayoutEffect, useState } from 'react'
import type { components } from '../../api/schema'
import type { EntryRow, MemberView } from '../../api/types'
import { arcNews } from '../../lib/arcNews'
import type { Turn } from '../../lib/arcStory'
import { authorOf } from '../../lib/entries'
import { atDayClock } from '../../lib/format'
import { Button } from '../../ui/Button'
import { Panel } from '../../ui/Panel'
import { useArcChildren } from './ArcPage'
import s from './ArcNews.module.css'

type SinceSeen = components['schemas']['ArcSinceSeen']

interface Read {
  ws: string | undefined
  key: string
  /** When the page began showing the project (useShownSince): one line a visit. */
  visit: number
  /** What the look before this visit's says (useArcLook); none on a first visit. */
  since: SinceSeen | undefined
  /** The project's turns, and the first event its history is read from while that is not its beginning. */
  turns: readonly Turn[] | undefined
  begins: number | undefined
  entries: { rows: readonly EntryRow[]; more: boolean } | undefined
  me: string
  /** None until they are read: they say whole whom an entry's row cuts. */
  members: readonly MemberView[] | undefined
}

/**
 * The line's parts; none until all they are told from is read, and none when nothing is new. They stay as they are for
 * the visit: what comes while the page is open is in Activity. onDraw runs right before the line is drawn.
 */
export function useArcNews({ ws, key, visit, since, turns, begins, entries, me, members }: Read, onDraw: () => void): string[] | undefined {
  const kids = useArcChildren(ws, key)
  const [told, setTold] = useState<{ key: string; visit: number; parts?: string[] }>()
  const done = told?.key === key && told.visit === visit
  useEffect(() => {
    if (done || !since || !turns || !kids.data || kids.loading || !entries || !members) return
    const parts = arcNews({ me, since, turns, cut: begins !== undefined && begins > since.since_seq, kids: kids.data, entries: entries.rows, more: entries.more, writer: (r) => authorOf(r, members) }, Date.now())
    if (parts) onDraw()
    setTold({ key, visit, parts })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [done, key, visit, since, turns, begins, kids.data, kids.loading, entries, me, members])
  return done ? told.parts : undefined
}

/** The line. onDrawn runs once it stands in the page, before the browser shows it. */
export function ArcNews({ parts, since, now, onShow, onDrawn }: { parts: readonly string[]; since: number; now: number; onShow: () => void; onDrawn: () => void }) {
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useLayoutEffect(() => onDrawn(), [])
  return (
    <Panel label="New since you looked" testid="arc-news">
      <div className={s.line}>
        <b>Since you looked {atDayClock(since, now)}</b>
        <span className={s.words}>
          {parts.map((x, i) => (
            <Fragment key={x}>
              <span className={s.part}>
                {i === 0 ? x.charAt(0).toUpperCase() + x.slice(1) : x}
                {i < parts.length - 1 && ' ·'}
              </span>{' '}
            </Fragment>
          ))}
        </span>
        <Button size="sm" onClick={onShow} aria-label="Show what is new">
          Show
        </Button>
      </div>
    </Panel>
  )
}
