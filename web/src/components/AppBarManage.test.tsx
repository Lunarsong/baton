// @vitest-environment jsdom
// Manage, the app bar's one menu for the places where a workspace and the
// server are kept (R216; BAT-66): each for those who may see it, the same
// places in the phone's Menu.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'

const who = vi.hoisted(() => ({ operator: false, admin: true, workspaces: true, read: true }))
vi.mock('../api/queries', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useNeedsCounts: () => ({ data: { total: 4, decide: 4, ratify: 0, approve: 0, answer: 0, unblock: 0, review: 0 }, loading: false, reload: async () => {} }),
  useWorkspaces: () => ({ data: !who.read ? undefined : { workspaces: who.workspaces ? [{ key: 'PA', name: 'Project A', open_tickets: 8 }] : [] }, loading: false, reload: async () => {} }),
}))
vi.mock('../session', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useMe: () => ({ person: { handle: 'lead', operator: who.operator, display_name: 'lead' }, memberships: [] }),
  useSession: () => ({ isAdmin: () => who.admin, signOut: async () => {} }),
}))
vi.mock('../lib/feed', async (orig) => ({ ...((await orig()) as Record<string, unknown>), hearEvents: () => () => {} }))

const { AppBar } = await import('./AppBar')

let root: ReturnType<typeof createRoot> | undefined
afterEach(() => {
  if (root) act(() => root!.unmount())
  root = undefined
  document.body.innerHTML = ''
  Object.assign(who, { operator: false, admin: true, workspaces: true, read: true })
  vi.unstubAllGlobals()
})

function mount(path: string, ws: string | undefined = 'PA'): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() =>
    root!.render(
      <MemoryRouter initialEntries={[path]}>
        <AppBar ws={ws} onHelp={() => {}} />
      </MemoryRouter>,
    ),
  )
  return host
}
const manage = (host: HTMLElement) => host.querySelector<HTMLButtonElement>('[data-testid="nav-manage"]')
const words = (host: HTMLElement, list: string) => [...host.querySelectorAll(`#${list} a`)].map((a) => a.textContent)
const open = (host: HTMLElement) => {
  act(() => manage(host)!.click())
  return words(host, 'appbar-manage')
}

