// The review step as a sheet (components/ReviewStep.tsx): the kit's side
// panel at 560 pixels over the page it opened from, or at the panel's width
// in the ticket panel's place (DC-G2); on a phone it fills the screen.
// Closed, it gives focus back to what opened it, else to the ticket's card
// where the board draws it now, else to the ticket page's Move.
import type { Target, TicketView } from '../api/types'
import { cx } from '../lib/cx'
import { guard } from '../lib/guard'
import { Dialog } from '../ui/Dialog'
import { useReviewParts, type ReviewDone, type ReviewOpen, type ReviewOutcome } from './ReviewStep'
import type { AsksDraft } from './StillToDo'
import s from './ReviewStep.module.css'

export interface ReviewSheetProps {
  open: ReviewOpen
  busy: boolean
  done?: ReviewDone
  problem?: unknown
  inPeek?: boolean
  /** Back to the list closes the sheet: the list is the page under it (the board). */
  backCloses?: boolean
  onSend: (t: TicketView, target: Target, outcome: ReviewOutcome, reason: string | undefined, told: string[], asks?: AsksDraft) => void
  onClose: () => void
}

const returnsToCard = guard('ui_review_returns_focus', "the review step, closed after its move redrew the ticket's card in its new column, leaves focus on the page, not on the card")

/**
 * Where focus goes when the review step closes and what opened it is gone:
 * the card's old link, or its For you chip, which the board drew again in
 * the card's new column after the move (BAT-23; review round 3, S1). The
 * ticket's card where it stands now, brought into view, else the ticket
 * page's Move.
 */
export function reviewReturn(key: string): () => HTMLElement | null {
  return () => {
    if (returnsToCard.off()) return null
    const link = document.querySelector<HTMLElement>(`[data-card-link="${CSS.escape(key)}"]`)
    link?.closest('article')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
    return link ?? document.querySelector<HTMLElement>('[data-testid="move-ticket"]')
  }
}

export function ReviewSheet({ open, busy, done, problem, inPeek, backCloses, onSend, onClose }: ReviewSheetProps) {
  const parts = useReviewParts({ open, busy, done, problem, backCloses, onSend, onClose })
  return (
    <Dialog
      title={parts.title}
      kicker={parts.kicker}
      side
      className={cx(s.sheet, inPeek && s.inPeek)}
      onClose={onClose}
      dirty={parts.dirty}
      footer={parts.footer}
      testid="review-sheet"
      returnFocus={reviewReturn(open.key)}
      // After the move, its line has the focus, as the sent card's has (R1-35).
      initialFocus={done ? '[role="status"]' : undefined}
    >
      {parts.body}
    </Dialog>
  )
}
