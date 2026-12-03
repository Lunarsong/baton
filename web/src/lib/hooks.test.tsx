// @vitest-environment jsdom
// useQuery (the polish batch's full checks): a change to the page's query
// starts from the address as it is now, so a second change made before the
// first has rendered keeps it. BrowserRouter renders each navigation in a
// transition; on Team, a search typed right after a chip was chosen wrote
// the old chip back (p18 in the browser).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useQuery } from './hooks'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})
beforeEach(() => window.history.replaceState(null, '', '/team?ws=PA'))

let set: (changes: Record<string, string>) => void = () => {}

function Probe() {
  const [params, s] = useQuery()
  set = s
  return <output>{params.toString()}</output>
}

function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <BrowserRouter>
        <Probe />
      </BrowserRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('useQuery (ui_query_from_address)', () => {
  it('keeps a change that has not rendered yet when a second one follows', () => {
    const host = mount()
    // Both before React renders the first: a chip, then a search.
    act(() => {
      set({ chip: 'people' })
      set({ q: 'impl' })
    })
    expect(window.location.search).toBe('?ws=PA&chip=people&q=impl')
    expect(host.querySelector('output')!.textContent).toBe('ws=PA&chip=people&q=impl')
  })

  it('removes a key given an empty value and keeps the others, replacing the history entry', () => {
    mount()
    const length = window.history.length
    act(() => set({ chip: 'agents', q: 'x' }))
    act(() => set({ q: '' }))
    expect(window.location.search).toBe('?ws=PA&chip=agents')
    expect(window.history.length).toBe(length)
  })
})
