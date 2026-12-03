// @vitest-environment jsdom
// The app bar after the Dashboard (BAT-244, D115 A): Dashboard with the
// one count, what waits on you, and no Decide in the nav or the Menu.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('../api/queries', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useNeedsCounts: () => ({ data: { total: 4, decide: 3, ratify: 0, approve: 1, answer: 0, unblock: 0, review: 0 }, loading: false, reload: async () => {} }),
  useWorkspaces: () => ({ data: [{ key: 'PA', name: 'Project A', open_tickets: 8 }], loading: false, reload: async () => {} }),
}))
vi.mock('../session', async (orig) => {
  const me = { person: { handle: 'lead', operator: false, display_name: 'lead' }, memberships: [{ workspace: 'PA', name: 'Project A', access: 'admin', roles: [] }] }
  return { ...((await orig()) as Record<string, unknown>), useMe: () => me, useSession: () => ({ me, isAdmin: () => true, signOut: async () => {}, membership: () => me.memberships[0] }) }
})
vi.mock('../lib/feed', async (orig) => ({ ...((await orig()) as Record<string, unknown>), hearEvents: () => () => {} }))

const { AppBar } = await import('./AppBar')

let root: ReturnType<typeof createRoot> | undefined
afterEach(() => {
  if (root) act(() => root!.unmount())
  root = undefined
  document.body.innerHTML = ''
})

function mount(path: string): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() =>
    root!.render(
      <MemoryRouter initialEntries={[path]}>
        <AppBar ws="PA" onHelp={() => {}} />
      </MemoryRouter>,
    ),
  )
  return host
}

describe('the app bar names the Dashboard (BAT-244)', () => {
  it('carries the one count, what waits on you, and no Decide', () => {
    const host = mount('/?view=tickets')
    const nav = host.querySelector('[data-testid="nav-needs"]')
    expect(nav?.textContent).toContain('Dashboard')
    expect(host.querySelector('[data-testid="needs-count"]')?.textContent).toBe('4')
    expect(host.querySelector('[data-testid="nav-decide"]')).toBeNull()
    expect(host.querySelector('[data-testid="phone-needs"]')?.textContent).toContain('Dashboard')
  })
  it('leaves Decide out of the phone’s Menu', () => {
    const host = mount('/')
    const menu = [...host.querySelectorAll('button')].find((b) => b.textContent?.includes('Menu'))
    act(() => menu?.click())
    const words = [...host.querySelectorAll('#appbar-nav a')].map((a) => a.textContent)
    expect(words.length).toBeGreaterThan(0)
    expect(words).not.toContain('Decide')
  })
  it('marks Dashboard on a decision’s own page', () => {
    const host = mount('/d/PA-D3')
    expect(host.querySelector('[data-testid="nav-needs"]')?.getAttribute('aria-current')).toBe('page')
  })
})
