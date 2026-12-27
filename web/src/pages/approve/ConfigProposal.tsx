// A config change on its proposal's page and in Approve together: the list
// its review in the workflow editor has, by the same code (BAT-298). The
// rows are the proposal's own (proposal.get's changes), so whoever reads it
// has them; what the change does to tickets and the notes for coordinators
// are config.validate's, for a reader in the workspace. In a batch, and on
// a phone, the list folds: no rule it takes away, and no right it gives, is
// ever only in the fold. A card cut to its 8 KB is read whole for its rows.
import { useState } from 'react'
import { Link } from 'react-router'
import { useConfig } from '../../api/queries'
import { useApi } from '../../api/useApi'
import type { ProposalView } from '../../api/types'
import { COORDINATOR_MOVE_ADDED } from '../../lib/coordinators'
import { usePhone } from '../../lib/hooks'
import { reviewLabel } from '../../lib/workflow'
import { ChangeList } from '../workflow/dialogs'
import { useProposalCheck, type ProposedConfig } from '../workflow/proposalCheck'
import { approveKeys, getProposal } from './requests'
import d from '../decide/Decide.module.css'
import s from './Approve.module.css'

export function ConfigProposal({ p: card, state, batch, locked, Title }: { p: ProposalView; state: ProposalView['state']; batch: boolean; locked?: boolean; Title: 'h2' | 'h3' }) {
  const cut = !!(card.omitted?.changes || card.omitted?.body_bytes || card.changes?.some((c) => c.cut))
  const whole = useApi(cut ? `${approveKeys.proposal(card.key)}:whole` : null, () => getProposal(card.key, true)).data?.proposal
  const p = cut && whole?.version === card.version ? whole : card
  const ws = p.params?.ws
  const body = p.body as ProposedConfig | undefined
  const phone = usePhone()
  const now = useConfig(ws).data
  const approved = state === 'approved'
  // The config the rows are compared with, as last read: an approval's own save does not take its place.
  const [base, setBase] = useState(now)
  if (now && now !== base && !locked && !approved) setBase(now)
  const check = useProposalCheck(state === 'pending' ? ws : undefined, p.key, body, p.changes)
  const changes = p.changes ?? []
  const more = p.omitted?.changes ?? 0

  // Approved and read again: the server lists no changes then, so it says what it became (round 1, R1-29).
  if (changes.length + more === 0 && approved)
    return (
      <>
        <Title className={s.partTitle}>Changed</Title>
        <p className={d.muted} data-testid="proposal-applied">
          {appliedText(body?.expected_version)}
          {ws && (
            <>
              {' '}
              <Link to={`/w/${ws}/admin/workflow`}>Open the workflow</Link>
            </>
          )}
        </p>
      </>
    )

  const made = body?.expected_version
  // A config read before the save that made the proposal stale does not say which version is in force.
  const version = base?.config_version !== made ? base?.config_version : undefined
  // A pending one's rows are as the server read them, which says whether the config had changed by then.
  const moved = state === 'pending' ? !!p.stale : !approved && made !== undefined && version !== undefined
  const stored = base?.config ?? body?.config
  const label = stored ? reviewLabel(body?.config ?? stored, stored, base?.arc_workflow_effective) : (key: string) => key
  return (
    <>
      <Title className={s.partTitle}>{approved ? 'Changed' : 'Changes'}</Title>
      {/* The workflow editor's review draws it as the map, with what it does to tickets (slice 2d, R64). */}
      {state === 'pending' && ws && (
        <p className={d.muted}>
          <Link to={`/w/${ws}/admin/workflow?proposal=${p.key}`} data-testid="proposal-in-editor">
            Review it in the workflow editor
          </Link>
        </p>
      )}
      {moved && (
        <p className={d.muted} data-testid="proposal-against">
          Compared with {version !== undefined ? `version ${version}, ` : 'the config '}in force now{made !== undefined ? `. It was made against version ${made}` : ''}, so what was saved since shows here as undone.
        </p>
      )}
      {changes.length + more > 0 ? (
        <div className={s.changes}>
          <ChangeList
            changes={changes}
            more={more}
            label={label}
            effects={check?.effects ?? []}
            fold={batch || phone}
            notes={(check?.warnings ?? []).filter((v) => v.code === COORDINATOR_MOVE_ADDED)}
            Heading={Title === 'h2' ? 'h3' : 'h4'}
          />
        </div>
      ) : (
        <p className={d.muted} data-testid="proposal-no-change">
          {p.diff?.length ? 'No changed state, move, rule or setting to list, though the config is written differently: the proposal’s JSON has it whole.' : 'Nothing: the config in force says the same already.'}
        </p>
      )}
    </>
  )
}

/** "Applied as config version 3.": the version it was made against, plus one, as the server applies it. */
function appliedText(made: number | undefined): string {
  return Number.isInteger(made) ? `Applied as config version ${made! + 1}.` : 'Applied to the config.'
}
