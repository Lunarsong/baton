// What comes after an approval is sent (round 2, R2-78): the next item
// waiting for the viewer's approval, in the Approve source's order (a
// ticket's review step, a request's or a proposal's card), or the way back
// to Decide's Approve tab, as a decision's card offers its next decision
// (round 1, R1-09; slice 2c plan, section 0).
import { useNeedsSection } from '../../api/queries'
import { proposalTitle } from '../../lib/approvals'
import { proposalLink } from '../../lib/docProposal'
import { reviewHref } from '../../lib/review'
import { ButtonLink } from '../../ui/Button'
import { NextStep } from '../../ui/NextStep'
import { approveItems, useApproveQueue } from '../decide/ApproveTab'
import s from './Approve.module.css'
import { decisionsHref } from '../../lib/dashboard'

export function ApproveNext({ current, now }: { current: string; now: number }) {
  const queue = useApproveQueue(now)
  const source = useNeedsSection('approve')
  const next = approveItems(queue.items, source.data?.rows ?? undefined).find((i) => (i.kind === 'approval' ? true : i.item.id !== current))
  return (
    <p className={s.next} data-testid="approve-next">
      {next ? (
        next.kind === 'approval' ? (
          <NextStep to={reviewHref(next.row.ticket!, 'decide')} lead="Next: " label={`${next.row.ticket} · ${next.row.what}`} testid="approve-next-link" />
        ) : (
          <NextStep
            to={next.item.kind === 'proposal' ? proposalLink(next.item.id, next.item.row.doc) : `/approve/${next.item.id}`}
            lead="Next: "
            label={next.item.kind === 'proposal' ? `${next.item.id} · ${proposalTitle(next.item.row)}` : `${next.item.row.agent} on ${next.item.row.host_label}`}
            testid="approve-next-link"
          />
        )
      ) : (
        <ButtonLink to={decisionsHref('?tab=approve')} data-testid="approve-back">
          Back to Decisions
        </ButtonLink>
      )}
    </p>
  )
}
