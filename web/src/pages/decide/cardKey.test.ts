// A decision card's keys (appendix C5): on an answer card c opens Change…,
// o Other… and d Delegate…; a weigh-in's card has Other… alone, so c and d
// do nothing there, and the numbers still choose (R427).
import { describe, expect, it } from 'vitest'
import { newDraft } from '../../lib/decisions'
import type { Action } from '../../lib/keys'
import type { CardState } from './DecisionCard'
import { cardKey } from './useCard'

const options = [{ key: 'A' }, { key: 'B' }]

function press(a: Action, weighIn: boolean): CardState | undefined {
  let got: CardState | undefined
  const c = { state: { draft: newDraft({}) }, setState: (s: CardState) => (got = s), waiting: false, undo: () => false }
  return cardKey(a, c, options, 'answer', true, weighIn) ? got : undefined
}

describe('cardKey', () => {
  it('opens Change…, Other… and Delegate… on an answer card', () => {
    expect(press('create', false)?.draft.mode).toBe('change')
    expect(press('other', false)?.draft.mode).toBe('other')
    expect(press('delegate', false)?.draft.mode).toBe('delegate')
  })

  it('never opens Change… or Delegate… on a weigh-in card; o opens Other… and 1 chooses', () => {
    expect(press('create', true)).toBeUndefined()
    expect(press('delegate', true)).toBeUndefined()
    expect(press('other', true)?.draft.mode).toBe('other')
    expect(press('pick1', true)?.draft.option).toBe('A')
  })
})
