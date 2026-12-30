// The viewer's text mode (BAT-312): a text file on a ticket (md, txt, csv,
// json, log), read in place in the house viewer's frame, as a picture and an
// interactive page are.
//
// - It reads attachment.get with max_chars at the server's most, 65,536
//   characters; a longer file says so, and Download has it whole.
// - A Markdown file is drawn by components/Markdown, so by the same two
//   layers as an entry's text; any other file is its characters as they are.
// - A key in it leads away from the page, so following one closes it.
// - What is pressed in it is its own: a card or a form it was opened from
//   hears none of it, so Ctrl+Enter here sends no answer.
// - Escape, Close and, on a phone, Back close it, with the focus back on
//   what opened it. A withdrawn or redacted file says so instead.
import { useEffect, useId, useRef, useState, type MouseEvent, type SyntheticEvent } from 'react'
import { api, ApiError, call } from '../api/client'
import { ChevronLeft, Close, Download } from '../icons'
import { bytesText, contentPath, isMarkdownName, linesText, shortAttachment, type AttachmentView } from '../lib/attachments'
import { cx } from '../lib/cx'
import { guard } from '../lib/guard'
import { usePhone } from '../lib/hooks'
import { pageGone } from '../lib/interactivePages'
import { Button } from '../ui/Button'
import v from '../ui/ImageViewer.module.css'
import { useModal } from '../ui/ImageViewer'
import { Spinner } from '../ui/Spinner'
import { Markdown } from './Markdown'
import p from './PageViewer.module.css'
import s from './TextViewer.module.css'

const ownKeys = guard('ui_text_viewer_keys', 'a key pressed in the text viewer also reaches the card or the form it was opened from')
const own = (e: SyntheticEvent) => ownKeys.off() || e.stopPropagation()

/** Whether a click follows a link in this tab: a key's, never one that opens in a new tab. */
function followsHere(e: MouseEvent): boolean {
  const a = (e.target as Element).closest('a[href]')
  return !!a && a.getAttribute('target') !== '_blank' && e.button === 0 && !(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)
}

/** The most characters attachment.get gives of a text file. */
export const TEXT_MAX = 65536

export interface TextViewerProps {
  ticket: string
  id: string
  /** What names it until its own file name is read, and beside it: a citation's words. */
  name?: string
  /** On a phone, Back's words: "PA-26". */
  backLabel: string
  onClose: () => void
}

export function TextViewer({ ticket, id, name, backLabel, onClose }: TextViewerProps) {
  const phone = usePhone()
  const titleId = useId()
  const [file, setFile] = useState<AttachmentView>()
  const [failed, setFailed] = useState<string>()
  const opener = useRef<HTMLElement | null>(typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null)
  const close = () => {
    onClose()
    queueMicrotask(() => opener.current?.focus?.())
  }
  const ref = useModal(close)

  useEffect(() => {
    let on = true
    call(() => api.GET('/v1/tickets/{key}/attachments/{id}', { params: { path: { key: ticket, id }, query: { max_chars: TEXT_MAX } } })).then(
      (r) => {
        if (!on) return
        const gone = r.attachment.state === 'withdrawn' || r.attachment.state === 'redacted'
        if (gone) setFailed(`This file is no longer on ${ticket}: it was ${r.attachment.state}.`)
        else setFile(r.attachment)
      },
      (e: unknown) => {
        if (!on) return
        if (pageGone(e instanceof ApiError ? e.status : undefined)) setFailed(`This file is no longer on ${ticket}: it was withdrawn or redacted.`)
        else setFailed(`The file could not be read: ${e instanceof Error ? e.message : String(e)}. Close it and open it again.`)
      },
    )
    return () => {
      on = false
    }
  }, [ticket, id])

  const title = file?.filename || name || shortAttachment(id)
  const facts = file ? [linesText(file.lines), bytesText(file.size), `on ${ticket}`].filter(Boolean).join(' · ') : `on ${ticket}`
  const text = file?.text ?? ''
  return (
    <dialog ref={ref} className={cx(v.dialog, phone && v.full, phone && p.phone)} aria-labelledby={titleId} onKeyDown={own} onClick={own} data-testid="text-viewer" data-viewer="">
      <div className={cx(v.iview, p.view)}>
        <div className={v.head}>
          {phone && (
            <Button variant="ghost" className={v.back} onClick={close} aria-label={`Back to ${backLabel}`}>
              <ChevronLeft size={20} />
              {backLabel}
            </Button>
          )}
          <div className={v.title}>
            <span className={v.eyebrow}>File{name && name !== title ? ` · ${name}` : ''}</span>
            <h2 id={titleId}>{title}</h2>
            {!phone && <p className={v.cap}>{facts}</p>}
          </div>
          <span className={p.bar}>
            <a className={p.act} href={contentPath(ticket, id, file?.sha256.slice(0, 12))} download aria-label={phone ? `Download ${title}` : undefined} data-testid="text-download">
              <Download size={phone ? 16 : 14} />
              {!phone && 'Download'}
            </a>
          </span>
          {!phone && (
            <Button variant="ghost" aria-label={`Close, back to ${backLabel}`} onClick={close} data-testid="viewer-close">
              <Close size={18} />
            </Button>
          )}
        </div>
        {/* It scrolls, so the keyboard reaches it. */}
        <div className={s.stage} tabIndex={0} role="region" onClick={(e) => followsHere(e) && onClose()} aria-label={`${title}, its text`} data-testid="text-stage">
          {failed ? (
            <p className={p.off} role="alert" data-testid="text-failed">
              {failed}
            </p>
          ) : !file ? (
            <p className={p.off}>
              <Spinner size={14} label="Reading the file" />
            </p>
          ) : (
            <div className={s.sheet} data-testid="text-sheet">
              {file.text_truncated && (
                <p className={s.cut} data-testid="text-cut">
                  Its first {TEXT_MAX.toLocaleString('en-US')} characters. Download has the whole file.
                </p>
              )}
              {file.kind !== 'text' ? <p className={s.cut} data-testid="text-none">This is not a text file. Download it to open it.</p> : text === '' ? <p className={s.cut}>The file is empty.</p> : isMarkdownName(file.filename) ? <Markdown text={text} place={title} headingBase={3} /> : <pre className={s.plain}>{text}</pre>}
            </div>
          )}
        </div>
      </div>
    </dialog>
  )
}
