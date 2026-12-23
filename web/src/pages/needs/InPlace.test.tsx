// @vitest-environment jsdom
// The Dashboard's rows open in place (R471; bat9 ask 1 B): a click or Enter
// opens the row under its title with its kind, its place and the full
// page; Escape, Close or another row closes it, the focus going back to its
// title; K and J move the open item; a sent row leaves, hidden but still
// mounted so Undo can reach its send, and the next opens; Undo brings it
// back open. Start here's button opens its row there too.
import { act, useRef } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OwedRow } from '../../api/types'
import { api } from '../../api/client'
import { undoWindowMs } from '../../lib/decisions'
import { owedId } from '../../lib/needs'
import { installShortcuts } from '../../lib/shortcuts'
import { ToastProvider } from '../../ui/Toast'
import { InPlaceContext, SentLineView, useInPlace, useInPlaceHost, type InPlace } from './inPlace'
import { OwedRowView } from './rows'
import { StartHere } from './StartHere'

vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: undefined }), useTicket: () => ({}), useMembers: () => ({}) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.spyOn(api, 'GET').mockReturnValue(new Promise(() => {}) as never)
  cleanup.push(installShortcuts(window))
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.restoreAllMocks()
})

const dec = (n: number): OwedRow => ({ kind: 'decision', section: 'decide', workspace: 'PA', object: `PA-D${n}`, ticket: `PA-${n}`, what: `Question ${n}?`, since: 1, by: 'impl-1' }) as OwedRow
const rows = [dec(1), dec(2)]
let ctx: InPlace | undefined

function Probe() {
  ctx = useInPlace()
  return null
}

function Host({ start, list: shown = rows }: { start?: OwedRow; list?: OwedRow[] }) {
  const list = useRef<HTMLDivElement>(null)
  const ip = useInPlaceHost(list)
  return (
    <>
      <SentLineView line={ip.line} said={ip.said} />
      <div ref={list}>
        <InPlaceContext.Provider value={ip.ctx}>
          <Probe />
          {start && <StartHere start={{ row: start, why: 'urgency' }} now={0} kindOf={() => 'human'} onChanged={() => {}} />}
          <ul>
            {shown.map((r) => (
              <OwedRowView key={owedId(r)} r={r} now={0} kindOf={() => 'human'} onChanged={() => {}} />
            ))}
          </ul>
        </InPlaceContext.Provider>
      </div>
    </>
  )
}

let rerender: (list: OwedRow[]) => void = () => {}
function mount(start?: OwedRow): HTMLElement {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const root = createRoot(el)
  const draw = (list: OwedRow[]) =>
    act(() =>
      root.render(
        <MemoryRouter>
          <ToastProvider>
            <Host start={start} list={list} />
          </ToastProvider>
        </MemoryRouter>,
      ),
    )
  draw(rows)
  rerender = draw
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}

const rowOf = (el: HTMLElement, n: number) => el.querySelector<HTMLElement>(`li[data-object="PA-D${n}"]`)!
const titleOf = (el: HTMLElement, n: number) => rowOf(el, n).querySelector<HTMLButtonElement>('[data-testid="needs-row-link"]')!
const key = (k: string) => act(() => void document.body.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })))

