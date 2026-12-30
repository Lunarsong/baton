// @vitest-environment jsdom
// The house dialog gives focus back to its opener when it closes (R367,
// BAT-126). WebKit focuses no button a click presses, as jsdom does not:
// the control a pointer pressed is the opener then, until a key is pressed.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import { hasDraft, shellAsks, useDraft } from '../lib/drafts'
import { Dialog } from './Dialog'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function Page() {
  const [open, setOpen] = useState(false)
  return (
    <main id="main" tabIndex={-1}>
      <button type="button" data-testid="opener" onClick={() => setOpen(true)}>
        Send back…
      </button>
      {open && (
        <Dialog title="Send the plan back?" onClose={() => setOpen(false)} footer={<button type="button" data-testid="cancel" onClick={() => setOpen(false)}>Cancel</button>}>
          <p>The plan goes back to Shaping.</p>
        </Dialog>
      )}
    </main>
  )
}

function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Page />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { opener: host.querySelector<HTMLButtonElement>('[data-testid="opener"]')!, cancel: () => host.querySelector<HTMLButtonElement>('[data-testid="cancel"]')! }
}

// A click as WebKit makes it: the pointer presses, nothing takes focus, then the click.
function press(el: HTMLElement) {
  act(() => {
    el.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }))
    el.click()
  })
}

describe('Dialog: a key held down', () => {
  it('takes Enter once, but in a text area, where each repeat is a new line', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    cleanup.push(() => (act(() => root.unmount()), host.remove()))
    await act(async () => root.render(<Dialog title="Invite" onClose={() => {}}><input /><textarea /></Dialog>))
    const taken = (on: string, key: string, repeat: boolean) => host.querySelector(on)!.dispatchEvent(new KeyboardEvent('keydown', { key, repeat, bubbles: true, cancelable: true }))
    expect([taken('input', 'Enter', false), taken('input', 'Enter', true), taken('input', 'a', true), taken('textarea', 'Enter', true)]).toEqual([true, false, true, true])
  })
})

describe('Dialog: focus back to its opener (ui_dialog_pressed_opener)', () => {
  it('goes back to the control a click pressed, where the click focused nothing', () => {
    const { opener, cancel } = mount()
    press(opener)
    expect(document.activeElement).not.toBe(opener)
    press(cancel())
    expect(document.activeElement).toBe(opener)
  })

  it('forgets the pressed control once a key is pressed: focus goes to the page’s main region', () => {
    const { opener, cancel } = mount()
    act(() => opener.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true })))
    act(() => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'o' })))
    act(() => opener.click())
    press(cancel())
    expect(document.activeElement).toBe(document.getElementById('main'))
  })

  it('a dirty dialog holds a draft, so a link, Back or a reload asks; a clean or a closed one holds none', () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    cleanup.push(() => (act(() => root.unmount()), host.remove()))
    const show = (dirty?: boolean) => act(() => root.render(dirty === undefined ? null : <Dialog title="Send back?" onClose={() => {}} dirty={dirty}>{null}</Dialog>))
    show(false)
    expect(hasDraft()).toBe(false)
    show(true)
    expect(hasDraft()).toBe(true)
    show(false)
    expect(hasDraft()).toBe(false)
    show(true)
    show()
    expect(hasDraft()).toBe(false)
  })

  it('holds the text of an editor in it: Cancel asks, the shell’s ask takes the place of its own, and its Discard lets go before it closes', () => {
    let atClose: boolean | undefined
    function Reason() {
      const [text, setText] = useState('')
      useDraft(text !== '')
      return <button type="button" data-testid="type" onClick={() => setText('Half a reason')} />
    }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    cleanup.push(() => (act(() => root.unmount()), host.remove()))
    act(() =>
      root.render(
        <Dialog title="Send back?" onClose={() => (atClose = hasDraft())} footer={<button type="button" data-testid="no" data-dialog-cancel />}>
          <Reason />
        </Dialog>,
      ),
    )
    const press = (id: string) => act(() => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)!.click())
    const own = () => host.querySelector('[data-testid="dialog-discard"]')
    press('type')
    expect(hasDraft()).toBe(true)
    press('no')
    expect(own()).not.toBeNull()
    act(() => shellAsks())
    expect(own()).toBeNull()
    press('no')
    press('dialog-discard-confirm')
    expect(atClose).toBe(false)
  })
})
