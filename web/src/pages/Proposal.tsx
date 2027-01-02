// /p/:key (slice 2b follow-up plan, section 6): one proposal of an admin
// operation, its card whole (full=true: the body and diff uncut), and
// Approve or Deny through 2b's Send bar with its 10-second undo. Approve
// sends the proposed operation with the stored body unchanged; the
// operation's own floor and access apply, so an admin or an operator
// approves on the web, as they would send it themselves. A document's edit
// is reviewed on the document's page and a focus change that waits on its
// own in Projects, so this address goes there in its place: the step back
// from it is the page before this one.
import { useEffect, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { Page } from '../components/Page'
import type { ProposalView } from '../api/types'
import { proposalHeading } from '../lib/proposalWhy'
import { editedDoc, proposalLink } from '../lib/docProposal'
import { useNow } from '../lib/hooks'
import { useSubmit } from '../lib/useSubmit'
import { ErrorState } from '../ui/ErrorState'
import { firstProposalDraft, ProposalFlow } from './approve/Flow'
import { newProposalDraft, ProposalFacts, proposalState, type ProposalDraft } from './approve/ProposalCard'
import { ApproveNext } from './approve/Next'
import { getProposal } from './approve/requests'
import { useArcsLevel } from './arcs/data'
import d from './decide/Decide.module.css'
import { useOnRedaction } from '../lib/redacted'
import { setTitle } from '../lib/title'
import { decisionsHref } from '../lib/dashboard'

export function ProposalPage() {
  const { key = '' } = useParams()
  const now = useNow(5_000)
  const [p, setP] = useState<ProposalView>()
  const [draft, setDraft] = useState<ProposalDraft>(newProposalDraft)
  // Sent from this page: its next step follows the outcome (round 2, R2-78).
  const [acted, setActed] = useState(false)
  const arcs = useArcsLevel(key.replace(/-P\d+$/, ''))

  const load = useSubmit(async () => {
    const got = (await getProposal(key, true)).proposal
    setP(got)
    // Approving is the Send bar's (ruling R92); one that cannot be approved starts at Deny.
    setDraft((dr) => (dr.choice === '' ? firstProposalDraft(got) : dr))
  })
  useEffect(() => {
    setTitle(`${key} · Baton`)
    void load.run()
    // Once per key.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  // A redaction may have taken words out of it, and with them its approval.
  useOnRedaction(() => void load.run())

  if (!p) {
    return (
      // The bare key, as a ticket's and a decision's frames are titled; the
      // line under it carries the noun (round 3, R3-69).
      <Page testid="proposal-page" title={key} titleClassName={d.pageTitle} width={1000} docTitle={key} loading={load.error ? undefined : 'Loading the proposal'}>
        {load.error ? <ErrorState error={load.error} what={key} title="The proposal could not be read." onRetry={() => load.run()} /> : null}
      </Page>
    )
  }

  const page = proposalLink(p)
  // Someone with no projects permission reads a focus change here: its page in Projects is closed to them.
  if (page !== `/p/${p.key}` && !acted && (editedDoc(p) || arcs !== 'none')) return <Navigate to={page} replace />

  const state = proposalState(p, now)

  return (
    <Page
      testid="proposal-page"
      // decision.html's frame, 1,000 pixels, as a request's card.
      width={1000}
      data={{ state }}
      docTitle={p.key}
      // On a phone the actions go under its title, as an item page's (R3-05).
      item
      // The subject as the heading, in words; the key in the breadcrumb (critique C-12).
      // The tab's own word in the crumbs (round 2, R2-57).
      crumbs={[{ label: 'Dashboard', to: decisionsHref() }, { label: 'Approve', to: decisionsHref('?tab=approve') }, { label: p.key }]}
      crumbsTestid="proposal-crumbs"
      // The change in a few words; the server's sentence in the tooltip (round 3, R3-28).
      title={<span data-testid="proposal-what" title={p.what}>{proposalHeading(p)}</span>}
      // In a decision's question's role (decision.html's .d-head h1).
      titleClassName={d.pageTitle}
      // Its key, operation, state and time left in the page's meta row, as
      // a decision's are (round 2, R2-57); the card leaves them out here.
      meta={<ProposalFacts p={p} now={now} />}
    >
      <ProposalFlow key={p.key} p={p} setP={setP} draft={draft} setDraft={setDraft} onActed={() => setActed(true)} now={now} />
      {acted && state !== 'pending' && <ApproveNext current={p.key} now={now} />}
    </Page>
  )
}
