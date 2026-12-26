// Progress (BAT-66; DECIDED: BAT-D126 to D128): what was built in a
// workspace, newest day first, with its pictures. A day is one card. A
// ticket has a row when a person approved it or a picture shows its result;
// the rest are technical, one line that counts them by project until Show
// opens their titles. Group by project, off at first and kept in this
// browser for each workspace, puts a slim tinted header over each project's
// part of the card, In no project last and plain. A day is one read of six
// rows; whatever else it holds is read when it is asked for. With ?arc= it
// is one project's.
import { useCallback, useEffect, useId, useRef, useState, type ReactNode, type RefObject } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { useConfig } from '../api/queries'
import { invalidate } from '../api/useApi'
import type { FeedEvent } from '../api/types'
import { Markdown } from '../components/Markdown'
import { Page, useWorkspaceLabel } from '../components/Page'
import { altFromName, pictureOf } from '../lib/attachments'
import { cx } from '../lib/cx'
import { plural } from '../lib/format'
import { useNow, useStored } from '../lib/hooks'
import { DAY_ROWS, dayGroups, dayName, daysShown, daysToReread, dayStart, doneStates, foldWords, otherGroups, passedWords, shortTitle, technicalWords, TITLES, type DayGroup, type DayRead, type ProgressPage as DayPage, type ProgressRow } from '../lib/progress'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { ImageViewer } from '../ui/ImageViewer'
import { Key } from '../ui/Key'
import { PictureStrip } from '../ui/PictureStrip'
import { Skeleton } from '../ui/Skeleton'
import { dayKey, useDayPart, useHasProjects, useProgressFeed } from './progress/data'
import s from './Progress.module.css'

/** A project's key as ?arc= takes it; anything else shows every project. */
const ARC = /^(none|[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17})$/

export function ProgressPage() {
  const { ws = '' } = useParams()
  const [params] = useSearchParams()
  const arc = params.get('arc') ?? ''
  const only = ARC.test(arc) ? arc : undefined
  // One page a workspace and a project: the switch, and what is open, are its own.
  return <WorkspaceProgress key={`${ws} ${only ?? ''}`} ws={ws} arc={only} />
}

