// @vitest-environment jsdom
// A decision's entry in a ticket's stream says what became of it: of a
// question, that it was answered; of what an agent decided without asking
// (BAT-185), that it did, and that a person confirmed or changed it.
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import type { EntryView } from '../../api/types'
import { DecisionEntry } from './DecisionEntry'

const said = (over: object): string => {
  const entry = { body: 'Keep the last four.', decision: { decision: 'PA-D3', answer: 'da_1', kind: 'technical', answer_kind: 'other', reasoning: 'The simplest.', ...over } } as EntryView
  const el = document.createElement('div')
  el.innerHTML = renderToStaticMarkup(
    <MemoryRouter>
      <DecisionEntry entry={entry} />
    </MemoryRouter>,
  )
  return el.textContent
}

describe('a decision’s entry (BAT-185)', () => {
  it('says what became of an agent’s own decision in the words of its page', () => {
    expect(said({ own: true })).toBe('PA-D3 decided without askingtechnicalKeep the last four.WhyThe simplest.')
    expect(said({ own: true, answer_kind: 'ratify' })).toContain('PA-D3 confirmed')
    expect(said({ own: true, answer_kind: 'override' })).toContain('PA-D3 changed')
  })

  it('says of a question that it was answered', () => {
    expect(said({})).toBe('PA-D3 answered otherwisetechnicalKeep the last four.ReasoningThe simplest.')
    expect(said({ answer_kind: 'ratify' })).toContain('PA-D3 ratified')
  })
})
