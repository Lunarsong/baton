import { describe, expect, it } from 'vitest'
import { FrameSplitter, readFrames, StreamStalled, type StreamFrame } from './stream'

const event = { seq: 11, at: 1, type: 'ticket.moved', object_type: 'ticket', object: 'PA-7', workspace: 'PA', actor: { handle: 'impl-1', kind: 'agent' } }

describe('the stream’s frames', () => {
  it('splits events, comments and a refusal, a line cut across two chunks included', () => {
    const text = `id: PA:11,PB:4\ndata: ${JSON.stringify(event)}\n\n: keep-alive\n\nevent: problem\ndata: {"status":401,"code":"unauthenticated"}\n\n`
    const split = new FrameSplitter()
    const frames: StreamFrame[] = []
    // Four pieces: inside the id line, inside the data line, inside the last frame's end.
    const cuts = [9, 30, text.length - 3]
    let from = 0
    for (const at of [...cuts, text.length]) {
      frames.push(...split.push(text.slice(from, at)))
      from = at
    }
    expect(frames).toEqual([{ kind: 'event', id: 'PA:11,PB:4', event }, { kind: 'comment' }, { kind: 'problem', problem: { status: 401, code: 'unauthenticated' } }])
  })

  it('reads a stream’s chunks as they come and ends when it does; silence ends it as stalled', async () => {
    const enc = new TextEncoder()
    const chunks = [`id: PA:11\ndata: ${JSON.stringify(event)}\n\n`, ': keep-alive\n\n']
    const ended = new ReadableStream<Uint8Array>({
      start(c) {
        for (const s of chunks) c.enqueue(enc.encode(s))
        c.close()
      },
    })
    const got: StreamFrame['kind'][] = []
    await readFrames(ended, new AbortController().signal, (fs) => got.push(...fs.map((f) => f.kind)), 1000)
    expect(got).toEqual(['event', 'comment'])

    const silent = new ReadableStream<Uint8Array>({ start() {} })
    await expect(readFrames(silent, new AbortController().signal, () => {}, 20)).rejects.toBeInstanceOf(StreamStalled)
  })
})
