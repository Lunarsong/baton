// New ticket's Similar tickets (R425, option B; design-work find, 1280-new-B
// and 390-new-B): while a person writes, ticket.similar on the draft, asked
// once they pause. At desktop widths the rows sit in a column beside the form
// that stays in view; below them, one line under the title opens to the rows.
// Each row has Open (a new tab, so the draft stays), Add my report to it (a
// ticket only: an arc or a design document never takes one, R414; it clears
// when its row leaves, R439) and Related. Nothing blocks: people are never
// refused (R413).
import { useEffect, useRef, useState } from 'react'
import { api, call } from '../api/client'
import { SimilarList } from '../components/SimilarList'
import { Check, Search } from '../icons'
import { lineWords, shownRows, type ShownRow, type SimilarConfig } from '../lib/similar'
import { Button, ButtonLink } from '../ui/Button'
import { Disclosure } from '../ui/Disclosure'
import { Panel } from '../ui/Panel'
import s from './NewTicketSimilar.module.css'

/** How long the person pauses before the draft is asked about, in ms. */
export const SIMILAR_WAIT = 400
/** The rows New ticket shows, at most (plan section 9). */
const ROWS = 5

/**
 * The shown rows for a draft, asked SIMILAR_WAIT after its last change. A
 * failed ask keeps what was shown: the panel never stands in the way.
 */
export function useDraftSimilar(ws: string, text: string, on: boolean, cfg?: SimilarConfig): ShownRow[] {
  const [rows, setRows] = useState<ShownRow[]>([])
  const asked = useRef(0)
  const strong = cfg?.strong
  const possible = cfg?.possible
  useEffect(() => {
    const n = ++asked.current
    if (!on) {
      setRows([])
      return
    }
    const t = setTimeout(() => {
      call(() => api.POST('/v1/workspaces/{ws}/similar', { params: { path: { ws } }, body: { text, limit: ROWS } })).then(
        (r) => {
          if (n === asked.current) setRows(shownRows(r.rows, { strong, possible }, ROWS))
        },
        () => {},
      )
    }, SIMILAR_WAIT)
    return () => clearTimeout(t)
  }, [ws, text, on, strong, possible])
  return rows
}

export interface DraftSimilarProps {
  rows: readonly ShownRow[]
  /** The ticket the person's report goes to instead of a new one. */
  addTo?: string
  /** The tickets the new one is filed as related to. */
  related: readonly string[]
  onAddTo: (key: string | undefined) => void
  onRelate: (key: string) => void
}

function Actions({ r, p }: { r: ShownRow; p: DraftSimilarProps }) {
  const adding = p.addTo === r.key
  const related = p.related.includes(r.key)
  return (
    <>
      <ButtonLink size="sm" to={`/t/${r.key}`} target="_blank" rel="noopener" aria-label={`Open ${r.key} in a new tab`}>
        Open
      </ButtonLink>
      {r.kind === 'ticket' && (
        <Button size="sm" aria-pressed={adding} icon={adding ? <Check size={14} /> : undefined} onClick={() => p.onAddTo(adding ? undefined : r.key)} data-testid="similar-add">
          Add my report to it
        </Button>
      )}
      <Button size="sm" variant="ghost" aria-pressed={related} icon={related ? <Check size={14} /> : undefined} onClick={() => p.onRelate(r.key)} data-testid="similar-related">
        Related
      </Button>
    </>
  )
}

/** The column's panel beside the form, at desktop widths. */
export function SimilarPanel(p: DraftSimilarProps) {
  return (
    <Panel title="Similar tickets" icon={<Search size={16} />} count={p.rows.length} testid="similar-panel">
      <SimilarList rows={p.rows} newTab actions={(r) => <Actions r={r} p={p} />} />
    </Panel>
  )
}

/** One line under the title, below desktop widths: "3 similar tickets · 2 strong matches". */
export function SimilarLine(p: DraftSimilarProps) {
  const [head, ...tail] = lineWords(p.rows).split(' · ')
  return (
    <Disclosure
      compact
      className={s.line}
      testid="similar-line"
      summary={
        <span className={s.words}>
          <Search size={14} />
          <b>{head}</b>
          {/* Read as words; the flex gap draws the space. */}
          {tail.length > 0 && ' '}
          {tail.length > 0 &&<span className={s.muted}>· {tail.join(' · ')}</span>}
        </span>
      }
    >
      <SimilarList rows={p.rows} newTab actions={(r) => <Actions r={r} p={p} />} />
    </Disclosure>
  )
}
