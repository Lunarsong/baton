// The ticket's Approved by review banner (BAT-249, A's ticket): above the
// summary, a green panel naming the review that approved the ticket and
// its author, with the setting it acted under, and Send back while the
// reader may send it back (ticket.get's approval.send_back). Send back asks
// for a reason and moves the ticket by its send-back move from
// next_transitions.
import { useState } from 'react'
import { api, call } from '../../api/client'
import type { components } from '../../api/schema'
import type { Config } from '../../api/types'
import { sendBackMove, type Move } from '../../lib/finished'
import { newKey } from '../../lib/useSubmit'
import { isFinished } from '../../lib/workflow'
import { Button } from '../../ui/Button'
import { BackDialog } from '../dashboard/BackDialog'
import s from './ApprovedByReview.module.css'

type Approval = components['schemas']['TicketApproval']

/** The setting's scope in words: "for task and bug tickets at normal and low priority", or "" for every ticket. */
export function scopeWords(a: Config['approve_by_review'] | undefined): string {
  const and = (xs: readonly string[]) => (xs.length > 1 ? `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}` : (xs[0] ?? ''))
  const types = a?.types ?? []
  const pri = a ? (a.priorities ?? []) : ['normal', 'low']
  const parts = [types.length ? `for ${and(types)} tickets` : '', pri.length ? `at ${and(pri)} priority` : ''].filter(Boolean)
  return parts.join(' ')
}

export function ApprovedByReview(p: { ticket: string; title: string; version: number; approval: Approval; targets: readonly Move[]; cfg: Config | undefined; ws: string; onDone: () => void }) {
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const who = p.approval.reviewer?.handle ?? 'another agent'
  const review = p.approval.review ?? ''
  const scope = scopeWords(p.cfg?.approve_by_review)
  async function go(reason: string) {
    const to = sendBackMove(p.targets, (st) => isFinished(p.cfg, st))
    setBusy(true)
    setError(undefined)
    try {
      if (!to) throw new Error('This ticket offers you no move back to review now. Read it again.')
      await call(() => api.POST('/v1/tickets/{key}/transition', { params: { path: { key: p.ticket } }, body: { to: to.to, expected_version: p.version, reason, idempotency_key: newKey() } }))
      setAsking(false)
      p.onDone()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className={s.banner} aria-label="Approved by review" data-testid="approved-by-review">
      <span className={s.mark} aria-hidden="true">
        ✓
      </span>
      <div className={s.body}>
        <p className={s.head}>
          Approved by {who}’s{' '}
          <a href={`#entry-${review}`} className={s.review} title={review} data-testid="approved-review-link">
            review
          </a>{' '}
          <code className={s.id}>{review}</code>
        </p>
        <p className={s.line}>
          {who} held no claim on this ticket. Approve by review is on in {p.ws}
          {scope ? ` ${scope}` : ''}.{p.approval.send_back ? ' You can send it back until it is done.' : ''}
        </p>
      </div>
      {p.approval.send_back && (
        <Button size="sm" className={s.act} onClick={() => (setError(undefined), setAsking(true))} data-testid="approved-send-back">
          Send back
        </Button>
      )}
      {asking && <BackDialog kind="send" rows={[{ ticket: p.ticket, title: p.title }]} busy={busy} error={error} onCancel={() => setAsking(false)} onGo={(reason) => void go(reason)} />}
    </section>
  )
}
