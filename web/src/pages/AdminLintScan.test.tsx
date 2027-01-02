// @vitest-environment jsdom
// Scan on the Lint page (BAT-339): a page of a large workspace's text may hold
// no match and a next. One press reads page after page, to the end or to 50
// matches, and says that nothing was found only at the end; a read that fails
// on the way keeps what was found and offers to go on from there; another
// scope starts anew; a page that is left reads no more.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { components } from '../api/schema'
import { ScanPanel } from './AdminLint'

type Out = components['schemas']['LintScanOut']
type Query = { scope: string; after?: string }
let answer: (q: Query) => Promise<Partial<Out>> = async () => ({})
const asked: Query[] = []
vi.mock('../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: (f: () => unknown) => f(),
  api: {
    GET: (_path: string, o: { params: { query: Query } }) => {
      asked.push(o.params.query)
      return answer(o.params.query)
    },
  },
}))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let leave = () => {}
afterEach(() => {
  leave()
  asked.length = 0
})

function mount() {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MemoryRouter>
        <ScanPanel ws="PA" names={new Map()} />
      </MemoryRouter>,
    ),
  )
  leave = () => {
    act(() => root.unmount())
    el.remove()
    leave = () => {}
  }
  const find = (id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`)
  const press = (b: HTMLElement | null | undefined) =>
    act(async () => {
      b!.click()
      for (let i = 0; i < 40; i++) await Promise.resolve()
    })
  const scope = (to: string) =>
    act(async () => {
      const select = find('lint-scan-scope') as HTMLSelectElement
      select.value = to
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
  return { el, find, scope, scan: () => press(find('lint-scan-run')), further: () => press([...el.querySelectorAll('button')].find((b) => b.textContent === 'Scan further')) }
}

const hit = (n: number) => ({ object: 'entry', id: `e_${n}`, ticket: 'PA-7', field: 'body', start: 0, end: 4, rule: 'internal-host', ruleset: 1 })
const rows = (w: { el: HTMLElement }) => w.el.querySelectorAll('[data-testid="lint-scan-hit"]').length

describe('Scan (ui_scan_reads_on, ui_scan_clean_at_end)', () => {
  it('reads on through pages without a match to the one in the last', async () => {
    answer = async ({ after }) => (after === undefined ? { hits: [], next: '4:e_1' } : after === '4:e_1' ? { hits: [], next: '4:e_2' } : { hits: [hit(3)] })
    const w = mount()
    await w.scan()
    expect(asked.map((q) => q.after)).toEqual([undefined, '4:e_1', '4:e_2'])
    expect(rows(w)).toBe(1)
    expect(w.el.textContent).toMatch(/Scanned .* · 1 match in 1 place/)
    expect(w.el.textContent).not.toContain('Scan further')
  })

  it('says that nothing was found only once the last page is read', async () => {
    let give: (o: Partial<Out>) => void = () => {}
    answer = ({ after }) => (after ? new Promise((done) => (give = done)) : Promise.resolve({ hits: [], next: '4:e_1' }))
    const w = mount()
    await w.scan()
    expect(w.find('lint-scan-clean')).toBeNull()
    expect(w.el.textContent).toContain('Reading on · 0 matches in 0 places so far')
    expect((w.find('lint-scan-scope') as HTMLSelectElement).disabled).toBe(true)
    expect(w.el.textContent).not.toContain('Scan further') // a second reading beside this one
    await act(async () => give({ hits: [] }))
    expect(w.find('lint-scan-clean')).not.toBeNull()
  })

  it('stops at 50 more matches, and goes on from there when asked', async () => {
    const page = (from: number) => Array.from({ length: 20 }, (_, i) => hit(from + i))
    answer = async ({ after }) => ({ hits: page(Number(after ?? 0)), next: after === '100' ? undefined : String(Number(after ?? 0) + 20) })
    const w = mount()
    await w.scan()
    expect(rows(w)).toBe(60)
    expect(w.el.textContent).toContain('Not read to the end · 60 matches in 60 places so far')
    await w.further()
    expect(rows(w)).toBe(120)
    expect(asked.map((q) => q.after)).toEqual([undefined, '20', '40', '60', '80', '100'])
  })

  it('keeps what it found when a read fails, says so, and goes on from there', async () => {
    let down = true
    answer = async ({ after }) => {
      if (after && down) throw new Error('The connection broke.')
      return after ? { hits: [] } : { hits: [hit(1)], next: '4:e_1' }
    }
    const w = mount()
    await w.scan()
    expect(rows(w)).toBe(1)
    expect(w.el.textContent).toContain('Not read to the end · 1 match')
    expect(w.find('lint-scan-clean')).toBeNull()
    down = false
    await w.further()
    expect(rows(w)).toBe(1)
    expect(w.el.textContent).toMatch(/Scanned .* · 1 match in 1 place/)
  })

  it('does not say that nothing was found when a read fails before the end, and drops the failure with the scope', async () => {
    answer = async ({ after }) => {
      if (after) throw new Error('The connection broke.')
      return { hits: [], next: '4:e_1' }
    }
    const w = mount()
    await w.scan()
    expect(w.find('lint-scan-clean')).toBeNull()
    expect(w.el.textContent).toContain('Not read to the end · 0 matches')
    expect(w.el.textContent).toContain('The connection broke.')
    await w.scope('events')
    expect(w.el.textContent).not.toContain('The connection broke.')
  })

  it('shows nothing of one scope under another', async () => {
    answer = async () => ({ hits: Array.from({ length: 50 }, (_, i) => hit(i)), next: '4:e_49' })
    const w = mount()
    await w.scan()
    await w.scope('events')
    expect(rows(w)).toBe(0)
    expect(w.el.textContent).not.toContain('Scan further')
  })

  it('reads no further page once it is left', async () => {
    let give: (o: Partial<Out>) => void = () => {}
    answer = () => new Promise((done) => (give = done))
    const w = mount()
    await w.scan()
    leave()
    await act(async () => give({ hits: [], next: '4:e_1' }))
    expect(asked).toHaveLength(1)
  })
})
