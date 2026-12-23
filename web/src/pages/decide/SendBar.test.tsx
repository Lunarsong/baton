// @vitest-environment jsdom
// Ruling R91: the shared send bar's Send now, beside Undo while the
// 10-second window runs, and Cmd or Ctrl+Enter pressed again during it,
// each send at once and once only, cancelling the window's timer.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, networkProblem } from '../../api/client'
import { heldDraft, sessionOver, tookDraft } from '../../lib/heldSend'
import { installShortcuts } from '../../lib/shortcuts'
import { ToastProvider } from '../../ui/Toast'
import { SendBar, useUndoSend, windowLeft, type Held } from './SendBar'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  // What one test holds is not the next one's.
  sessionOver()
  vi.useRealTimers()
})

/** A bar with its own undo window; sent counts what was sent. */
function mount() {
  const sent = { n: 0 }
  function Harness() {
    const undo = useUndoSend('test:bar')
    return (
      <SendBar
        summary="Answer A"
        canSend={!undo.waiting}
        waiting={undo.waiting}
        msLeft={undo.msLeft}
        onSend={() => undo.start(() => sent.n++, { what: 'Answer A', keys: ['A'] })}
        onUndo={undo.undo}
        onSendNow={undo.sendNow}
      />
    )
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Harness />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const q = (id: string) => host.querySelector<HTMLButtonElement>(`[data-testid="${id}"]`)
  return { host, q, sent }
}

const click = (b: HTMLElement | null) => act(() => void b!.click())
const modEnter = () =>
  act(() => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, metaKey: true, bubbles: true, cancelable: true }))
  })

describe('SendBar (ruling R91)', () => {
  it('shows Send now beside Undo while the window runs, and Send now sends once, at once', () => {
    const { q, sent } = mount()
    expect(q('send-now')).toBeNull()
    click(q('send'))
    expect(q('undo')).not.toBeNull()
    expect(q('send-now')!.textContent).toBe('Send now')
    expect(sent.n).toBe(0)
    click(q('send-now'))
    expect(sent.n).toBe(1)
    expect(q('send-now')).toBeNull()
    expect(q('send')).not.toBeNull()
    // The window's timer was cancelled: nothing more is sent when it would have ended.
    act(() => void vi.advanceTimersByTime(15_000))
    expect(sent.n).toBe(1)
  })

  it('Cmd or Ctrl+Enter sends, and pressed again during the window sends at once', () => {
    const { q, sent } = mount()
    modEnter()
    expect(q('undo')).not.toBeNull()
    expect(sent.n).toBe(0)
    modEnter()
    expect(sent.n).toBe(1)
    act(() => void vi.advanceTimersByTime(15_000))
    expect(sent.n).toBe(1)
  })

  it('Undo still stops it: nothing is sent', () => {
    const { q, sent } = mount()
    click(q('send'))
    click(q('undo'))
    act(() => void vi.advanceTimersByTime(15_000))
    expect(sent.n).toBe(0)
  })

  it('keeps focus in the bar: Send to Undo when the window starts, and back to Send (review q-10)', async () => {
    const { q } = mount()
    act(() => q('send')!.focus())
    click(q('send'))
    expect(document.activeElement).toBe(q('undo'))
    click(q('undo'))
    await act(async () => {})
    expect(document.activeElement).toBe(q('send'))
  })

  it('leaves focus where it is when it was never in the bar', () => {
    const { q } = mount()
    const outside = document.createElement('button')
    document.body.append(outside)
    cleanup.push(() => outside.remove())
    act(() => outside.focus())
    modEnter()
    expect(q('undo')).not.toBeNull()
    expect(document.activeElement).toBe(outside)
  })
})

describe('windowLeft (the bar\'s rule, R121b)', () => {
  it('runs from 1 down to 0 over the window, and is 0 with no window', () => {
    expect(windowLeft(10_000, 10_000)).toBe(1)
    expect(windowLeft(8_000, 10_000)).toBe(0.8)
    expect(windowLeft(0, 10_000)).toBe(0)
    expect(windowLeft(12_000, 10_000)).toBe(1)
    expect(windowLeft(500, 0)).toBe(0)
  })
})

