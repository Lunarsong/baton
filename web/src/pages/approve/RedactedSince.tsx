// An approval refused because a redaction took words out of the text it
// writes over, after the change was proposed (409 text_redacted): what was
// redacted, by whom and why, and the approver's two ways on. The server's
// own fix names a member of the request, which the next Approve sends.
import { Alert } from '../../ui/Alert'
import type { ProblemDoc } from '../../api/client'
import type { ProposalView } from '../../api/types'
import { ITEM_WORDS } from '../../lib/approvals'
import { fieldLabel } from '../../lib/format'
import { andList } from '../../lib/grid'
import { uiText } from '../../lib/problem'

const FIELDS = /: ([\w.]+(?:, [\w.]+)*)(?: and (\d+ more))? (?:was|were) redacted, and now reads? ("redacted by (?:[^"\\]|\\.)*")/

/** What the refusal says was redacted: "The item’s text was redacted … “redacted by lead, …”.", or the server's words where they read otherwise. */
export function redactedWords(detail: string | undefined, p: Pick<ProposalView, 'key' | 'operation'>): string {
  const m = FIELDS.exec(detail ?? '')
  let marker: string | undefined
  try {
    marker = m ? (JSON.parse(m[3]) as string) : undefined
  } catch {
    // The marker's own words are not worth a guess: the server's sentence stands.
  }
  if (!m || !marker) return uiText(detail)
  const names = m[1].split(', ').map((f) => f.replace(/^fields\./, ''))
  const labels = names.map((n) => ITEM_WORDS[n]?.toLowerCase() ?? fieldLabel(n).toLowerCase())
  if (m[2]) labels.push(m[2])
  return `The ${p.operation === 'doc.save' ? 'document' : 'item'}’s ${andList(labels)} ${labels.length > 1 ? 'were' : 'was'} redacted after ${p.key} was proposed, and now ${labels.length > 1 ? 'read' : 'reads'} “${marker}”.`
}

export function RedactedSince({ p, problem, edited }: { p: Pick<ProposalView, 'key' | 'operation' | 'proposed'>; problem: ProblemDoc; edited?: boolean }) {
  const by = p.proposed.by?.handle ?? 'its proposer'
  return (
    <Alert tone="danger" role="alert" testid="approve-redacted" data-code={problem.code} title="Nothing was saved.">
      <p>{redactedWords(problem.detail, p)}</p>
      {edited ? (
        <p>Your text may still hold the words taken out: take them out of it, then Approve again.</p>
      ) : (
        <p>
          {p.key} may still hold the words taken out. If it does not, Approve again. If it does, Deny it and ask {by} for a new one.
        </p>
      )}
    </Alert>
  )
}
