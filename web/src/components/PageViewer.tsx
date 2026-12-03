// The viewer's page mode (R400, BAT-178; design-work pages, the viewer
// shots): an agent's interactive page, open in the house viewer's frame.
//
// - Each open asks attachment.page_link for the page's address, a link
//   that lasts 15 minutes; the frame keeps it while the viewer is open.
// - The page runs in <iframe sandbox="allow-scripts" allow=""
//   referrerpolicy="no-referrer">: an opaque origin, no session, no
//   forms, popups or navigation of Baton's page; its policy loads only its
//   own files, but its script can still reach the internet through
//   WebRTC, which no page policy closes, so a warning notice above the
//   frame says not to type secrets into it (R404). A page is only ever
//   shown in this frame, never alone in a tab (R402).
// - On a server whose public_url is plain HTTP other than loopback,
//   page_link refuses (pages_need_https): the viewer shows its words
//   instead of the frame, and Download still works.
// - The bar: Open full screen (the viewer itself fills the screen, the
//   page running on in it; Leave full screen, Escape or Close end it),
//   Download (the page's zip, attachment.content) and Close. On a phone the
//   viewer fills the screen: Back, and Download alone.
// - A page withdrawn or redacted answers 404 or 410: the viewer says so
//   instead of the frame, and the ticket's attachment lists are read again.
import { useEffect, useId, useRef, useState } from 'react'
import { api, ApiError, call } from '../api/client'
import { invalidate } from '../api/useApi'
import { ChevronLeft, Close, Download, FullScreen } from '../icons'
import { contentPath } from '../lib/attachments'
import { cx } from '../lib/cx'
import { usePhone } from '../lib/hooks'
import { frameSrc, PAGE_NOTICE, pageGone, pageLine, pagesRefused, pageTitle } from '../lib/interactivePages'
import { problemText } from '../lib/problem'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import v from '../ui/ImageViewer.module.css'
import { useModal } from '../ui/ImageViewer'
import { Spinner } from '../ui/Spinner'
import s from './PageViewer.module.css'

/** The page the viewer opens: its attachment, and what the bar says of it. */
export interface ViewedPage {
  ticket: string
  id: string
  title?: string
  filename?: string
  by?: string
  files?: number
  size?: number
  sha256?: string
}

export interface PageViewerProps {
  page: ViewedPage
  /** Where it was opened from, after "Interactive page · ": "PA-26’s pages", "Step 1’s details". */
  where: string
  /** On a phone, Back's words: "PA-26". */
  backLabel: string
  onClose: () => void
}

const theme = () => (typeof document !== 'undefined' ? document.documentElement.dataset.theme : undefined)

export function PageViewer({ page, where, backLabel, onClose }: PageViewerProps) {
  const phone = usePhone()
  const titleId = useId()
  const [src, setSrc] = useState<string>()
  const [failed, setFailed] = useState<string>()
  // Full screen is the viewer's own box: a dialog itself cannot be the browser's full-screen element.
  const box = useRef<HTMLDivElement>(null)
  const [full, setFull] = useState(false)
  const canFull = typeof document !== 'undefined' && !!document.fullscreenEnabled
  const opener = useRef<HTMLElement | null>(typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null)
  const close = () => {
    if (document.fullscreenElement) void document.exitFullscreen?.()?.catch(() => {})
    onClose()
    queueMicrotask(() => opener.current?.focus?.())
  }
  const ref = useModal(close)
  const { ticket, id } = page

  useEffect(() => {
    const changed = () => setFull(!!box.current && document.fullscreenElement === box.current)
    document.addEventListener('fullscreenchange', changed)
    return () => document.removeEventListener('fullscreenchange', changed)
  }, [])
  const toggleFull = () => {
    if (document.fullscreenElement) void document.exitFullscreen?.()?.catch(() => {})
    else void box.current?.requestFullscreen?.()?.catch(() => {})
  }

  useEffect(() => {
    let on = true
    void (async () => {
      try {
        const r = await call(() => api.POST('/v1/tickets/{key}/attachments/{id}/page_link', { params: { path: { key: ticket, id } } }))
        if (on) setSrc(frameSrc(r.url, theme()))
      } catch (e) {
        if (!on) return
        if (e instanceof ApiError && pagesRefused(e.code)) setFailed(problemText(e.problem))
        else if (pageGone(e instanceof ApiError ? e.status : undefined)) {
          setFailed(`This page is no longer on ${ticket}: it was withdrawn or redacted.`)
          // The Pages line, the Gallery and a document's pictures read the ticket's attachments again.
          invalidate(`attachment.list:${ticket}`)
        } else setFailed(`The page could not be opened: ${e instanceof Error ? e.message : String(e)}. Close it and open it again.`)
      }
    })()
    return () => {
      on = false
    }
  }, [ticket, id])

  const name = pageTitle(page)
  return (
    <dialog ref={ref} className={cx(v.dialog, phone && v.full, phone && s.phone)} aria-labelledby={titleId} data-testid="page-viewer" data-viewer="">
      <div ref={box} className={cx(v.iview, s.view)} data-testid="page-box">
        <div className={v.head}>
          {phone && (
            <Button variant="ghost" className={v.back} onClick={close} aria-label={`Back to ${backLabel}`}>
              <ChevronLeft size={20} />
              {backLabel}
            </Button>
          )}
          <div className={v.title}>
            <span className={v.eyebrow}>Interactive page · {where}</span>
            <h2 id={titleId}>{name}</h2>
            {!phone && <p className={v.cap}>{pageLine(page)}</p>}
          </div>
          <span className={s.bar}>
            {!phone && canFull && (
              <button type="button" className={s.act} onClick={toggleFull} data-testid="page-full-screen">
                <FullScreen size={14} />
                {full ? 'Leave full screen' : 'Open full screen'}
              </button>
            )}
            <a className={s.act} href={contentPath(ticket, id, page.sha256)} download={page.filename || `${name}.zip`} aria-label={phone ? `Download ${name}` : undefined} data-testid="page-download">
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
        <div className={s.stage}>
          {!failed && (
            <Alert tone="warning" role="none" className={s.note} testid="page-notice">
              {PAGE_NOTICE}
            </Alert>
          )}
          {failed ? (
            <p className={s.off} role="alert" data-testid="page-failed">
              {failed}
            </p>
          ) : src ? (
            <iframe className={s.frame} src={src} sandbox="allow-scripts" allow="" referrerPolicy="no-referrer" title={`${name}, an interactive page`} data-testid="page-frame" />
          ) : (
            <p className={s.off}>
              <Spinner size={14} label="Opening the page" />
            </p>
          )}
        </div>
      </div>
    </dialog>
  )
}
