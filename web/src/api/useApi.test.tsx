// @vitest-environment jsdom
// A read started before its page opens (useApi's prefetch, as the review
// step's Next starts the next ticket's read; R213): a prefetch that fails is
// not kept, so the page that opens next reads the ticket again and never
// shows the prefetch's error. A page already showing the read when it fails
// shows its error, as its own read's. The reads go through the real client
// and queries, against a fetch that answers as the server does.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'

const server = vi.hoisted(() => {
  const state: { reads: number; configs: number; fail: number; holding: boolean; held: (() => void)[] } = { reads: 0, configs: 0, fail: 0, holding: false, held: [] }
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': status < 400 ? 'application/json' : 'application/problem+json' } })
  const answer = (): Response => {
    if (state.fail > 0) {
      state.fail--
      return json({ type: 'about:blank', title: 'Internal error', status: 500, code: 'internal', detail: 'try again', fix: '', retryable: true }, 500)
    }
    return json({ ticket: { key: 'PA-3', title: 'Title of PA-3', state: 'review' }, next_transitions: [] })
  }
  // The client is made when its module loads, with the fetch there then.
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const r = input instanceof Request ? input : new Request(String(input), init)
    if (new URL(r.url).pathname === '/v1/workspaces/PA/config') {
      state.configs++
      return json({ config: { version: 1 }, version: 1 })
    }
    if (new URL(r.url).pathname !== '/v1/tickets/PA-3') return json({ type: 'about:blank', title: 'Not found', status: 404, code: 'not_found', detail: '', fix: '', retryable: false }, 404)
    state.reads++
    if (state.holding) return new Promise<Response>((resolve) => state.held.push(() => resolve(answer())))
    return answer()
  }) as typeof fetch
  return state
})

import { keys, prefetchTicket, useConfig, useTicket } from './queries'
import { clearCache, heardOf, invalidate, readAllAgain, TRUST_FEED, TRUST_JUST_READ, TRUST_UNHEARD, wrote } from './useApi'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

/** The ticket's page, as far as its read goes: what it shows at each render. */
function Page({ shown }: { shown: string[] }) {
  const t = useTicket('PA-3')
  const now = t.error ? 'error' : t.data ? t.data.ticket.title : 'loading'
  shown.push(now)
  return (
    <div>
      <output>{now}</output>
      <button onClick={() => void t.reload()}>Retry</button>
    </div>
  )
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  Object.assign(server, { reads: 0, configs: 0, fail: 0, holding: false, held: [] })
  clearCache()
  document.body.innerHTML = ''
})

async function settle() {
  for (let i = 0; i < 6; i++) await act(async () => await new Promise((r) => setTimeout(r, 0)))
}

async function openPage(shown: string[]): Promise<HTMLElement> {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<Page shown={shown} />))
  cleanup.push(() => act(() => root.unmount()))
  return host
}

describe('a prefetched read (R213)', () => {
  it('is not kept when it fails: the page that opens next reads the ticket again and never shows the error', async () => {
    server.fail = 1
    prefetchTicket('PA-3')
    await settle()
    expect(server.reads).toBe(1)
    const shown: string[] = []
    const host = await openPage(shown)
    await settle()
    expect(server.reads).toBe(2)
    expect(shown).not.toContain('error')
    expect(host.querySelector('output')?.textContent).toBe('Title of PA-3')
  })

  it('shows its error on a page that opened while it was under way, as that page’s own read', async () => {
    server.fail = 1
    server.holding = true
    prefetchTicket('PA-3')
    const shown: string[] = []
    const host = await openPage(shown)
    await settle()
    // The page waits on the prefetch's read rather than starting its own.
    expect(server.reads).toBe(1)
    server.holding = false
    for (const h of server.held) h()
    await settle()
    expect(host.querySelector('output')?.textContent).toBe('error')
    expect(server.reads).toBe(1)
    // Its Retry reads it again: the read stays in the cache while shown.
    await act(async () => host.querySelector('button')?.click())
    await settle()
    expect(server.reads).toBe(2)
    expect(host.querySelector('output')?.textContent).toBe('Title of PA-3')
  })
})

