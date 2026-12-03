// @vitest-environment jsdom
// The ticket's ⋯ menu (BAT-232): on a project, Drop… sits under Copy link and
// Copy agent snapshot when the page hands it a drop, and opens its dialog;
// with none, the menu has no Drop….
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TicketMenu } from './TicketHeader'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function open(drop?: () => void) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<TicketMenu ticket="PA-7" drop={drop} />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  act(() => host.querySelector<HTMLElement>('[data-testid="ticket-menu"]')!.click())
  return host
}

describe('TicketMenu', () => {
  it('offers Drop… last when handed a drop, and pressing it closes the menu and calls it', () => {
    const drop = vi.fn()
    const host = open(drop)
    const items = [...host.querySelectorAll('[data-testid="ticket-menu-panel"] button')].map((b) => b.textContent)
    expect(items.at(-1)).toBe('Drop…')
    act(() => host.querySelector<HTMLElement>('[data-testid="ticket-drop"]')!.click())
    expect(drop).toHaveBeenCalledOnce()
    expect(host.querySelector('[data-testid="ticket-drop"]')).toBeNull()
  })
  it('has no Drop… without one', () => {
    const host = open()
    expect(host.querySelector('[data-testid="ticket-copy-link"]')).not.toBeNull()
    expect(host.querySelector('[data-testid="ticket-drop"]')).toBeNull()
  })
})
