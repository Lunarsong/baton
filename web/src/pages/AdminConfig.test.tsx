// @vitest-environment jsdom
// R398: the Config page's JSON editor checks the JSON 400 ms after the last
// keystroke and lists what it lowers of the human-only floor above it, in
// plain words; Save config asks first ("Save config?"), Cancel keeps the
// JSON, Save anyway saves; a save that lowers nothing does not ask.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Config } from '../api/types'
import { ToastProvider } from '../ui/Toast'
import { AdminConfigPage } from './AdminConfig'

const put = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { config_version: 8 } }))
const post = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { valid: true, warnings: [] } }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { PUT: (...a: unknown[]) => put(...a), POST: (...a: unknown[]) => post(...a), GET: async () => ({ data: {} }) } }
})
const cfg = { workflow: { initial: 'a', states: [{ name: 'a', category: 'backlog' }, { name: 'b', category: 'done' }], transitions: [] } } as unknown as Config
vi.mock('../api/queries', () => ({ useConfig: () => ({ data: { config: cfg, config_version: 7 } }), keys: { config: (ws: string) => `config.get:${ws}` } }))
vi.mock('../api/useApi', () => ({ useApi: () => ({}), invalidate: () => {}, forgetOnClear: () => {} }))
vi.mock('../components/Page', () => ({ Page: (p: { children?: ReactNode }) => <div>{p.children}</div>, useWorkspaceLabel: () => 'Project A' }))
vi.mock('./arcs/data', () => ({ useFocus: () => ({}) }))
vi.mock('../session', () => ({ useSession: () => ({ isAdmin: () => true, me: { handle: 'lead' } }) }))
vi.mock('../lib/drafts', async (actual) => ({ ...(await actual<typeof import('../lib/drafts')>()), useDraft: () => {} }))
vi.mock('./ServerAdmin', () => ({ storedText: () => ({ text: '', high: false }) }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no modal dialog: the floor's confirm opens as an open dialog.
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  put.mockClear()
  post.mockReset()
  post.mockImplementation(async () => ({ data: { valid: true, warnings: [] } }))
  vi.useRealTimers()
})

const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 5; i++) await Promise.resolve()
  })
}
const settle = async () => {
  await act(async () => {
    vi.advanceTimersByTime(400)
  })
  await flush()
}

function mount() {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MemoryRouter initialEntries={['/w/PA/admin/config#json']}>
        <ToastProvider>
          <Routes>
            <Route path="/w/:ws/admin/config" element={<AdminConfigPage />} />
          </Routes>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  const tid = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`)
  const write = (next: Config) => {
    const area = el.querySelector<HTMLTextAreaElement>('textarea[name="config"]')!
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(area, JSON.stringify(next, null, 2))
      area.dispatchEvent(new Event('input', { bubbles: true }))
    })
  }
  const save = async () => {
    act(() => [...el.querySelectorAll('button')].find((b) => b.textContent === 'Save config')!.click())
    await flush()
  }
  return { el, tid, write, save }
}

const initial = 'Agents may now make a ticket that starts in b. Only people moved a ticket into b before.'
const wait = "Tickets in a would no longer wait for a person's approval: agents may move them on."
const lowers = () =>
  post.mockImplementation(async () => ({
    data: {
      valid: true,
      warnings: [
        { code: 'floor_lowered', field: 'workflow.initial', detail: initial },
        { code: 'floor_lowered', field: 'states.a', detail: wait },
        { code: 'dead_end', field: 'workflow.states.b', detail: 'not the floor' },
      ],
    },
  }))
const next = { ...cfg, workflow: { ...cfg.workflow, initial: 'b' } } as Config

describe('the JSON editor and the floor (R398)', () => {
  it('lists each floor_lowered warning above the JSON 400 ms after an edit, and no other warning', async () => {
    vi.useFakeTimers()
    lowers()
    const m = mount()
    m.write(next)
    expect(m.tid('cfg-json-floor')).toBeNull()
    await settle()
    expect((post.mock.calls[0][1] as { body: { config: Config } }).body.config.workflow.initial).toBe('b')
    expect([...m.el.querySelectorAll('[data-testid="cfg-json-floor"]')].map((p) => p.textContent)).toEqual([initial, wait])
  })

  it('Save config asks first, naming each; Cancel keeps the JSON; Save anyway saves', async () => {
    vi.useFakeTimers()
    lowers()
    const m = mount()
    m.write(next)
    await settle()
    await m.save()
    expect(put).not.toHaveBeenCalled()
    const ask = m.tid('cfg-floor-confirm')
    expect(ask?.textContent).toContain('Save config?')
    expect(ask?.textContent).toContain(initial)
    expect(ask?.textContent).toContain(wait)
    expect(ask?.textContent).not.toContain('not the floor')
    act(() => m.tid('cfg-floor-cancel')!.click())
    expect(m.tid('cfg-floor-confirm')).toBeNull()
    expect(put).not.toHaveBeenCalled()
    expect(JSON.parse(m.el.querySelector<HTMLTextAreaElement>('textarea[name="config"]')!.value).workflow.initial).toBe('b')
    await m.save()
    act(() => m.tid('cfg-floor-save')!.click())
    await flush()
    expect(put).toHaveBeenCalledTimes(1)
    expect((put.mock.calls[0][1] as { body: { config: Config } }).body.config.workflow.initial).toBe('b')
    expect(m.tid('cfg-floor-confirm')).toBeNull()
  })

  it('lists a shape_move_missing warning above the JSON as a project’s, and Save does not ask about it', async () => {
    vi.useFakeTimers()
    const missing = 'agents_may_shape is on, but the arc workflow has no move from "idea" to "to-shape", the one move it opens to agents, so it opens none'
    post.mockImplementation(async () => ({
      data: {
        valid: true,
        warnings: [
          { code: 'shape_move_missing', field: 'agents_may_shape', detail: missing },
          { code: 'dead_end', field: 'workflow.states.b', detail: 'not the floor' },
        ],
      },
    }))
    const m = mount()
    m.write(next)
    await settle()
    expect([...m.el.querySelectorAll('[data-testid="cfg-json-shape"]')].map((p) => p.textContent)).toEqual([missing.replace('arc workflow', 'project workflow')])
    expect(m.tid('cfg-json-floor')).toBeNull()
    await m.save()
    expect(m.tid('cfg-floor-confirm')).toBeNull()
    expect(put).toHaveBeenCalledTimes(1)
  })

  it('a save that lowers nothing saves without asking, checking first when no check of this JSON came back yet', async () => {
    const m = mount()
    m.write(next)
    await m.save()
    expect(post).toHaveBeenCalledTimes(1)
    expect(m.tid('cfg-floor-confirm')).toBeNull()
    expect(put).toHaveBeenCalledTimes(1)
  })
})
