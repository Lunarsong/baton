// A config change on its proposal's page and in Approve together: the list
// its review in the workflow editor has, by the same code (BAT-298). The
// rows are the proposal's own (proposal.get's changes), so whoever reads it
// has them; what the change does to tickets and the notes for coordinators
// are config.validate's, for a reader in the workspace. In a batch, and on
// a phone, the list folds: no rule it takes away is ever only in the fold.
import { useState } from 'react'
import { Link } from 'react-router'
import { useConfig } from '../../api/queries'
import type { ProposalView } from '../../api/types'
import { COORDINATOR_MOVE_ADDED } from '../../lib/coordinators'
import { usePhone } from '../../lib/hooks'
import { reviewLabel } from '../../lib/workflow'
import { ChangeList } from '../workflow/dialogs'
import { useProposalCheck, type ProposedConfig } from '../workflow/proposalCheck'
import d from '../decide/Decide.module.css'
import s from './Approve.module.css'

export function ConfigProposal({ p, state, batch, Title }: { p: ProposalView; state: ProposalView['state']; batch: boolean; Title: 'h2' | 'h3' }) {
  const ws = p.params?.ws
  const body = p.body as ProposedConfig | undefined
  const phone = usePhone()
  const now = useConfig(ws).data
  // The config the rows were compared with: an approval's own save does not take its place.
  const [base, setBase] = useState<{ of: unknown; cfg: NonNullable<typeof now> }>()
  if (now && base?.of !== p.changes) setBase({ of: p.changes, cfg: now })
  const check = useProposalCheck(state === 'pending' ? ws : undefined, p.key, body, p.changes)
  const changes = p.changes ?? []
  const approved = state === 'approved'

  // Approved and read again: the server lists no changes then, so it says what it became (round 1, R1-29).
  if (changes.length === 0 && approved)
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
  const version = base?.cfg.config_version
  const moved = !approved && (made !== undefined && version !== undefined ? made !== version : !!p.stale)
  const stored = base?.cfg.config ?? body?.config
  const label = stored ? reviewLabel(body?.config ?? stored, stored, base?.cfg.arc_workflow_effective) : (key: string) => key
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
      {changes.length > 0 ? (
        <div className={s.changes}>
          <ChangeList
            changes={changes}
            more={p.omitted?.changes ?? 0}
            label={label}
            effects={check?.effects ?? []}
            fold={batch || phone}
            notes={(check?.warnings ?? []).filter((v) => v.code === COORDINATOR_MOVE_ADDED)}
            Heading={Title === 'h2' ? 'h3' : 'h4'}
          />
        </div>
      ) : (
        <p className={d.muted} data-testid="proposal-no-change">
          Nothing: the config in force says the same already.
        </p>
      )}
    </>
  )
}

/** "Applied as config version 3.": the version it was made against, plus one, as the server applies it. */
function appliedText(made: number | undefined): string {
  return Number.isInteger(made) ? `Applied as config version ${made! + 1}.` : 'Applied to the config.'
}
