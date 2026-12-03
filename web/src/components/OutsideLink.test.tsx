// @vitest-environment jsdom
// R127 #6, as R128 and R129 extend it to every evidence link: an outside
// link says where it opens. A ticket entry's evidence, a decision's
// evidence and an entry opened whole all draw their addresses through
// OutsideLink.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { Evidence } from '../pages/ticket/EntryWhole'
import { OutsideLink } from './OutsideLink'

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
  act(() => root.render(<MemoryRouter>{el}</MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

/** What a screen reader hears of a link: its text, hidden parts left out. */
const heard = (a: Element) => [...a.childNodes].map((n) => (n instanceof HTMLElement && n.getAttribute('aria-hidden') === 'true' ? '' : n.textContent)).join('')
/** What the eye reads after it. */
const seenAfter = (a: Element) => [...(a.parentElement?.querySelectorAll('[aria-hidden="true"]') ?? [])].filter((e) => !a.contains(e)).map((e) => e.textContent)

describe('a ticket entry’s evidence link (ui_link_where)', () => {
  it('says a loopback or private host opens only there, in its name and after it, and a public host alone', () => {
    const host = mount(
      <>
        <p>
          <OutsideLink href="http://127.0.0.1:8765/runs/41">127.0.0.1:8765/runs/41</OutsideLink>
        </p>
        <p>
          <OutsideLink href="http://10.0.4.12:3000/runs/42">10.0.4.12:3000/runs/42</OutsideLink>
        </p>
        <p>
          <OutsideLink href="https://ci.example.org/runs/9120">ci.example.org/runs/9120</OutsideLink>
        </p>
      </>,
    )
    const [loop, priv, pub] = [...host.querySelectorAll('a')]
    expect(heard(loop)).toBe('127.0.0.1:8765/runs/41 (only on the computer that runs it; opens in a new tab)')
    expect(seenAfter(loop)).toEqual(['only on the computer that runs it'])
    expect(heard(priv)).toBe('10.0.4.12:3000/runs/42 (only on its local network; opens in a new tab)')
    expect(seenAfter(priv)).toEqual(['only on its local network'])
    expect(heard(pub)).toBe('ci.example.org/runs/9120 (opens in a new tab)')
    expect(seenAfter(pub)).toEqual([])
    expect(pub.getAttribute('target')).toBe('_blank')
    expect(pub.getAttribute('rel')).toContain('noopener')
    expect(pub.getAttribute('title')).toBe('https://ci.example.org/runs/9120')
  })

  it('says so in an entry opened whole', () => {
    const host = mount(<Evidence refs={[{ url: 'http://192.168.1.20:5173/runs/7', url_kind: 'ci_run' }, { entry: 'e_01' }]} />)
    const a = host.querySelector('a[target="_blank"]')!
    expect(heard(a)).toBe('ci run: http://192.168.1.20:5173/runs/7 (only on its local network; opens in a new tab)')
    expect(seenAfter(a)).toEqual(['only on its local network'])
  })
})
