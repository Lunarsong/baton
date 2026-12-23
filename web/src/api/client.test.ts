import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { readFor } from '../lib/longRead'
import { failureText, endedText } from '../lib/problem'
import { api, ApiError, busyDelays, call, isAbort, makeClient, onRefusal, setCSRFToken, setUnauthenticatedHandler, toProblem } from './client'

function recorder(status = 200, body: unknown = {}) {
  const seen: Request[] = []
  const fetch = async (r: Request) => {
    seen.push(r)
    const headers = { 'Content-Type': status < 400 ? 'application/json' : 'application/problem+json' }
    return new Response(JSON.stringify(body), { status, headers })
  }
  return { seen, client: makeClient({ baseUrl: 'http://baton.test', fetch }) }
}

afterEach(() => {
  setCSRFToken('')
  setUnauthenticatedHandler(() => {})
})

describe('request headers (ui_csrf_header, ui_client_header)', () => {
  it('sends Baton-Client on every request', async () => {
    const { seen, client } = recorder()
    await client.GET('/v1/workspaces')
    expect(seen[0].headers.get('Baton-Client')).toBe('web')
  })
  it('sends the CSRF token on a cookie write, not on a read', async () => {
    setCSRFToken('csrf-abc')
    const { seen, client } = recorder()
    await client.GET('/v1/workspaces')
    await client.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' } }, body: { title: 'Checkout flow' } })
    expect(seen[0].headers.get('X-CSRF-Token')).toBeNull()
    expect(seen[1].headers.get('X-CSRF-Token')).toBe('csrf-abc')
  })
  it('sends no CSRF token beside a bearer link', async () => {
    setCSRFToken('csrf-abc')
    const { seen, client } = recorder()
    await client.POST('/v1/setup', { headers: { Authorization: 'Bearer bt_link' }, body: { handle: 'lead', password: 'x'.repeat(12), workspace_key: 'STU', workspace_name: 'Studio' } })
    expect(seen[0].headers.get('X-CSRF-Token')).toBeNull()
  })
})

describe('call (ui_unauth_redirect)', () => {
  it('opens the sign-in page on a 401', async () => {
    const { client } = recorder(401, { status: 401, code: 'session_ended', detail: 'Your session ended.', fix: 'Sign in again.', retryable: false, end_reason: 'unseen' })
    let seen = ''
    setUnauthenticatedHandler((p) => (seen = p.code))
    await expect(call(() => client.GET('/v1/workspaces'))).rejects.toBeInstanceOf(ApiError)
    expect(seen).toBe('session_ended')
  })
  it('leaves a 401 to the page when asked', async () => {
    const { client } = recorder(401, { status: 401, code: 'unauthenticated', detail: 'Wrong handle or password.', fix: '', retryable: false })
    let called = false
    setUnauthenticatedHandler(() => (called = true))
    const err = await call(() => client.POST('/v1/auth/login', { body: { handle: 'lead', password: 'nope' } }), { allow401: true }).catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).code).toBe('unauthenticated')
    expect(called).toBe(false)
  })
  it('says in plain words that a form changed after a lost reply was not sent, as its first try was saved', async () => {
    const { client } = recorder(422, { status: 422, code: 'idempotency_key_reused', detail: 'This key was used for ticket.create on PA with a different request (event 41).', fix: 'Use a new key for a new request, or resend the original request to get its result.', retryable: false })
    const err = (await call(() => client.POST('/v1/auth/login', { body: { handle: 'lead', password: 'x' } })).catch((e) => e)) as ApiError
    expect(err.problem).toMatchObject({ code: 'idempotency_key_reused', detail: 'Your earlier try was saved after all, so this changed one was not sent.' })
    expect(err.problem.fix).toBe('Look at what was saved first; send this again only if you still want it too.')
  })
  it('returns the data of a success', async () => {
    const { client } = recorder(200, { workspaces: [{ key: 'PA', name: 'Project A', open_tickets: 6 }] })
    const data = await call(() => client.GET('/v1/workspaces'))
    expect(data.workspaces?.[0].key).toBe('PA')
  })
})

