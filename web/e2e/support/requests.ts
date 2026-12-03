// Counts the requests a page sends Baton, by operation, as the server's
// request limit counts them (one per request that reaches it): through the
// browser's own network events, so a picture the browser keeps (served from
// its cache) is not counted. Each request is named by its operation in
// api/openapi.json. Chromium only (the desktop and phone projects).
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { repoDir } from './env'

interface Operation {
  method: string
  path: RegExp
  /** How many of the path's segments are parameters: the fewest wins. */
  params: number
  id: string
}

let operations: Operation[] | undefined

function ops(): Operation[] {
  operations ??= (() => {
    const doc = JSON.parse(readFileSync(join(repoDir, 'api', 'openapi.json'), 'utf8')) as { paths: Record<string, Record<string, { operationId?: string }>> }
    const out: Operation[] = []
    for (const [p, item] of Object.entries(doc.paths)) {
      const parts = p.split('/')
      const path = new RegExp('^' + parts.map((s) => (/^\{.+\}$/.test(s) ? '[^/]+' : s.replace(/[.*+?^$()|[\]\\]/g, '\\$&'))).join('/') + '$')
      const params = parts.filter((s) => /^\{.+\}$/.test(s)).length
      for (const [method, op] of Object.entries(item)) if (op?.operationId) out.push({ method: method.toUpperCase(), path, params, id: op.operationId })
    }
    return out.sort((a, b) => a.params - b.params)
  })()
  return operations
}

/** The operation a request names: its operationId, or its method and path. */
export function operationOf(method: string, url: string): string {
  const path = new URL(url).pathname
  return ops().find((o) => o.method === method && o.path.test(path))?.id ?? `${method} ${path}`
}

export type Counts = Record<string, number>

export interface RequestCounter {
  /** Every request to /v1 so far, in order: its operation. */
  readonly sent: readonly string[]
  /** Each of sent's requests by its path and query; '' for one the browser answered from its cache. */
  readonly paths: readonly string[]
  /** The counts by operation since mark (an index into sent), and their total. */
  since(mark: number): { total: number; by: Counts }
  /** Waits until no request has started for quiet ms (at most max ms). */
  settle(quiet?: number, max?: number): Promise<void>
}

/** Starts counting page's requests to Baton's API. */
export async function countRequests(page: Page): Promise<RequestCounter> {
  const cdp = await page.context().newCDPSession(page)
  const sent: string[] = []
  const paths: string[] = []
  const index = new Map<string, number>()
  let last = Date.now()
  cdp.on('Network.requestWillBeSent', (e: { requestId: string; request: { url: string; method: string }; redirectResponse?: unknown }) => {
    const u = e.request.url
    if (!/^https?:/.test(u) || !new URL(u).pathname.startsWith('/v1/') || e.redirectResponse) return
    index.set(e.requestId, sent.length)
    sent.push(operationOf(e.request.method, u))
    paths.push(new URL(u).pathname + new URL(u).search)
    last = Date.now()
  })
  // A request the browser answers from its own cache never reaches Baton.
  const fromCache = (id: string) => {
    const i = index.get(id)
    if (i !== undefined) sent[i] = paths[i] = ''
  }
  cdp.on('Network.requestServedFromCache', (e: { requestId: string }) => fromCache(e.requestId))
  cdp.on('Network.responseReceived', (e: { requestId: string; response: { fromDiskCache?: boolean; fromPrefetchCache?: boolean } }) => {
    if (e.response.fromDiskCache || e.response.fromPrefetchCache) fromCache(e.requestId)
  })
  await cdp.send('Network.enable')
  return {
    sent,
    paths,
    since(mark) {
      const by: Counts = {}
      for (const op of sent.slice(mark)) if (op) by[op] = (by[op] ?? 0) + 1
      return { total: Object.values(by).reduce((a, b) => a + b, 0), by: Object.fromEntries(Object.entries(by).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))) }
    },
    async settle(quiet = 1500, max = 20_000) {
      const end = Date.now() + max
      while (Date.now() < end && Date.now() - last < quiet) await new Promise((r) => setTimeout(r, 100))
    },
  }
}
