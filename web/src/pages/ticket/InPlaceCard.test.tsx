// @vitest-environment jsdom
// A decision's card over its ticket, opened with the composer's words on a
// Send that counts still: another's change to the decision stops the Send
// and marks the card, and the words carried join its draft.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { holdSend, sessionOver } from '../../lib/heldSend'
import { answerId } from '../decide/useCard'
import type { CardState } from '../decide/DecisionCard'
import { InPlaceCard } from './DecisionsBlock'

let state: CardState
let hear: (ws: string, es: unknown[]) => void
let read = false
const d = { key: 'PA-D3', version: 4, state: 'open', raised: { by: { handle: 'impl-1', kind: 'agent' } }, options: [{ key: 'A', label: 'Code first' }, { key: 'B', label: 'Gift card first' }] }
vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), useDecisionCard: () => ({ data: read ? { decision: d } : undefined, reload: async () => {} }), useConfig: () => ({}) }))
vi.mock('../decide/live', () => ({ useViewer: () => ({}), useDelegates: () => [], useDecisionFeed: (_: string[], on: typeof hear) => void (hear = on) }))
vi.mock('../../session', () => ({ useSession: () => ({ me: { sessionId: 's_mine' } }) }))
vi.mock('../decide/DecisionCard', () => ({ DecisionCard: (p: { state: CardState }) => ((state = p.state), null) }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let done = () => {}
afterEach(() => {
  done()
  sessionOver()
})

it('another’s change stops the Send it opened on: the card is marked, and has the words carried to it', async () => {
  const send = vi.fn()
  holdSend(answerId('PA-D3'), send, { what: 'PA-D3', keys: ['PA-D3'], kept: { draft: { mode: 'option', option: 'B', comment: 'As we said.' }, version: 4, state: 'open' } })
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  const show = () => act(async () => root.render(<MemoryRouter><InPlaceCard decisionKey="PA-D3" purpose="answer" ticket="PA-7" still={[]} now={0} comment="And the card number stays hidden." onSent={() => {}} onClose={() => {}} /></MemoryRouter>))
  // The decision is read once the card is up.
  await show()
  read = true
  await show()
  expect([state.draft.comment, state.mark]).toEqual(['As we said.', undefined])
  act(() => hear('PA', [{ type: 'decision.amended', object: 'PA-D3', actor: { session: 's_other' } }]))
  expect([state.draft.comment, state.mark]).toEqual(['As we said.\n\nAnd the card number stays hidden.', 'amended'])
  expect(send).not.toHaveBeenCalled()
})
