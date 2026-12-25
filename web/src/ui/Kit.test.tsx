// @vitest-environment jsdom
// The kit's pieces the look step draws in the blend (look step plan,
// sections 3 and 7): a face's sizes and its pending outline, the count's
// tones (filled only for the app bar's Decide), the drawn check box on the
// native input, and the switch drawn from it.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { Button } from './Button'
import { Checkbox, Switch } from './Check'
import { Count } from './Count'
import { Panel } from './Panel'
import { Tabs } from './Tabs'
import { Avatar, Who } from './Who'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { host, render: (next: React.ReactNode) => act(() => root.render(next)) }
}

describe('Avatar', () => {
  it('draws each of the blend sizes, 20 by default', () => {
    for (const size of [20, 24, 28, 32, 40] as const) {
      const { host } = mount(<Avatar handle="lead" size={size} />)
      expect(host.querySelector('span')!.dataset.size).toBe(String(size))
    }
    expect(mount(<Avatar handle="lead" />).host.querySelector('span')!.dataset.size).toBe('20')
  })

  it("draws a person's initial and an agent's mark with its bot badge, hidden from screen readers", () => {
    const person = mount(<Avatar handle="lead" kind="human" />).host.querySelector('span')!
    expect(person.textContent).toBe('L')
    expect(person.getAttribute('aria-hidden')).toBe('true')
    expect(person.querySelector('[data-badge]')).toBeNull()
    const agent = mount(<Avatar handle="impl-1" kind="agent" />).host.querySelector('span')!
    expect(agent.textContent).toBe('I1')
    expect(agent.querySelector('[data-badge="agent"]')).not.toBeNull()
  })

  it('draws one not yet joined as a pending face, with no badge', () => {
    const face = mount(<Avatar handle="impl-4" kind="agent" pending />).host.querySelector('span')!
    expect(face.dataset.pending).toBe('true')
    expect(face.querySelector('[data-badge]')).toBeNull()
  })

  it('stands beside a handle in Who, which says "Agent" in words', () => {
    const { host } = mount(<Who handle="impl-1" kind="agent" size={28} />)
    expect(host.textContent).toBe('I1impl-1Agent')
    expect(host.querySelector('[data-size]')!.getAttribute('data-size')).toBe('28')
  })
})

describe('Count', () => {
  it('is quiet by default and says its tone', () => {
    const { host } = mount(<Count n={3} />)
    expect(host.querySelector('span')!.dataset.tone).toBe('quiet')
    expect(host.textContent).toBe('3')
  })

  it('takes each tone, filled among them for the app bar', () => {
    for (const tone of ['waiting', 'warning', 'danger', 'filled'] as const) {
      expect(mount(<Count n={1} tone={tone} />).host.querySelector('span')!.dataset.tone).toBe(tone)
    }
  })

  it('is tinted, never filled, on a tab or a panel that marks what waits on the viewer', () => {
    const tabs = mount(<Tabs label="Decide" value="a" onChange={() => {}} tabs={[{ id: 'a', label: 'Answer', count: 2, attention: true }, { id: 'b', label: 'Approve', count: 0, attention: true }, { id: 'c', label: 'Full', count: 3, tone: 'warning' }]} />).host
    expect([...tabs.querySelectorAll('[data-tone]')].map((c) => (c as HTMLElement).dataset.tone)).toEqual(['waiting', 'quiet', 'warning'])
    const panel = mount(<Panel title="Waiting for you" count={2} countOn countTestid="n" />).host
    expect(panel.querySelector<HTMLElement>('[data-testid="n"]')!.dataset.tone).toBe('waiting')
    expect(panel.querySelector('[data-tone="filled"]')).toBeNull()
  })
})

describe('Button', () => {
  it('blocked, does nothing when pressed, says so, and can still have the focus', () => {
    let pressed = 0
    const { host, render } = mount(<Button blocked onClick={() => pressed++}>Add</Button>)
    const b = host.querySelector('button')!
    act(() => b.click())
    b.focus()
    expect([pressed, b.getAttribute('aria-disabled'), b.disabled, document.activeElement === b]).toEqual([0, 'true', false, true])
    render(<Button onClick={() => pressed++}>Add</Button>)
    act(() => b.click())
    expect(pressed).toBe(1)
  })
  it('takes no press of a key or a pointer that began while it was blocked, and every one after', () => {
    let pressed = 0
    const button = (blocked: boolean) => <Button blocked={blocked} onClick={() => pressed++}>Add</Button>
    const { host, render } = mount(button(true))
    const b = host.querySelector('button')!
    const down = (e: Event) => act(() => void b.dispatchEvent(e))
    const letGo = (detail: number) => act(() => void b.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail })))
    // Space acts when it is let go; its repeats while it is held are no new press.
    down(new KeyboardEvent('keydown', { key: ' ', bubbles: true }))
    render(button(false))
    down(new KeyboardEvent('keydown', { key: ' ', bubbles: true, repeat: true }))
    letGo(0)
    expect(pressed).toBe(0)
    down(new KeyboardEvent('keydown', { key: ' ', bubbles: true }))
    letGo(0)
    expect(pressed).toBe(1)
    // A pointer's press that ended elsewhere does not take a later Enter in a field, whose click has no detail.
    render(button(true))
    down(new MouseEvent('pointerdown', { bubbles: true }))
    render(button(false))
    letGo(0)
    expect(pressed).toBe(2)
  })
})

describe('Checkbox', () => {
  it('is the native check box, named by its label, which theme.css draws', () => {
    let on = false
    const { host, render } = mount(<Checkbox label="bug" hint="(label)" checked={on} onChange={(e) => (on = e.target.checked)} />)
    const box = host.querySelector('input')!
    expect(box.type).toBe('checkbox')
    expect(box.getAttribute('role')).toBeNull()
    expect(box.closest('label')!.textContent).toBe('bug (label)')
    act(() => box.click())
    expect(on).toBe(true)
    render(<Checkbox label="bug" checked={on} onChange={() => {}} />)
    expect(box.checked).toBe(true)
  })
})

describe('Switch', () => {
  it('is a check box with the role switch, its state in words for the eye', () => {
    let on = true
    const { host, render } = mount(<Switch aria-label="Single-key shortcuts" stateWord checked={on} onChange={(e) => (on = e.target.checked)} />)
    const input = host.querySelector('input')!
    expect(input.type).toBe('checkbox')
    expect(input.getAttribute('role')).toBe('switch')
    const word = host.querySelector('[aria-hidden="true"]')!
    expect(word.textContent).toBe('On')
    act(() => input.click())
    expect(on).toBe(false)
    render(<Switch aria-label="Single-key shortcuts" stateWord checked={on} onChange={(e) => (on = e.target.checked)} />)
    expect(word.textContent).toBe('Off')
  })

  it('ignores a change while busy, staying focusable and saying so', () => {
    let changes = 0
    const { host } = mount(<Switch aria-label="Single-key shortcuts" busy checked onChange={() => changes++} />)
    const input = host.querySelector('input')!
    expect(input.disabled).toBe(false)
    expect(input.getAttribute('aria-disabled')).toBe('true')
    input.focus()
    act(() => input.click())
    expect(changes).toBe(0)
    expect(document.activeElement).toBe(input)
  })
})
