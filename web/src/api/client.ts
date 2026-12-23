// The UI's API client (plan section 6): openapi-fetch typed by schema.d.ts,
// which scripts/gen-api.sh generates from api/openapi.json.
//
// Every request carries "Baton-Client: web". Every cookie-authenticated
// request other than GET carries the session's CSRF token as X-CSRF-Token;
// one that carries a bearer credential (a setup, invitation or reset link)
// does not, since the server ignores cookies there. call() turns a problem
// document into an ApiError, a 401 into the sign-in page, and retries a write
// once when its CSRF token was stale (the same person's sign-in in another tab;
// someone else's ends this tab's session, and nothing is sent). A read
// that answers 503 busy it sends again quietly, twice, each time asking the
// server to read for up to 30 seconds, before the page sees an error (R394).
import createClient, { type Middleware } from 'openapi-fetch'
import { guard } from '../lib/guard'
import { askingAgain, either, leavingSignal } from '../lib/longRead'
import type { paths } from './schema'
import type { EventRef, Problem, Violation, WhoCan } from './types'

const csrfHeader = guard('ui_csrf_header', 'cookie writes go without the X-CSRF-Token header')
const clientHeader = guard('ui_client_header', 'requests go without the Baton-Client: web header')
const unauthRedirect = guard('ui_unauth_redirect', 'a 401 leaves the page as it is instead of opening the sign-in page')
const samePerson = guard('ui_same_person', 'a write goes again as whoever signed in on this browser since')
const longRead = guard('ui_long_read', 'a busy read is sent again with no more time than the first, so one that needs longer never arrives')
const busyRetry = guard('ui_busy_retry', 'a read that answers 503 busy shows its error at once, with the server’s words')

/**
 * A refusal (an RFC 9457 problem document with Baton's members), or a
 * failure to reach the server (code "network"). Members a refusal adds, such
 * as "allowed", "waits", "withheld" or "end_reason", are read by name.
 */
export interface ProblemDoc {
  type: string
  title: string
  status: number
  code: Problem['code'] | 'network'
  detail: string
  fix: string
  retryable: boolean
  field?: string
  retry_after_ms?: number
  who_can?: WhoCan
  fix_call?: Problem['fix_call']
  current?: unknown
  events_since?: EventRef[] | null
  violations?: Violation[] | null
  [member: string]: unknown
}

export class ApiError extends Error {
  readonly problem: ProblemDoc
  constructor(problem: ProblemDoc) {
    super(problem.detail)
    this.name = 'ApiError'
    this.problem = problem
  }
  get status(): number {
    return this.problem.status
  }
  get code(): ProblemDoc['code'] {
    return this.problem.code
  }
}

let csrfToken = ''
// Whose session this tab shows; '' while it shows none.
let person = ''

/** Sets the CSRF token that cookie writes send (from auth.session or a sign-in), and whose session it is. */
export function setCSRFToken(token: string, handle = ''): void {
  csrfToken = token
  person = handle
}

export function getCSRFToken(): string {
  return csrfToken
}

/** Whose session this tab shows; '' while it shows none. */
export function shownPerson(): string {
  return person
}

/** Whether a session read is someone else's than the one this tab shows, or showed last ('' before the first). */
export function isSomeoneElse(shown: string, handle: string): boolean {
  return shown !== '' && handle !== shown && !samePerson.off()
}

/**
 * Never settles once someone else has signed in, in this tab, since a
 * request of the last person's (mine) went: what waits on its reply was
 * theirs, a ticket's files after the ticket, and its next step would go as
 * whoever is signed in now.
 */
export async function sameTurn(mine: string): Promise<void> {
  if (person && isSomeoneElse(mine, person)) await new Promise(() => {})
}

type Handler = (p: ProblemDoc) => void
let onUnauthenticated: Handler = () => {}

/** Sets what a 401 does: the app opens the sign-in page. */
export function setUnauthenticatedHandler(h: Handler): void {
  onUnauthenticated = h
}

const refusalHandlers = new Set<Handler>()

/**
 * Hears every refusal call() throws, as a list that a refusal shows stale
 * listens: a workspace_archived drops the workspace from the switcher
 * (R364). Returns what stops it.
 */
export function onRefusal(h: Handler): () => void {
  refusalHandlers.add(h)
  return () => void refusalHandlers.delete(h)
}

/**
 * The headers a request of the UI carries: Baton-Client on every request,
 * and the session's CSRF token on a cookie write (one that carries no
 * bearer credential). The typed client and the upload (api/upload.ts) both
 * send these.
 */
export function requestHeaders(method: string, bearer = false): Record<string, string> {
  const h: Record<string, string> = {}
  if (!clientHeader.off()) h['Baton-Client'] = 'web'
  const write = method !== 'GET' && method !== 'HEAD'
  if (write && csrfToken && !bearer && !csrfHeader.off()) h['X-CSRF-Token'] = csrfToken
  return h
}

/** How long, in seconds, a read sent again asks the server to take (Baton-Read-Limit). */
export const LONG_READ_S = 30

