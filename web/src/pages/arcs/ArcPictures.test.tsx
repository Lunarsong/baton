// @vitest-environment jsdom
// An arc's Pictures panel (BAT-148, option A): nothing at no pictures; one
// closed line otherwise, read nothing until Show; Show reads
// ticket.pictures once and draws the result with its pins and their
// numbered list, each step's group under its plan number with its
// pictures and its diagram through the house Markdown; a tile opens the
// viewer with the pins and "Callouts · n" beside the picture; Hide closes.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import { ArcPictures, namesPictures } from './ArcPictures'

const at = (n: number) => `at_01JA6Z3E4M7Q8R2S5T6V7W8X${['9Y', '9Z', 'A0'][n]}`
const ref = (n: number) => ({ id: at(n), ticket: 'PA-7', state: 'ready', kind: 'image', filename: `m${n}.png`, width: 1200, height: 750, size: 48_213 })
const pictures = {
  key: 'PA-7',
  result: [
    { image: `attachment:${at(0)}`, caption: 'Support’s refund form', callouts: [{ x: 87, y: 30, label: 'Each card’s part' }, { x: 12, y: 61, label: 'The parts add up' }] },
    { image: `attachment:${at(1)}`, caption: 'The customer’s receipt' },
  ],
  steps: [{ item: 'i_2', text: 'A declined part is retried', pictures: [{ image: `attachment:${at(2)}`, caption: 'The declined part' }], diagrams: ['stateDiagram-v2\n  [*] --> Requested\n'] }],
  count: 4,
  refs: [ref(0), ref(1), ref(2)],
  as_of_seq: 9,
}
const get = vi.fn(async (_path: string, ..._a: unknown[]) => ({ data: pictures }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, ...a: unknown[]) => get(p, ...a) } }
})
vi.mock('./ArcPage', () => ({
  useArcItems: () => ({ data: { items: [{ id: 'i_1', state: 'open', position: 1 }, { id: 'i_0', state: 'dropped', position: 0 }, { id: 'i_2', state: 'open', position: 2 }] } }),
}))
// The drawing is a chunk of its own: loaded in time or not, the diagram is its text here.
vi.mock('../../components/DiagramView', () => ({ default: ({ source }: { source: string }) => <pre><code>{source}</code></pre> }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  get.mockClear()
  clearCache()
})

async function mount(count: number | undefined) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  await act(async () => {
    root.render(
      <MemoryRouter>
        <ArcPictures arc="PA-7" count={count} />
      </MemoryRouter>,
    )
  })
  return host
}
const q = (host: HTMLElement, id: string) => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)
const all = (root: ParentNode, id: string) => [...root.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)]

it('draws nothing on an arc without pictures, and reads nothing', async () => {
  const host = await mount(0)
  expect(host.innerHTML).toBe('')
  const none = await mount(undefined)
  expect(none.innerHTML).toBe('')
  expect(get).not.toHaveBeenCalled()
})

it('is one closed line, "Pictures 4" and Show, and reads nothing until Show', async () => {
  const host = await mount(4)
  const toggle = q(host, 'arc-pictures-toggle')!
  expect(q(host, 'arc-pictures')!.querySelector('h2')!.getAttribute('aria-label')).toBe('Pictures, 4')
  expect(toggle.textContent).toBe('Show the pictures')
  expect(toggle.getAttribute('aria-expanded')).toBe('false')
  expect(document.getElementById(toggle.getAttribute('aria-controls')!)!.hidden).toBe(true)
  expect(get).not.toHaveBeenCalled()
})