/**
 * A server that answers busy n times (or always, n < 0), then the
 * workspaces: at once, or, with needs, as a server whose read needs that
 * many ms does, busy at its read limit of 5 s or at the limit asked for. A
 * request stopped by its signal is counted in stopped.
 */
function busyServer(n: number, needs = 0) {
  const seen: Request[] = []
  const stopped: Request[] = []
  const busy = {
    status: 503,
    code: 'busy',
    detail: 'workspace.list ran past the server’s read limit; nothing was changed.',
    fix: 'Retry in a moment. If reads keep running past it, raise the read limit (5 s) with baton serve’s --read-timeout.',
    retryable: true,
    retry_after_ms: 250,
  }
  const ok = () => new Response(JSON.stringify({ workspaces: [{ key: 'PA', name: 'Project A', open_tickets: 6 }] }), { status: 200, headers: { 'Content-Type': 'application/json' } })
  const fetch = async (r: Request) => {
    seen.push(r)
    if (needs) {
      const limit = 1000 * Number(r.headers.get('Baton-Read-Limit') ?? 5)
      await new Promise<void>((resolve, reject) => {
        setTimeout(resolve, Math.min(needs, limit))
        r.signal.addEventListener('abort', () => {
          stopped.push(r)
          reject(new DOMException('stopped', 'AbortError'))
        })
      })
      if (n >= 0 && needs <= limit) return ok()
    }
    if (n < 0 || needs || seen.length <= n) return new Response(JSON.stringify(busy), { status: 503, headers: { 'Content-Type': 'application/problem+json' } })
    return ok()
  }
  return { seen, stopped, client: makeClient({ baseUrl: 'http://baton.test', fetch }) }
}

