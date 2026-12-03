// The arc page's Design row (R360; arc-shaping.html, arc-building.html and
// arc-checking.html draw it as the Approach panel's last row): the last row
// of the panel each phase shows, the summary in Shaping and Plan review and
// the brief in Building and Checking. It names each design document about
// the arc (doc.list's arc) by title, linked to it, with who wrote it, its
// open comments and its Needs updating count when it has one. doc.list gives
// no section count, so the design's "5 sections" and Show its sections are
// left out (the plan's fourth cut line). With no documents there is no row.
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { Note, Warning } from '../../icons'
import { designDocWords, docHref, docPages, updateWords } from '../../lib/docs'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Button } from '../../ui/Button'
import s from './ArcPage.module.css'

/** The arc's design documents, every page of doc.list about the arc. */
export function useArcDocs(ws: string, arc: string) {
  return useApi(`doc.list:arc:${ws}:${arc}`, () => docPages((cursor) => call(() => api.GET('/v1/workspaces/{ws}/docs', { params: { path: { ws }, query: { arc, cursor } } }))))
}

/** The Design row, as one of the panel's dl rows; nothing while the arc has no design documents. A failed read says so, with Try again, as Linked here does. */
export function ArcDesignRow({ ws, arc }: { ws: string; arc: string }) {
  const read = useArcDocs(ws, arc)
  const docs = read.data?.docs ?? []
  if (read.error)
    return (
      <div data-testid="arc-design-row">
        <dt>Design</dt>
        <dd>
          <ProblemNotice
            error={read.error}
            title="This project’s design documents could not be read."
            showDetail={false}
            action={
              <Button size="sm" onClick={() => void read.reload()}>
                Try again
              </Button>
            }
          />
        </dd>
      </div>
    )
  if (!docs.length) return null
  return (
    <div data-testid="arc-design-row">
      <dt>Design</dt>
      <dd>
        {docs.map((d) => {
          const upd = updateWords(d.sections_needing_update)
          return (
            <span key={d.key} className={s.designFile} data-testid="arc-design-doc" data-doc={d.key}>
              <Link to={docHref(ws, d.key)}>
                <Note size={14} />
                {d.title}
              </Link>
              <span className={s.designBy} data-testid="arc-design-by">
                {designDocWords(d)}
              </span>
              {upd && (
                <span className={s.designUpd} data-testid="arc-design-update">
                  <Warning size={14} />
                  {upd}
                </span>
              )}
            </span>
          )
        })}
      </dd>
    </div>
  )
}