function WorkspaceProgress({ ws, arc }: { ws: string; arc?: string }) {
  const name = useWorkspaceLabel(ws)
  const today = dayStart(useNow(60_000))
  const cfg = useConfig(ws).data
  const hasProjects = useHasProjects(ws)
  const [stored, setStored] = useStored<'on' | 'off'>(`baton.progress.byProject:${ws}`, 'off', ['on', 'off'])
  const grouped = !arc && stored === 'on' && hasProjects !== false
  const [reads, setReads] = useState<ReadonlyMap<number, DayRead & { asOf: number; title?: string }>>(new Map())
  const [loads, setLoads] = useState(1)
  const { days, reading, next } = daysShown(today, reads, loads)
  const list = useRef<HTMLDivElement>(null)

  const onRead = useCallback(
    (day: number, d: DayPage) =>
      setReads((m) => new Map(m).set(day, { total: d.total, rows: Math.min(DAY_ROWS, d.rows?.length ?? 0), earlier: d.earlier_at, asOf: d.as_of_seq, title: arc && d.projects?.find((p) => p.key === arc)?.title })),
    [arc],
  )

  // A ticket finished or reopened reads its day again, and no other.
  const done = doneStates(cfg?.config.workflow, cfg?.arc_workflow_effective)
  const holds = (day: number, key: string) => !!list.current?.querySelector(`[data-day="${day}"] [data-ticket="${key}"]`)
  const asOf = [...reads.values()][0]?.asOf
  useProgressFeed(
    ws,
    asOf,
    (es: FeedEvent[]) => {
      const again = new Set<number>()
      for (const e of es) {
        const d = e.data as { from?: unknown; to?: unknown } | undefined
        if (!e.type.startsWith('ticket.') || typeof d?.from !== 'string' || typeof d.to !== 'string') continue
        const move = { key: e.tickets?.[0] ?? e.object, at: e.at, into: done.has(d.to), out: done.has(d.from) }
        for (const day of daysToReread(days, move, holds)) again.add(day)
      }
      for (const day of again) invalidate(dayKey(ws, day))
    },
    () => invalidate(`progress.get:${ws}`),
  )

  // Earlier's first new day takes the focus once it is there, unless the reader has moved on.
  const from = useRef<number>(undefined)
  useEffect(() => {
    const day = from.current
    const at = day === undefined ? null : list.current?.querySelector<HTMLElement>(`[data-day="${day}"] h2`)
    if (!at || reading) return
    from.current = undefined
    const on = document.activeElement
    if (!on || on === document.body || on.matches('[data-testid="progress-earlier"]')) at.focus()
  })

  const nothing = !reading && days.every((d) => reads.get(d)?.total === 0)
  const title = [...reads.values()].find((r) => r.title)?.title
  const project = arc === 'none' ? 'no project' : title ? `${arc} ${shortTitle(title)}` : arc
  return (
    <Page title="Progress" docTitle={`Progress · ${name}`} sub={`What was built in ${name}, newest first, with its pictures.`} testid="progress-page">
      <div className={s.topline}>
        {arc ? (
          <p className={s.only} data-testid="progress-only">
            <span>
              Only {arc === 'none' ? 'the tickets in no project' : <Link to={`/t/${arc}`}>{project}</Link>}
            </span>
            <Link to={`/w/${ws}/progress`}>Show every project</Link>
          </p>
        ) : (
          <Link to={`/w/${ws}/arcs`} className={s.where}>
            Where each project stands: Projects
          </Link>
        )}
        {!arc && hasProjects && <Checkbox label="Group by project" checked={grouped} onChange={(e) => setStored(e.target.checked ? 'on' : 'off')} data-testid="progress-by-project" />}
      </div>
      <div className={s.days} ref={list}>
        {days.map((day) => (
          <Day key={day} ws={ws} day={day} arc={arc} grouped={grouped} onRead={onRead} />
        ))}
        {nothing && (
          <EmptyState title="Nothing finished yet" testid="progress-empty">
            A ticket shows here on the day it is done, with the pictures of its result.
          </EmptyState>
        )}
      </div>
      {(next !== undefined || (loads > 1 && reading)) && (
        <div className={s.earlier}>
          <Button
            aria-busy={reading || undefined}
            onClick={() => {
              if (next === undefined) return
              from.current = next
              setLoads(loads + 1)
            }}
            data-testid="progress-earlier"
          >
            Earlier
          </Button>
        </div>
      )}
    </Page>
  )
}

/** One day: its heading and its card. A day that finished nothing draws nothing; its read still names the day before. */
function Day({ ws, day, arc, grouped, onRead }: { ws: string; day: number; arc?: string; grouped: boolean; onRead: (day: number, d: DayPage) => void }) {
  const now = useNow(60_000)
  const id = useId()
  const list = useRef<HTMLUListElement>(null)
  const [want, setWant] = useState(DAY_ROWS)
  const read = useDayPart(ws, day, { arc, order: grouped ? 'project' : 'pictures' }, grouped ? DAY_ROWS : want)
  const d = read.data
  useEffect(() => {
    if (d) onRead(day, d)
  }, [d, day, onRead])
  const rows = d?.rows ?? []
  const willFocus = useFocusNew(list, rows)
  const ask = askFor(want, setWant, read)
  if (!d) return read.error ? <ErrorState error={read.error} what={dayName(day, now)} onRetry={() => void read.reload()} /> : <Skeleton what="what was finished" kind="rows" rows={3} />
  if (d.total === 0) return null
  // The read before a switch stays until the other order's is there, drawn as it was read.
  const byProject = d.order === 'project'
  return (
    <section className={s.day} data-day={day} data-testid="progress-day" aria-labelledby={id}>
      <h2 id={id} className={s.date} tabIndex={-1}>
        {dayName(day, now)} · {d.total} finished
      </h2>
      <ul className={s.card} ref={list}>
        {byProject ? (
          <Projects ws={ws} day={day} d={d} />
        ) : (
          <>
            {rows.map((r) => (
              <Row key={r.key} ws={ws} r={r} project={!arc} />
            ))}
            {d.rows_more > 0 && (
              <More
                n={d.rows_more}
                read={read}
                onMore={() => {
                  willFocus()
                  ask(rows.length + d.rows_more)
                }}
              />
            )}
            {d.technical > 0 && <Technical ws={ws} day={day} arc={arc} n={d.technical} words={arc ? `${technicalWords(d.technical)}, approved by agents` : foldWords(d)} />}
          </>
        )}
      </ul>
    </section>
  )
}

