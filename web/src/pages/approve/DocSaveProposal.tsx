// A proposed edit to a document on a proposal's card: which sections it
// changes, and the way to its review on the document's page, where each
// change shows formatted. Where the document cannot be read (its page's
// fallback), the card shows the text proposed, formatted.
import type { ElementType } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import type { ProposalView } from '../../api/types'
import { Markdown } from '../../components/Markdown'
import { changeBadge } from '../../lib/docHistory'
import { editedDoc, namePictures, proposalLink } from '../../lib/docProposal'
import { projectWords } from '../../lib/problem'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import s from './Approve.module.css'

export function DocSaveProposal({ p, page, Title }: { p: ProposalView; page: boolean; Title: ElementType }) {
  const ws = p.params?.ws ?? ''
  const doc = editedDoc(p) ?? ''
  const open = p.state === 'pending' && !page
  const approval = useApi(open && doc ? `doc.approval:${doc}:${p.key}` : null, () =>
    call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/proposals/{proposal}', { params: { path: { ws, doc, proposal: p.key } } })),
  ).data
  const changes = approval?.sections
  const refused = approval?.refused
  const text = (p.body as { text?: string } | null)?.text
  if (page) {
    return text ? (
      <>
        <Title className={s.partTitle}>The whole document as proposed</Title>
        <Markdown text={namePictures(text)} data-testid="proposal-doc-text" />
      </>
    ) : null
  }
  return (
    <div data-testid="proposal-doc">
      {refused && (
        // Approving would be refused: the review says which sections changed since, and who changed them.
        <Alert tone="warning" testid="proposal-doc-stale" title={`${p.key} no longer applies.`}>
          {projectWords(refused.detail)}
        </Alert>
      )}
      {changes && changes.length > 0 && (
        <>
          <Title className={s.partTitle}>Sections it changes</Title>
          <ul className={s.scopeList} data-testid="proposal-doc-sections">
            {changes.map((c) => {
              const b = changeBadge(c.change)
              return (
                <li key={c.id}>
                  {c.heading} <Badge tone={b.tone}>{b.word}</Badge>
                </li>
              )
            })}
          </ul>
        </>
      )}
      <p>
        <Link to={proposalLink(p)} data-testid="proposal-doc-review">
          Review the change to the document
        </Link>
      </p>
    </div>
  )
}
