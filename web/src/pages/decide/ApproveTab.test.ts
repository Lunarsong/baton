import { describe, expect, it, vi } from 'vitest'
import type { OwedRow, ProposalView } from '../../api/types'
import type { ApproveItem } from '../../lib/approvals'
import { approveProposal } from '../approve/requests'
import { newProposalDraft } from '../approve/ProposalCard'
import { approvalRowHref, approvalRowWords, batchItems, cardRead, sendProposal } from './ApproveTab'

vi.mock('../approve/requests', async (orig) => ({ ...(await orig<object>()), approveProposal: vi.fn(async () => ({})), denyProposal: vi.fn(async () => ({})) }))

describe('approvalRowHref', () => {
  const row = (r: Partial<OwedRow>): OwedRow => ({ section: 'approve', kind: 'approval', workspace: 'PA', what: 'Gift card codes', since: 0, read: 'ticket.get', ...r })
  it('opens an approval on its review step, and one asked only to weigh in on at its ticket, where the weigh-in card is, never the move picker (R406 part 4)', () => {
    expect(approvalRowHref(row({ ticket: 'PA-9' }), 'PA')).toBe('/t/PA-9?review&from=decide&ws=PA')
    expect(approvalRowHref(row({ ticket: 'PA-9', lean: true, shared_by: 'lead' }), 'PA')).toBe('/t/PA-9')
  })
  it('reads Review and who moved it there, and Weigh in and who asks their view for one asked only to weigh in (review 38d, F1)', () => {
    expect(approvalRowWords(row({ ticket: 'PA-9', by: 'impl-1' }))).toEqual({ action: 'Review', who: 'moved here by impl-1' })
    expect(approvalRowWords(row({ ticket: 'PA-9', by: 'impl-1', lean: true, shared_by: 'lead' }))).toEqual({ action: 'Weigh in', who: 'lead asks your view' })
  })
})

describe('batchItems (ui_floor_alone; R444)', () => {
  const proposal = (key: string, lowers_floor?: boolean): ApproveItem => ({
    kind: 'proposal',
    id: key,
    expires_at: 1,
    row: { key, operation: 'config.change', what: 'Change the workflow config of PA', proposer: 'coord-1', state: 'pending', proposed_at: 0, expires_at: 1, version: 1, may_approve: true, lowers_floor },
  })
  it('never takes a config change that lowers the human-only floor: an admin approves it alone', () => {
    const items = [proposal('PA-P1'), proposal('PA-P2', true), proposal('PA-P3', false)]
    expect(batchItems(items.map((item) => ({ kind: 'proposal' as const, item }))).map((i) => i.id)).toEqual(['PA-P1', 'PA-P3'])
  })
})

describe('cardRead (BAT-329)', () => {
  const p = { key: 'PA-P4', operation: 'lint_allow.add', state: 'pending', may_approve: true } as ProposalView
  it('lets go of an Approve that a redaction has made impossible, so the other cards can be sent, and of no other answer', () => {
    const card = (choice: 'approve' | 'deny') => ({ id: p.key, draft: { ...newProposalDraft(choice), reason: 'Typed' } })
    expect(cardRead(card('approve'), { ...p, redacted: true })).toMatchObject({ id: 'PA-P4', p: { redacted: true }, draft: { choice: '', reason: 'Typed' } })
    expect(cardRead(card('deny'), { ...p, redacted: true }).draft.choice).toBe('deny')
    expect(cardRead(card('approve'), p).draft.choice).toBe('approve')
  })
})

describe('sendProposal (BAT-231)', () => {
  it('sends the moves a person unticked on a projects move card in the batch, as its own page does', async () => {
    const p = { key: 'PA-P4', operation: 'arcs.move' } as ProposalView
    await sendProposal(p, { ...newProposalDraft('approve'), skip: ['PA-5'] }, 'k:0')
    expect(vi.mocked(approveProposal)).toHaveBeenCalledWith(p, 'k:0', undefined, undefined, ['PA-5'], false)
  })
})
