// The line at the top of a proposal, the same on every kind's page
// (lib/proposalWhy): who asks for it, why it waits and what approving does.
import { approvalWhy, type WhyOf } from '../../lib/proposalWhy'
import s from './Approve.module.css'

export function ApprovalWhy({ p, saves, testid = 'proposal-why' }: { p: WhyOf; saves?: number; testid?: string }) {
  const w = approvalWhy(p, saves)
  if (!w) return null
  return (
    <p className={s.why} data-testid={testid}>
      <b>{w.who}</b> {w.rule}
      {w.does && ` ${w.does}`}
    </p>
  )
}
