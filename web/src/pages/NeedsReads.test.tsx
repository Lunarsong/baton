// @vitest-environment jsdom
// What one event costs the open Dashboard: the page's own read and one count
// for the app bar, which hears the event too. The count costs the server as
// much as the page's read, so it is asked once.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { AppBar } from '../components/AppBar'
import type { FeedEvent } from '../api/types'
import { tellHearers } from '../lib/feed'
import type { ListFeedOptions } from '../lib/listFeed'
import { ToastProvider } from '../ui/Toast'
import { NeedsPage } from './Needs'

/** Each needs.get asked, by its query. */
let asked: string[] = []
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as { makeClient: (o: { baseUrl: string; fetch: (r: Request) => Promise<Response> }) => unknown }
  const counts = { total: 0, decide: 0, ratify: 0, approve: 0, answer: 0, unblock: 0, review: 0, check: 0, fyi: 0, asked: 0 }
  const fetch = (r: Request): Promise<Response> => {
    const u = new URL(r.url)
    if (u.pathname !== '/v1/needs') return new Promise(() => {})
    asked.push(u.search)
    const out = u.search ? { counts } : { counts, heads: { PA: 7 }, sections: [] }
    return Promise.resolve(new Response(JSON.stringify(out), { headers: { 'Content-Type': 'application/json' } }))
  }
  return { ...real, api: real.makeClient({ baseUrl: 'http://localhost:1', fetch }) }
})
vi.mock('../session', async (orig) => {
  const me = { person: { handle: 'lead', kind: 'human', version: 3, needs_group: 'kind' }, memberships: [{ workspace: 'PA', name: 'Project A', access: 'admin', roles: [] }] }
  return { ...((await orig()) as Record<string, unknown>), useMe: () => me, useSession: () => ({ me, membership: () => me.memberships[0], isAdmin: () => true, refresh: async () => {}, signOut: async () => {} }) }
})
let feed: ListFeedOptions
vi.mock('../lib/listFeed', () => ({
  ListFeed: class {
    constructor(o: ListFeedOptions) {
      feed = o
    }
    run = () => new Promise(() => {})
    stop = () => {}
  },
}))
vi.mock('../lib/feed', async (orig) => ({ ...((await orig()) as object), watchNetwork: () => () => {}, stopOnPageHide: () => () => {} }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let leave: () => void
beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  leave()
  vi.useRealTimers()
})

it('one event asks the page and the count once each, and so does a restore', async () => {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  leave = () => {
    act(() => root.unmount())
    el.remove()
  }
  const pass = () => act(async () => void (await vi.advanceTimersByTimeAsync(600)))
  await act(async () =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <AppBar ws="PA" onHelp={() => {}} />
          <NeedsPage />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  await pass()
  expect(asked.sort()).toEqual(['', '?fields=counts'])
  const hear = async (type: string) => {
    asked = []
    const es = [{ seq: 8, type, object: 'PA-6', tickets: ['PA-6'], at: 1, actor: { handle: 'builder' } }] as unknown as FeedEvent[]
    act(() => {
      feed.onEvents(es)
      tellHearers(es)
    })
    await pass()
    return asked.sort()
  }
  expect(await hear('entry.appended')).toEqual(['', '?fields=counts'])
  // An event the bar does not read the count for: the page asks for it.
  expect(await hear('claim.ended')).toEqual(['', '?fields=counts'])
  asked = []
  act(() => feed.onReset?.())
  await pass()
  expect(asked.sort()).toEqual(['', '?fields=counts'])
})
