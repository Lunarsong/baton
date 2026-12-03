// Team's "Waiting for you" (ruling R102; R121b), as team.html draws it:
// one panel of rows, oldest first, each with the asking agent's face (a new
// agent's dashed, as it has none yet), the request in one sentence with
// its warning badges and one meta line, then Deny and "Review and approve",
// a quiet button, so Invite a person stays the page's one primary (R92).
// Deny asks for the reason the device is shown, then sends it. "Review and
// approve" opens the request's own card on /approve, where approving
// happens with its checks and its send bar (R53, R64): nothing is approved
// from the row.
//
// What waits is the enrolment requests the viewer could approve, which the
// server lists only to them, then the people whose invitation is unused
// (R102), each a row of the same frame: the person's face, "Invitation for
// qa to PA, as a member", and a meta line saying it is not yet accepted and
// when its link expires, or that it expired. An operator, who alone issues
// a link, gets Reissue link, a quiet button too; an admin is told to ask an
// operator (R121a: the ruling's action, the mock-up's layout). An outside
// agent's workspaces, and an invited person's, are named only where the
// viewer shares them (R109e).
import { useRef, useState } from 'react'
import type { EnrolmentRequestRow } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { requestRowLine, type ApproveItem } from '../../lib/approvals'
import { dateTime, until } from '../../lib/format'
import { invitationState, invitationTo, keepOrder, type TeamRow } from '../../lib/team'
import { newKey } from '../../lib/useSubmit'
import { Button, ButtonLink } from '../../ui/Button'
import { MetaLine, metaFacts } from '../../ui/MetaLine'
import { Panel } from '../../ui/Panel'
import { useToast } from '../../ui/Toast'
import { Avatar } from '../../ui/Who'
import { denyRequest } from '../approve/requests'
import { RequestBadges, requestSentence } from '../approve/RequestRow'
import { useWholeRequests } from '../decide/ApproveTab'
import { ReasonDialog } from './Connections'
import s from './Waiting.module.css'

export function WaitingForYou({
  requests,
  invitations = [],
  operator = false,
  reissue,
  error,
  known,
  now,
  mine,
}: {
  requests: EnrolmentRequestRow[]
  /** The people whose invitation is unused (waitingInvitations). */
  invitations?: TeamRow[]
  /** An operator reissues an invitation's link; an admin asks one. */
  operator?: boolean
  reissue?: { busy: boolean; error?: unknown; run: (handle: string) => Promise<void> }
  error: unknown
  known: boolean
  now: number
  mine: (ws: string) => boolean
}) {
  // Each request whole, for the same warning badges as the Approve tab's row.
  const wholes = useWholeRequests(requests.map((r): ApproveItem => ({ kind: 'request', id: r.id, expires_at: r.expires_at, row: r })))
  const [denying, setDenying] = useState<EnrolmentRequestRow>()
  const toast = useToast()
  // The invitations keep the order they were first shown in, so a reissue
  // never moves a row under the pointer (BAT-31).
  const shown = useRef<string[]>([])
  const listed = keepOrder(shown.current, invitations)
  shown.current = listed.map((r) => r.handle)
  if (!known && !error && invitations.length === 0) return null
  const count = requests.length + invitations.length
  if (count === 0) return error ? <ProblemNotice error={error} title="What waits for you could not be read." /> : null
  return (
    <Panel
      title="Waiting for you"
      count={count}
      countOn
      countTestid="waiting-count"
      note="Oldest first"
      // A region named by its heading, as team.html's section is.
      id="team-waiting"
      className={s.panel}
      testid="team-waiting-panel"
    >
      <ProblemNotice error={error ?? reissue?.error} />
      <ul className={s.rows} data-testid="team-waiting">
        {requests.map((r) => {
          const sentence = requestSentence(r)
          return (
            <li key={r.id} className={s.row} data-testid="team-waiting-item" data-id={r.id}>
              <Avatar handle={r.agent} kind="agent" size={32} pending={!!r.new_agent} className={s.face} />
              <div className={s.text}>
                <div className={s.title} data-testid="team-waiting-title">
                  {/* Handles and hosts move to the next line whole (round 1, R1-22). */}
                  <span>
                    <span className="ident">{r.agent}</span>
                    {r.new_agent ? ' (a new agent)' : ''} asks to connect from <span className="ident">{r.host_label}</span>
                  </span>
                  <RequestBadges r={r} whole={wholes[r.id]} />
                </div>
                <MetaLine className={s.meta} testid="team-waiting-line">
                  {['Connection request', ...metaFacts(requestRowLine(r, now, wholes[r.id], mine))]}
                </MetaLine>
              </div>
              <div className={s.actions}>
                <Button variant="ghost" onClick={() => setDenying(r)}>
                  Deny<span className="sr-only">: {sentence}</span>
                </Button>
                <ButtonLink to={`/approve/${r.id}`}>
                  Review and approve<span className="sr-only">: {sentence}</span>
                </ButtonLink>
              </div>
            </li>
          )
        })}
        {listed.map((r) => {
          const expired = invitationState(r.invitation, now) === 'expired'
          const at = r.invitation?.expires_at
          return (
            <li key={`invitation-${r.handle}`} className={s.row} data-testid="team-waiting-invitation" data-handle={r.handle} data-state={expired ? 'expired' : 'pending'}>
              <Avatar handle={r.handle} kind="human" size={32} className={s.face} />
              <div className={s.text}>
                <div className={s.title}>
                  <span data-testid="team-waiting-invitation-title">
                    Invitation for <span className="ident">{r.handle}</span>
                    {invitationTo(r, mine)}
                  </span>
                </div>
                <MetaLine className={s.meta} testid="team-waiting-line">
                  {expired ? ['Not accepted', 'the link expired and no longer works'] : ['Not yet accepted', at ? `the link expires ${until(at, now)}, ${dateTime(at)}` : '']}
                </MetaLine>
              </div>
              <div className={s.actions}>
                {operator && reissue ? (
                  <Button busy={reissue.busy} onClick={() => void reissue.run(r.handle)} data-testid="invitation-reissue">
                    Reissue link<span className="sr-only"> for {r.handle}</span>
                  </Button>
                ) : (
                  <span className={s.meta} data-testid="invitation-ask-operator">
                    Ask an operator to reissue the link.
                  </span>
                )}
              </div>
            </li>
          )
        })}
      </ul>
      {denying && (
        <ReasonDialog
          title={`Deny ${denying.agent} on ${denying.host_label}`}
          lead="The device is shown your reason, and nothing connects."
          action="Deny"
          onClose={() => setDenying(undefined)}
          send={async (reason) => {
            await denyRequest(denying.id, reason, newKey())
            toast(`${denying.agent} on ${denying.host_label} denied.`, 'success')
            setDenying(undefined)
          }}
        />
      )}
    </Panel>
  )
}
