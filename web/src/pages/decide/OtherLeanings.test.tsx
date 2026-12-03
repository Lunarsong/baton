// @vitest-environment jsdom
// R422: under the card, the decider reads each Other leaning by name with
// its words whole, line breaks kept; Show all opens words past a few lines.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { describe, expect, it, vi } from 'vitest'
import { OtherLeanings } from './OtherLeanings'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

describe('OtherLeanings (R422)', () => {
  it('names who suggests something else, with their words whole', () => {
    // jsdom has no ResizeObserver, which Show all's fold watches with.
    vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const words = 'Neither: show the shop’s best seller,\nwith a link to add it.'
    act(() => root.render(<OtherLeanings leanings={[{ by: 'dee', option: 'B', at: 1 }, { by: 'omar', other: words, at: 2 }]} />))
    const block = host.querySelector('[data-testid="leaners-other"]')
    expect(block?.textContent).toContain('omar suggests something else')
    expect(block?.textContent).not.toContain('dee')
    expect(host.querySelector('[data-testid="leaner-words"]')?.textContent).toBe(words)
    act(() => root.render(<OtherLeanings leanings={[{ by: 'dee', option: 'B', at: 1 }]} />))
    expect(host.querySelector('[data-testid="leaners-other"]')).toBeNull()
    act(() => root.unmount())
    host.remove()
    vi.unstubAllGlobals()
  })
})
