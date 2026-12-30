// A ticket's or an arc's Pages (R400, BAT-178, the owner's option B;
// design-work pages, 1280-b-line and 1280-b-list): closed to one line,
// "Pages 2" and Show, under an arc's Pictures and above a plain ticket's
// Attachments, only when the ticket has a live page. Show opens the list
// in place: each page's still (its preview.png) or a placeholder with its
// title, its title, "Interactive page · attached by plan-1 · 3 files,
// 18 KB" and Open, which opens it in the viewer. Hide closes it.
//
// It reads nothing of its own, but for an open list's page whose still is
// being made (lib/previews): the pages are the Gallery's read of the
// ticket's attachments (galleryKey), which every ticket page holds and
// the ticket's feed reads again on an attachment's event or a redaction,
// so a page withdrawn or redacted leaves the list.
import { useId, useState } from 'react'
import { useApi } from '../../api/useApi'
import { PageViewer } from '../../components/PageViewer'
import { ChevronDown, ChevronUp, PageIcon } from '../../icons'
import { thumbnailPath, thumbnailSrcset, type AttachmentRow } from '../../lib/attachments'
import { livePages, pageLine, pageTitle } from '../../lib/interactivePages'
import { usePreviews } from '../../lib/previews'
import { Button } from '../../ui/Button'
import { Panel } from '../../ui/Panel'
import pic from '../arcs/ArcPictures.module.css'
import { galleryKey, readGallery } from './Gallery'
import s from './PagesPanel.module.css'

export function PagesPanel({ ticket }: { ticket: string }) {
  const read = useApi(galleryKey(ticket), () => readGallery(ticket))
  const [open, setOpen] = useState(false)
  const [viewing, setViewing] = useState<AttachmentRow>()
  const body = useId()
  const live = livePages(read.data?.rows)
  const shown = usePreviews(open ? live : [], ticket)
  const pages = open ? shown : live
  if (!pages.length) return null
  return (
    <Panel
      title="Pages"
      icon={<PageIcon size={16} />}
      count={pages.length}
      testid="pages"
      countTestid="pages-count"
      action={
        <button type="button" className={pic.toggle} aria-expanded={open} aria-controls={body} onClick={() => setOpen((v) => !v)} data-testid="pages-toggle">
          {open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
          {open ? 'Hide' : 'Show'}
          <span className="sr-only"> the pages</span>
        </button>
      }
    >
      <div id={body} hidden={!open}>
        {open && (
          <ul className={s.list} data-testid="pages-list">
            {pages.map((r) => {
              const name = pageTitle(r)
              return (
                <li key={r.id} className={s.row} data-page={r.id}>
                  <span className={s.still}>
                    {r.state === 'ready' ? (
                      <img src={thumbnailPath(ticket, r.id, 400, r.sha256)} srcSet={thumbnailSrcset(ticket, r.id, r.sha256)} alt="" loading="lazy" decoding="async" data-testid="page-still" />
                    ) : (
                      <span className={s.placeholder} aria-hidden="true" data-testid="page-placeholder">
                        {name}
                      </span>
                    )}
                  </span>
                  <span className={s.text}>
                    <b className={s.name}>{name}</b>
                    <span className={s.sub}>{pageLine(r)}</span>
                  </span>
                  <Button size="sm" className={s.open} onClick={() => setViewing(r)} aria-label={`Open ${name}`} data-testid="page-open">
                    Open
                  </Button>
                </li>
              )
            })}
          </ul>
        )}
      </div>
      {viewing && <PageViewer page={{ ...viewing, ticket }} where={`${ticket}’s pages`} backLabel={ticket} onClose={() => setViewing(undefined)} />}
    </Panel>
  )
}
