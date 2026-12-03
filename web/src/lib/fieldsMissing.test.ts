import { describe, expect, it } from 'vitest'
import type { FeedEvent } from '../api/types'
import { fieldsMissingWords, lastRemap } from './fieldsMissing'

let seq = 0
function ev(type: string, data: unknown, handle = 'pat'): FeedEvent {
  return { seq: ++seq, at: 0, type, object_type: 'ticket', object: 't_1', actor: { handle, kind: 'human' }, data }
}

describe('lastRemap', () => {
  const into = ev('ticket.transitioned', { from: 'backlog', to: 'qa' }, 'impl-3')
  const remap = ev('ticket.state_remapped', { key: 'PB-4', from: 'qa', to: 'in-review', config_version: 6, fields_missing: ['head_revision'] })
  it('finds the workflow save that mapped the ticket into its state', () => {
    expect(lastRemap([into, ev('ticket.updated', { set: { title: 'x' } }), remap, ev('ticket.updated', { set: { fields: {} } })], 'in-review')).toEqual({ by: 'pat', from: 'qa', version: 6 })
  })
  it('says nothing once the ticket has moved since, or when the map was into another state', () => {
    expect(lastRemap([remap, ev('ticket.transitioned', { from: 'in-review', to: 'in-progress' })], 'in-progress')).toBeUndefined()
    expect(lastRemap([remap], 'done')).toBeUndefined()
    expect(lastRemap([into], 'qa')).toBeUndefined()
    expect(lastRemap([], 'qa')).toBeUndefined()
  })
})

describe('fieldsMissingWords', () => {
  const remap = { by: 'pat', from: 'qa', version: 6 }
  it('names the fields, who moved the ticket, from where and in which version, as drawn', () => {
    expect(fieldsMissingWords({ key: 'PB-4', stateLabel: 'Review', missing: ['head_revision', 'verification'], remap })).toBe(
      'Review asks for head_revision and verification, and PB-4 has neither. pat moved it here from qa when qa was removed, in version 6 of the workflow.',
    )
  })
  it('counts one field and many, and names a state that is still there by its label', () => {
    expect(fieldsMissingWords({ key: 'PB-4', stateLabel: 'Review', missing: ['fields.head_revision'], remap, fromLabel: 'QA' })).toBe(
      'Review asks for head_revision, and PB-4 lacks it. pat moved it here from QA in version 6 of the workflow.',
    )
    expect(fieldsMissingWords({ key: 'PB-4', stateLabel: 'Review', missing: ['a', 'b', 'summary.next_step'], remap })).toContain('a, b and next step, and PB-4 has none of them.')
  })
  it('names a removed state by the label the remap entry kept, and by its key only when it had none (R190)', () => {
    const labelled = ev('ticket.state_remapped', { key: 'PB-4', from: 'qa', from_label: 'QA', to: 'in-review', to_label: 'Review', config_version: 6 })
    const entry = lastRemap([labelled], 'in-review')
    expect(entry).toEqual({ by: 'pat', from: 'qa', fromLabel: 'QA', version: 6 })
    expect(fieldsMissingWords({ key: 'PB-4', stateLabel: 'Review', missing: ['head_revision'], remap: entry! })).toBe(
      'Review asks for head_revision, and PB-4 lacks it. pat moved it here from QA when QA was removed, in version 6 of the workflow.',
    )
    expect(fieldsMissingWords({ key: 'PB-4', stateLabel: 'Review', missing: ['head_revision'], remap: entry!, fromLabel: 'Quality' })).toContain('from Quality in version 6')
  })
})
