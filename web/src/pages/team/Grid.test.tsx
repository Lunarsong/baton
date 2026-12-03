// @vitest-environment jsdom
// The grid's bar at the foot (BAT-38, review round 1): the selection's
// sub-line after C's way in (D31), and the save's sub-line when more than
// one save's worth of connections is pending.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { ConnectionRow } from '../../api/types'
import { Grid } from './Grid'

// A save's answer, as connection.update_batch gives it.
const saved: { result: unknown } = { result: { results: [] } }
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: vi.fn(async () => saved.result), api: { POST: vi.fn(async () => ({ data: saved.result })) } }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const conn = (id: string, agent: string, scopes: string[]): ConnectionRow => ({
  id, agent, host_label: `box-${id}`, responsible: 'lead', live_sessions: 0, scopes, workspaces: ['PA'], version: 3, enrolled_at: 1, responsible_confirmed_at: 1,
})

function mount(rows: ConnectionRow[], give?: string) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <Grid rows={rows} viewer={{ operator: true, isAdmin: () => false }} workspaces={[]} give={give} onGiven={() => {}} read onSaved={() => {}} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const box = (host: HTMLElement, label: string) => {
  const el = host.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`)
  if (!el) throw new Error(`no box labelled ${label}`)
  return el
}

describe("the selection's sub-line (D31)", () => {
  it('says what C’s way in ticked until the ticks change, then names the ticked connections', () => {
    const rows = [conn('a', 'impl-1', ['read']), conn('b', 'impl-2', ['read']), conn('c', 'impl-3', ['read', 'attach']), conn('d', 'rev-1', ['read'])]
    const host = mount(rows, 'attach')
    const line = () => host.querySelector('[data-testid="grid-selection"] span')?.textContent
    expect(host.querySelector('[data-testid="grid-selection"]')?.textContent).toContain('3 connections selected')
    expect(line()).toBe('Each lacks attach. Untick any to leave it out.')
    act(() => box(host, 'Select impl-1 on box-a').click())
    expect(line()).toBe('impl-2 on box-b, rev-1 on box-d')
  })
  it('names the ticked connections when the viewer ticked them', () => {
    const host = mount([conn('a', 'impl-1', ['read']), conn('b', 'impl-2', ['read'])])
    act(() => box(host, 'Select impl-2 on box-b').click())
    expect(host.querySelector('[data-testid="grid-selection"] span')?.textContent).toBe('impl-2 on box-b')
  })
})

describe("the save's sub-line over one save's worth", () => {
  // 52 connections lose read: rev-1 would keep none, the other 51 are more than a save sends.
  const rows = [...Array.from({ length: 51 }, (_, i) => conn(`r${i}`, `impl-${i}`, ['read', 'write'])), conn('z', 'rev-1', ['read'])]
  const sub = (host: HTMLElement) => host.querySelector('[data-testid="grid-save"] span')?.textContent
  it('adds that a save sends 50 connections to the message shown, a connection to fix first included', () => {
    const host = mount(rows)
    act(() => box(host, 'read on all 52 shown').click())
    expect(sub(host)).toBe('A connection keeps at least one permission. A save sends 50 connections; the rest stay pending for the next.')
  })
  it('adds it after the changes the filter hides', () => {
    const host = mount(rows)
    act(() => box(host, 'read on all 52 shown').click())
    const search = host.querySelector<HTMLInputElement>('input[type="search"]')!
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(search, 'rev-1')
      search.dispatchEvent(new Event('input', { bubbles: true }))
    })
    expect(sub(host)).toMatch(/^51 hidden by the filter, on impl-0 on box-r0, .*impl-50 on box-r50\. Show them\. A save sends 50 connections; the rest stay pending for the next\.$/)
  })
})

// Team's grid with claim (team-3.html; BAT-40): claim by write is no control,
// claim's top box says how many hold it so, and the key and the save bar sit
// after the table, not inside it.
describe('claim by write, and the bar outside the table', () => {
  it('reads by write on a write row, and puts the key and the bar after role=table', () => {
    const host = mount([conn('a', 'impl-1', ['read', 'write']), conn('b', 'watch-1', ['read'])])
    const rowA = host.querySelector('[data-testid="grid-row"][data-agent="impl-1"]')!
    const claimA = rowA.querySelector('[data-scope="claim"]')!
    expect(claimA.querySelector('input')).toBeNull()
    expect(claimA.textContent).toBe('claim, by writeby write')
    expect(host.querySelector('[data-testid="grid-row"][data-agent="watch-1"] [data-scope="claim"] input')).not.toBeNull()
    expect(host.querySelector('[role="columnheader"] input[aria-label="claim on the 1 shown without write; 1 has it through write"]')).not.toBeNull()
    // Untick write: claim becomes a box, ticked.
    const write = rowA.querySelector<HTMLInputElement>('[data-scope="write"] input')!
    act(() => write.click())
    const box = rowA.querySelector<HTMLInputElement>('[data-scope="claim"] input')!
    expect(box.checked).toBe(true)
    const table = host.querySelector('[role="table"]')!
    expect(host.querySelector('[data-testid="grid-bar"]')).not.toBeNull()
    expect(table.contains(host.querySelector('[data-testid="grid-bar"]'))).toBe(false)
    expect(table.contains(host.querySelector('[data-testid="grid-key"]'))).toBe(false)
    expect([...table.querySelectorAll(':scope > *')].every((el) => el.getAttribute('role') === 'row')).toBe(true)
  })
})

// R457: a refused save's reason reads the server's arcs permission as the projects permission.
describe('a refused save', () => {
  beforeAll(() => {
    HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
      this.setAttribute('open', '')
    }
    HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
      this.removeAttribute('open')
    }
  })

  it('says the projects permission where the server says the arcs permission', async () => {
    const detail = (w: string) => `impl-1’s connection on box-a changes the ${w} permission in PA; only an admin of every one of them gives or removes it`
    saved.result = { results: [{ key: 'a', status: 403, problem: { code: 'access_required', title: 'Access required', detail: `${detail('arcs')}.` } }] }
    const host = mount([conn('a', 'impl-1', ['read'])])
    act(() => box(host, 'attach for impl-1 on box-a').click())
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="grid-review"]')!.click())
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="grid-save-now"]')!.click())
    await act(async () => {})
    expect(document.querySelector('[data-testid="grid-outcome"]')?.textContent).toContain(`did not: ${detail('projects')}.`)
    // The server's sentence ends the line with its own full stop, not a second.
    expect(document.querySelector('[data-testid="grid-outcome"] p')?.textContent).toMatch(/gives or removes it\.$/)
  })

  it('ends a reason that has no full stop with one', async () => {
    saved.result = { results: [{ key: 'a', status: 403, problem: { code: 'access_required', title: 'Access required' } }] }
    const host = mount([conn('a', 'impl-1', ['read'])])
    act(() => box(host, 'attach for impl-1 on box-a').click())
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="grid-review"]')!.click())
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="grid-save-now"]')!.click())
    await act(async () => {})
    expect(document.querySelector('[data-testid="grid-outcome"] p')?.textContent).toMatch(/did not: Access required\.$/)
  })

  it('keeps a reason that ends in its own question mark', async () => {
    saved.result = { results: [{ key: 'a', status: 403, problem: { code: 'access_required', title: 'Access required', detail: 'Who gives it?' } }] }
    const host = mount([conn('a', 'impl-1', ['read'])])
    act(() => box(host, 'attach for impl-1 on box-a').click())
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="grid-review"]')!.click())
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="grid-save-now"]')!.click())
    await act(async () => {})
    expect(document.querySelector('[data-testid="grid-outcome"] p')?.textContent).toMatch(/did not: Who gives it\?$/)
  })
})