describe('a held Send whose page is left (BAT-217; ui_hold_pagehide, ui_hold_follows)', () => {
  const refused = () => new ApiError({ ...networkProblem(new Error('x')), status: 409, code: 'version_conflict', detail: 'PA-D4 changed.', fix: 'Read it again.' })
  /** A page holding a Send of `held`; gone() takes the page away, the toasts staying; again() brings it back. */
  function hold(held: Held, reply: () => Promise<unknown> = async () => undefined, id = 'decision:PA-D4') {
    const sent = { n: 0 }
    let hook: ReturnType<typeof useUndoSend>
    const ends: string[] = []
    function Page() {
      hook = useUndoSend(id, { sent: () => ends.push('sent'), refused: () => ends.push('refused'), undone: () => ends.push('undone') })
      return <b>{hook.waiting ? `held ${Math.ceil(hook.msLeft / 1000)}` : 'idle'}</b>
    }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const draw = (on: boolean) => act(() => root.render(<MemoryRouter><ToastProvider>{on && <Page />}</ToastProvider></MemoryRouter>))
    draw(true)
    cleanup.push(() => {
      act(() => void hook.undo())
      act(() => root.unmount())
      host.remove()
    })
    const press = () => act(() => {
      hook.start(() => {
        sent.n++
        return reply()
      }, held)
    })
    press()
    const all = (t: string) => [...host.querySelectorAll<HTMLElement>(`[data-testid="${t}"]`)]
    return { sent, press, ends, all, says: () => host.querySelector('b')?.textContent, lines: () => all('held-words').map((t) => t.textContent), said: () => all('held-said')[0].textContent, toasts: () => all('toast').map((t) => t.textContent), gone: () => draw(false), again: () => draw(true), undo: () => act(() => void hook.undo()) }
  }
  const pageHide = () => act(() => void window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })))
  const settled = () => act(async () => void (await Promise.resolve()))
  const pass = (ms: number) => act(async () => void vi.advanceTimersByTime(ms))
  const small: Held = { what: 'PA-D4, B', keys: ['PA-D4'], body: { option: 'B' }, back: { to: '/d/PA-D4', words: 'Open PA-D4' }, kept: { words: 'as typed' } }

  it('is sent at once, once, as the page goes; a page brought back shows it as sent, with no Undo', async () => {
    const h = hold(small)
    expect(h.says()).toBe('held 10')
    pageHide()
    expect(h.sent.n).toBe(1)
    act(() => void window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))
    expect(h.says()).toBe('idle')
    pageHide()
    await pass(15_000)
    await settled()
    expect(h.sent.n).toBe(1)
    expect(h.toasts()).toEqual([])
    expect(h.ends).toEqual(['sent'])
  })

  it('pressed again before the page is drawn again, it is held once and goes once', async () => {
    const h = hold(small)
    h.press()
    h.gone()
    expect(h.lines()).toHaveLength(1)
    await pass(10_000)
    expect(h.sent.n).toBe(1)
  })

  it('is never sent after Undo, whatever leaves', async () => {
    const h = hold(small)
    h.undo()
    pageHide()
    h.gone()
    await pass(15_000)
    expect(h.sent.n).toBe(0)
  })

  it('left in the app it counts on with the toasts, the same ten seconds, then says it was sent', async () => {
    const h = hold(small)
    expect(h.lines()).toEqual([])
    await pass(2_000)
    h.gone()
    expect(h.sent.n).toBe(0)
    expect(h.lines()).toEqual(['Sending PA-D4, B, in 8 s.'])
    await pass(3_000)
    expect(h.lines()).toEqual(['Sending PA-D4, B, in 5 s.'])
    await pass(4_900)
    expect(h.sent.n).toBe(0)
    await pass(100)
    await settled()
    expect(h.sent.n).toBe(1)
    expect(h.lines()).toEqual([])
    expect(h.toasts()).toEqual(['Sent: PA-D4, B.'])
  })

  it('is said once to a screen reader, not each second, its number drawn for the eye alone', async () => {
    const h = hold(small)
    h.gone()
    expect(h.said()).toBe('Sending PA-D4, B, in 10 seconds. Press U to undo.')
    await pass(4_000)
    expect(h.said()).toBe('Sending PA-D4, B, in 10 seconds. Press U to undo.')
    expect(h.all('held-words')[0].getAttribute('aria-hidden')).toBe('true')
    expect(h.all('held-line')[0].closest('[role="status"], [aria-live]')).toBeNull()
  })

  it('Undo there sends nothing, says so with the way back, and keeps the words for the item’s card', async () => {
    const h = hold(small)
    h.gone()
    const undo = h.all('held-undo')[0]
    act(() => undo.focus())
    click(undo)
    expect(h.toasts()).toEqual(['Not sent: PA-D4, B. It is kept as you left it. Open PA-D4'])
    expect(h.all('held-back')[0].getAttribute('href')).toBe('/d/PA-D4')
    expect(document.activeElement).toBe(h.all('held-back')[0])
    expect(heldDraft('decision:PA-D4')).toEqual({ kept: { words: 'as typed' }, error: undefined })
    pageHide()
    await pass(15_000)
    expect(h.sent.n).toBe(0)
  })

  it('its way back stays until it is closed or its card has the words, then goes in a toast’s time', async () => {
    const h = hold(small)
    h.gone()
    click(h.all('held-undo')[0])
    await pass(60_000)
    expect(h.toasts()).toEqual(['Not sent: PA-D4, B. It is kept as you left it. Open PA-D4'])
    act(() => tookDraft('decision:PA-D4'))
    expect(h.all('held-back')).toEqual([])
    await pass(6_000)
    expect(h.toasts()).toEqual([])
    const again = hold(small)
    again.gone()
    click(again.all('held-undo')[0])
    click(again.all('toast')[0].querySelector<HTMLElement>('[aria-label="Dismiss"]')!)
    expect(again.toasts()).toEqual([])
    const used = hold(small)
    used.gone()
    click(used.all('held-undo')[0])
    click(used.all('held-back')[0])
    expect(used.toasts()).toEqual([])
  })

  it('back on its page while it counts, it is held there and not twice; its end is that card’s to say', async () => {
    const h = hold(small)
    h.gone()
    await pass(3_000)
    h.again()
    expect([h.says(), h.lines()]).toEqual(['held 7', []])
    await pass(7_000)
    await settled()
    expect([h.sent.n, h.ends, h.toasts()]).toEqual([1, ['sent'], []])
  })

  it('refused with its page gone, the toast says why with the way back, and the words are kept with it', async () => {
    const h = hold(small, () => Promise.reject(refused()))
    h.gone()
    await pass(10_000)
    await settled()
    expect(h.toasts()).toEqual([expect.stringMatching(/^Not sent: PA-D4, B\. PA-D4 changed\..*Open PA-D4$/)])
    expect(heldDraft('decision:PA-D4')).toMatchObject({ kept: { words: 'as typed' }, error: { status: 409 } })
  })

  it('two left at once each have their line and Undo; u stops the newest, and each goes once', async () => {
    const stop = installShortcuts()
    cleanup.push(stop)
    const one = hold(small)
    one.gone()
    await pass(1_000)
    const two = hold({ ...small, what: 'PA-D5, A', keys: ['PA-D5'] }, undefined, 'decision:PA-D5')
    two.gone()
    expect(one.lines()).toEqual(['Sending PA-D4, B, in 9 s.', 'Sending PA-D5, A, in 10 s.'])
    act(() => void document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'u', bubbles: true })))
    expect(one.lines()).toEqual(['Sending PA-D4, B, in 9 s.'])
    await pass(15_000)
    expect([one.sent.n, two.sent.n]).toEqual([1, 0])
  })

  it('hidden, it goes all the same, as its button says, u or not, and its end is told', async () => {
    cleanup.push(installShortcuts())
    const h = hold(small)
    h.gone()
    expect(h.all('held-hide')[0].getAttribute('aria-label')).toBe('Hide; it is still sent')
    click(h.all('held-hide')[0])
    act(() => void document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'u', bubbles: true })))
    expect([h.lines(), h.sent.n]).toEqual([[], 0])
    await pass(10_000)
    await settled()
    expect([h.sent.n, h.toasts()]).toEqual([1, ['Sent: PA-D4, B.']])
  })

  it('left, it still goes at once as the tab closes', () => {
    const h = hold(small)
    h.gone()
    pageHide()
    expect(h.sent.n).toBe(1)
  })

  it('asks before the tab closes only while what waits cannot outlive it, all of it counted, its page left or not', () => {
    const asks = () => {
      const e = new Event('beforeunload', { cancelable: true })
      window.dispatchEvent(e)
      return e.defaultPrevented
    }
    const one = hold(small)
    expect(asks()).toBe(false)
    one.undo()
    const half = { ...small, body: { comment: 'x'.repeat(35_000) } }
    const first = hold(half)
    expect(asks()).toBe(false)
    const second = hold(half, undefined, 'decision:PA-D5')
    expect(asks()).toBe(true)
    first.undo()
    second.undo()
    expect(asks()).toBe(false)
    const approval = hold({ ...small, body: undefined })
    approval.gone()
    expect(asks()).toBe(true)
    pageHide()
    expect(approval.sent.n).toBe(0)
  })
})
