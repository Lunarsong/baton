import { describe, expect, it } from 'vitest'
import type { FeedEvent } from '../api/types'
import { describeEvent, pendingGuards, skippedWaits, summaryChanges } from './events'

function ev(type: string, data: unknown): FeedEvent {
  return { seq: 1, at: 0, type, object_type: 'ticket', object: 't_1', actor: { handle: 'impl-1', kind: 'agent' }, data }
}

describe('describeEvent', () => {
  it('says what a create, a move and an update did', () => {
    expect(describeEvent(ev('ticket.created', { key: 'PA-7', state: 'backlog' }))).toBe('created PA-7 in backlog')
    // A state by its label, as the page names it (BAT-75).
    const label = (st: string) => ({ backlog: 'Backlog', 'wont-fix': "Won't fix" })[st] ?? st
    expect(describeEvent(ev('ticket.created', { key: 'PA-7', state: 'backlog' }), label)).toBe('created PA-7 in Backlog')
    expect(describeEvent(ev('ticket.transitioned', { from: 'backlog', to: 'wont-fix' }), label)).toBe("moved from Backlog to Won't fix")
    expect(describeEvent(ev('ticket.transitioned', { from: 'in-progress', to: 'in-review', fields: { head_revision: 'abc1234', verification: [] } }))).toBe(
      'moved from in-progress to in-review, setting head revision, verification',
    )
    expect(describeEvent(ev('ticket.transitioned', { from: 'done', to: 'ready', reason: 'Regressed in checkout flow' }))).toBe(
      'moved from done to ready: “Regressed in checkout flow”',
    )
    expect(describeEvent(ev('ticket.updated', { set: { labels: ['checkout'], fields: { verification: [] } } }))).toBe('changed labels and field verification')
    expect(describeEvent(ev('ticket.updated', { set: { title: 'Checkout flow: wrong total' } }))).toBe('set title to “Checkout flow: wrong total”')
  })
  // R367, BAT-135: the assignment a claim made is the claim's.
  it('says a claim made its claimer the assignee', () => {
    const data = { key: 'PA-1', set: { assignees: [{ handle: 'impl-1' }] }, was: { assignees: [] } }
    expect(describeEvent(ev('ticket.updated', { ...data, claim: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }))).toBe('became its assignee by claiming it')
    expect(describeEvent(ev('ticket.updated', data))).toBe('changed assignees')
  })
  it('falls back to the type without data', () => {
    expect(describeEvent(ev('ticket.updated', undefined))).toBe('updated the ticket')
    expect(describeEvent(ev('member.added', undefined))).toBe('member.added')
  })
  // Round 3, R3-21: what a Move anyway skipped is on the record, and said.
  it('says a move past the WIP limit, and the waits a move skipped', () => {
    expect(describeEvent(ev('ticket.transitioned', { from: 'ready', to: 'in-progress', confirmed_wip: { state: 'in-progress', limit: 4, count: 4 } }))).toBe(
      'moved from ready to in-progress past its WIP limit (4 of 4)',
    )
    expect(skippedWaits(ev('ticket.transitioned', { confirmed_waits: [{ id: 'w1', kind: 'decision', target: 'PA-D3', since: 1 }, { id: 'w2', kind: 'question', since: 2 }] }))).toEqual({ decisions: ['PA-D3'], others: 1 })
    expect(skippedWaits(ev('ticket.transitioned', {}))).toEqual({ decisions: [], others: 0 })
  })
  it('reads the pending guards of a move', () => {
    expect(pendingGuards(ev('ticket.transitioned', { pending_guards: ['summary.goal'] }))).toEqual(['summary.goal'])
    expect(pendingGuards(ev('ticket.created', {}))).toEqual([])
  })
})

describe('slice 2a events', () => {
  it('says what a summary edit, an append and an entry move did', () => {
    const edit = ev('summary.updated', { key: 'PA-7', set: { status: 'Fixed.', next_step: 'Ship it.' }, pending_guards: [] })
    expect(describeEvent(edit)).toBe('edited the summary: status and next step')
    expect(summaryChanges(edit)).toEqual([
      { field: 'status', label: 'Status', text: 'Fixed.' },
      { field: 'next_step', label: 'Next step', text: 'Ship it.' },
    ])
    expect(summaryChanges(ev('summary.updated', { key: 'PA-7', set: { status_evidence: [{ url: 'https://ci.example.org/1' }] } }))[0].text).toBe('https://ci.example.org/1')
    expect(describeEvent(ev('entry.appended', { ticket: 'PA-7', type: 'finding', number: 'F2', body: 'x', fields: {}, state: 'open' }))).toBe('added a finding F2')
    expect(describeEvent(ev('entry.appended', { ticket: 'PA-7', type: 'evidence', body: 'x', fields: {}, state: 'current', supersedes: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }))).toBe('added evidence, superseding e_…8X9Y')
    expect(describeEvent(ev('entry.appended', { ticket: 'PA-7', type: 'handoff', body: '', fields: {}, state: 'current' }))).toBe('added a hand-off')
    expect(describeEvent({ ...ev('entry.state_set', { ticket: 'PA-7', from: 'open', to: 'resolved' }), object: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' })).toBe('resolved e_…8X9Y')
    // R209: a question closed with its ticket, and opened again with it.
    expect(describeEvent({ ...ev('entry.state_set', { ticket: 'PA-7', from: 'superseded', to: 'current' }), object: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' })).toBe('restored e_…8X9Y')
    expect(describeEvent({ ...ev('entry.state_set', { ticket: 'PA-7', from: 'open', to: 'closed', reason: 'done' }), object: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' })).toBe('closed e_…8X9Y with the ticket')
    expect(describeEvent({ ...ev('entry.state_set', { ticket: 'PA-7', from: 'closed', to: 'open' }), object: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' })).toBe('opened e_…8X9Y again with the ticket')
  })
})
