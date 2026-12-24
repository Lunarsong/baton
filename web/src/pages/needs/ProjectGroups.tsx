// The Dashboard by project (R464, d15c): each project's name (21px/800), its key,
// how many of its items wait on you and Open the project, then its rows,
// each with its kind in small capitals over its title. Projects come in the
// order of their first row, Start here's project first; an effort's rows go
// under its parent, the effort named on the row; rows in no project come
// last, under "Not in a project". Rows past each section's first page wait
// behind one Show n more, which reads them in place.
import { useId, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { needsSection, type NeedsQuery } from '../../api/queries'
import type { CheckRow, EnrolmentRequestRow, EnrolmentRequestView, NeedsSection, OwedRow } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { ArrowRight, ChevronDown } from '../../icons'
import { GROUPED, groupByProject, type ArcBrief, type GroupRow, type NeedsStart } from '../../lib/needsGroup'
import { Button } from '../../ui/Button'
import { Count } from '../../ui/Count'
import type { WhoKind } from '../../ui/Who'
import { useInPlace } from './inPlace'
import { CheckRowView, NeedsRowLines, OwedRowView } from './rows'
import s from './Needs.module.css'

interface RowProps {
  now: number
  kindOf: (h: string) => WhoKind
  requestOf: (id: string | undefined) => EnrolmentRequestRow | undefined
  wholeOf: (id: string | undefined) => EnrolmentRequestView | undefined
  fresh: ReadonlySet<string>
  onChanged: (said?: string) => void
}

export function ProjectGroups({ sections, arcs, start, q, ...row }: RowProps & { sections: readonly NeedsSection[]; arcs: ReadonlyMap<string, ArcBrief>; start?: NeedsStart; q: NeedsQuery }) {
  // Every page of the sections that have more, once Show more read them.
  const [rest, setRest] = useState<NeedsSection[]>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const all = rest ?? sections
  const { projects, loose } = useMemo(() => groupByProject(all, arcs, start), [all, arcs, start])
  const more = rest ? 0 : sections.filter((sec) => GROUPED.includes(sec.section as never)).reduce((n, sec) => n + sec.more, 0)
  const lines = useMemo(() => ({ arcs, group: 'project' as const }), [arcs])

  async function showMore() {
    setBusy(true)
    setError(undefined)
    try {
      const read = await Promise.all(
        sections.map(async (sec) => {
          if (!sec.more || sec.section === 'news' || !GROUPED.includes(sec.section as never)) return sec
          const got: { rows: OwedRow[]; checks: CheckRow[] } = { rows: [], checks: [] }
          let cursor: string | undefined
          for (let i = 0; i < 10; i++) {
            const page = await needsSection({ ...q, section: sec.section, limit: 50, cursor })
            got.rows.push(...(page?.rows ?? []))
            got.checks.push(...(page?.checks ?? []))
            cursor = page?.next_cursor
            if (!cursor) break
          }
          return { ...sec, ...got, more: 0 }
        }),
      )
      setRest(read)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  return (
    <NeedsRowLines.Provider value={lines}>
      {projects.map((g) => (
        <Group key={g.key} name={g.title} arc={g.key} rows={g.rows} {...row} />
      ))}
      {loose.length > 0 && <Group name="Not in a project" rows={loose} {...row} />}
      <ProblemNotice error={error} />
      {more > 0 && (
        <p className={s.foot}>
          <Button variant="link" size="sm" busy={busy} icon={<ChevronDown size={14} />} onClick={() => void showMore()} data-testid="needs-more">
            Show {more} more
          </Button>
        </p>
      )}
    </NeedsRowLines.Provider>
  )
}

/** One project's group: its head, then its rows, each drawn as its section draws it. */
function Group({ name, arc, rows, now, kindOf, requestOf, wholeOf, fresh, onChanged }: RowProps & { name: string; arc?: string; rows: GroupRow[] }) {
  const id = useId()
  // A held row is off the list (R471): not counted, and a group of nothing else is out of sight with it.
  const ip = useInPlace()
  const n = rows.filter((g) => !ip?.leaving.has(g.id)).length
  return (
    <section hidden={n === 0 || undefined} className={s.project} aria-labelledby={id} data-testid="needs-project" data-arc={arc ?? ''} data-count={n}>
      <div className={s.projectHead}>
        <h2 className={s.projectName} id={id} aria-label={`${name}, ${n}`}>
          {name}
        </h2>
        {arc && <span className={s.key}>{arc}</span>}
        <Count n={n} tone="waiting" aria-hidden="true" />
        {arc && (
          <Link to={`/t/${arc}`} className={s.end} data-testid="needs-project-open">
            Open the project
            <ArrowRight size={14} />
          </Link>
        )}
      </div>
      <div className={s.panel}>
        <ul className={s.rows} aria-label={name}>
          {rows.map((g) =>
            g.owed ? (
              <OwedRowView key={g.id} r={g.owed} now={now} fresh={fresh.has(g.id)} kindOf={kindOf} onChanged={onChanged} request={g.owed.kind === 'enrolment_request' ? requestOf(g.owed.object) : undefined} requestWhole={g.owed.kind === 'enrolment_request' ? wholeOf(g.owed.object) : undefined} />
            ) : (
              g.check && <CheckRowView key={g.id} r={g.check} now={now} fresh={fresh.has(`${g.check.source}:${g.check.id}`)} onChanged={onChanged} />
            ),
          )}
        </ul>
      </div>
    </section>
  )
}