it('opens in place: the result with its pins and list, then each step under its plan number, its diagram through the Markdown; Hide closes it', async () => {
  const host = await mount(4)
  const toggle = q(host, 'arc-pictures-toggle')!
  await act(async () => toggle.click())
  await act(async () => {})
  expect(get).toHaveBeenCalledTimes(1)
  expect(get).toHaveBeenCalledWith('/v1/tickets/{key}/pictures', { params: { path: { key: 'PA-7' } } })
  expect(toggle.textContent).toBe('Hide the pictures')
  expect(toggle.getAttribute('aria-expanded')).toBe('true')
  const result = q(host, 'arc-pictures-result')!
  expect(result.querySelector('h3')!.textContent).toBe('The result 2 pictures of what it will look like')
  expect(all(result, 'pin').map((p) => [p.textContent, p.getAttribute('aria-label'), p.style.left, p.style.top])).toEqual([
    ['1', 'Callout 1', '87%', '30%'],
    ['2', 'Callout 2', '12%', '61%'],
  ])
  const list = q(result, 'callouts')!
  expect(list.getAttribute('aria-label')).toBe('Callouts on Support’s refund form')
  expect([...list.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['1Each card’s part', '2The parts add up'])
  expect([...result.querySelectorAll('figcaption')].map((f) => f.textContent)).toEqual(['Support’s refund form', 'The customer’s receipt'])
  const step = q(host, 'arc-pictures-step')!
  // Step 2 of the plan: the dropped step is not numbered.
  expect(step.querySelector('h3')!.textContent).toBe('Step 2A declined part is retried In its details')
  expect(step.querySelectorAll('figure')).toHaveLength(1)
  expect(q(step, 'arc-pictures-diagram')!.querySelector('code')!.textContent).toContain('[*] --> Requested')

  await act(async () => toggle.click())
  expect(toggle.getAttribute('aria-expanded')).toBe('false')
  expect(q(host, 'arc-pictures-body')).toBeNull()
})

it('opens a picture in the viewer with its pins on it and its callouts listed beside it', async () => {
  const host = await mount(4)
  await act(async () => q(host, 'arc-pictures-toggle')!.click())
  await act(async () => {})
  const tile = host.querySelector<HTMLButtonElement>('[data-picture="result:0"]')!
  expect(tile.getAttribute('aria-label')).toBe('Open Support’s refund form, 2 callouts')
  await act(async () => tile.click())
  const viewer = document.querySelector<HTMLElement>('[data-testid="image-viewer"]')!
  expect(viewer.textContent).toContain('PA-7’s pictures · 1 of 3')
  expect(all(viewer, 'pin')).toHaveLength(2)
  const side = q(viewer, 'viewer-callouts')!
  expect(side.querySelector('h3')!.textContent).toBe('Callouts · 2')
  expect(viewer.textContent).toContain('Used in the project’s pictures')
  // The file's size beside its pixels, and Compare, as from the Gallery (R383).
  expect(viewer.textContent).toContain('1200 × 750 · 48 KB')
  expect(q(viewer, 'viewer-compare')).not.toBeNull()
  // The next picture has no callouts: no pins and no list.
  await act(async () => viewer.querySelector<HTMLButtonElement>('button[aria-label^="Next"]')!.click())
  expect(all(viewer, 'pin')).toHaveLength(0)
  expect(q(viewer, 'viewer-callouts')).toBeNull()
})

it('is read once while trusted: Hide and Show again read nothing until an event names what it shows (R383)', async () => {
  const host = await mount(4)
  const toggle = q(host, 'arc-pictures-toggle')!
  await act(async () => toggle.click())
  await act(async () => {})
  expect(get).toHaveBeenCalledTimes(1)
  await act(async () => toggle.click())
  await act(async () => toggle.click())
  await act(async () => {})
  expect(q(host, 'arc-pictures-body')).not.toBeNull()
  expect(get).toHaveBeenCalledTimes(1)
  expect(namesPictures([{ type: 'ticket.updated', data: { set: { fields: { pictures: [] } } } }])).toBe(true)
  expect(namesPictures([{ type: 'ticket.updated', data: { set: { fields: { goal_ref: 'x' } } } }])).toBe(false)
  expect(namesPictures([{ type: 'item.added', data: { text: 'A step' } }, { type: 'entry.appended' }])).toBe(false)
  expect(namesPictures([{ type: 'item.added', data: { text: 'A step', detail: '![a](attachment:x)' } }])).toBe(true)
  expect(namesPictures([{ type: 'item.updated', data: { set: { detail: '' } } }])).toBe(true)
  expect(namesPictures([{ type: 'item.updated', data: { set: { done_when: 'x' } } }])).toBe(false)
  expect(namesPictures([{ type: 'attachment.redacted' }])).toBe(true)
})

it('opens Compare from the viewer over the panel’s pictures (R383)', async () => {
  const host = await mount(4)
  await act(async () => q(host, 'arc-pictures-toggle')!.click())
  await act(async () => {})
  await act(async () => host.querySelector<HTMLButtonElement>('[data-picture="result:1"]')!.click())
  await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="viewer-compare"]')!.click())
  const cmp = document.querySelector<HTMLElement>('[data-testid="image-compare"]')!
  expect(cmp.textContent).toContain('PA-7’s pictures')
  expect(document.querySelector('[data-testid="image-viewer"]')).toBeNull()
})
