// @vitest-environment jsdom
// When focus has left a menu (BAT-320): each menu closes as focus goes to
// another field, and stays open as a press in it puts focus on a box around
// it, as Safari does for a pressed button; from the keyboard that box is
// left for, as any other place.
import { act, useRef, useState, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { members } from '../ui/picker/fixtures.test-util'
import { memberGroups } from '../ui/picker/groups'
import { GroupedPicker } from '../ui/picker/Picker'
import { Popover } from '../ui/Popover'
import { useMenuClosing } from './useMenuClosing'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

/** A menu that closes by the hook alone, as the bar's are. */
function BarMenu() {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  useMenuClosing(open, () => setOpen(false), box, () => button.current)
  return (
    <div ref={box}>
      <button ref={button} aria-expanded={open} onClick={() => setOpen(!open)}>
        Manage
      </button>
      {open && <input aria-label="Words" />}
    </div>
  )
}

const kinds: [string, ReactNode][] = [
  ['a popover', <Popover label="Filter">{() => <input aria-label="Words" />}</Popover>],
  ['a menu of the bar', <BarMenu />],
  ['a picker', <GroupedPicker label="Assignees" groups={memberGroups(members, {})} multi={false} value={[]} onChange={() => {}} />],
]

/** A menu, open with its field focused, in a box that takes focus and holds another field. */
function mount(menu: ReactNode) {
  const around = document.createElement('div')
  around.tabIndex = 0
  const other = document.createElement('input')
  const host = document.createElement('div')
  around.append(host, other)
  document.body.append(around)
  const root = createRoot(host)
  act(() => root.render(menu))
  cleanup.push(() => {
    act(() => root.unmount())
    around.remove()
  })
  const button = host.querySelector<HTMLElement>('[aria-expanded="false"]')!
  act(() => button.click())
  const field = host.querySelector<HTMLElement>('input')!
  act(() => field.focus())
  return { around, other, field, button, open: () => button.getAttribute('aria-expanded') === 'true' }
}

describe.each(kinds)('%s and focus that leaves it', (_, menu) => {
  it('stays open as a press in it puts focus on a box around it, and closes for another field', () => {
    const m = mount(menu)
    act(() => void m.field.dispatchEvent(new Event('pointerdown', { bubbles: true })))
    act(() => m.around.focus())
    expect(document.activeElement).toBe(m.around)
    expect(m.open()).toBe(true)
    act(() => m.field.focus())
    act(() => m.other.focus())
    expect(m.open()).toBe(false)
  })

  it('closes as Shift+Tab lands on a box around it', () => {
    const m = mount(menu)
    act(() => void m.around.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true })))
    act(() => m.around.focus())
    expect(m.open()).toBe(false)
  })
})

// A picker holds the focus in its search box as it opens.
describe.each(kinds.slice(0, 2))('%s and Escape', (_, menu) => {
  it('closes on Escape once a press in it put focus on a box around it, or nowhere, and gives its button the focus', () => {
    for (const nowhere of [false, true]) {
      const m = mount(menu)
      act(() => void m.field.dispatchEvent(new Event('pointerdown', { bubbles: true })))
      act(() => (nowhere ? m.field.blur() : m.around.focus()))
      expect(m.open()).toBe(true)
      act(() => void (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })))
      expect(m.open(), nowhere ? 'nowhere' : 'around').toBe(false)
      expect(document.activeElement).toBe(m.button)
    }
  })
})
