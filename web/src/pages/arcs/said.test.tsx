// @vitest-environment jsdom
// The steps strip's live region says each landing, two in a row on the same
// state as well: its words clear, then come back (useSaid; R372).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useSaid } from './landing'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

afterEach(() => {
  vi.useRealTimers()
  document.body.replaceChildren()
})

describe("the steps strip's live region (useSaid; R372)", () => {
  it('says two landings in a row on the same state twice: the words clear, then come back', async () => {
    vi.useFakeTimers()
    let say!: (words: string) => void
    function Region() {
      const [said, s] = useSaid()
      say = s
      return <span aria-live="polite">{said}</span>
    }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<Region />))
    const region = host.querySelector('span')!
    const heard: string[] = []
    new MutationObserver(() => heard.push(region.textContent ?? '')).observe(region, { childList: true, characterData: true, subtree: true })
    const words = 'PA-1 moved to Shaping'
    for (let i = 0; i < 2; i++) {
      await act(async () => say(words))
      await act(async () => {
        vi.runAllTimers()
      })
    }
    expect(heard).toEqual([words, '', words])
    act(() => root.unmount())
  })
})
