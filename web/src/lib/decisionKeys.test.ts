// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { linkDecisionKeys } from './decisionKeys'
import { renderMarkdown } from './markdown'

function render(md: string): HTMLDivElement {
  const div = document.createElement('div')
  div.innerHTML = renderMarkdown(md)
  return div
}

describe('linkDecisionKeys (ui_decision_keys_inline)', () => {
  it('turns each decision key in the text into a button, and keeps the text', () => {
    const div = render('As **PA-D7** decided, and BASIC-D12 after it; see [PA-D9](https://ci.example.org/PA-D9) and `PA-D3`.')
    expect(linkDecisionKeys(div)).toBe(2)
    const keys = [...div.querySelectorAll('button[data-decision-key]')].map((b) => b.getAttribute('data-decision-key'))
    expect(keys).toEqual(['PA-D7', 'BASIC-D12'])
    // The renderer ends a paragraph with a line break; the words are unchanged.
    expect(div.textContent).toBe('As PA-D7 decided, and BASIC-D12 after it; see PA-D9 and PA-D3.\n')
    expect(div.querySelector('a button, code button')).toBeNull()
  })
})

describe('linkDecisionKeys', () => {
  it('leaves ticket keys and look-alikes as text', () => {
    const div = render('PA-7, PA-D0, pa-d7 and XPA-D7Z are not decisions.')
    expect(linkDecisionKeys(div)).toBe(0)
    expect(div.querySelector('button')).toBeNull()
  })
})