/** A day project by project: those the read names, then the projects past them in one line, then the tickets in no project. */
function Projects({ ws, day, d }: { ws: string; day: number; d: DayPage }) {
  const groups = dayGroups(d)
  const draw = (g: DayGroup) => <Group key={g.key ?? 'none'} ws={ws} day={day} g={g} />
  return (
    <>
      {groups.filter((g) => g.key).map(draw)}
      {d.more_projects && <OtherProjects ws={ws} day={day} d={d} more={d.more_projects} />}
      {groups.filter((g) => !g.key).map(draw)}
    </>
  )
}

/**
 * One project's part of a day under its header. Its rows in the day's read
 * stand under it, with Show more where they stop; with none of its rows in
 * the read, or none at all, the header has Show, which reads it alone.
 */
function Group({ ws, day, g }: { ws: string; day: number; g: DayGroup }) {
  const list = useRef<HTMLUListElement>(null)
  const [open, setOpen] = useState(false)
  const [want, setWant] = useState<number | null>(null)
  const arc = g.key ?? 'none'
  const technicalOnly = g.finished === g.technical
  const folded = !technicalOnly && g.rows.length === 0
  const read = useDayPart(ws, day, { arc, order: 'project' }, technicalOnly ? null : folded ? (open ? (want ?? DAY_ROWS) : null) : want)
  const rows = read.data?.rows ?? g.rows
  const hidden = read.data ? read.data.rows_more : folded ? 0 : g.hidden
  const willFocus = useFocusNew(list, rows)
  const ask = askFor(want, setWant, read)
  const what = g.key ? `of ${g.title || g.key}` : 'in no project'
  const show = (words: string) => <Show open={open} what={`${words} ${what}`} onClick={() => setOpen(!open)} />
  return (
    <li className={cx(s.group, !g.key && s.none)} data-testid="progress-project" data-project={arc}>
      <div className={s.head}>
        <h3 className={s.name}>
          {g.key ? <FolderMark /> : <DashMark />}
          {g.key ? (
            <>
              <Link to={`/t/${g.key}`}>{g.title || g.key}</Link>
              <Key>{g.key}</Key>
            </>
          ) : (
            <span>In no project</span>
          )}
        </h3>
        <span className={s.count}>{technicalOnly ? technicalWords(g.technical) : `${g.finished} finished`}</span>
        {technicalOnly ? show(technicalWords(g.technical)) : folded && show(plural(g.finished, 'ticket'))}
      </div>
      {technicalOnly
        ? open && <Titles ws={ws} day={day} arc={arc} label={`${technicalWords(g.technical)} ${what}`} />
        : (!folded || open) && (
            <ul className={s.rows} ref={list}>
              {rows.map((r) => (
                <Row key={r.key} ws={ws} r={r} />
              ))}
              {folded && !read.data && <Waiting read={read} />}
              {hidden > 0 && (
                <More
                  n={hidden}
                  read={read}
                  onMore={() => {
                    willFocus()
                    ask(rows.length + hidden)
                  }}
                />
              )}
              {g.technical > 0 && <Technical ws={ws} day={day} arc={arc} n={g.technical} words={technicalWords(g.technical)} what={what} />}
            </ul>
          )}
    </li>
  )
}

