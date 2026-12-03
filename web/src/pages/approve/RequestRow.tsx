// One connection request as a row (round 1, R1-43): the same sentence,
// the same warning badges and the whole row as its link, on the Approve
// tab and in Team's "Waiting for you"; /approve's card is titled with the
// same sentence.
import { Link } from 'react-router'
import type { EnrolmentRequestRow, EnrolmentRequestView } from '../../api/types'
import { blockedText, requestRowLine } from '../../lib/approvals'
import { Badge } from '../../ui/Badge'
import s from '../decide/Decide.module.css'
import a from './Approve.module.css'
import { MetaLine, metaFacts } from '../../ui/MetaLine'

/** "coord-1 (a new agent) asks to connect from box-k". */
export function requestSentence(r: Pick<EnrolmentRequestRow, 'agent' | 'new_agent' | 'host_label'>): string {
  return `${r.agent}${r.new_agent ? ' (a new agent)' : ''} asks to connect from ${r.host_label}`
}

/** The request's warnings as badges: what the card will ask the approver to check. */
export function RequestBadges({ r, whole }: { r: EnrolmentRequestRow; whole?: EnrolmentRequestView }) {
  return (
    <span className={s.rowBadges}>
      {/* The card's alert carries the danger; the row's mark is neutral (round 2, R2-50). */}
      {whole && blockedText(whole) ? (
        <Badge outline testid="request-badge">
          cannot be approved
        </Badge>
      ) : (
        r.new_agent && (
          <Badge tone="warning" testid="request-badge">
            new agent
          </Badge>
        )
      )}
      {(r.scopes ?? []).includes('decide') && (
        <Badge tone="warning" testid="request-badge">
          decide
        </Badge>
      )}
      {whole && !whole.address_seen && (
        <Badge tone="warning" testid="request-badge">
          new address
        </Badge>
      )}
      {whole?.label_in_use && (
        <Badge tone="warning" testid="request-badge">
          label in use
        </Badge>
      )}
    </span>
  )
}

/**
 * The row: its sentence, its warning badges and one meta line it builds
 * itself, the same wherever it is shown (round 2, R2-63).
 */
export function RequestRowLink({ r, whole, now, mine, lineTestid = 'approve-row-line' }: { r: EnrolmentRequestRow; whole?: EnrolmentRequestView; now: number; mine?: (ws: string) => boolean; lineTestid?: string }) {
  // Its card's page, on a desktop and on a phone (R161).
  return (
    <Link to={`/approve/${r.id}`} className={s.rowLink}>
      {/* Its sentence and its marks on one line, as Decide's rows have them. */}
      <span className={s.rowTop}>
        <span className={s.rowQuestion}>
          {/* Handles and hosts move to the next line whole, never split at a
              hyphen (round 1, R1-22). */}
          <span className={a.rowKind}>Connection request</span> <span className="ident">{r.agent}</span>
          {r.new_agent ? ' (a new agent)' : ''} asks to connect from <span className="ident">{r.host_label}</span>
        </span>
        <RequestBadges r={r} whole={whole} />
      </span>
      {/* Each fact whole on a wrap (round 3, R3-40). */}
      <MetaLine className={s.rowMeta} testid={lineTestid}>
        {metaFacts(requestRowLine(r, now, whole, mine))}
      </MetaLine>
    </Link>
  )
}
