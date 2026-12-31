// The reads and writes of approving (slice 2b follow-up plan, section 2):
// enrolment requests, proposals and grants, each under a cache key that a
// write invalidates by name.
import { api, call } from '../../api/client'
import type { EnrolmentApproveBody, ProposalView } from '../../api/types'
import { invalidate, useApi } from '../../api/useApi'
import { saidRedacted } from '../../lib/redacted'
import { approvalRequest, withEdits, type ApprovalEdit, type ProposalConfirm } from '../../lib/approvals'
import { othersProposals } from '../../lib/focusDraft'
import { allPages } from '../../lib/pages'
import { useSession } from '../../session'

export const approveKeys = {
  requests: 'enrolment.list:pending',
  request: (id: string) => `enrolment.get:${id}`,
  proposals: 'proposal.list:pending',
  proposal: (key: string) => `proposal.get:${key}`,
  grants: 'grant.list',
  grant: (id: string) => `grant.get:${id}`,
  /** Every cached read the Approve tab shows. */
  any: (k: string) => k.startsWith('enrolment.') || k.startsWith('proposal.') || k.startsWith('needs.get'),
}

/** The pending requests the caller could approve, soonest expiry first. */
export function useRequests(enabled = true) {
  return useApi(enabled ? approveKeys.requests : null, () => allPages((cursor?: string) => call(() => api.GET('/v1/enrolment-requests', { params: { query: { limit: 50, cursor } } })), 'requests'))
}

/** The pending proposals the caller may approve: never their own, which proposal.list also returns (R262). */
export function useProposals(enabled = true) {
  const handle = useSession().me?.person.handle
  return useApi(enabled ? approveKeys.proposals : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/proposals', { params: { query: { limit: 50, cursor } } })), 'proposals').then((r) => ({ ...r, proposals: othersProposals(r.proposals, handle) })),
  )
}

export async function getRequest(id: string) {
  return (await call(() => api.GET('/v1/enrolment-requests/{id}', { params: { path: { id } } }))).request
}

export function useRequest(id: string | undefined) {
  return useApi(id ? approveKeys.request(id) : null, () => getRequest(id!))
}

/** The one pending request with this code: 404 when none has it. */
export async function findByCode(code: string) {
  const page = await call(() => api.GET('/v1/enrolment-requests', { params: { query: { user_code: code, limit: 1 } } }))
  const row = page.requests?.[0]
  if (!row) return undefined
  return getRequest(row.id)
}

export async function approveRequest(id: string, body: Omit<EnrolmentApproveBody, 'idempotency_key'>, key: string) {
  const r = await call(() => api.POST('/v1/enrolment-requests/{id}/approve', { params: { path: { id } }, body: { ...body, idempotency_key: key } }))
  invalidate(approveKeys.any)
  return r
}

export async function denyRequest(id: string, reason: string, key: string) {
  const r = await call(() => api.POST('/v1/enrolment-requests/{id}/deny', { params: { path: { id } }, body: { reason, idempotency_key: key } }))
  invalidate(approveKeys.any)
  return r
}

export async function getProposal(key: string, full = false) {
  return call(() => api.GET('/v1/proposals/{key}', { params: { path: { key }, query: full ? { full: true } : {} } }))
}

export function useProposal(key: string | undefined) {
  return useApi(key ? approveKeys.proposal(key) : null, () => getProposal(key!))
}

/**
 * Approves a proposal: reads it whole (the card's body may be cut), then
 * sends its operation with the stored body, proposal and a key added (and,
 * for a connection's powers, confirm). Every read the operation may change
 * is fetched again: configs, connections, members, people and agents, so
 * agent.list shows an agent an approval made. A move's approval sends the
 * confirms its person gave (R246), and its ticket is read again. over: its
 * person was told of a redaction of what it changes, and approves it again.
 * Refused for one, what it changes is read again.
 */
export async function approveProposal(p: Pick<ProposalView, 'key'>, key: string, confirms: readonly ProposalConfirm[] = [], edit?: ApprovalEdit, skip: readonly string[] = [], over = false): Promise<unknown> {
  const whole = (await getProposal(p.key, true)).proposal
  const req = approvalRequest(whole, key, undefined, confirms, over)
  // The moves of an arcs.move its person unticked, left out (BAT-231).
  if (whole.operation === 'arcs.move' && skip.length > 0) req.body = { ...(req.body as Record<string, unknown>), skip: [...skip] }
  // A person's edited approval of a document's proposed edit sends their text (R330).
  if (edit) req.body = withEdits(req.body, edit)
  const send = () => {
    const opts = { body: req.body as never }
    switch (req.method) {
      case 'PUT':
        return api.PUT(req.path as never, opts as never)
      case 'PATCH':
        return api.PATCH(req.path as never, opts as never)
      default:
        return api.POST(req.path as never, opts as never)
    }
  }
  const body = await call(send as () => Promise<{ data?: unknown; error?: unknown; response: Response }>).catch((e: unknown) => {
    if (saidRedacted(e)) invalidate((k) => k.startsWith('item.'))
    throw e
  })
  invalidate(approveKeys.any)
  invalidate((k) => k.startsWith('config.get:') || k.startsWith('connection.') || k.startsWith('member.') || k.startsWith('person.') || k.startsWith('agent.') || k.startsWith('ticket.') || k.startsWith('event.read:ticket:'))
  return body
}

export async function denyProposal(key: string, reason: string, idem: string) {
  const r = await call(() => api.POST('/v1/proposals/{key}/deny', { params: { path: { key } }, body: { reason, idempotency_key: idem } }))
  invalidate(approveKeys.any)
  return r
}

export function useGrants(enabled = true) {
  return useApi(enabled ? approveKeys.grants : null, () => allPages((cursor?: string) => call(() => api.GET('/v1/grants', { params: { query: { limit: 50, cursor } } })), 'grants'))
}

export async function getGrant(id: string) {
  return (await call(() => api.GET('/v1/grants/{id}', { params: { path: { id } } }))).grant
}
