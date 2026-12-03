// A plan step's detail (BAT-143, the owner's option A): "Details" with a
// chevron ends the step's Done when, only on a step that has one, closed
// by default; it opens the detail beneath the step, read whole with
// item.get at the row's version (wholeItem keeps the read, as the plan's
// whole reads are kept), at most 12 lines, then Show all. An @handle in it
// that names a member of the arc's workspace links to them (R390).
import { useMemo } from 'react'
import { ChevronDown } from '../../icons'
import { useApi } from '../../api/useApi'
import { Markdown } from '../../components/Markdown'
import { wsOfTicket } from '../../lib/current'
import { cx } from '../../lib/cx'
import { pageRefs } from '../../lib/interactivePages'
import { Fold } from '../../ui/Fold'
import { Spinner } from '../../ui/Spinner'
import { galleryKey, readGallery } from '../ticket/Gallery'
import { wholeItem } from '../ticket/ItemsBlock'
import s from './StepDetail.module.css'

/** The toggle: a button with aria-expanded and aria-controls, named for its step ("Details of step 2"). */
export function DetailsToggle({ n, open, controls, onToggle, testid = 'step-details' }: { n?: number; open: boolean; controls: string; onToggle: () => void; testid?: string }) {
  return (
    <button type="button" className={s.toggle} aria-expanded={open} aria-controls={controls} onClick={onToggle} data-testid={testid}>
      <ChevronDown size={14} className={cx(s.chevron, open && s.chevronOpen)} />
      Details
      {n ? <span className="sr-only"> of step {n}</span> : null}
    </button>
  )
}

/** The detail, opened: a region labelled for its step, the Markdown folded after 12 lines. */
export function StepDetail({ arc, row, n, id, className }: { arc: string; row: { id: string; version: number }; n?: number; id: string; className?: string }) {
  const read = useApi(`item.detail:${arc}:${row.id}:${row.version}`, () => wholeItem(arc, row))
  // A page the detail cites shows as its card (R400): the refs are the
  // arc's pages from the server's list of its attachments (the Gallery's
  // read), never the text; item.get lists only its evidence's.
  const cites = !!read.data?.detail?.includes('](attachment:')
  const atts = useApi(cites ? galleryKey(arc) : null, () => readGallery(arc))
  const refs = useMemo(() => pageRefs(arc, atts.data?.rows), [arc, atts.data])
  const name = n ? `Details of step ${n}` : 'Details of the step'
  return (
    <div id={id} role="region" aria-label={name} className={cx(s.detail, className)} data-testid="step-detail">
      {read.data ? (
        <Fold lines={12} what={n ? `of step ${n}’s details` : 'of the details'} testid="step-detail-body">
          <Markdown text={read.data.detail ?? ''} headingBase={4} className={s.md} mentions={wsOfTicket(arc)} refs={refs} pictureSet={arc} pagesFrom={n ? `Step ${n}’s details` : 'A step’s details'} />
        </Fold>
      ) : read.loading ? (
        <Spinner size={14} label="Reading the detail" />
      ) : (
        <p className={s.failed}>The detail could not be read. Reload the page to try again.</p>
      )}
    </div>
  )
}
