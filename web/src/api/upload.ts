// An attachment's upload (slice 4 plan, sections 2 and 6): attachment.upload
// is multipart/form-data on a raw route, so it is sent here rather than
// through openapi-fetch, as one XMLHttpRequest, which reports the bytes sent
// and can be cancelled. It carries the headers every request of the UI
// carries (client.ts's requestHeaders: Baton-Client and, on a cookie write,
// the CSRF token), to the page's own origin, and, as call() does, sends
// itself again once when its CSRF token was stale and the session is still
// the same person's, and opens the sign-in page on a 401.
//
// The parts go in the order the server reads them: idempotency_key, entry,
// meta (one JSON object), then the file, last, under its own filename.
import { ApiError, getCSRFToken, networkProblem, refreshCSRF, requestHeaders, sameTurn, shownPerson, toProblem, unauthenticated, type ProblemDoc } from './client'
import { thisSession } from '../lib/heldSend'
import type { components } from './schema'

export type AttachmentAck = components['schemas']['AttachmentAck']
export type UploadOut = components['schemas']['AttachmentUploadOut']

export interface UploadRequest {
  /** The ticket's key: an attachment belongs to a ticket. */
  ticket: string
  file: Blob
  /** The file's name, its base name only; the server keeps nothing more. */
  filename: string
  /** An entry of the ticket to attach it to. */
  entry?: string
  meta?: Record<string, string>
  idempotencyKey?: string
  /** Bytes sent so far, of the request's whole body. */
  onProgress?: (sent: number, total: number) => void
  /** Every byte is sent: the server is reading and linting the file. */
  onSent?: () => void
  signal?: AbortSignal
}

/** Where the upload goes: the page's own origin. */
export function uploadPath(ticket: string): string {
  return `/v1/tickets/${encodeURIComponent(ticket)}/attachments`
}

function form(r: UploadRequest): FormData {
  const f = new FormData()
  if (r.idempotencyKey) f.append('idempotency_key', r.idempotencyKey)
  if (r.entry) f.append('entry', r.entry)
  if (r.meta && Object.keys(r.meta).length > 0) f.append('meta', JSON.stringify(r.meta))
  f.append('file', r.file, r.filename)
  return f
}

interface Answer {
  status: number
  statusText: string
  body: string
}

function sendOnce(r: UploadRequest): Promise<Answer> {
  return new Promise((resolve, reject) => {
    if (r.signal?.aborted) {
      reject(new DOMException('The upload was cancelled.', 'AbortError'))
      return
    }
    const x = new XMLHttpRequest()
    x.open('POST', uploadPath(r.ticket))
    x.withCredentials = true
    for (const [k, v] of Object.entries(requestHeaders('POST'))) x.setRequestHeader(k, v)
    x.setRequestHeader('Accept', 'application/json')
    let sent = false
    const done = () => {
      if (!sent) {
        sent = true
        r.onSent?.()
      }
    }
    x.upload.onprogress = (e) => {
      if (e.lengthComputable) r.onProgress?.(e.loaded, e.total)
      if (e.lengthComputable && e.loaded >= e.total) done()
    }
    x.upload.onload = done
    x.onload = () => resolve({ status: x.status, statusText: x.statusText, body: x.responseText })
    x.onerror = () => reject(new ApiError(networkProblem(new Error('the upload did not reach the server'))))
    x.ontimeout = x.onerror
    const abort = () => x.abort()
    x.onabort = () => {
      r.signal?.removeEventListener('abort', abort)
      reject(new DOMException('The upload was cancelled.', 'AbortError'))
    }
    r.signal?.addEventListener('abort', abort, { once: true })
    x.send(form(r))
  })
}

function problemOf(a: Answer): ProblemDoc {
  let body: unknown = a.body
  try {
    body = a.body ? JSON.parse(a.body) : undefined
  } catch {
    // A body that is not JSON is shown as the server's words.
  }
  return toProblem(body, new Response(null, { status: a.status, statusText: a.statusText }))
}

/** How many uploads the page sends at once: the server takes two at a time from one person. */
export const SENDING_MAX = 2
let sending = 0
const waiting: (() => void)[] = []

/** Waits for one of the page's turns to send, and returns its release. */
async function turn(signal?: AbortSignal): Promise<() => void> {
  while (sending >= SENDING_MAX) {
    await new Promise<void>((resolve) => waiting.push(resolve))
    if (signal?.aborted) {
      // A cancelled upload passes its turn on.
      waiting.shift()?.()
      throw new DOMException('The upload was cancelled.', 'AbortError')
    }
  }
  sending++
  let released = false
  return () => {
    if (released) return
    released = true
    sending--
    waiting.shift()?.()
  }
}

/**
 * Uploads one file to a ticket and returns the server's acknowledgement,
 * or throws an ApiError (a refusal, or code "network"), or an AbortError
 * when the signal cancels it. The page sends at most SENDING_MAX at once;
 * a further one waits its turn.
 */
export async function uploadAttachment(r: UploadRequest): Promise<UploadOut> {
  const mine = shownPerson()
  const still = thisSession()
  const release = await turn(r.signal)
  try {
    // One that waited its turn past its session would go as whoever signed in next.
    if (!still()) throw new ApiError(toProblem(undefined, new Response(null, { status: 401 })))
    const was = getCSRFToken()
    let a = await sendOnce(r)
    if (a.status === 403 && problemOf(a).code === 'csrf_failed' && (await refreshCSRF(mine, was))) a = await sendOnce(r)
    if (a.status >= 200 && a.status < 300) return JSON.parse(a.body) as UploadOut
    const p = problemOf(a)
    if (p.status === 401) unauthenticated(p)
    throw new ApiError(p)
  } finally {
    release()
    await sameTurn(mine)
  }
}
