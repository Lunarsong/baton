// The board's live events make the reads they change stale: the open peek's
// claim among them, so whom a question starts at follows a claim taken,
// released or broken elsewhere (review 40b F5).
import { expect, it } from 'vitest'
import type { FeedEvent } from '../../api/types'
import { heardReads } from './heard'

const ev = (type: string, tickets: string[] = []) => ({ seq: 1, at: 0, type, object_type: 'ticket', object: tickets[0] ?? 'x', version: 1, tickets, actor: { kind: 'agent', handle: 'impl-1' } }) as unknown as FeedEvent

it('a claim event makes its ticket’s claim stale, with the ticket; another event only the ticket; a config event the config', () => {
  const keys = heardReads([ev('claim.taken', ['PA-7']), ev('ticket.transitioned', ['PA-8']), ev('config.updated')], 'PA')
  expect(keys).toContain('claim:PA-7')
  expect(keys).toContain('ticket.get:PA-7')
  expect(keys).toContain('ticket.get:PA-8')
  expect(keys).not.toContain('claim:PA-8')
  expect(keys).toContain('config.get:PA')
})
