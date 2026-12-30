// A ticket's attachments, under its activity (slice 4 plan, section 6;
// attach.md view 4; S8): newest first, filtered by kind with counts, 20 at a
// time with Show more. Each tile: the picture (or the file's mark) at one
// size, its name, size, whether it was linted (an archive's says what was
// linted inside), its metadata as chips, who and when, and where it is used
// or "Not used yet". A tile that cannot show keeps its size: on its way (it
// shows itself once its preview is made, lib/previews), no preview (which
// opens the file), redacted with its name read as the marker. The viewer's
// own upload that nothing cites carries Withdraw for 24 hours (ruling 32).
// Attach a file… uploads to the ticket. A raster picture opens the viewer
// over the ticket's pictures, and Compare sets any two side by side
// (AD-10). Nothing here changes the ticket's work.
import { useEffect, useMemo, useRef, useState } from 'react'
import { api, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { Archive, Clip, Clock, Eraser, FileIcon, ImageIcon, Plus } from '../../icons'
import { bytesText, contentPath, extensionOf, linesText, pixelsText, thumbnailPath, type AttachmentRow } from '../../lib/attachments'
import { ago, agoShort, plural } from '../../lib/format'
import { canRetry, uploadStatus, useUploads, withdrawAttachment } from '../../lib/uploads'
import { Button } from '../../ui/Button'
import { Chips } from '../../ui/Chips'
import { EmptyState } from '../../ui/EmptyState'
import { ImageCompare } from '../../ui/ImageCompare'
import { TextViewer } from '../../components/TextViewer'
import { ImageViewer } from '../../ui/ImageViewer'
import { Panel } from '../../ui/Panel'
import { Skeleton } from '../../ui/Skeleton'
import { noPreviewWhy, type Picture } from '../../ui/Thumbnail'
import { UploadChip, UploadChips } from '../../ui/UploadChip'
import { RedactDialog } from '../../components/RedactDialog'
import { wsOfTicket } from '../../lib/current'
import { usePreviews } from '../../lib/previews'
import { projectWords } from '../../lib/problem'
import s from './Gallery.module.css'

type Kind = 'all' | 'image' | 'text' | 'archive'
const KINDS: { id: Kind; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'image', label: 'Images' },
  { id: 'text', label: 'Text' },
  { id: 'archive', label: 'Archives' },
]
const PAGE = 20

/** A gallery row as the kit's picture: a raster picture's thumbnail and file. */
export function rowPicture(r: AttachmentRow, ticket: string): Picture {
  const ready = r.kind === 'image' && r.state === 'ready'
  return {
    key: r.id,
    id: r.id,
    ticket,
    src: ready ? thumbnailPath(ticket, r.id, 400, r.sha256) : undefined,
    href: r.kind === 'image' && (ready || r.state === 'no_preview') ? contentPath(ticket, r.id, r.sha256) : undefined,
    alt: r.filename,
    caption: r.filename,
    state: r.state,
    width: r.width,
    height: r.height,
    attached: `${r.by} · ${agoShort(r.at, Date.now())}`,
    set: ticket,
  }
}

/** How many metadata chips a tile shows, each one line, before "+n more". */
const META_SHOWN = 3

/** A row's first meta line: "1280 × 800 · 184 KB · linted". */
export function sizeLine(r: Pick<AttachmentRow, 'width' | 'height' | 'size' | 'linted' | 'state' | 'lines' | 'kind'>, inside?: string): string {
  const parts = [pixelsText(r.width, r.height), bytesText(r.size)]
  if (r.state === 'redacted') parts.push('redacted')
  else parts.push(r.linted ? (inside ? `linted: ${inside}` : 'linted') : 'not linted')
  return parts.filter(Boolean).join(' · ')
}

export interface GalleryProps {
  ticket: string
  canWrite: boolean
  /** A workspace admin: each file offers Redact… (D6). */
  admin?: boolean
  /** The place a row's used_in names, in words, when the page holds it ("the note of 10:41"). */
  placeName?: (usedIn: string) => string | undefined
  onGoToEntry?: (id: string) => void
}

/** How many pages (each at most 8 KB) the gallery's read takes before Show more reads on. */
const PAGES = 3

