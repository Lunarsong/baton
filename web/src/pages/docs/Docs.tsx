// Docs (design-docs plan, section 6; docs.html, BAT-D51): the workspace's
// design documents in one list, newest change first. Each row is a link to
// the document: its title and first line, the arc it is about, its author,
// its open comments, when it last changed and, on a line of its own, how
// many sections need updating, in words beside the warning mark. Search
// reads titles and the text (doc.list's q); the Arc and Author chips choose
// among the arcs and authors the list names, and Needs updating keeps the
// documents with a section to update. With none, the empty state says what
// a document is for. A viewer reads the same page: it holds nothing to
// write.
import { useEffect, useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router'
import { api, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ArcMark, Check, ChevronDown, Comment, DocMark, Plus, Warning } from '../../icons'
import { cx } from '../../lib/cx'
import { arcWords, changedWords, choices, commentWords, docHref, docListQuery, docPages, mayWriteDocs, noFilter, updateWords, type DocFilter, type DocRow } from '../../lib/docs'
import { useSession } from '../../session'
import { ImportButton } from './ImportDialog'
import { useNow } from '../../lib/hooks'
import { Button, ButtonLink } from '../../ui/Button'
import { ErrorState } from '../../ui/ErrorState'
import { Popover, PopoverItem } from '../../ui/Popover'
import { SearchField } from '../../ui/SearchField'
import { Skeleton } from '../../ui/Skeleton'
import s from './Docs.module.css'

function readDocs(ws: string, f: DocFilter) {
  return docPages((cursor) => call(() => api.GET('/v1/workspaces/{ws}/docs', { params: { path: { ws }, query: { ...docListQuery(f), cursor } } })))
}

export function DocsPage() {
  const { ws = '' } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  const { membership } = useSession()
  const now = useNow(60_000)
  const [filter, setFilter] = useState<DocFilter>(noFilter)
  const [typed, setTyped] = useState('')
  // The search reads once typing pauses.
  useEffect(() => {
    const t = setTimeout(() => setFilter((f) => (f.q === typed ? f : { ...f, q: typed })), 250)
    return () => clearTimeout(t)
  }, [typed])

  const all = useApi(ws ? `doc.list:${ws}` : null, () => readDocs(ws, noFilter))
  const query = docListQuery(filter)
  const filtered = Object.keys(query).length > 0
  const some = useApi(ws && filtered ? `doc.list:${ws}:${JSON.stringify(query)}` : null, () => readDocs(ws, filter))
  const shown = filtered ? some : all

  // Import… and New document, the head's primary, for those who write documents (docs.html's head).
  const writer = mayWriteDocs(membership(ws)?.access)
  const newDoc = (
    <ButtonLink variant="primary" icon={<Plus size={14} />} to={`/w/${ws}/docs/new`}>
      New document
    </ButtonLink>
  )
  const head = { title: 'Docs', titleClassName: s.title, docTitle: `Docs · ${wsLabel}`, testid: 'docs-page', actions: writer ? <><ImportButton ws={ws} />{newDoc}</> : undefined }
  if (all.error) return <Page {...head}><ErrorState error={all.error} what="the documents" onRetry={() => void all.reload()} /></Page>
  if (!all.data) return <Page {...head}><Skeleton what="the documents" kind="rows" rows={5} /></Page>
  if (all.data.docs.length === 0) return <Page {...head}><NoDocs newDoc={writer ? newDoc : undefined} /></Page>

  const rows = all.data.docs
  const stale = rows.filter((d) => (d.sections_needing_update ?? 0) > 0).length
  const clear = () => {
    setTyped('')
    setFilter(noFilter)
  }
  return (
    <Page {...head}>
      <div className={s.tools} data-testid="docs-tools">
        <SearchField label="Search documents" placeholder="Search titles and sections" className={s.search} value={typed} onChange={setTyped} testid="docs-search" />
        <Choice label="Project" any="Any project" value={filter.arc} options={choices(rows, 'arc')} onPick={(arc) => setFilter({ ...filter, arc })} testid="docs-arc" />
        <Choice label="Author" any="Anyone" value={filter.author} options={choices(rows, 'author')} onPick={(author) => setFilter({ ...filter, author })} testid="docs-author" />
        <Button size="sm" className={s.chip} aria-pressed={filter.needs} onClick={() => setFilter({ ...filter, needs: !filter.needs })} data-testid="docs-needs">
          <Warning size={14} />
          Needs updating · {stale}
        </Button>
      </div>
      {shown.error ? (
        <ErrorState error={shown.error} what="the documents" onRetry={() => void shown.reload()} />
      ) : !shown.data ? (
        <Skeleton what="the documents" kind="rows" rows={3} />
      ) : shown.data.docs.length === 0 ? (
        <p className={s.none} data-testid="docs-none">
          No documents match the search and filters.
          <Button size="sm" onClick={clear}>
            Clear them
          </Button>
        </p>
      ) : (
        <>
          <ul className={s.list} aria-label="Documents" data-testid="docs-list">
            <li className={cx(s.row, s.headrow)} aria-hidden="true" data-testid="docs-headrow">
              <span>Document</span>
              <span>Project</span>
              <span>Author</span>
              <span>Comments</span>
              <span>Changed</span>
            </li>
            {shown.data.docs.map((d) => (
              <DocLine key={d.key} ws={ws} d={d} now={now} />
            ))}
          </ul>
          {shown.data.more && <p className={s.more}>Showing the first {shown.data.docs.length.toLocaleString('en')} documents: search to find the rest.</p>}
        </>
      )}
    </Page>
  )
}

/** One document's row: a link to it, its columns as docs.html draws them. */
function DocLine({ ws, d, now }: { ws: string; d: DocRow; now: number }) {
  const upd = updateWords(d.sections_needing_update)
  return (
    <li data-doc={d.key}>
      <Link className={s.row} to={docHref(ws, d.key)}>
        <span className={s.tt}>
          <b>{d.title}</b>
          {d.first_line && <span>{d.first_line}</span>}
        </span>
        <span className={cx(s.dc, s.arc)} data-testid="doc-arc">
          {(d.arcs?.length ?? 0) > 0 && <ArcMark size={14} />}
          {arcWords(d.arcs)}
        </span>
        <span className={cx(s.dc, s.by)} data-testid="doc-by">
          {d.author}
        </span>
        <span className={cx(s.dc, s.cmts)} data-testid="doc-comments">
          <Comment size={14} />
          <span className="sr-only">Comments: </span>
          {commentWords(d.open_comments)}
        </span>
        <span className={cx(s.dc, s.when)} data-testid="doc-when">
          {changedWords(d.changed_at, now)}
        </span>
        {upd && (
          <span className={cx(s.dc, s.upd)} data-testid="doc-update">
            <Warning size={14} />
            {upd}
          </span>
        )}
      </Link>
    </li>
  )
}

/** The Arc or Author chip: its choices in a menu, the one chosen ticked, and Any to clear it. */
function Choice({ label, any, value, options, onPick, testid }: { label: string; any: string; value: string | undefined; options: string[]; onPick: (v: string | undefined) => void; testid: string }) {
  return (
    <Popover
      label={value ? `${label}: ${value}` : label}
      text={
        <>
          {value ? `${label}: ${value}` : label}
          <ChevronDown size={14} />
        </>
      }
      size="sm"
      align="start"
      on={!!value}
      className={s.chip}
      boxClassName={s.chipBox}
      panelClassName={s.menu}
      testid={testid}
    >
      {(close) => (
        <>
          <PopoverItem icon={!value ? <Check size={14} /> : undefined} onClick={() => (onPick(undefined), close())}>
            {any}
          </PopoverItem>
          {options.map((o) => (
            <PopoverItem key={o} icon={o === value ? <Check size={14} /> : undefined} onClick={() => (onPick(o), close())}>
              {o}
            </PopoverItem>
          ))}
        </>
      )}
    </Popover>
  )
}

/** No documents yet (docs.html, view 4): what a document holds. */
function NoDocs({ newDoc }: { newDoc: ReactNode }) {
  return (
    <div className={s.empty} data-testid="docs-empty">
      <DocMark />
      <p className={s.emptyTitle}>No design documents yet</p>
      <p className={s.emptyText}>A document holds a design in sections, with pictures, comments on each section and every version.</p>
      {newDoc && <div className={s.emptyActs}>{newDoc}</div>}
    </div>
  )
}
