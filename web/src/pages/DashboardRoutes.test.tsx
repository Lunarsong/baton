// @vitest-environment jsdom
// /decide redirects to the Dashboard's Decisions view with its filters
// (BAT-244, D115 A), so every old link into Decide still works.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { DecideRedirect } from './Dashboard'

let root: ReturnType<typeof createRoot> | undefined
afterEach(() => {
  if (root) act(() => root!.unmount())
  root = undefined
})

function Where() {
  const l = useLocation()
  return <p data-testid="where">{l.pathname + l.search}</p>
}

function landing(path: string): string {
  const host = document.createElement('div')
  root = createRoot(host)
  act(() =>
    root!.render(
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/decide" element={<DecideRedirect />} />
          <Route path="/" element={<Where />} />
        </Routes>
      </MemoryRouter>,
    ),
  )
  return host.querySelector('[data-testid="where"]')?.textContent ?? ''
}

describe('/decide redirects to /?view=decisions', () => {
  it('with no filters', () => {
    expect(landing('/decide')).toBe('/?view=decisions')
  })
  it('keeping tab, others, ws, q, open, urgency, kind and ticket', () => {
    expect(landing('/decide?tab=decided&q=refund&ws=PA')).toBe('/?view=decisions&tab=decided&q=refund&ws=PA')
    expect(landing('/decide?others=1&open=PA-D3&urgency=high&kind=choice&ticket=PA-7')).toBe('/?view=decisions&others=1&open=PA-D3&urgency=high&kind=choice&ticket=PA-7')
  })
})