describe('a Dashboard row open in place', () => {
  it('opens under its title on a click, with its kind, its place and the full page; Escape closes it and the focus goes back to its title', () => {
    const el = mount()
    const t = titleOf(el, 1)
    expect(t.tagName).toBe('BUTTON')
    expect(t.getAttribute('aria-expanded')).toBe('false')
    act(() => t.click())
    expect(t.getAttribute('aria-expanded')).toBe('true')
    const open = rowOf(el, 1).querySelector('[data-testid="needs-open-item"]')!
    expect(open.querySelector('[data-testid="needs-open-place"]')!.textContent).toBe('Decide · 1 of 2')
    expect(open.querySelector('[data-testid="needs-open-page"]')!.getAttribute('href')).toBe('/d/PA-D1')
    key('Escape')
    expect(rowOf(el, 1).querySelector('[data-testid="needs-open-item"]')).toBeNull()
    expect(document.activeElement).toBe(t)
  })

  it('Escape in a field holding a draft leaves the field for the title, the row open and the draft kept; Escape again closes it', () => {
    const el = mount()
    const t = titleOf(el, 1)
    act(() => t.click())
    const box = document.createElement('textarea')
    rowOf(el, 1).querySelector('[data-testid="needs-open-item"]')!.append(box)
    box.value = 'A reply half written'
    box.focus()
    act(() => void box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })))
    expect(rowOf(el, 1).querySelector('[data-testid="needs-open-item"]')).not.toBeNull()
    expect(box.value).toBe('A reply half written')
    expect(document.activeElement).toBe(t)
    key('Escape')
    expect(rowOf(el, 1).querySelector('[data-testid="needs-open-item"]')).toBeNull()
  })

  it('opening another row closes the first; K and J move the open item', () => {
    const el = mount()
    act(() => titleOf(el, 1).click())
    act(() => titleOf(el, 2).click())
    expect(el.querySelectorAll('[data-testid="needs-open-item"]')).toHaveLength(1)
    expect(rowOf(el, 2).querySelector('[data-testid="needs-open-place"]')!.textContent).toBe('Decide · 2 of 2')
    key('k')
    expect(rowOf(el, 1).hasAttribute('data-open')).toBe(true)
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(false)
    key('j')
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(true)
  })

  it('an item that loads after the person moved the focus leaves it where they put it, so K and J stay keys; one that loads first takes it', () => {
    const el = mount()
    const t1 = titleOf(el, 1)
    const t2 = titleOf(el, 2)
    const id = rowOf(el, 1).dataset.openId!
    // The item's body, under the open row's head.
    const bodyOf = () => rowOf(el, 1).querySelector<HTMLElement>('[data-testid="needs-open-item"] > div:last-child')!
    const reply = () => {
      const box = document.createElement('textarea')
      bodyOf().append(box)
      return box
    }
    // Opened from its title, which keeps the focus while the item loads: once loaded, the item takes it.
    t1.focus()
    act(() => t1.click())
    let box = reply()
    act(() => ctx!.ready(id, bodyOf()))
    expect(document.activeElement).toBe(box)
    // Opened again, and the person puts the focus on another row's title before the item loads: it stays there.
    act(() => ctx!.close())
    t1.focus()
    act(() => t1.click())
    box = reply()
    t2.focus()
    act(() => ctx!.ready(id, bodyOf()))
    expect(document.activeElement).toBe(t2)
  })

  it('a sent row leaves the list, hidden but mounted, and the next opens; Undo brings it back open', () => {
    const el = mount()
    act(() => titleOf(el, 1).click())
    const undo = vi.fn()
    const id = owedId(rows[0])
    act(() => ctx!.leave(id, { words: 'Sending PA-D1 in 8 s: A. It left the list.', undo }))
    expect(rowOf(el, 1).hidden).toBe(true)
    expect(rowOf(el, 1).querySelector('[data-testid="needs-open-item"]')).not.toBeNull()
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(true)
    expect(rowOf(el, 2).querySelector('[data-testid="needs-open-place"]')!.textContent).toBe('Decide · 1 of 1')
    expect(el.querySelector('[data-testid="needs-sent"]')!.textContent).toContain('Sending PA-D1 in 8 s: A. It left the list.')
    act(() => el.querySelector<HTMLButtonElement>('[data-testid="needs-sent-undo"]')!.click())
    expect(undo).toHaveBeenCalledTimes(1)
    act(() => ctx!.back(id))
    expect(rowOf(el, 1).hidden).toBe(false)
    expect(rowOf(el, 1).hasAttribute('data-open')).toBe(true)
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(false)
  })

  it('Start here’s button opens its row in place and gives way to it', () => {
    const el = mount(dec(3))
    const go = el.querySelector<HTMLButtonElement>('[data-testid="needs-start-go"]')!
    expect(go.tagName).toBe('BUTTON')
    expect(go.textContent).toBe('Decide PA-D3')
    act(() => go.click())
    const start = el.querySelector('[data-testid="needs-start"]')!
    expect(start.querySelector('[data-testid="needs-open-place"]')!.textContent).toBe('Decide · 1 of 3')
    expect(start.querySelector('[data-testid="needs-start-go"]')).toBeNull()
  })

  it('the Sent line goes once the window is over, Undo with it', () => {
    vi.useFakeTimers()
    try {
      const el = mount()
      act(() => titleOf(el, 1).click())
      act(() => ctx!.leave(owedId(rows[0]), { id: owedId(rows[0]), words: 'Sent: your answer to plan-1’s question on PA-1. It left the list.', undo: () => {} }))
      expect(el.querySelector('[data-testid="needs-sent-undo"]')).not.toBeNull()
      act(() => void vi.advanceTimersByTime(Math.max(4000, undoWindowMs()) + 1))
      expect(el.querySelector('[data-testid="needs-sent"]')).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  it('a Send shows the next row’s title once the line is drawn, before that row’s item has loaded, and never scrolls to the line', () => {
    const el = mount()
    const shown: string[] = []
    HTMLElement.prototype.scrollIntoView = function (this: HTMLElement) {
      shown.push(this.dataset.testid === 'needs-sent' ? 'line' : `title, line ${el.querySelector('[data-testid="needs-sent"]') ? 'drawn' : 'not yet'}`)
    }
    try {
      const id = owedId(rows[0])
      act(() => ctx!.leave(id, { id, words: 'Sending', undo: () => {} }))
      expect(shown).toEqual(['title, line not yet', 'title, line drawn'])
    } finally {
      delete (HTMLElement.prototype as { scrollIntoView?: unknown }).scrollIntoView
    }
  })

  it('a row speaks over its own line only, never over another row’s that can still be undone', () => {
    const el = mount()
    const [a, b] = rows.map(owedId)
    act(() => ctx!.leave(a, { id: a, words: 'Sending PA-D1 in 8 s: A. It left the list.', undo: () => {} }))
    act(() => ctx!.leave(b, { id: b, words: 'Sending PA-D2 in 9 s: B. It left the list.', undo: () => {} }))
    act(() => ctx!.say({ id: a, words: 'Sent: PA-D1, A. It left the list.' }))
    expect(el.querySelector('[data-testid="needs-sent"]')!.textContent).toContain('Sending PA-D2 in 9 s')
    act(() => ctx!.drop(a))
    expect(el.querySelector('[data-testid="needs-sent"]')).not.toBeNull()
    act(() => ctx!.drop(b))
    expect(el.querySelector('[data-testid="needs-sent"]')).toBeNull()
  })

  it('a row whose words give way to another row’s line is still heard: a screen reader is told them after that line', () => {
    const el = mount()
    const [a, b] = rows.map(owedId)
    const said = () => el.querySelector('[data-testid="needs-sent-said"]')!.textContent
    act(() => ctx!.leave(a, { id: a, words: 'Sending PA-D1 in 8 s: A. It left the list.', undo: () => {} }))
    act(() => ctx!.leave(b, { id: b, words: 'Sending PA-D2 in 9 s: B. It left the list.', undo: () => {} }))
    expect(said()).toBe('Sending PA-D2 in 9 s: B. It left the list.')
    act(() => ctx!.say({ id: a, words: 'Sending PA-D1 now: A.' }))
    expect(said()).toBe('Sending PA-D1 now: A.')
    act(() => ctx!.say({ id: a, words: 'Sent: PA-D1, A. It left the list.' }))
    expect(said()).toBe('Sent: PA-D1, A. It left the list.')
    expect(el.querySelector('[data-testid="needs-sent"]')!.textContent).toContain('Sending PA-D2 in 9 s')
    expect(el.querySelector('[data-testid="needs-sent-undo"]')).not.toBeNull()
  })

  it('a row that left and was taken off the list shows again when the list brings it back', () => {
    const el = mount()
    const id = owedId(rows[0])
    act(() => ctx!.leave(id, { id, words: 'Sent: PA-D1, A. It left the list.' }))
    expect(rowOf(el, 1).hidden).toBe(true)
    rerender([rows[1]])
    act(() => ctx!.leave(owedId(rows[1]), { id: owedId(rows[1]), words: 'Sent: PA-D2, B. It left the list.' }))
    rerender(rows)
    expect(rowOf(el, 1).hidden).toBe(false)
  })
})