// What the GET being sent asks besides its own call: more time, and to be
// stopped when its page is left. It is set only while send() runs, and the
// typed client calls its middleware before its first await, so no other
// request sees it.
let asking: { stop: AbortSignal | undefined } | undefined

/** Sends a read again with LONG_READ_S to take; stop ends it, on the server too. */
function askLonger<T>(send: () => T, stop: AbortSignal | undefined): T {
  asking = longRead.off() ? undefined : { stop }
  try {
    return send()
  } finally {
    asking = undefined
  }
}

/** The request each response of the typed client answered: call() reads its method, URL and signal. */
const requestOf = new WeakMap<Response, Request>()

export const headersMiddleware: Middleware = {
  onRequest({ request }) {
    for (const [k, v] of Object.entries(requestHeaders(request.method, request.headers.has('Authorization')))) request.headers.set(k, v)
    if (!asking || request.method !== 'GET') return request
    request.headers.set('Baton-Read-Limit', String(LONG_READ_S))
    return asking.stop ? new Request(request, { signal: either(request.signal, asking.stop) }) : request
  },
  onResponse({ request, response }) {
    requestOf.set(response, request)
  },
}

/** What a 401 does, for a request sent outside call() (an upload). */
export function unauthenticated(p: ProblemDoc): void {
  if (!unauthRedirect.off()) onUnauthenticated(p)
}

/** A typed client; tests pass their own fetch and base URL. */
export function makeClient(opts: { baseUrl?: string; fetch?: (r: Request) => Promise<Response> } = {}) {
  const c = createClient<paths>({
    baseUrl: opts.baseUrl ?? globalThis.location?.origin ?? '',
    credentials: 'same-origin',
    ...(opts.fetch ? { fetch: opts.fetch } : {}),
  })
  c.use(headersMiddleware)
  return c
}

export const api = makeClient()

type Result = { data?: unknown; error?: unknown; response: Response }

export interface CallOptions {
  /** A 401 is the caller's to show (sign-in, setup and link pages). */
  allow401?: boolean
  /** A live feed's read: the feed keeps its own back-off, so call() never sends it again quietly. */
  feed?: boolean
  /** A read that keeps its own schedule (the Dashboard's automatic reads of an unread section): call() never sends it again quietly. */
  once?: boolean
  /** A read the server has already left out for want of time (an unread section): its first try asks for the longer read. */
  long?: boolean
}

/**
 * How long call() waits before each quiet retry of a busy read (R394): the
 * server's retry_after (within 250 ms to 2.5 s), then 2.5 s. Each retry then
 * has the time it asks for (LONG_READ_S), and may first wait as long for its
 * turn, so two are enough.
 */
export function busyDelays(retryAfterMs: number | undefined): number[] {
  return [Math.min(Math.max(retryAfterMs ?? 1000, 250), 2500), 2500]
}

/**
 * Whether call() retries a refusal quietly: a GET that answered 503 busy,
 * retryable, and that answers at once, with no wait or a wait of 0 (a
 * ticket's history, an arc's moves). A long-poll (a wait over 0) and a live
 * feed's read (opts.feed, its catch-up reads with a wait of 0 too) keep the
 * feed's own back-off. A write is never sent again without the person.
 */
export function retriesQuietly(request: Request | undefined, p: ProblemDoc, opts: CallOptions = {}): boolean {
  if (!request || request.method !== 'GET' || opts.feed || opts.once || busyRetry.off()) return false
  if (p.status !== 503 || p.code !== 'busy' || !p.retryable) return false
  const wait = new URL(request.url).searchParams.get('wait')
  return wait === null || Number(wait) === 0
}

const TIMES = ['', 'once', 'twice']

/**
 * A busy read's refusal once call() has retried it, in plain words, with
 * how long it tried in all (ms): the server's detail and fix (an operator's
 * is a serve flag) stay in the server log and the CLI.
 */
export function busyProblem(p: ProblemDoc, tries: number, ms: number): ProblemDoc {
  const seconds = Math.max(1, Math.round(ms / 1000))
  return {
    ...p,
    detail: `Baton is slow because this computer is busy. It tried again ${TIMES[tries] ?? `${tries} times`}, for ${seconds} ${seconds === 1 ? 'second' : 'seconds'} in all.`,
    fix: 'Try again in a moment.',
    tries,
  }
}

/**
 * A form changed after a try whose reply was lost, sent under that try's
 * key: the server refuses the key only once the first try is stored, so that
 * is what the person is told, in place of the key's own words.
 */
function savedBefore(p: ProblemDoc): ProblemDoc {
  return { ...p, detail: 'Your earlier try was saved after all, so this changed one was not sent.', fix: 'Look at what was saved first; send this again only if you still want it too.' }
}

/** Waits ms, or throws an AbortError when signal ends first. */
function pause(ms: number, signal: AbortSignal | undefined): Promise<void> {
  return new Promise((resolve, reject) => {
    const abort = () => {
      clearTimeout(t)
      reject(new DOMException('The read was stopped.', 'AbortError'))
    }
    const t = setTimeout(() => {
      signal?.removeEventListener('abort', abort)
      resolve()
    }, ms)
    if (signal?.aborted) abort()
    else signal?.addEventListener('abort', abort, { once: true })
  })
}

