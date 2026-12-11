// A history row's proposal (R82g, BAT-42): an approved proposal's events
// name it and its proposer, so the row says whose proposal the change
// approved, linked to the proposal. The event names the proposer by actor
// id; the handle comes from the proposal, for a reader who may read it.
import { Link } from 'react-router'
import { editedDoc, proposalLink } from '../../lib/docProposal'
import { actorShort } from '../../lib/format'
import { useProposal } from '../approve/requests'

export function ProposedBy({ proposal }: { proposal: string }) {
  const p = useProposal(proposal).data?.proposal
  const by = p?.proposed.by
  // The handle alone: the row's identity line carries hosts and sessions.
  const who = by ? by.handle || actorShort(by) : ''
  return (
    <span data-testid="history-proposal">
      , approving {who ? `${who}’s proposal` : 'proposal'} <Link to={proposalLink(proposal, p && editedDoc(p))}>{proposal}</Link>
    </span>
  )
}