/** "2 more projects · 5 finished": the projects a day's read leaves out, grouped from its parts read whole once Show asks. */
function OtherProjects({ ws, day, d, more }: { ws: string; day: number; d: DayPage; more: NonNullable<DayPage['more_projects']> }) {
  const [open, setOpen] = useState(false)
  const rows = useDayPart(ws, day, { order: 'project' }, open && d.total > d.technical ? d.total - d.technical : null)
  const technical = useDayPart(ws, day, { order: 'project', part: 'technical' }, open && d.technical > 0 ? d.technical : null)
  const waits = open && ((d.total > d.technical && !rows.data) || (d.technical > 0 && !technical.data))
  const words = `${more.projects} more ${more.projects === 1 ? 'project' : 'projects'} · ${more.finished} finished`
  return (
    <>
      <li className={s.line} data-testid="progress-other-projects">
        <span>{words}</span>
        <Show open={open} what={words} onClick={() => setOpen(!open)} />
      </li>
      {waits ? <Waiting read={rows.error ? rows : technical} /> : open && otherGroups(d.projects ?? [], rows.data?.rows ?? [], technical.data?.rows ?? []).map((g) => <Group key={g.key} ws={ws} day={day} g={g} />)}
    </>
  )
}

/** A finished ticket: its title, what is true now, who approved it, and the pictures of its result. */
function Row({ ws, r, project = false }: { ws: string; r: ProgressRow; project?: boolean }) {
  const navigate = useNavigate()
  const [at, setAt] = useState<number>()
  const pictures = (r.pictures ?? []).map((a) => pictureOf(a, a.title || (a.filename && altFromName(a.filename)) || `A picture of ${r.key}`))
  const facts: ReactNode[] = [
    project && r.arc && !r.arc_finished && (
      <b key="project">
        {r.arc.key} {shortTitle(r.arc.title)}
      </b>
    ),
    r.arc_finished && <b key="finished">Project finished</b>,
    <span key="by">{passedWords(r)}</span>,
  ].filter(Boolean)
  return (
    <li className={s.item} data-ticket={r.key} data-testid="progress-row">
      <div className={s.main}>
        <Link to={`/t/${r.key}`} className={s.title}>
          <Key>{r.key}</Key>
          <span className={s.words}>{r.title}</span>
        </Link>
        {r.line && (
          <p className={s.now}>
            <Markdown inline text={r.line} mentions={ws} />
          </p>
        )}
        <p className={s.facts}>{facts.flatMap((f, i) => (i ? [<span key={`dot-${i}`} aria-hidden="true">·</span>, f] : [f]))}</p>
      </div>
      {pictures.length > 0 && (
        <PictureStrip
          pictures={pictures}
          omitted={r.pictures_more}
          label={`Pictures of ${r.key}`}
          moreLabel={(n) => `${plural(n, 'more picture')}: open ${r.key}`}
          onOpen={(i) => (i < pictures.length ? setAt(i) : void navigate(`/t/${r.key}`))}
          size="sm"
          className={s.pics}
          testId="progress-pictures"
        />
      )}
      {at !== undefined && pictures[at] && <ImageViewer pictures={pictures} index={at} setName={(_p, i, n) => `${r.key} · ${i + 1} of ${n}`} title={(p) => p.caption || p.alt} backLabel="Progress" onClose={() => setAt(undefined)} />}
    </li>
  )
}

/** Technical tickets in one line, their titles under it once Show opens them. */
function Technical({ ws, day, arc, n, words, what = '' }: { ws: string; day: number; arc?: string; n: number; words: string; what?: string }) {
  const [open, setOpen] = useState(false)
  const name = `${technicalWords(n)} ${what}`.trim()
  return (
    <li data-testid="progress-technical">
      <div className={s.line}>
        <TerminalMark />
        <span>{words}</span>
        <Show open={open} what={name} onClick={() => setOpen(!open)} />
      </div>
      {open && <Titles ws={ws} day={day} arc={arc} label={name} />}
    </li>
  )
}

/** Technical tickets by title alone, ten at first; each opens its ticket. */
function Titles({ ws, day, arc, label }: { ws: string; day: number; arc?: string; label: string }) {
  const list = useRef<HTMLUListElement>(null)
  const [want, setWant] = useState(TITLES)
  const read = useDayPart(ws, day, { arc, part: 'technical' }, want)
  const rows = read.data?.rows ?? []
  const more = read.data?.rows_more ?? 0
  const willFocus = useFocusNew(list, rows)
  const ask = askFor(want, setWant, read)
  return (
    <ul className={s.titles} aria-label={label} ref={list} data-testid="progress-titles">
      {rows.map((r) => (
        <li key={r.key} data-ticket={r.key}>
          <Link to={`/t/${r.key}`}>
            <Key>{r.key}</Key>
            <span>{r.title}</span>
          </Link>
        </li>
      ))}
      {!read.data && <Waiting read={read} />}
      {more > 0 && (
        <More
          n={more}
          read={read}
          onMore={() => {
            willFocus()
            ask(rows.length + more)
          }}
        />
      )}
    </ul>
  )
}

