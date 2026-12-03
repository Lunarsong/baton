// What Cmd or Ctrl+Enter sends from a decision card (R406 part 4): on a
// weigh-in card the leaning, never the answer (403 weigh_in_only).
import { describe, expect, it } from 'vitest'
import { sendKeyAction } from './DecisionCard'

describe('sendKeyAction', () => {
  const answer = () => {}
  const lean = () => {}
  it('sends the leaning from a weigh-in card, never the answer', () => {
    expect(sendKeyAction({ weighIn: { by: 'lead', onSend: lean }, onSendKey: answer })).toBe(lean)
    expect(sendKeyAction({ weighIn: { by: 'lead' }, onSendKey: answer })).toBeUndefined()
  })
  it('sends the answer from any other card', () => {
    expect(sendKeyAction({ onSendKey: answer })).toBe(answer)
  })
})
