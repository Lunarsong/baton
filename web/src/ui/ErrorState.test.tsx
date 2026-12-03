// @vitest-environment jsdom
// Audit F01 and F12: a page that is not there (404, 403) reads as a quiet
// "not here" with links, never an alert; any other failure is the danger
// notice with Try again, busy until the read settles.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { ApiError, type ProblemDoc } from '../api/client'
import { ErrorState, isNotHere } from './ErrorState'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const problem = (status: number, code: string): ApiError =>
  new ApiError({ type: 'about:blank', title: 'x', status, code: code as ProblemDoc['code'], detail: `Refused with ${status}.`, fix: 'Try again in a moment.', retryable: status >= 500 })

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<MemoryRouter>{el}</MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('ErrorState', () => {
  it('reads a 404 or a 403 as not here, with links and no alert', () => {
    expect(isNotHere(problem(404, 'not_found'))).toBe(true)
    expect(isNotHere(problem(403, 'access_required'))).toBe(true)
    expect(isNotHere(problem(503, 'unavailable'))).toBe(false)
    expect(isNotHere(new Error('offline'))).toBe(false)
    const host = mount(<ErrorState error={problem(404, 'not_found')} what="PA-999" onRetry={() => undefined} />)
    expect(host.querySelector('[data-testid="not-here"]')?.textContent).toContain('PA-999 isn’t here, or you can’t see it.')
    expect([...host.querySelectorAll('a')].map((a) => a.textContent)).toEqual(['Your workspaces', 'Decisions'])
    expect(host.querySelector('[role="alert"]')).toBeNull()
    expect(host.querySelector('[data-testid="try-again"]')).toBeNull()
  })

  it('shows any other failure as an alert with Try again, busy until the read settles', async () => {
    let settle = () => {}
    let tries = 0
    const host = mount(
      <ErrorState
        error={problem(503, 'unavailable')}
        what="The PA board"
        onRetry={() => {
          tries++
          return new Promise<void>((r) => (settle = r))
        }}
      />,
    )
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('The PA board could not be read.')
    const button = host.querySelector<HTMLButtonElement>('[data-testid="try-again"]')!
    act(() => button.click())
    expect(tries).toBe(1)
    // Busy, it keeps its focus (round 1, R1-34): aria-disabled, not disabled.
    expect(button.getAttribute('aria-disabled')).toBe('true')
    act(() => button.click())
    expect(tries).toBe(1)
    await act(async () => settle())
    expect(button.getAttribute('aria-disabled')).toBeNull()
  })

  it('renders nothing without an error', () => {
    const host = mount(<ErrorState error={undefined} what="PA-1" />)
    expect(host.textContent).toBe('')
  })
})
