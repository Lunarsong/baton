// @vitest-environment jsdom
// Arcs current on an arc's own page (the arcs plan's section 6, as the arc
// pages draw the bar): the ticket page says its key while it shows an arc
// and unsays it as it goes, and the bar takes it for the arc's path alone.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { describe, expect, it } from 'vitest'
import { ArcPageContext, onArcPage, useArcPage } from './arcPage'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

function Page({ arc }: { arc: string | undefined }) {
  useArcPage(arc)
  return null
}

describe('useArcPage', () => {
  it('says the arc while its page shows, unsays it as it goes, and says nothing for a plain ticket', () => {
    const said: (string | undefined)[] = []
    const set = (k: string | undefined) => void said.push(k)
    const root = createRoot(document.createElement('div'))
    const show = (arc: string | undefined) =>
      act(() =>
        root.render(
          <ArcPageContext.Provider value={set}>
            <Page arc={arc} />
          </ArcPageContext.Provider>,
        ),
      )
    show(undefined)
    expect(said).toEqual([])
    show('PA-1')
    expect(said).toEqual(['PA-1'])
    show('PA-2')
    expect(said).toEqual(['PA-1', undefined, 'PA-2'])
    show(undefined)
    expect(said).toEqual(['PA-1', undefined, 'PA-2', undefined])
    show('PA-3')
    act(() => root.unmount())
    expect(said.slice(-2)).toEqual(['PA-3', undefined])
  })
})

describe('onArcPage', () => {
  it('holds on the arc’s own path alone', () => {
    expect(onArcPage('/t/PA-1', 'PA-1')).toBe(true)
    expect(onArcPage('/t/PA-2', 'PA-1')).toBe(false)
    expect(onArcPage('/t/PA-1', undefined)).toBe(false)
    expect(onArcPage('/w/PA/arcs', 'PA-1')).toBe(false)
  })
})
