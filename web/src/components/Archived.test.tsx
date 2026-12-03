// @vitest-environment jsdom
// An archived workspace says so (R397, BAT-150): the board's banner names
// it and since when, with Restore, which restores it as Server admin's
// does; the switcher names it with an Archived chip, not as a choice; the
// board's mark reads Archived where it would read Not live; a page's title
// carries the chip, after the crumbs where there are crumbs.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { LiveMark } from '../ui/LiveMark'
import { ArchivedBanner, ArchivedContext } from './Archived'
import { Page } from './Page'
import { WorkspaceSwitcher } from './WorkspaceSwitcher'

const seen = vi.hoisted(() => ({ posts: [] as unknown[], toasts: [] as string[], refreshed: 0, invalidated: [] as unknown[], notArchived: false }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as typeof import('../api/client')
  return {
    ...real,
    api: {
      POST: async (path: string, init: unknown) => {
        seen.posts.push([path, init])
        // Restored already, in another tab: the server's answer.
        if (seen.notArchived)
          throw new real.ApiError({ type: 'about:blank', title: 'Validation failed', status: 400, code: 'validation_failed', field: 'ws', detail: 'The workspace PB is not archived.', fix: '', retryable: false })
        return { data: {}, response: new Response(null, { status: 200 }) }
      },
    },
    call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  }
})
vi.mock('../api/useApi', async (orig) => ({ ...((await orig()) as Record<string, unknown>), invalidate: (k: unknown) => void seen.invalidated.push(k) }))
vi.mock('../ui/Toast', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useToast: () => (text: string) => seen.toasts.push(text) }))
vi.mock('../session', async (orig) => {
  const session = { refresh: async () => void seen.refreshed++, me: { person: { handle: 'lead', operator: true }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...((await orig()) as Record<string, unknown>), useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const PB = { key: 'PB', name: 'Project B', open_tickets: 6, archived_at: new Date(new Date().getFullYear(), 10, 11, 12).getTime() }

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(node: React.ReactNode): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<MemoryRouter>{node}</MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('the board’s banner', () => {
  it('names the workspace and since when, read-only, with Restore', () => {
    const host = mount(<ArchivedBanner w={PB} onRestored={() => {}} />)
    const banner = host.querySelector('[data-testid="archived-banner"]')!
    expect(banner.textContent).toBe('Project B is archived: read-only since 11 Nov.Restore')
    expect(banner.querySelector('b')!.textContent).toBe('Project B is archived')
  })

  it('restores on Restore, as Server admin does, then reads the session again and tells the board', async () => {
    seen.posts = []
    seen.toasts = []
    seen.refreshed = 0
    const restored = vi.fn()
    const host = mount(<ArchivedBanner w={PB} onRestored={restored} />)
    await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="archived-banner"] button')!.click())
    expect(seen.posts).toEqual([['/v1/workspaces/{ws}/restore', { params: { path: { ws: 'PB' } }, body: {} }]])
    expect(seen.toasts).toEqual(['PB is restored.'])
    expect(seen.refreshed).toBe(1)
    expect(restored).toHaveBeenCalledTimes(1)
  })

  it('in a second tab, where Restore answers that the workspace is not archived, reads the lists, the session and the board again', async () => {
    Object.assign(seen, { posts: [], toasts: [], refreshed: 0, invalidated: [], notArchived: true })
    try {
      const restored = vi.fn()
      const host = mount(<ArchivedBanner w={PB} onRestored={restored} />)
      await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="archived-banner"] button')!.click())
      expect(seen.posts).toHaveLength(1)
      expect(seen.invalidated).toEqual(['workspace.list', 'team'])
      expect(seen.refreshed).toBe(1)
      expect(restored).toHaveBeenCalledTimes(1)
      // Nothing to say: the banner goes as the lists answer.
      expect(seen.toasts).toEqual([])
      expect(host.querySelector('[role="alert"]')).toBeNull()
    } finally {
      seen.notArchived = false
    }
  })
})

describe('the switcher', () => {
  it('names an archived workspace with the chip, and never offers it as a choice', () => {
    const host = mount(<WorkspaceSwitcher choices={[{ value: '*', name: 'All workspaces', all: true }, { value: 'PA', name: 'Project A' }]} value="" placeholder="Workspace" archived={{ value: 'PB', name: 'Project B' }} onChoose={() => {}} />)
    const button = host.querySelector('[data-testid="workspace-switcher"]')!
    expect(button.getAttribute('aria-label')).toBe('Switch workspace: PB · Project B, archived')
    expect(host.querySelector('[data-testid="workspace-switcher-name"]')!.textContent).toBe('Project BArchived')
    expect(host.querySelector('[data-testid="workspace-switcher-name"] [data-testid="archived-chip"]')).not.toBeNull()
    expect([...host.querySelectorAll('[role="option"]')].map((o) => o.getAttribute('data-value'))).toEqual(['*', 'PA'])
  })
})

describe('the live mark', () => {
  it('reads Archived where it would read Not live, and Live as ever', () => {
    expect(renderToStaticMarkup(<LiveMark status={{ state: 'stopped', asOf: 0 }} archived />)).toContain('>Archived</span>')
    expect(renderToStaticMarkup(<LiveMark status={{ state: 'stopped', asOf: 0 }} />)).toContain('Not live')
    expect(renderToStaticMarkup(<LiveMark status={{ state: 'live' }} archived />)).toContain('>Live</span>')
  })
})

describe('a page’s title', () => {
  it('carries the chip in an archived workspace: in the title, or after the crumbs', () => {
    const plain = renderToStaticMarkup(
      <MemoryRouter>
        <ArchivedContext.Provider value={PB}>
          <Page title="Config">x</Page>
        </ArchivedContext.Provider>
      </MemoryRouter>,
    )
    expect(plain).toMatch(/<h1[^>]*>Config<span[^>]*data-testid="archived-chip"[^>]*>Archived<\/span><\/h1>/)
    const crumbed = renderToStaticMarkup(
      <MemoryRouter>
        <ArchivedContext.Provider value={PB}>
          <Page title="Which receipt layout?" crumbs={[{ label: 'PB', to: '/w/PB/board' }, { label: 'PB-D1' }]}>
            x
          </Page>
        </ArchivedContext.Provider>
      </MemoryRouter>,
    )
    expect(crumbed).toMatch(/aria-label="Breadcrumb".*data-testid="archived-chip".*<\/nav>/)
    expect(crumbed).toMatch(/<h1[^>]*>Which receipt layout\?<\/h1>/)
    expect(renderToStaticMarkup(<Page title="Config">x</Page>)).not.toContain('archived-chip')
  })

  it('and the tab’s title says archived', () => {
    mount(
      <ArchivedContext.Provider value={PB}>
        <Page title="Config" docTitle="PB config">
          x
        </Page>
      </ArchivedContext.Provider>,
    )
    expect(document.title).toBe('PB config (archived) · Baton')
    mount(<Page title="Config" docTitle="PA config">x</Page>)
    expect(document.title).toBe('PA config · Baton')
  })
})
