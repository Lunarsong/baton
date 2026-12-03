// The ticket page's Similar section (R425, option B; design-work find,
// 1280-block-B and 390-block-B): in the main column under the description,
// and on a phone straight after the summary. ticket.similar for the ticket,
// read again when its title, labels or signals change, never for a move or
// a claim, which change none of what the ranking reads; its possible and
// stronger rows, less
// a pair someone dismissed (a pair judged distinct stays, marked with who
// said so: R439), each with Open and, for a writer, Not related
// (similar.dismiss), which stops suggesting the pair. Arcs and design
// documents are marked by their kind (R414). Its head has Mark as duplicate
// of… for a writer, which opens the merge dialog with the rows' tickets
// (Merge.tsx). On an open ticket the section shows once read, so any open
// ticket can be merged: with no row to show it reads None found (R453). A
// closed ticket's is not drawn without rows.
import { useState } from 'react'
import { api, ApiError, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { SimilarList } from '../../components/SimilarList'
import { problemOf } from '../../components/ProblemNotice'
import { Search } from '../../icons'
import { problemText } from '../../lib/problem'
import { shownRows, type ShownRow, type SimilarConfig } from '../../lib/similar'
import { Button, ButtonLink } from '../../ui/Button'
import { Panel } from '../../ui/Panel'
import { useToast } from '../../ui/Toast'
import { MergeDialog } from './Merge'
import s from './SimilarSection.module.css'

/** The read's key, by ticket and what the ranking reads of it. */
export const similarKey = (ticket: string, ranks: string) => `similar:${ticket}:${ranks}`

/** What the ranking reads of a ticket that its version can carry: its title, labels and signals, with their counts. */
export const ranksOf = (t: { title: string; labels: string[] | null; signals?: unknown; signal_counts?: unknown }) =>
  JSON.stringify([t.title, t.labels ?? [], t.signals ?? null, t.signal_counts ?? null])

export interface SimilarSectionProps {
  ticket: string
  ws: string
  /** The ticket's version, which a merge sends. */
  version: number
  /** ranksOf the ticket: a change reads the ranking again. */
  ranks: string
  cfg?: SimilarConfig
  canWrite: boolean
  /** An admin of ws: a merge refused for want of the duplicate state offers Config. */
  admin?: boolean
  /**
   * The ticket was merged: the page reads it again. Given only for an open
   * ticket, whose section shows with no rows too; Mark as duplicate of…
   * shows with it.
   */
  onMerged?: () => void
}

export function SimilarSection({ ticket, ws, version, ranks, cfg, canWrite, admin, onMerged }: SimilarSectionProps) {
  const read = useApi(similarKey(ticket, ranks), () => call(() => api.POST('/v1/workspaces/{ws}/similar', { params: { path: { ws } }, body: { for: ticket, limit: 10 } })))
  const toast = useToast()
  const [gone, setGone] = useState<readonly string[]>([])
  const [busy, setBusy] = useState<string>()
  const [merging, setMerging] = useState(false)
  const rows = shownRows(
    read.data?.rows?.filter((r) => !gone.includes(r.key)),
    cfg,
  )
  // An open ticket's head, once the ranking is read; a closed one's only with rows.
  if (!rows.length && !(onMerged && read.data)) return null

  async function notRelated(r: ShownRow) {
    setBusy(r.key)
    try {
      await call(() => api.POST('/v1/tickets/{key}/similar/dismiss', { params: { path: { key: ticket } }, body: { other: r.key } }))
      setGone((g) => [...g, r.key])
      toast(`${r.key} won’t be suggested with ${ticket} again.`, 'success')
    } catch (e) {
      toast(e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail, 'error')
    } finally {
      setBusy(undefined)
    }
  }

  const merge =
    canWrite && onMerged ? (
      <Button size="sm" onClick={() => setMerging(true)} data-testid="similar-merge">
        Mark as duplicate of…
      </Button>
    ) : undefined

  return (
    <Panel title="Similar" icon={<Search size={16} />} count={rows.length} action={merge} testid="similar-section">
      {merging && onMerged && (
        <MergeDialog
          ticket={ticket}
          version={version}
          ws={ws}
          rows={rows}
          admin={admin}
          onDone={() => {
            setMerging(false)
            onMerged()
          }}
          onClose={() => setMerging(false)}
        />
      )}
      {rows.length ? (
        <SimilarList
          rows={rows}
          actions={(r) => (
            <>
              <ButtonLink size="sm" to={`/t/${r.key}`}>
                Open
              </ButtonLink>
              {canWrite && (
                <Button size="sm" variant="ghost" busy={busy === r.key} onClick={() => void notRelated(r)} data-testid="similar-not-related">
                  Not related
                </Button>
              )}
            </>
          )}
        />
      ) : (
        <p className={s.none} data-testid="similar-none">
          None found
        </p>
      )}
    </Panel>
  )
}
