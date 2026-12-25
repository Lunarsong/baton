// The live feed's stream (plan section 6, ruling 14; appendix A9):
// event.stream sends server-sent events. Each event is a frame whose id: is
// the cursor map to resume after it; while nothing comes the server writes a
// comment, every 15 s at most; a refusal is the last frame, event: problem.
// This file opens the stream through the typed client, so a refusal before
// it starts is an ordinary ApiError, and splits what it sends into frames.
import { api, ApiError, call, type ProblemDoc } from '../api/client'
import type { operations } from '../api/schema'
import type { EventListPage, FeedEvent } from '../api/types'

/** One frame: an event with the cursor map after it, a refusal, or a comment saying the stream is open. */
export type StreamFrame = { kind: 'event'; id: string; event: FeedEvent } | { kind: 'problem'; problem: ProblemDoc } | { kind: 'comment' }

/** Splits a stream's text into frames as it arrives, a line cut across two chunks included. */
export class FrameSplitter {
  private rest = ''
  private id = ''
  private type = ''
  private data: string[] = []

  push(text: string): StreamFrame[] {
    this.rest += text
    const out: StreamFrame[] = []
    for (let nl = this.rest.indexOf('\n'); nl >= 0; nl = this.rest.indexOf('\n')) {
      let line = this.rest.slice(0, nl)
      this.rest = this.rest.slice(nl + 1)
      if (line.endsWith('\r')) line = line.slice(0, -1)
      if (line === '') {
        const f = this.dispatch()
        if (f) out.push(f)
        continue
      }
      if (line.startsWith(':')) {
        out.push({ kind: 'comment' })
        continue
      }
      const colon = line.indexOf(':')
      const field = colon < 0 ? line : line.slice(0, colon)
      let value = colon < 0 ? '' : line.slice(colon + 1)
      if (value.startsWith(' ')) value = value.slice(1)
      if (field === 'id') this.id = value
      else if (field === 'event') this.type = value
      else if (field === 'data') this.data.push(value)
    }
    return out
  }

  private dispatch(): StreamFrame | undefined {
    const data = this.data.join('\n')
    const type = this.type
    this.data = []
    this.type = ''
    if (!data) return undefined
    const body: unknown = JSON.parse(data)
    if (type === 'problem') return { kind: 'problem', problem: body as ProblemDoc }
    return { kind: 'event', id: this.id, event: body as FeedEvent }
  }
}

/** A stream that went silent past its comments: the read ends as a failure. */
export class StreamStalled extends Error {
  constructor() {
    super('The stream went silent.')
    this.name = 'StreamStalled'
  }
}

/**
 * Reads a stream's frames until it ends or the signal aborts, handing on
 * each chunk's frames at once. No byte for stallMs ends the read with
 * StreamStalled. An error onFrames throws ends the read with it.
 */
export async function readFrames(body: ReadableStream<Uint8Array>, signal: AbortSignal, onFrames: (frames: StreamFrame[]) => void, stallMs: number): Promise<void> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  const split = new FrameSplitter()
  let stalled = false
  let timer: ReturnType<typeof setTimeout> | undefined
  const arm = () => {
    clearTimeout(timer)
    if (Number.isFinite(stallMs))
      timer = setTimeout(() => {
        stalled = true
        void reader.cancel().catch(() => {})
      }, stallMs)
  }
  const cut = () => void reader.cancel().catch(() => {})
  signal.addEventListener('abort', cut, { once: true })
  try {
    if (signal.aborted) return
    arm()
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      arm()
      const frames = split.push(decoder.decode(value, { stream: true }))
      if (frames.length > 0) onFrames(frames)
    }
  } finally {
    clearTimeout(timer)
    signal.removeEventListener('abort', cut)
    void reader.cancel().catch(() => {})
  }
  if (stalled) throw new StreamStalled()
}

/** How long an event.list read is held while nothing comes, in seconds. */
const HELD_S = 25

/**
 * One event.list read after the cursor map ('' for every workspace's head):
 * held while nothing comes or, short, answered at once, which takes none of
 * the four held reads a sign-in has (BAT-280). The feed keeps its own back-off.
 */
export function readEventList(after: string, short: boolean, query: StreamQuery, signal: AbortSignal): Promise<EventListPage> {
  return call(() => api.GET('/v1/events', { params: { query: { ...query, ...(after ? { after } : {}), wait: short ? 0 : HELD_S } }, signal }), { feed: true })
}

/** event.stream's filters: event.list's, less the cursor and the wait. */
export type StreamQuery = Omit<NonNullable<operations['event.stream']['parameters']['query']>, 'after' | 'wait'>

/**
 * Opens event.stream after the cursor map ('' reads every workspace from its
 * head). Opened again (resume), the map goes as Last-Event-ID. A refusal
 * throws an ApiError, as any read's does.
 */
export async function openEventStream(after: string, resume: boolean, query: StreamQuery, signal: AbortSignal): Promise<ReadableStream<Uint8Array>> {
  const body = await call(() =>
    api.GET('/v1/events/stream', {
      params: { query: { ...query, ...(after ? { after } : {}) }, ...(resume && after ? { header: { 'Last-Event-ID': after } } : {}) },
      parseAs: 'stream',
      signal,
    }),
  )
  if (!body) throw new ApiError({ type: 'about:blank', title: 'No stream', status: 0, code: 'network', detail: 'The server sent no stream.', fix: 'Reload the page.', retryable: true })
  return body as ReadableStream<Uint8Array>
}
