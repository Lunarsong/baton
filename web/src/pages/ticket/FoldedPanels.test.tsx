// @vitest-environment jsdom
// A project's side panels folded into one row (R464, d15c B): each chip
// names its panel with a fact, opens the panel in place under the row and
// closes it again; one is open at a time.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it } from 'vitest'
import { FoldedPanels } from './SidePanels'
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let unmount: (() => void) | undefined
afterEach(() => unmount?.())

it('opens one chip’s panel in place at a time, and closes it again', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  const items = [
    { id: 'waits', label: 'Waits', fact: '1, approval', panel: <p>The waits panel</p> },
    { id: 'details', label: 'Details', panel: <p>The details panel</p> },
  ]
  await act(async () => root.render(<FoldedPanels label="More on this project" items={items} />))
  const chips = [...host.querySelectorAll<HTMLButtonElement>('[data-testid="fold-chip"]')]
  expect(host.querySelector('h2')?.textContent).toBe('More on this project')
  expect(chips.map((c) => c.textContent)).toEqual(['Waits1, approval', 'Details'])
  expect(chips.map((c) => c.getAttribute('aria-expanded'))).toEqual(['false', 'false'])
  expect(host.textContent).not.toContain('panel')
  await act(async () => chips[0].click())
  expect(chips[0].getAttribute('aria-expanded')).toBe('true')
  expect(document.getElementById(chips[0].getAttribute('aria-controls')!)?.textContent).toBe('The waits panel')
  await act(async () => chips[1].click())
  expect(chips.map((c) => c.getAttribute('aria-expanded'))).toEqual(['false', 'true'])
  expect(host.querySelector('[data-testid="fold-open"]')?.textContent).toBe('The details panel')
  await act(async () => chips[1].click())
  expect(host.querySelector('[data-testid="fold-open"]')).toBeNull()
})
