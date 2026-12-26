// @vitest-environment jsdom
// Focus after an arc call's action lands on the arc's current step, once,
// when the arc reads the state the move named (ui_arc_call_lands; R367,
// BAT-127).
import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { dropLanding, landOnStep, landWhenFree, useFlowLanding, wantsLanding } from './landing'

function step(): HTMLElement {
  const el = document.createElement('span')
  el.tabIndex = -1
  document.body.append(el)
  return el
}

afterEach(() => {
  dropLanding('PA-3')
  document.body.replaceChildren()
})

describe('landing (ui_arc_call_lands)', () => {
  it('lands once, when the arc reads the state the move named', () => {
    const el = step()
    landOnStep('PA-3', 'building')
    expect(landWhenFree('PA-3', 'plan-review', () => el)).toBeUndefined()
    expect(document.activeElement).not.toBe(el)
    landWhenFree('PA-3', 'building', () => el)
    expect(document.activeElement).toBe(el)
    expect(wantsLanding('PA-3', 'building')).toBe(false)
  })

  it('waits for a dialog still open to close, after it gives focus back', () => {
    const el = step()
    const dlg = document.createElement('dialog')
    dlg.setAttribute('open', '')
    document.body.append(dlg)
    landOnStep('PA-3', 'shaping')
    landWhenFree('PA-3', 'shaping', () => el)
    expect(document.activeElement).not.toBe(el)
    dlg.dispatchEvent(new Event('close'))
    expect(document.activeElement).toBe(el)
  })

  it('a refused move drops the ask', () => {
    const el = step()
    landOnStep('PA-3', 'done')
    dropLanding('PA-3')
    landWhenFree('PA-3', 'done', () => el)
    expect(document.activeElement).not.toBe(el)
  })
})

describe('landing only where focus is free (ui_arc_landing_free; R372)', () => {
  const control = (inCall: boolean) => {
    const b = document.createElement('button')
    if (inCall) {
      const call = document.createElement('section')
      call.dataset.arcCall = ''
      call.append(b)
      document.body.append(call)
    } else document.body.append(b)
    return b
  }

  it('leaves focus where the person moved it, on a control outside the call, and drops the ask', () => {
    const el = step()
    const said = vi.fn()
    landOnStep('PA-3', 'to-shape')
    const link = control(false)
    link.focus()
    landWhenFree('PA-3', 'to-shape', () => el, said)
    expect(document.activeElement).toBe(link)
    expect(said).not.toHaveBeenCalled()
    expect(wantsLanding('PA-3', 'to-shape')).toBe(false)
  })

  it('lands from inside the call, from the page, and where the redraw removed the control, and says so each time', () => {
    const el = step()
    const said = vi.fn()
    const inCall = control(true)
    inCall.focus()
    landOnStep('PA-3', 'to-shape')
    landWhenFree('PA-3', 'to-shape', () => el, said)
    expect(document.activeElement).toBe(el)
    const gone = control(false)
    gone.focus()
    gone.remove()
    landOnStep('PA-3', 'shaping')
    landWhenFree('PA-3', 'shaping', () => el, said)
    expect(document.activeElement).toBe(el)
    expect(said).toHaveBeenCalledTimes(2)
  })
})

describe('a call whose move the page’s move flow sends (useFlowLanding, BAT-283)', () => {
  it('keeps the ask while the move is sent and while a dialog asks for more, and drops it once that ends without the move', async () => {
    ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    const asked = { current: false }
    const Page = ({ busy }: { busy: boolean }) => (useFlowLanding('PA-3', asked, busy), null)
    const root = createRoot(document.createElement('div'))
    const flow = (busy: boolean) => act(async () => root.render(createElement(Page, { busy })))
    const press = () => {
      asked.current = true
      landOnStep('PA-3', 'checking')
    }
    await flow(false)
    press()
    await flow(true)
    expect(wantsLanding('PA-3', 'checking')).toBe(true)
    await flow(false)
    expect(wantsLanding('PA-3', 'checking')).toBe(false)
    expect(asked.current).toBe(false)

    press()
    await flow(true)
    asked.current = false // the page, as the move is made
    await flow(false)
    expect(wantsLanding('PA-3', 'checking')).toBe(true)
    act(() => root.unmount())
  })
})
