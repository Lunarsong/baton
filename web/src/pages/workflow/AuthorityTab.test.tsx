// @vitest-environment jsdom
// The workflow editor's Authority tab reads others_may_answer as the server
// does (R50): on unless the config sets it false.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { Config } from '../../api/types'
import { basic } from '../../lib/fixtures.test-util'
import { draftOf } from '../../lib/workflowDraft'
import { AuthorityTab } from './EditorTabs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

afterEach(() => {
  document.body.innerHTML = ''
})

function others(cfg: Config): string {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MemoryRouter>
        <AuthorityTab ws="PA" draft={draftOf(cfg)} />
      </MemoryRouter>,
    ),
  )
  const words = el.querySelector('[data-testid="wf-others"] b')?.textContent ?? ''
  act(() => root.unmount())
  return words
}

describe('AuthorityTab', () => {
  it('reads others_may_answer as on when the config leaves it out', () => {
    const { others_may_answer: _, ...cfg } = basic
    expect(others(cfg)).toBe('Others may answer: On')
  })
  it('reads it as set', () => {
    expect(others({ ...basic, others_may_answer: true })).toBe('Others may answer: On')
    expect(others({ ...basic, others_may_answer: false })).toBe('Others may answer: Off')
  })
})