describe('a read trusted once it arrives (R375)', () => {
  it('is shown to the page that opens just after its prefetch arrived, with no read of its own', async () => {
    prefetchTicket('PA-3')
    await settle()
    expect(server.reads).toBe(1)
    const shown: string[] = []
    const host = await openPage(shown)
    await settle()
    expect(server.reads).toBe(1)
    expect(host.querySelector('output')?.textContent).toBe('Title of PA-3')
  })

  it('is read again by a page that opens after the time trusted', async () => {
    prefetchTicket('PA-3')
    await settle()
    const later = vi.spyOn(Date, 'now').mockReturnValue(Date.now() + TRUST_JUST_READ + 1)
    cleanup.push(() => later.mockRestore())
    await openPage([])
    await settle()
    expect(server.reads).toBe(2)
  })
})

describe('a trusted read no feed of the page invalidates (R385)', () => {
  function Config({ trust }: { trust?: number }) {
    const c = useConfig('PA', trust)
    return <output>{c.data ? 'read' : 'loading'}</output>
  }
  async function open(trust?: number) {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<Config trust={trust} />))
    cleanup.push(() => act(() => root.unmount()))
    await settle()
  }

  it('is trusted a minute off the board, and five minutes where the board’s feed reads it again', async () => {
    await open()
    expect(server.configs).toBe(1)
    const later = vi.spyOn(Date, 'now').mockReturnValue(Date.now() + TRUST_UNHEARD + 1)
    cleanup.push(() => later.mockRestore())
    await open(TRUST_FEED)
    expect(server.configs).toBe(1)
    await open()
    expect(server.configs).toBe(2)
  })
})

describe('a write’s invalidation stands in for its live event (R375)', () => {
  it('reads nothing again for the events of a write the read began after, and reads a later event', async () => {
    await openPage([])
    await settle()
    expect(server.reads).toBe(1)
    // The page's move: its reply names event 41, and it invalidates the ticket.
    wrote('PA', 41)
    invalidate(keys.ticket('PA-3'))
    await settle()
    expect(server.reads).toBe(2)
    // Its events, 41 and the 42 it made with it (same time, same actor),
    // come live: the read already shows them.
    const lead = { handle: 'lead' }
    invalidate(keys.ticket('PA-3'), heardOf('PA', [{ seq: 41, at: 5, actor: lead }, { seq: 42, at: 5, actor: lead }]))
    await settle()
    expect(server.reads).toBe(2)
    // Another workspace's 41, and then an agent's 43 here, are news.
    invalidate(keys.ticket('PA-3'), heardOf('PB', [{ seq: 41, at: 5, actor: lead }]))
    await settle()
    expect(server.reads).toBe(3)
    invalidate(keys.ticket('PA-3'), heardOf('PA', [{ seq: 43, at: 6, actor: { handle: 'impl-1' } }]))
    await settle()
    expect(server.reads).toBe(4)
  })

  it('after a restore every read on screen is asked again, and an event below the page’s old write is news', async () => {
    await openPage([])
    await settle()
    wrote('PA', 41)
    readAllAgain()
    await settle()
    expect(server.reads).toBe(2)
    invalidate(keys.ticket('PA-3'), heardOf('PA', [{ seq: 5, at: 5, actor: { handle: 'impl-1' } }]))
    await settle()
    expect(server.reads).toBe(3)
  })

  it('reads another actor’s event in the batch of a write’s events, at the same time', async () => {
    await openPage([])
    await settle()
    wrote('PA', 61)
    invalidate(keys.ticket('PA-3'))
    await settle()
    expect(server.reads).toBe(2)
    invalidate(keys.ticket('PA-3'), heardOf('PA', [{ seq: 61, at: 9, actor: { handle: 'lead' } }, { seq: 62, at: 9, actor: { handle: 'impl-1' } }]))
    await settle()
    expect(server.reads).toBe(3)
  })

  it('reads a write’s events again when the read the write started failed', async () => {
    await openPage([])
    await settle()
    wrote('PA', 71)
    server.fail = 1
    invalidate(keys.ticket('PA-3'))
    await settle()
    expect(server.reads).toBe(2)
    invalidate(keys.ticket('PA-3'), heardOf('PA', [{ seq: 71, at: 11, actor: { handle: 'lead' } }]))
    await settle()
    expect(server.reads).toBe(3)
  })
})
