// @vitest-environment jsdom
// An arc's hill in the web's words (R410): "Waiting on answers" and "Only
// building left", each with its mark; hovering over the words shows the
// reason, and a tap (a click) keeps it open until a second tap, Esc or a press
// elsewhere. On the Arcs page, which reads no plan items, an uphill reason
// says "part of the plan". Inside a link (Every arc) the words are no button.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it } from 'vitest'
import { hillWords, type ArcInfo } from '../../lib/arcs'
import { ArcTags, arcsHillReason, Hill } from '../Arcs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
})

function mount(node: ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  act(() => root.render(<MemoryRouter>{node}</MemoryRouter>))
  return host
}
const q = (host: ParentNode, id: string) => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)
const fire = (el: Element, type: string, init: Record<string, unknown> = {}) => act(() => void el.dispatchEvent(new (type.startsWith('key') ? KeyboardEvent : MouseEvent)(type, { bubbles: true, ...init })))

const REASON = 'PA-8 waits on you, so part of the plan is still being worked out.'
const uphill: ArcInfo = { key: 'PA-5', title: 'Checkout', state: 'building', category: 'active', rollup: { hill: 'uphill', states: { active: 2 }, blocked: [{ key: 'PA-8', owed_by: 'lead' }] } }

it('says the hill in the web words, never uphill or downhill', () => {
  expect(hillWords('uphill')).toBe('Waiting on answers')
  expect(hillWords('downhill')).toBe('Only building left')
  const host = mount(
    <>
      <Hill hill="uphill" />
      <Hill hill="downhill" />
    </>,
  )
  const words = [...host.querySelectorAll('[data-testid="arc-hill"]')]
  expect(words.map((w) => w.textContent)).toEqual(['Waiting on answers', 'Only building left'])
  expect(words.every((w) => w.querySelector('svg'))).toBe(true)
  expect(host.textContent).not.toMatch(/uphill|downhill/i)
})

it('gives the Arcs page reason with "part of the plan", as it reads no plan items', () => {
  expect(arcsHillReason(uphill, 'lead')).toBe(REASON)
  expect(arcsHillReason({ rollup: { hill: 'downhill', states: {} } }, 'lead')).toBe('Nothing waits on a person: only building is left.')
})

it('shows the reason on hover, keeps it on a tap until a second tap, and closes on Esc', () => {
  const host = mount(<Hill hill="uphill" reason={REASON} />)
  const words = q(host, 'arc-hill')!
  expect(words.tagName).toBe('BUTTON')
  expect(q(host, 'arc-hill-tip')).toBeNull()
  fire(words, 'mouseover')
  expect(q(host, 'arc-hill-tip')?.textContent).toBe(REASON)
  expect(q(host, 'arc-hill-tip')?.getAttribute('role')).toBe('tooltip')
  expect(words.getAttribute('aria-describedby')).toBe(q(host, 'arc-hill-tip')?.id)
  fire(words, 'mouseout')
  expect(q(host, 'arc-hill-tip')).toBeNull()
  // A phone's tap: the tip stays until a second tap.
  fire(words, 'click')
  expect(q(host, 'arc-hill-tip')?.textContent).toBe(REASON)
  expect(words.getAttribute('aria-expanded')).toBe('true')
  fire(words, 'click')
  expect(q(host, 'arc-hill-tip')).toBeNull()
  // Focus shows it, and Esc closes it.
  act(() => words.focus())
  expect(q(host, 'arc-hill-tip')).not.toBeNull()
  fire(words, 'keydown', { key: 'Escape' })
  expect(q(host, 'arc-hill-tip')).toBeNull()
})

it('closes a tapped tip on a press elsewhere', () => {
  const host = mount(<Hill hill="uphill" reason={REASON} />)
  fire(q(host, 'arc-hill')!, 'click')
  expect(q(host, 'arc-hill-tip')).not.toBeNull()
  act(() => void document.body.dispatchEvent(new Event('pointerdown', { bubbles: true })))
  expect(q(host, 'arc-hill-tip')).toBeNull()
})

it('gives an Arcs row the tip, and other rows (a focus change) the words alone', () => {
  const row = mount(<ArcTags a={uphill} labels={{ building: 'Building' }} now={Date.now()} tip me="lead" />)
  expect(q(row, 'arc-hill')?.tagName).toBe('BUTTON')
  fire(q(row, 'arc-hill')!, 'click')
  expect(q(row, 'arc-hill-tip')?.textContent).toBe(REASON)
  unmount?.()
  const other = mount(<ArcTags a={uphill} labels={{ building: 'Building' }} now={Date.now()} />)
  expect(q(other, 'arc-hill')?.tagName).toBe('SPAN')
  expect(q(other, 'arc-hill')?.textContent).toBe('Waiting on answers')
})