describe('call retries a busy read (ui_busy_retry)', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('sends a busy read again after its retry_after, then with back-off, and returns the answer', async () => {
    const { seen, client } = busyServer(2)
    const heard: string[] = []
    const stop = onRefusal((p) => heard.push(p.code))
    const read = call(() => client.GET('/v1/workspaces'))
    await vi.advanceTimersByTimeAsync(249)
    expect(seen).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(seen).toHaveLength(2)
    await vi.advanceTimersByTimeAsync(2499)
    expect(seen).toHaveLength(2)
    await vi.advanceTimersByTimeAsync(1)
    const data = await read
    expect(seen).toHaveLength(3)
    expect(data.workspaces?.[0].key).toBe('PA')
    // The page heard no refusal while the read was retried.
    expect(heard).toEqual([])
    stop()
  })
  it('gives up after two retries, in plain words that say how long it tried, with no serve flag', async () => {
    const { seen, client } = busyServer(-1, 30_000)
    const read = call(() => client.GET('/v1/workspaces')).catch((e) => e)
    await vi.advanceTimersByTimeAsync(5_000 + 250 + 30_000 + 2_500 + 30_000)
    const err = (await read) as ApiError
    expect(seen).toHaveLength(3)
    expect(err).toBeInstanceOf(ApiError)
    expect(err.problem).toMatchObject({ status: 503, code: 'busy', retryable: true, tries: 2 })
    expect(err.problem.detail).toBe('Baton is slow because this computer is busy. It tried again twice, for 68 seconds in all.')
    expect(err.problem.fix).toBe('Try again in a moment.')
  })
  it('leaves a read that keeps its own schedule (once: the Dashboard’s automatic reads) to it', async () => {
    const { seen, client } = busyServer(-1)
    const err = await call(() => client.GET('/v1/workspaces'), { once: true }).catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(seen).toHaveLength(1)
  })
  it('never sends a write again without the person', async () => {
    const { seen, client } = busyServer(-1)
    const err = (await call(() => client.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' } }, body: { title: 'Checkout flow' } })).catch((e) => e)) as ApiError
    expect(seen).toHaveLength(1)
    expect(err.problem.detail).toContain('read limit')
  })
  it('leaves a read with a wait (the live feed) to its own back-off', async () => {
    const { seen, client } = busyServer(-1)
    const err = await call(() => client.GET('/v1/events', { params: { query: { after: '0', wait: 25 } } })).catch((e) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(seen).toHaveLength(1)
  })
  it('sends a one-shot read with wait=0 (a history, the arc’s moves) again quietly', async () => {
    const { seen, client } = busyServer(1)
    const read = call(() => client.GET('/v1/events', { params: { query: { after: '0', wait: 0 } } }))
    await vi.advanceTimersByTimeAsync(250)
    await read
    expect(seen).toHaveLength(2)
  })
  it('leaves a live feed’s read to its own back-off, its catch-up read with wait=0 too', async () => {
    const { seen, client } = busyServer(-1)
    const read = call(() => client.GET('/v1/events', { params: { query: { after: '0', wait: 0 } } }), { feed: true }).catch((e) => e)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(await read).toBeInstanceOf(ApiError)
    expect(seen).toHaveLength(1)
  })
  it('stops waiting when the read is stopped', async () => {
    const { seen, client } = busyServer(-1)
    const ctl = new AbortController()
    const read = call(() => client.GET('/v1/workspaces', { signal: ctl.signal })).catch((e) => e)
    await vi.advanceTimersByTimeAsync(100)
    ctl.abort()
    expect(isAbort(await read)).toBe(true)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(seen).toHaveLength(1)
  })
  it('waits five seconds at most in all between its tries', () => {
    for (const ra of [undefined, 0, 250, 60_000]) expect(busyDelays(ra).reduce((a, b) => a + b, 0)).toBeLessThanOrEqual(5_000)
  })
})

describe('a read slower than the server’s read limit (ui_long_read)', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  for (const needs of [6_000, 12_000, 25_000]) {
    it(`arrives when it needs ${needs / 1000} seconds: the second try asks for thirty, the first for nothing`, async () => {
      const { seen, client } = busyServer(0, needs)
      const read = call(() => client.GET('/v1/workspaces'))
      await vi.advanceTimersByTimeAsync(5_000 + 250 + needs)
      expect((await read).workspaces?.[0].key).toBe('PA')
      expect(seen.map((r) => r.headers.get('Baton-Read-Limit'))).toEqual([null, '30'])
    })
  }
  it('asks for thirty seconds at once where the server has already left the read out (long), and no other request does', async () => {
    const { seen, client } = busyServer(0, 12_000)
    const read = call(() => client.GET('/v1/workspaces'), { once: true, long: true })
    void client.GET('/v1/workspaces')
    await vi.advanceTimersByTimeAsync(12_000)
    await read
    expect(seen.map((r) => r.headers.get('Baton-Read-Limit'))).toEqual(['30', null])
  })
  it('never asks a write for it', async () => {
    const { seen, client } = busyServer(0)
    await call(() => client.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' } }, body: { title: 'Checkout flow' } }), { long: true })
    expect(seen[0].headers.get('Baton-Read-Limit')).toBeNull()
  })
  it('ends when its page is left: the retry under way is stopped, on the server too, and none follows', async () => {
    const { seen, stopped, client } = busyServer(-1, 60_000)
    const page = new AbortController()
    const read = readFor(page.signal, () => call(() => client.GET('/v1/workspaces'))).catch((e) => e)
    await vi.advanceTimersByTimeAsync(5_000 + 250 + 1_000)
    expect(seen).toHaveLength(2)
    page.abort()
    expect(isAbort(await read)).toBe(true)
    expect(stopped).toEqual([seen[1]])
    await vi.advanceTimersByTimeAsync(60_000)
    expect(seen).toHaveLength(2)
  })
  it('lets a first try finish though its page is left, and does not ask again', async () => {
    const quick = busyServer(0, 3_000)
    const page = new AbortController()
    const kept = readFor(page.signal, () => call(() => quick.client.GET('/v1/workspaces')))
    const slow = busyServer(0, 6_000)
    const dropped = readFor(page.signal, () => call(() => slow.client.GET('/v1/workspaces'))).catch((e) => e)
    page.abort()
    await vi.advanceTimersByTimeAsync(20_000)
    expect((await kept).workspaces?.[0].key).toBe('PA')
    expect(isAbort(await dropped)).toBe(true)
    expect(slow.seen).toHaveLength(1)
  })
})

describe('toProblem', () => {
  it('reads a problem document', () => {
    const p = toProblem({ status: 409, code: 'version_conflict', detail: 'Stale.', fix: 'Reload.', retryable: false }, new Response(null, { status: 409 }))
    expect(p.code).toBe('version_conflict')
  })
  it('makes one from a bare status', () => {
    const p = toProblem('', new Response(null, { status: 502, statusText: 'Bad Gateway' }))
    expect(p).toMatchObject({ status: 502, code: 'internal' })
    expect(p.fix).not.toBe('')
  })
})

describe('onRefusal', () => {
  it('hears each refusal call() throws, until stopped', async () => {
    const heard: string[] = []
    const stop = onRefusal((p) => heard.push(p.code))
    const { client } = recorder(409, { status: 409, code: 'workspace_archived', detail: 'The workspace PA is archived.', fix: '', retryable: false })
    await expect(call(() => client.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' } }, body: { title: 'Checkout flow' } }))).rejects.toBeInstanceOf(ApiError)
    expect(heard).toEqual(['workspace_archived'])
    stop()
    await expect(call(() => client.GET('/v1/workspaces'))).rejects.toBeInstanceOf(ApiError)
    expect(heard).toEqual(['workspace_archived'])
  })
})

/** A server whose cookie is now this person's, with a token of its own: a write under another token is refused, as the server refuses it. */
function cookieOf(handle: string) {
  const writes: string[] = []
  vi.spyOn(api, 'GET').mockResolvedValue({ data: { csrf_token: 'csrf-new', person: { handle } }, response: new Response() } as never)
  const client = makeClient({
    baseUrl: 'http://baton.test',
    fetch: async (r) => {
      const ok = r.headers.get('X-CSRF-Token') === 'csrf-new'
      writes.push(ok ? `stored as ${handle}` : 'refused')
      return Response.json(ok ? { key: 'PA-9' } : { status: 403, code: 'csrf_failed', detail: 'The X-CSRF-Token header does not match the session.', fix: 'Read the session again.', retryable: false }, { status: ok ? 200 : 403 })
    },
  })
  return { writes, send: () => call(() => client.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' } }, body: { title: 'Checkout flow' } })) }
}

describe('a write refused for its CSRF token (ui_same_person)', () => {
  afterEach(() => void vi.restoreAllMocks())

  it('goes again when the browser’s session is still the same person’s', async () => {
    setCSRFToken('csrf-old', 'lead')
    const { writes, send } = cookieOf('lead')
    await expect(send()).resolves.toEqual({ key: 'PA-9' })
    expect(writes).toEqual(['refused', 'stored as lead'])
  })

  it('never goes as someone else who signed in: the tab’s session ends, and says so', async () => {
    setCSRFToken('csrf-old', 'lead')
    const over: string[] = []
    setUnauthenticatedHandler((p) => over.push(endedText(p)))
    const { writes, send } = cookieOf('ines')
    const err = await send().catch((e) => e)
    expect(writes).toEqual(['refused'])
    const words = 'You’re signed out here: someone else signed in on this browser. Nothing you did here since was sent.'
    expect(over).toEqual([words])
    expect(failureText(err)).toBe(words)
    // Nor does the next one, on the token that was theirs.
    await send().catch(() => {})
    expect(writes).toEqual(['refused', 'refused'])
  })

  it('never goes from a tab that is signed out', async () => {
    setCSRFToken('')
    const { writes, send } = cookieOf('ines')
    await expect(send()).rejects.toBeInstanceOf(ApiError)
    expect(writes).toEqual(['refused'])
  })
})
