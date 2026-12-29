// A page's card (R400, BAT-178; design-work pages, 1280-c-detail): an
// agent's interactive page cited in text, `![Checkout steps](attachment:at_…)`,
// shown in place as a cited picture is. Its still is the page's own
// preview.png (the thumbnail) when the page has one, else a placeholder
// with its title; under it the title, its files and size, and Open, which
// opens the page in the viewer. Nothing of the page runs in the card. A
// withdrawn or redacted page says so and does not open. In a line of
// chips (a clamped description), it is a chip: its icon and its title.
// The viewer opens on the document's body, outside the text, so the text's
// styles never reach it: it draws as the Pages list's viewer does.
import { useState } from 'react'
import { createPortal } from 'react-dom'
import { PageIcon } from '../icons'
import { thumbnailPath, thumbnailSrcset } from '../lib/attachments'
import { pageSize, pageTitle, type PageRef } from '../lib/interactivePages'
import { usePreviews } from '../lib/previews'
import { Button } from '../ui/Button'
import s from './PageCard.module.css'
import { PageViewer } from './PageViewer'

export interface PageCardProps {
  page: PageRef
  /** Where the viewer says it was opened from: "Section 2", "Step 1’s details". */
  where: string
  /** On a phone, the viewer's Back: "PA-26". */
  backLabel: string
  /** A chip in a line, not a card. */
  chip?: boolean
}

export function PageCard({ page: read, where, backLabel, chip }: PageCardProps) {
  const [page] = usePreviews([read])
  const [open, setOpen] = useState(false)
  const name = pageTitle(page)
  const gone = page.state === 'withdrawn' || page.state === 'redacted' ? (page.state === 'redacted' ? 'Redacted' : 'Withdrawn') : undefined
  const viewer = open && createPortal(<PageViewer page={{ ...page, by: page.attached?.by?.handle }} where={where} backLabel={backLabel} onClose={() => setOpen(false)} />, document.body)
  if (chip) {
    return (
      <span className={s.chipWrap} data-testid="page-card" data-page={page.id} data-state={page.state}>
        <button type="button" className={s.chip} disabled={!!gone} onClick={() => setOpen(true)} aria-label={gone ? `${name}, an interactive page: ${gone}` : `Open ${name}, an interactive page`}>
          <PageIcon size={14} />
          <span>{gone ? `${name}: ${gone}` : name}</span>
        </button>
        {viewer}
      </span>
    )
  }
  return (
    <span className={s.card} role="group" aria-label={`${name}, an interactive page`} data-testid="page-card" data-page={page.id} data-state={page.state}>
      <span className={s.shot}>
        {page.state === 'ready' ? (
          <img src={thumbnailPath(page.ticket, page.id, 400, page.sha256)} srcSet={thumbnailSrcset(page.ticket, page.id, page.sha256)} alt="" loading="lazy" decoding="async" draggable={false} data-testid="page-still" />
        ) : (
          <span className={s.placeholder} aria-hidden="true" data-testid="page-placeholder">
            <span>{gone ?? name}</span>
          </span>
        )}
        <span className={s.badge}>
          <PageIcon size={14} />
          Interactive page
        </span>
      </span>
      <span className={s.caption}>
        <span>
          <span className={s.name}>{name}</span>
          <span className={s.sub}>{gone ?? pageSize(page.files, page.size)}</span>
        </span>
        {!gone && (
          <Button size="sm" onClick={() => setOpen(true)} aria-label={`Open ${name}`} data-testid="page-open">
            Open
          </Button>
        )}
      </span>
      {viewer}
    </span>
  )
}