/** Every attachment of the ticket the gallery read, newest first, and where Show more reads on. */
interface GalleryRead {
  rows: AttachmentRow[]
  cursor?: string
}

/** The gallery's read in the read cache: invalidating attachment.list:<ticket> reads it again. */
export function galleryKey(ticket: string): string {
  return `attachment.list:${ticket}:gallery`
}

/**
 * Up to PAGES pages of the ticket's attachments, live, withdrawn and
 * redacted, each live row with its metadata and what an archive's lint
 * read (meta): what every tile and count shows, with no read for each.
 */
export async function readGallery(ticket: string, cursor?: string): Promise<GalleryRead> {
  const rows: AttachmentRow[] = []
  let next = cursor
  for (let i = 0; i < PAGES; i++) {
    const r = await call(() => api.GET('/v1/tickets/{key}/attachments', { params: { path: { key: ticket }, query: { state: 'all', meta: true, limit: 200, cursor: next } } }))
    rows.push(...(r.attachments ?? []))
    next = r.next_cursor || undefined
    if (!next) break
  }
  return { rows, cursor: next }
}

const ofKind = (k: Kind) => (r: AttachmentRow) => k === 'all' || r.kind === k
const isLive = (r: AttachmentRow) => r.state !== 'redacted' && r.state !== 'withdrawn'

