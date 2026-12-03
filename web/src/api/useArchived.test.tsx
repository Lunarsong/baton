// @vitest-environment jsdom
// The archived workspace a page shows (useArchived, R397): read only for an
// operator, its only reader (R364), and only for a workspace the live list
// does not hold, so a live workspace never reads as archived. A person who
// is not an operator reads neither list for it. The reads go through the
// real client and queries, against a fetch that answers as the server does.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'

const server = vi.hoisted(() => {
  const state = { operator: true, reads: [] as string[] }
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
  // The client is made when its module loads, with the fetch there then.
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const r = input instanceof Request ? input : new Request(String(input), init)
    const archived = new URL(r.url).searchParams.get('archived') === 'true'
    state.reads.push(archived ? 'archived' : 'live')
    return json({ workspaces: archived ? [{ key: 'PB', name: 'Project B', open_tickets: 0, archived_at: 1 }] : [{ key: 'PA', name: 'Project A', open_tickets: 3 }] })
  }) as typeof fetch
  return state
})
vi.mock('../session', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useSession: () => ({ me: { person: { handle: 'lead', operator: server.operator }, memberships: [] } }),
}))

import { useArchived } from './queries'
import { clearCache } from './useApi'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  Object.assign(server, { operator: true, reads: [] })
  clearCache()
})

function Shows({ ws, seen }: { ws: string; seen: (string | undefined)[] }) {
  seen.push(useArchived(ws)?.key)
  return null
}

/** What useArchived(ws) gives once both reads have answered. */
async function archivedOf(ws: string): Promise<string | undefined> {
  const seen: (string | undefined)[] = []
  const root = createRoot(document.createElement('div'))
  await act(async () => root.render(<Shows ws={ws} seen={seen} />))
  for (let i = 0; i < 5; i++) await act(() => new Promise((r) => setTimeout(r, 0)))
  cleanup.push(() => act(() => root.unmount()))
  return seen[seen.length - 1]
}

describe('useArchived', () => {
  it('gives nothing for a workspace the live list holds, and reads no archived list for it', async () => {
    expect(await archivedOf('PA')).toBeUndefined()
    expect(server.reads).toEqual(['live'])
  })

  it('gives the archived workspace that the live list does not hold', async () => {
    expect(await archivedOf('PB')).toBe('PB')
    expect(server.reads).toEqual(['live', 'archived'])
  })

  it('reads nothing for a person who is not an operator', async () => {
    server.operator = false
    expect(await archivedOf('PB')).toBeUndefined()
    expect(server.reads).toEqual([])
  })
})