/**
 * Runs one request and returns its data, or throws an ApiError. The request
 * is a function so that a write refused for a stale CSRF token can be sent
 * again once with the current token, and a read the server answered busy
 * can be sent again after a wait, with longer to read; while it waits, the
 * caller's promise is still pending, so the page keeps what it shows. A
 * retry of a read whose page is left (readFor) is stopped, on the server
 * too; the first try runs on, as its answer is still worth keeping.
 */
export async function call<R extends Result>(
  send: () => Promise<R>,
  opts: CallOptions = {},
): Promise<NonNullable<R['data']>> {
  const mine = person
  try {
    return await ask(send, opts, mine)
  } finally {
    await sameTurn(mine)
  }
}

async function ask<R extends Result>(send: () => Promise<R>, opts: CallOptions, mine: string): Promise<NonNullable<R['data']>> {
  const was = csrfToken
  const left = leavingSignal()
  const begin = Date.now()
  const again = () => sendOnce(() => askLonger(send, left))
  let r = await (opts.long ? again() : sendOnce(send))
  if (!r.response.ok && r.response.status === 403) {
    const p = toProblem(r.error, r.response)
    if (p.code === 'csrf_failed' && (await refreshCSRF(mine, was))) r = await sendOnce(send)
  }
  let tries = 0
  let ended: (() => void) | undefined
  try {
    for (; !r.response.ok && tries < 2; tries++) {
      const request = requestOf.get(r.response)
      const p = toProblem(r.error, r.response)
      if (!retriesQuietly(request, p, opts)) break
      ended ??= askingAgain()
      await pause(busyDelays(p.retry_after_ms)[tries], either(request?.signal, left))
      r = await again()
    }
  } finally {
    ended?.()
  }
  if (r.response.ok) return r.data as NonNullable<R['data']>
  let p = toProblem(r.error, r.response)
  if (tries > 0 && p.code === 'busy') p = busyProblem(p, tries, Date.now() - begin)
  if (p.code === 'idempotency_key_reused') p = savedBefore(p)
  if (p.status === 401 && !opts.allow401 && !unauthRedirect.off()) onUnauthenticated(p)
  for (const h of refusalHandlers) h(p)
  throw new ApiError(p)
}

async function sendOnce<R extends Result>(send: () => Promise<R>): Promise<R> {
  try {
    return await send()
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') throw e
    throw new ApiError(networkProblem(e))
  }
}

/**
 * After a write refused for its CSRF token (was): reads the browser's
 * session again, and is true when it is a new one of the person who pressed
 * (mine, whom the tab showed as the write began), so the write may go again,
 * though another write of the page had the new token first. When
 * it is someone else's, this tab's session is over: the sign-in page opens,
 * saying so, and it throws that. The token is its session's own, so a write
 * that goes again is refused, never recorded as someone else's, if yet
 * another signs in meanwhile.
 */
export async function refreshCSRF(mine: string, was: string): Promise<boolean> {
  let now: { csrf_token: string; person: { handle: string } } | undefined
  try {
    now = (await api.GET('/v1/auth/session')).data
  } catch {
    // The original refusal stands.
  }
  if (!now || now.csrf_token === was) return false
  if ((!mine || now.person.handle !== mine) && !samePerson.off()) {
    if (!mine) return false
    const p = someoneElse()
    // Said once: the first of two writes ends the tab's session.
    if (person === mine) unauthenticated(p)
    throw new ApiError(p)
  }
  csrfToken = now.csrf_token
  return true
}

/** Someone else signed in on this browser, so this tab's session is over, and nothing it did since was sent. */
export function someoneElse(): ProblemDoc {
  return {
    type: 'about:blank',
    title: 'Signed out',
    status: 401,
    code: 'session_ended',
    detail: 'Someone else signed in on this browser.',
    fix: 'Sign in again.',
    retryable: false,
    end_reason: 'someone_else',
  }
}

/** A problem document from an error body, or one made from the status. */
export function toProblem(body: unknown, response: Response): ProblemDoc {
  if (body && typeof body === 'object' && 'code' in body && 'status' in body) {
    const b = body as ProblemDoc
    return { ...b, detail: b.detail ?? '', fix: b.fix ?? '', retryable: !!b.retryable }
  }
  const status = response.status
  return {
    type: 'about:blank',
    title: response.statusText,
    status,
    code: status === 401 ? 'unauthenticated' : status === 404 ? 'not_found' : 'internal',
    detail: typeof body === 'string' && body ? body : `The server answered ${status} ${response.statusText}.`,
    fix: 'Reload the page; if it happens again, the server log says why.',
    retryable: false,
  }
}

export function networkProblem(e: unknown): ProblemDoc {
  return {
    type: 'about:blank',
    title: 'Network error',
    status: 0,
    code: 'network',
    detail: `The server could not be reached${e instanceof Error && e.message ? ` (${e.message})` : ''}.`,
    fix: 'Check that baton serve is running, then try again.',
    retryable: true,
  }
}

export function isAbort(e: unknown): boolean {
  return e instanceof DOMException && e.name === 'AbortError'
}