export function Gallery({ ticket, canWrite, admin, placeName, onGoToEntry }: GalleryProps) {
  const [kind, setKind] = useState<Kind>('all')
  // How many live tiles show: Show more adds a page.
  const [n, setN] = useState(PAGE)
  // What Show more read past the gallery's read, until it is read again.
  const [later, setLater] = useState<GalleryRead>()
  const [reading, setReading] = useState(false)
  const [counted, setCounted] = useState<Partial<Record<Kind, number>>>({})
  const [viewing, setViewing] = useState<number>()
  // The text file open in the viewer (BAT-312).
  const [openText, setOpenText] = useState<AttachmentRow>()
  const [comparing, setComparing] = useState<[number, number]>()
  const [redacting, setRedacting] = useState<AttachmentRow>()
  const file = useRef<HTMLInputElement>(null)
  const uploads = useUploads(ticket, { withdrawOnLeave: false })

  const read = useApi(galleryKey(ticket), () => readGallery(ticket))
  useEffect(() => setLater(undefined), [read.data])
  const all = useMemo(() => [...(read.data?.rows ?? []), ...(later?.rows ?? [])], [read.data, later])
  const cursor = later ? later.cursor : read.data?.cursor
  const live = useMemo(() => all.filter((r) => isLive(r) && ofKind(kind)(r)), [all, kind])
  const page = usePreviews(useMemo(() => live.slice(0, n), [live, n]), ticket)
  // One withdrawn while its preview was awaited leaves, as the next read leaves it out.
  const rows = useMemo(() => page.filter((r) => r.state !== 'withdrawn'), [page])
  // Redacted files keep their tiles after the live ones, and each kind's
  // count holds both.
  const shown = useMemo(() => [...rows, ...all.filter((r) => r.state === 'redacted' && ofKind(kind)(r)).slice(0, PAGE)], [rows, all, kind])
  const loading = (read.loading && !read.data) || reading
  const error = read.data ? undefined : read.error

  // Each kind's count, for the filters: from the rows when the read holds
  // them all; past PAGES pages, each kind's totals, read once per read.
  const readCursor = read.data?.cursor
  useEffect(() => {
    if (!readCursor) return
    let on = true
    const out: Partial<Record<Kind, number>> = {}
    void Promise.all(
      KINDS.map(async (k) => {
        try {
          const of = (state?: 'redacted') =>
            call(() => api.GET('/v1/tickets/{key}/attachments', { params: { path: { key: ticket }, query: { limit: 1, ...(state ? { state } : {}), ...(k.id === 'all' ? {} : { kind: k.id }) } } }))
          const [l, red] = await Promise.all([of(), of('redacted')])
          out[k.id] = l.total + red.total
        } catch {
          // A count not read stays "–".
        }
      }),
    ).then(() => on && setCounted(out))
    return () => {
      on = false
    }
  }, [readCursor, ticket])
  const counts = useMemo(() => {
    if (readCursor) return counted
    const out: Partial<Record<Kind, number>> = {}
    if (read.data) for (const k of KINDS) out[k.id] = all.filter((r) => r.state !== 'withdrawn' && ofKind(k.id)(r)).length
    return out
  }, [readCursor, counted, read.data, all])

  async function showMore() {
    if (live.length > n || !cursor) {
      setN((x) => x + PAGE)
      return
    }
    setReading(true)
    try {
      const r = await readGallery(ticket, cursor)
      setLater((l) => ({ rows: [...(l?.rows ?? []), ...r.rows], cursor: r.cursor }))
      setN((x) => x + PAGE)
    } catch {
      // Show more stays, to try again.
    } finally {
      setReading(false)
    }
  }

  const pictures = useMemo(() => rows.filter((r) => r.kind === 'image').map((r) => rowPicture(r, ticket)), [rows, ticket])
  // What the viewer and Compare step through is what showed when they
  // opened: a picture whose preview is made meanwhile moves none of them.
  const [stepped, setStepped] = useState<readonly string[]>()
  const openable = pictures.filter((p) => p.state === 'ready' && (!stepped || stepped.includes(p.key)))
  const view = (i: number | undefined) => {
    setStepped(i === undefined ? undefined : openable.map((p) => p.key))
    setViewing(i)
  }
  const reload = () => {
    void read.reload()
  }

  async function withdraw(r: AttachmentRow) {
    if (await withdrawAttachment(ticket, r.id)) reload()
  }

  function usedLine(r: AttachmentRow) {
    if (r.state === 'redacted') return r.used ? `Was in ${r.used_in ? (placeName?.(r.used_in) ?? projectWords(r.used_in)) : 'the ticket'}` : 'Not used'
    if (!r.used || !r.used_in) return 'Not used yet'
    const entry = r.used_in.startsWith('entry ') ? r.used_in.slice(6) : undefined
    const name = placeName?.(r.used_in) ?? projectWords(r.used_in)
    const rest = r.used > 1 ? ` and ${plural(r.used - 1, 'other place')}` : ''
    return (
      <>
        Used in{' '}
        {entry && onGoToEntry ? (
          <a
            href={`#entry-${entry}`}
            onClick={(e) => {
              e.preventDefault()
              onGoToEntry(entry)
            }}
          >
            {name}
          </a>
        ) : (
          name
        )}
        {rest}
      </>
    )
  }

  function tile(r: AttachmentRow) {
    if (r.state === 'redacted') {
      // Who redacted it and when, as its row names them.
      const by = r.redacted_at ? `by ${r.redacted_by || 'an admin'} · ${agoShort(r.redacted_at, Date.now())}` : 'its bytes are gone'
      return (
        <span className={s.off} role="img" aria-label={`${r.filename}: redacted ${by}`}>
          <Eraser size={16} />
          Redacted
          <small>{by}</small>
        </span>
      )
    }
    if (r.kind === 'image') {
      if (r.state === 'pending')
        return (
          <span className={s.off} role="img" aria-label={`${r.filename}: its preview is on its way`}>
            <Clock size={16} />
            On its way
            <small>the preview is being made</small>
          </span>
        )
      if (r.state === 'no_preview')
        return (
          <a className={s.off} href={contentPath(ticket, r.id, r.sha256)} target="_blank" rel="noopener" aria-label={`${r.filename}: no preview; open the file`}>
            <ImageIcon size={16} />
            No preview
            <small>{noPreviewWhy}</small>
          </a>
        )
      const i = openable.findIndex((p) => p.id === r.id)
      return (
        <button type="button" className={s.open} aria-label={`Open ${r.filename}`} data-picture={r.id} onClick={() => view(i)}>
          <span className={s.fr}>
            <img src={thumbnailPath(ticket, r.id, 400, r.sha256)} alt="" loading="lazy" decoding="async" />
          </span>
        </button>
      )
    }
    const ext = extensionOf(r.filename)
    const what = r.kind === 'text' ? linesText(r.lines) || 'text' : r.kind === 'archive' ? (r.linted_inside ?? 'archive') : 'file'
    if (r.kind === 'text')
      return (
        <button type="button" className={s.file} aria-label={`Open ${r.filename}`} data-text-file={r.id} onClick={(e) => (e.currentTarget.focus(), setOpenText(r))}>
          <FileIcon size={22} />
          {ext && <span className={s.ext}>{ext}</span>}
          <small>{what}</small>
        </button>
      )
    return (
      <a className={s.file} href={contentPath(ticket, r.id, r.sha256)} aria-label={`Download ${r.filename}`} download>
        {r.kind === 'archive' ? <Archive size={22} /> : <FileIcon size={22} />}
        {ext && <span className={s.ext}>{ext}</span>}
        <small>{what}</small>
      </a>
    )
  }

  const total = counts.all
  const chips = KINDS.map((k) => ({ id: k.id, label: k.label, count: counts[k.id] ?? '–' }))
  const empty = !loading && !error && shown.length === 0
  return (
    <Panel
      title="Attachments"
      icon={<Clip size={14} />}
      count={total}
      testid="gallery"
      id="attachments"
      action={
        canWrite ? (
          <Button variant="ghost" size="sm" icon={<Plus size={14} />} onClick={() => file.current?.click()} data-testid="gallery-attach">
            Attach a file…
          </Button>
        ) : undefined
      }
    >
      {canWrite && (
        <input
          ref={file}
          type="file"
          hidden
          multiple
          data-testid="gallery-file"
          onChange={(e) => {
            for (const f of [...(e.target.files ?? [])]) void uploads.add(f, { source: 'pick', onStored: () => reload() })
            e.target.value = ''
          }}
        />
      )}
      {uploads.uploads.some((u) => u.state !== 'stored') && (
        <div className={s.chips}>
          <UploadChips refused={uploads.uploads.some((u) => u.state === 'refused')}>
            {uploads.uploads
              .filter((u) => u.state !== 'stored')
              .map((u) => (
                <UploadChip
                  key={u.key}
                  name={u.name}
                  size={u.size}
                  preview={u.preview}
                  picture={u.picture}
                  state={u.state}
                  progress={u.progress}
                  status={uploadStatus(u)}
                  fix={u.state === 'refused' ? u.problem?.fix : undefined}
                  onCancel={() => uploads.cancel(u.key)}
                  onRetry={u.state === 'refused' && canRetry(u.problem) ? () => uploads.retry(u.key) : undefined}
                  onDismiss={() => uploads.dismiss(u.key)}
                />
              ))}
          </UploadChips>
        </div>
      )}
      {error ? (
        <div className={s.body}>
          <EmptyState title="The attachments couldn’t be read." action={<Button size="sm" onClick={reload}>Try again</Button>} testid="gallery-error">
            The server didn’t answer. Your attachments are safe.
          </EmptyState>
        </div>
      ) : empty && kind === 'all' ? (
        <div className={s.body}>
          <EmptyState title="No attachments yet." testid="gallery-empty">
            Paste a screenshot into a note or the description, or attach a file from the command line: <code>baton attach {ticket} FILE</code>.
          </EmptyState>
        </div>
      ) : (
        <>
          <div className={s.tools}>
            <Chips label="Show" chips={chips} value={kind} onChange={(k) => {
                setKind(k as Kind)
                setN(PAGE)
              }} testid="gallery-filters" />
          </div>
          {empty ? (
            <div className={s.body}>
              <EmptyState title={`No ${KINDS.find((k) => k.id === kind)!.label.toLowerCase()} on ${ticket}.`} />
            </div>
          ) : (
            <ul className={s.grid} data-testid="gallery-list">
              {shown.map((r) => {
                // A redacted file's metadata is the marker, on its row: what
                // was read of it while it was live is never shown again.
                const meta = Object.entries((r.state === 'redacted' ? undefined : r.meta) ?? {})
                return (
                  <li key={r.id} className={s.item} data-testid="gallery-item" data-attachment={r.id} data-state={r.state}>
                    {tile(r)}
                    <span className={s.name}>
                      <span title={r.filename}>{r.filename}</span>
                    </span>
                    <span className={s.meta}>
                      <span>{sizeLine(r, r.kind === 'archive' ? r.linted_inside : undefined)}</span>
                      {meta.length > 0 && (
                        <span className={s.kvs} data-testid="gallery-meta">
                          {meta.slice(0, META_SHOWN).map(([k, v]) => (
                            <span key={k} className={s.kv} title={`${k}=${v}`}>
                              {k}={v}
                            </span>
                          ))}
                          {meta.length > META_SHOWN && (
                            <span className={s.kv} title={meta.slice(META_SHOWN).map(([k, v]) => `${k}=${v}`).join('\n')}>
                              +{meta.length - META_SHOWN} more
                            </span>
                          )}
                        </span>
                      )}
                      <span>
                        {r.by} · {agoShort(r.at, Date.now())}
                      </span>
                      <span data-testid="gallery-used">{usedLine(r)}</span>
                    </span>
                    {(r.withdrawable || (admin && r.state !== 'redacted')) && (
                      <span className={s.acts}>
                        {r.withdrawable && (
                          <Button variant="ghost" size="sm" onClick={() => void withdraw(r)} aria-label={`Withdraw ${r.filename}: nothing cites it, so it leaves ${ticket}`} data-testid="gallery-withdraw">
                            Withdraw
                          </Button>
                        )}
                        {admin && r.state !== 'redacted' && (
                          <Button variant="ghost" size="sm" onClick={() => setRedacting(r)} aria-label={`Redact ${r.filename}`} data-testid="gallery-redact">
                            Redact…
                          </Button>
                        )}
                      </span>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
          {loading && shown.length === 0 && (
            <div className={s.body}>
              <Skeleton what="Reading the attachments" kind="rows" rows={2} testid="gallery-loading" />
            </div>
          )}
          {(live.length > n || cursor) && (
            <div className={s.foot}>
              <Button size="sm" busy={loading} onClick={() => void showMore()} data-testid="gallery-more">
                {cursor ? 'Show more' : `Show ${Math.min(PAGE, live.length - n)} more`}
              </Button>
            </div>
          )}
        </>
      )}
      {openText && <TextViewer ticket={ticket} id={openText.id} name={openText.filename} backLabel={ticket} onClose={() => setOpenText(undefined)} />}
      {viewing !== undefined && openable[viewing] && (
        <ImageViewer
          pictures={openable}
          index={viewing}
          setName={(_p, i, n) => `${ticket}’s pictures · ${i + 1} of ${n}`}
          title={(p) => p.caption}
          detail={(p) => {
            const r = rows.find((x) => x.id === p.id)
            return r ? sizeLine(r) : null
          }}
          // The viewer's tools open the picture's file in a new tab, so its note does not.
          note={(p) => {
            const r = rows.find((x) => x.id === p.id)
            if (!r) return null
            return (
              <>
                {r.by} attached it to {ticket} {ago(r.at, Date.now())} · {usedLine(r)}
              </>
            )
          }}
          onCompare={(i) => {
            setViewing(undefined)
            // The picture showing on the right, the one before it on the left.
            setComparing([i > 0 ? i - 1 : Math.min(1, openable.length - 1), i])
          }}
          backLabel={ticket}
          onClose={() => view(undefined)}
        />
      )}
      {redacting && (
        <RedactDialog
          ws={wsOfTicket(ticket) ?? ''}
          targets={[{ object: 'attachment', id: redacting.id, field: 'content' }]}
          subject={redacting.filename}
          onClose={() => setRedacting(undefined)}
          onDone={reload}
        />
      )}
      {comparing && (
        <ImageCompare
          sets={[{ key: ticket, label: ticket, pictures: openable }]}
          left={[0, comparing[0]]}
          right={[0, comparing[1]]}
          title="Compare two pictures"
          eyebrow={`${ticket}’s pictures`}
          caption={(p) => (
            <>
              <b>{p.caption}</b> · {p.attached}
              {p.width && p.height ? ` · ${pixelsText(p.width, p.height)}` : ''}
            </>
          )}
          backLabel={ticket}
          onClose={() => {
            setComparing(undefined)
            view(undefined)
          }}
        />
      )}
    </Panel>
  )
}