type Read = Pick<ReturnType<typeof useDayPart>, 'loading' | 'error' | 'reload'>

/** Asks for n in all; asked for already, as when the read stopped short of them, it reads again. */
function askFor(want: number | null, set: (n: number) => void, read: Read): (n: number) => void {
  return (n) => (n === want ? void read.reload() : set(n))
}

/** The first read of what Show opened: on its way, or refused with Try again. */
function Waiting({ read }: { read: Read }) {
  return (
    <li className={s.more} role="status">
      {read.error ? <Failed read={read} /> : 'Reading…'}
    </li>
  )
}

function Failed({ read }: { read: Read }) {
  return (
    <>
      They could not be read.{' '}
      <button type="button" className={s.show} onClick={() => void read.reload()}>
        Try again
      </button>
    </>
  )
}

/** "Show 35 more": what is left after the rows shown, when a read stopped short of them too. */
function More({ n, read, onMore }: { n: number; read: Read; onMore: () => void }) {
  if (read.error) return <Waiting read={read} />
  return (
    <li className={s.more}>
      <button type="button" className={s.show} aria-busy={read.loading || undefined} onClick={() => !read.loading && onMore()} data-testid="progress-more">
        Show {n} more
      </button>
    </li>
  )
}

/** Show, or Hide once it is open; its name says what of. */
function Show({ open, what, onClick }: { open: boolean; what: string; onClick: () => void }) {
  const word = open ? 'Hide' : 'Show'
  return (
    <button type="button" className={s.show} aria-expanded={open} aria-label={`${word} ${what}`} onClick={onClick}>
      {word}
    </button>
  )
}

/** Gives the focus to the first ticket a longer read adds, as the button that asked for it goes, unless the reader has moved on. */
function useFocusNew(list: RefObject<HTMLElement | null>, rows: readonly { key: string }[]): () => void {
  const from = useRef<number>(undefined)
  useEffect(() => {
    if (from.current === undefined || rows.length <= from.current) return
    const next = rows[from.current]!.key
    from.current = undefined
    const on = document.activeElement
    if (on && on !== document.body && !on.matches('[data-testid="progress-more"]')) return
    list.current?.querySelector<HTMLElement>(`[data-ticket="${next}"] a`)?.focus()
  }, [list, rows])
  return () => {
    from.current = rows.length
  }
}

const mark = { viewBox: '0 0 16 16', width: 14, height: 14, fill: 'none', stroke: 'currentColor', strokeWidth: 1.5, 'aria-hidden': true } as const

/** A project's mark in its header. */
function FolderMark() {
  return (
    <svg {...mark} className={s.mark}>
      <path d="M1.75 4.25c0-.83.67-1.5 1.5-1.5h2.9c.4 0 .78.16 1.06.44l.85.85c.1.1.22.15.35.15h4.34c.83 0 1.5.67 1.5 1.5v6.06c0 .83-.67 1.5-1.5 1.5H3.25c-.83 0-1.5-.67-1.5-1.5z" strokeLinejoin="round" />
    </svg>
  )
}

/** The dashed mark of In no project. */
function DashMark() {
  return (
    <svg {...mark} className={s.mark}>
      <path d="M2.5 8h11" strokeLinecap="round" strokeDasharray="2.2 2.6" />
    </svg>
  )
}

/** The mark of a line of technical tickets: a terminal. */
function TerminalMark() {
  return (
    <svg {...mark} width={16} height={16} className={s.term}>
      <rect x="1.75" y="2.75" width="12.5" height="10.5" rx="1.5" />
      <path d="m4.5 6 2 2-2 2M8.5 10h3" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
