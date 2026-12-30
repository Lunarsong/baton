// @vitest-environment jsdom
// The coordinator's mark on a decision's answer (the owner's BAT-D55 A):
// an answer decision.get marks a coordinator's carries the grey chip after
// the answerer; anyone else's carries none.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { DecisionAnswerView } from '../../api/types'
import { AnswerQuote } from './Answer'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  cleanup.forEach((f) => f())
  cleanup = []
})

function render(a: Partial<DecisionAnswerView>, props: { record?: boolean; said?: boolean } = {}): HTMLElement {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  const full = { id: 'da_1', kind: 'option', option: 'B', at: 1, seq: 3, config_version: 1, by: { id: 'a_1', handle: 'lead-coord', kind: 'agent' }, ...a } as DecisionAnswerView
  act(() => root.render(<AnswerQuote a={full} options={[{ key: 'B', label: 'the home currency' }]} {...props} />))
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}

describe('AnswerQuote, the coordinator chip', () => {
  it('draws the chip after a coordinator’s name', () => {
    const el = render({ coordinator: true })
    const chip = el.querySelector('[data-testid="answer-coord"]')
    expect(chip?.textContent).toBe('coordinator')
    expect(el.querySelector('[data-testid="answer-who"]')?.nextElementSibling).toBe(chip)
  })
  it('draws none for anyone else’s answer', () => {
    expect(render({}).querySelector('[data-testid="answer-coord"]')).toBeNull()
  })
})

describe('an agent’s record of what it decided (BAT-185)', () => {
  it('reads as decided without asking, with why and its source, and never as an answer to a question', () => {
    const el = render({ kind: 'other', option: undefined, text: 'Keep the last four.', reasoning: 'The simplest.', source: 'pull request 52' })
    expect(el.textContent).toContain('decided this without asking')
    expect(el.textContent).toContain('WhyThe simplest.')
    expect(el.textContent).toContain('Source: pull request 52')
    expect(el.textContent).not.toMatch(/answered otherwise|Decided elsewhere|Reasoning/)
  })

  it('says of a person’s answer to it what its page’s buttons say, and leaves out what its card says above', () => {
    const lead = { kind: 'override', option: undefined, text: 'All eight.', by: { id: 'a_2', handle: 'lead', kind: 'human' } } as const
    expect(render(lead, { record: true }).textContent).toContain('changed it')
    expect(render({ ...lead, kind: 'ratify' }, { record: true }).textContent).toContain('confirmed it')
    expect(render(lead).textContent).toContain('overrode')
    expect(render({ kind: 'other', option: undefined, text: 'Keep the last four.', reasoning: 'The simplest.', source: 'pull request 52' }, { said: true }).textContent).toBe('WhyThe simplest.Source: pull request 52')
  })
})
