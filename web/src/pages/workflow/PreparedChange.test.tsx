// @vitest-environment jsdom
// duplicate_state_missing's prepared change (find-step plan, section 9): the
// refusal's fix_call, a PUT of the whole config with the duplicate state and
// its unmerge move added, travels from the merge dialog's Open Config in
// the router's state to Config's workflow card, which shows it as a diff
// (config.validate's changes) with Apply; Apply sends the body as it came,
// once, an admin's own edit. A config saved since says so and offers no
// Apply. Anyone but an admin sees no panel.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import type { Config } from '../../api/types'
import { preparedFrom, preparedOf, type Prepared } from '../../lib/prepared'
import { ToastProvider } from '../../ui/Toast'
import { ConfigCards } from '../ConfigCards'
import { MergeDialog } from '../ticket/Merge'
import { PreparedChange } from './PreparedChange'

const base = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', label: 'Ready', category: 'ready' },
      { name: 'done', category: 'done' },
    ],
    transitions: [{ from: ['backlog'], to: 'ready' }],
  },
} as unknown as Config
const withDup = {
  workflow: {
    ...base.workflow,
    states: [...base.workflow.states!, { name: 'duplicate', category: 'closed' }],
    transitions: [...base.workflow.transitions!, { from: ['duplicate'], to: 'ready', requires_reason: true }],
  },
} as unknown as Config
const refusal = {
  code: 'duplicate_state_missing',
  status: 422,
  detail: "This workspace's workflow has no duplicate state, so PA-5 cannot be merged.",
  fix: 'An admin adds the duplicate state and its unmerge move to ready on the Config page: the prepared config.change adds both.',
  fix_call: { method: 'PUT', path: '/v1/workspaces/PA/config', body: { expected_version: 7, config: withDup } },
} as unknown as ProblemDoc
const prepared: Prepared = { config: withDup, expected_version: 7 }

let refuse: ProblemDoc | undefined
const put = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { config_version: 8 } }))
const post = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (path.endsWith('/duplicate') && refuse) throw new ApiError(refuse)
  if (path.endsWith('/config/validate'))
    return { data: { valid: true, config_version: 7, changes: [{ path: 'states.duplicate', before: '', after: 'closed' }, { path: 'moves.duplicate->ready', before: '', after: 'allowed' }], effects: [], warnings: [] } }
  return { data: {} }
})
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { PUT: (...a: unknown[]) => put(...a), POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
beforeEach(() => {
  put.mockClear()
  post.mockClear()
  refuse = undefined
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  document.body.innerHTML = ''
})

function mount(node: React.ReactNode, entries: unknown[] = ['/']) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter initialEntries={entries as never}>
        <ToastProvider>{node}</ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
  return host
}
const pause = (ms = 10) => act(() => new Promise((r) => setTimeout(r, ms)))
const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`)

describe('preparedOf and preparedFrom', () => {
  it('take the refusal’s config.change for its own workspace only, and read it back from the router’s state', () => {
    expect(preparedOf(refusal, 'PA')).toEqual(prepared)
    expect(preparedOf(refusal, 'PB')).toBeUndefined()
    expect(preparedOf({ ...refusal, code: 'merge_not_allowed' } as ProblemDoc, 'PA')).toBeUndefined()
    expect(preparedOf({ ...refusal, fix_call: undefined } as ProblemDoc, 'PA')).toBeUndefined()
    expect(preparedFrom({ prepared })).toEqual(prepared)
    expect(preparedFrom(null)).toBeUndefined()
    expect(preparedFrom({ prepared: { config: {} } })).toBeUndefined()
  })
})

describe('PreparedChange', () => {
  it('shows the change as a diff from config.validate and Apply sends the body as it came', async () => {
    const applied = vi.fn()
    mount(<PreparedChange ws="PA" prepared={prepared} version={7} onApplied={applied} onDismiss={() => {}} />)
    await pause()
    expect(post).toHaveBeenCalledWith('/v1/workspaces/{ws}/config/validate', { params: { path: { ws: 'PA' } }, body: { config: withDup } })
    const panel = q('prepared-change')!
    expect(panel.textContent).toContain('State duplicate added (key duplicate)')
    expect(panel.textContent).toContain('Allows duplicate → Ready')
    expect(q('prepared-apply')!.textContent).toBe('Apply')
    act(() => q('prepared-apply')!.click())
    await pause()
    expect(put).toHaveBeenCalledTimes(1)
    expect(put.mock.calls[0]).toEqual(['/v1/workspaces/{ws}/config', { params: { path: { ws: 'PA' } }, body: { config: withDup, expected_version: 7 } }])
    expect(applied).toHaveBeenCalledWith(withDup, 8)
    expect(document.body.textContent).toContain('Config saved: version 8. Tickets in PA can be merged now.')
  })

  it('says a config saved since the change was prepared, and offers no Apply', async () => {
    mount(<PreparedChange ws="PA" prepared={prepared} version={9} onApplied={() => {}} onDismiss={() => {}} />)
    await pause()
    expect(q('prepared-stale')!.textContent).toContain('version 9 is saved now')
    expect(q('prepared-apply')).toBeNull()
  })
})

describe('Config’s workflow card', () => {
  const props = { ws: 'PA', config: base, version: 7, reload: async () => base, onSaved: () => {}, setElsewhere: () => {}, setOpen: () => {} }
  it('opens the prepared change for an admin, with Apply', async () => {
    mount(<ConfigCards {...props} admin prepared={prepared} onPrepared={() => {}} />)
    await pause()
    const card = q('cfg-card-workflow')!
    expect(card.querySelector('[data-testid="prepared-change"]')).not.toBeNull()
    expect(card.querySelector('[data-testid="prepared-apply"]')).not.toBeNull()
  })
  it('shows a member no prepared change', async () => {
    mount(<ConfigCards {...props} admin={false} prepared={prepared} onPrepared={() => {}} />)
    await pause()
    expect(q('prepared-change')).toBeNull()
  })
})

function ShowState() {
  const loc = useLocation()
  return <pre data-testid="where">{`${loc.pathname}${loc.hash} ${JSON.stringify(preparedFrom(loc.state) ?? null)}`}</pre>
}

describe('the merge dialog’s Open Config', () => {
  it('carries the prepared change to Config’s workflow card', async () => {
    refuse = refusal
    mount(
      <Routes>
        <Route path="/" element={<MergeDialog ticket="PA-5" version={3} ws="PA" of="PA-4" admin onDone={() => {}} onClose={() => {}} />} />
        <Route path="/w/:ws/admin/config" element={<ShowState />} />
      </Routes>,
    )
    act(() => q('merge-send')!.click())
    await pause()
    const link = document.querySelector<HTMLAnchorElement>('[data-code="duplicate_state_missing"] a')!
    expect(link.getAttribute('href')).toBe('/w/PA/admin/config#workflow')
    act(() => link.click())
    await pause()
    const [where, state] = q('where')!.textContent!.split(/ (.*)/s)
    expect(where).toBe('/w/PA/admin/config#workflow')
    expect(JSON.parse(state!)).toEqual(prepared)
  })
})
