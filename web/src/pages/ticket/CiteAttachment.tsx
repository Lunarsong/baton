// Cite an attachment… (slice 4 plan, section 2; attach.md view 7): evidence
// takes a web address, an entry id or an attachment id, one a line; this
// menu lists the ticket's attachments, newest first, by a small picture or
// the file's mark, its name and size, and adds the one chosen as a line of
// its own. One already cited is marked and not added twice.
import { useEffect, useState } from 'react'
import { api, call } from '../../api/client'
import { Clip, FileIcon } from '../../icons'
import { bytesText, thumbnailPath, type AttachmentRow } from '../../lib/attachments'
import { usePreviews } from '../../lib/previews'
import { Popover, PopoverItem } from '../../ui/Popover'
import s from './CiteAttachment.module.css'

export function CiteAttachment({ ticket, cited, onCite }: { ticket: string; cited: readonly string[]; onCite: (id: string) => void }) {
  return (
    <Popover label="Cite an attachment…" icon={<Clip size={14} />} size="sm" align="start" fixed testid="cite-attachment">
      {(close) => (
        <List
          ticket={ticket}
          cited={cited}
          onCite={(id) => {
            onCite(id)
            close()
          }}
        />
      )}
    </Popover>
  )
}

function List({ ticket, cited, onCite }: { ticket: string; cited: readonly string[]; onCite: (id: string) => void }) {
  const [read, setRows] = useState<AttachmentRow[]>()
  const now = usePreviews(read ?? [], ticket)
  const rows = read && now
  const [error, setError] = useState(false)
  useEffect(() => {
    let live = true
    call(() => api.GET('/v1/tickets/{key}/attachments', { params: { path: { key: ticket }, query: { limit: 50 } } })).then(
      (r) => live && setRows(r.attachments ?? []),
      () => live && setError(true),
    )
    return () => {
      live = false
    }
  }, [ticket])
  if (error) return <p className={s.note}>The attachments couldn’t be read.</p>
  if (!rows) return <p className={s.note}>Reading {ticket}’s attachments…</p>
  if (rows.length === 0) return <p className={s.note}>{ticket} has no attachments yet. Paste a picture into the text, or attach one from the command line.</p>
  return (
    <div className={s.menu} aria-label={`Cite one of ${ticket}’s attachments`} role="group">
      {rows.map((r) => {
        const done = cited.includes(r.id)
        return (
          <PopoverItem key={r.id} onClick={() => (done ? undefined : onCite(r.id))} testid="cite-item">
            {r.kind === 'image' && r.state === 'ready' ? (
              <span className={s.mini} aria-hidden="true">
                <img src={thumbnailPath(ticket, r.id, 400, r.sha256)} alt="" loading="lazy" />
              </span>
            ) : (
              <FileIcon size={16} />
            )}
            <span className={s.nm}>{r.filename}</span> <span className={s.sz}>{done ? 'cited' : bytesText(r.size)}</span>
          </PopoverItem>
        )
      })}
    </div>
  )
}