describe('Manage holds the places where a workspace and the server are kept', () => {
  it('each for those who may see it', () => {
    who.operator = true
    let host = mount('/w/PA/board')
    expect([...host.querySelectorAll('nav[aria-label="Main"] > a')].map((a) => a.textContent)).toEqual(['Dashboard, 4', 'Projects', 'Board', 'Progress', 'Docs'])
    expect(open(host)).toEqual(['Team', 'Templates', 'Config', 'Grants', 'Lint', 'Server admin'])
    expect(host.querySelectorAll('#appbar-manage > div')).toHaveLength(1)
    act(() => root!.unmount())
    Object.assign(who, { operator: false })
    host = mount('/w/PA/board')
    expect(open(host)).toEqual(['Team', 'Templates', 'Config', 'Grants', 'Lint'])
    act(() => root!.unmount())
    Object.assign(who, { admin: false })
    host = mount('/w/PA/board')
    expect(open(host)).toEqual(['Team', 'Templates'])
    expect(host.querySelectorAll('#appbar-manage > div'), 'one group has no rule').toHaveLength(0)
  })
  it('is the one link itself for a viewer with one place', () => {
    Object.assign(who, { admin: false, workspaces: false })
    const host = mount('/team', undefined)
    expect(manage(host)).toBeNull()
    const team = host.querySelector('[data-testid="nav-team"]')
    expect([team?.textContent, team?.getAttribute('aria-current')]).toEqual(['Team', 'page'])
    act(() => host.querySelector<HTMLButtonElement>('[aria-controls="appbar-nav"]')!.click())
    expect(words(host, 'appbar-nav')[0]).toBe('Team')
    expect(host.querySelector('#appbar-nav [role="group"]')).toBeNull()
  })
  it('keeps its place while the workspaces are read, as the switcher does', () => {
    Object.assign(who, { admin: false, read: false })
    const host = mount('/w/PA/board')
    expect(open(host)).toEqual(['Team'])
    expect(host.querySelector('nav[aria-label="Main"] > [data-testid="nav-team"]')).toBeNull()
  })
  it('lists the same places in Menu, under its name', () => {
    who.operator = true
    const host = mount('/w/PA/board')
    act(() => host.querySelector<HTMLButtonElement>('[aria-controls="appbar-nav"]')!.click())
    expect(words(host, 'appbar-nav').slice(0, 10)).toEqual(['Projects', 'Board', 'Progress', 'Docs', 'Team', 'Templates', 'Config', 'Grants', 'Lint', 'Server admin'])
    const group = host.querySelector('#appbar-nav [role="group"]')!
    expect(document.getElementById(group.getAttribute('aria-labelledby')!)?.textContent).toBe('Manage')
    expect(group.querySelectorAll('a')).toHaveLength(6)
  })
  it.each([
    ['/team?ws=PA', 'Team'],
    ['/w/PA/templates', 'Templates'],
    ['/w/PA/templates/bug', 'Templates'],
    ['/w/PA/admin/lint', 'Lint'],
    ['/admin', 'Server admin'],
  ])('is marked on %s, and its row %s is the page', (path, name) => {
    who.operator = true
    const host = mount(path)
    expect(manage(host)?.getAttribute('aria-current')).toBe('true')
    open(host)
    expect([...host.querySelectorAll('#appbar-manage [aria-current="page"]')].map((a) => a.textContent)).toEqual([name])
  })
  it('is not marked elsewhere', () => {
    expect(manage(mount('/w/PA/board'))?.getAttribute('aria-current')).toBeNull()
  })
  it.each([
    [true, 'takes the focus it had'],
    [false, 'takes no focus it had not'],
  ])('closes as the nav folds, and Menu %s: %s', async (focused) => {
    // The window's 1,100 pixels, and each read of it: one a measure of the bar.
    let [wide, reads] = [true, 0]
    let change = () => {}
    const query = { get matches() { reads++; return wide }, addEventListener: (_: string, f: () => void) => { change = f }, removeEventListener: () => {} }
    vi.stubGlobal('matchMedia', () => query)
    const host = mount('/w/PA/board')
    open(host)
    if (focused) act(() => host.querySelector<HTMLElement>('#appbar-manage a')!.focus())
    // The bar hears of the open list first, so what is counted is the fold's.
    await act(async () => {})
    ;[wide, reads] = [false, 0]
    await act(async () => {
      change()
      await new Promise((r) => setTimeout(r, 20))
    })
    expect(host.querySelector('#appbar-manage')).toBeNull()
    expect(document.activeElement === host.querySelector('[aria-controls="appbar-nav"]')).toBe(focused)
    expect(reads, 'a measure of the width and one of the list gone, never a loop').toBe(2)
  })
  it('closes on Escape, on a press elsewhere, as focus leaves and as its page opens, and Escape gives focus back', () => {
    const host = mount('/w/PA/board')
    const shown = () => !!host.querySelector('#appbar-manage')
    const first = () => host.querySelector<HTMLElement>('#appbar-manage a')!
    open(host)
    act(() => first().focus())
    act(() => void first().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })))
    expect([shown(), document.activeElement === manage(host)]).toEqual([false, true])
    open(host)
    act(() => void document.body.dispatchEvent(new Event('pointerdown', { bubbles: true })))
    expect(shown()).toBe(false)
    open(host)
    act(() => first().focus())
    act(() => host.querySelector<HTMLElement>('[data-testid="account-menu"]')!.focus())
    expect(shown()).toBe(false)
    open(host)
    act(() => first().click())
    expect(shown()).toBe(false)
  })
})
