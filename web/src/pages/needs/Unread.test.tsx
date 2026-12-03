// @vitest-environment jsdom
// The Dashboard's unread section (R225): a busy server left Check unread. Its
// line is the kit's warning notice, the warning icon in a solid frame, its
// words in the page's own weight, and Retry a button, not a link; so beside
// an empty section's dashed, muted line it never reads as empty.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { UnreadSection } from './Unread'

let host: HTMLDivElement | undefined
afterEach(() => {
  host?.remove()
  host = undefined
})

function render(onRetry: () => void) {
  host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<UnreadSection nameId="needs-check-name" name="Check" mark={<i />} busy={false} onRetry={onRetry} />))
  return host
}

describe('an unread section (ui_needs_unread_warning; R225)', () => {
  it('reads as a warning with Retry a button, not as an empty section', () => {
    const onRetry = vi.fn()
    const el = render(onRetry)
    const notice = el.querySelector('[data-testid="needs-unread"]')
    expect(notice?.getAttribute('data-tone')).toBe('warning')
    expect(notice?.querySelector('svg')).not.toBeNull()
    expect(notice?.textContent).toBe('Check Not read in time: the server is busy.Retry')
    expect(el.querySelector('#needs-check-name')?.textContent).toBe('Check')
    const retry = el.querySelector<HTMLButtonElement>('[data-testid="needs-retry"]')
    expect(retry?.getAttribute('data-variant')).not.toBe('link')
    act(() => retry?.click())
    expect(onRetry).toHaveBeenCalledOnce()
  })
})
