// The line at the top of a proposal, the same on every kind's page
// (lib/proposalWhy): who asks for it, why it waits and what approving does.
import type { ReactNode } from 'react'
import { approvalWhy, type WhyOf } from '../../lib/proposalWhy'
import s from './Approve.module.css'

/** Text whose handles stay whole at a line's end, where the browser would break one at its hyphen. */
export function whole(text: string, ...handles: (string | undefined)[]): ReactNode {
  const named = handles.filter((h) => h?.includes('-')).map((h) => h!.replaceAll('.', '\\.'))
  if (named.length === 0) return text
  return text.split(new RegExp(`(${named.join('|')})`)).map((t, i) => (i % 2 ? <span key={i} className={s.whole}>{t}</span> : t))
}

export function ApprovalWhy({ p, saves, testid = 'proposal-why' }: { p: WhyOf; saves?: number; testid?: string }) {
  const w = approvalWhy(p, saves)
  if (!w) return null
  return (
    <p className={s.why} data-testid={testid}>
      <b>{whole(w.who, p.proposed.by?.handle)}</b> {whole(w.rule, p.proposed.by?.handle)}
      {w.does && ` ${w.does}`}
    </p>
  )
}
