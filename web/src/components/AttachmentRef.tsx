// An attachment cited as evidence (slice 4 plan, section 2; attach.md view
// 7): its kind in words, a small picture (or the file's mark), its name and
// its size, never an address. A picture's name opens it in the viewer; any
// other file's downloads from Baton's origin. Its name, size and kind are
// the read's refs' (R223), so a chip makes no request of its own, but for a
// picture whose preview is being made (lib/previews).
import { useState } from 'react'
import { FileIcon } from '../icons'
import { bytesText, contentPath, pictureOf, shortAttachment, thumbnailPath, type AttachmentInfo } from '../lib/attachments'
import { usePreviews } from '../lib/previews'
import { ImageViewer } from '../ui/ImageViewer'
import s from './AttachmentRef.module.css'

export function AttachmentRef({ id, info: read, label = 'Attachment' }: { id: string; info?: AttachmentInfo; label?: string }) {
  const [info] = usePreviews(read ? [read] : [])
  const ticket = info?.ticket
  const [open, setOpen] = useState(false)
  // The file's link has the focus: it stays the link until it is left, so
  // the focus is not lost when the picture's preview is made meanwhile.
  const [linkHeld, setLinkHeld] = useState(false)
  if (!ticket || !info) {
    return (
      <span className={s.ref} data-testid="attachment-ref" data-attachment={id}>
        {label && <span className={s.kind}>{label}</span>} <span className={s.mono}>{shortAttachment(id)}</span>
      </span>
    )
  }
  const picture = info.state === 'ready' && (info.kind ?? 'image') === 'image' && !!info.width
  const name = info.filename || shortAttachment(id)
  const redacted = info.state === 'redacted'
  return (
    <span className={s.ref} data-testid="attachment-ref" data-attachment={id} data-state={info.state}>
      {label && <span className={s.kind}>{label}</span>}
      {picture ? (
        <span className={s.mini} aria-hidden="true">
          <img src={thumbnailPath(ticket, id, 400, info.sha256)} alt="" loading="lazy" />
        </span>
      ) : (
        <FileIcon size={14} />
      )}
      {redacted ? (
        <span className={s.nm}>Redacted</span>
      ) : picture && !linkHeld ? (
        <button type="button" className={s.link} data-picture={id} onClick={() => setOpen(true)}>
          {name}
        </button>
      ) : (
        <a className={s.link} href={contentPath(ticket, id, info.sha256)} download onFocus={() => setLinkHeld(true)} onBlur={() => setLinkHeld(false)}>
          {name}
        </a>
      )}
      {!!info.size && !redacted && <span className={s.sz}>{bytesText(info.size)}</span>}
      {open && <ImageViewer pictures={[pictureOf(info, name)]} index={0} setName={() => `${ticket}’s attachment`} title={() => name} backLabel={ticket} onClose={() => setOpen(false)} />}
    </span>
  )
}
