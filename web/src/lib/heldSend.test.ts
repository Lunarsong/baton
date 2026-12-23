// @vitest-environment jsdom
// A held Send's request outlives its page (BAT-217): it is kept alive when
// it is small enough, and one whose reply went with its page is asked again,
// under the same key, once the page is back.
import { describe, expect, it, vi } from 'vitest'
import { api, ApiError, call } from '../api/client'
import { KEEP_MAX, keeps, sendHeld, sessionOver } from './heldSend'

const page = (type: 'pagehide' | 'pageshow') => window.dispatchEvent(new PageTransitionEvent(type, { persisted: true }))
const body = { option: 'B', expected_version: 1, idempotency_key: 'web:K' }
// The client took its fetch when it was made, so each request names this one.
let fetched: (r: Request) => Promise<Response>
const answer = () => call(() => api.POST('/v1/decisions/{key}/answers', { params: { path: { key: 'PA-D4' } }, body: body as never, keepalive: keeps(body), baseUrl: 'http://baton.test', fetch: (r: Request) => fetched(r) }))

describe('sendHeld (ui_hold_return)', () => {
  it('keeps a small request alive past its page', async () => {
    const seen: boolean[] = []
    fetched = async (r) => (seen.push(r.keepalive), Response.json({ ok: true }))
    await sendHeld(answer)
    expect(seen).toEqual([true])
    expect(keeps({ comment: 'x'.repeat(KEEP_MAX) })).toBe(false)
  })

  it('asks again with the same key once the page is back, when the reply went with it', async () => {
    const sent: string[] = []
    let lost: (e: Error) => void = () => {}
    fetched = async (r) => {
      sent.push(((await r.clone().json()) as typeof body).idempotency_key)
      return sent.length === 1 ? new Promise((_, no) => (lost = no)) : Response.json({ decision: 'PA-D4' })
    }
    page('pagehide')
    const got = sendHeld(answer)
    await vi.waitFor(() => expect(sent).toHaveLength(1))
    lost(new TypeError('Load failed'))
    await new Promise((r) => setTimeout(r, 20))
    expect(sent).toHaveLength(1)
    page('pageshow')
    expect(await got).toEqual({ decision: 'PA-D4' })
    expect(sent).toEqual(['web:K', 'web:K'])
  })

  it('is not asked again once its session is over: it would go as whoever has signed in by then', async () => {
    let n = 0
    let lost: (e: Error) => void = () => {}
    fetched = () => (n++, new Promise((_, no) => (lost = no)))
    const got = sendHeld(answer)
    await vi.waitFor(() => expect(n).toBe(1))
    page('pagehide')
    page('pageshow')
    sessionOver()
    lost(new TypeError('Load failed'))
    await expect(got).rejects.toMatchObject({ problem: { code: 'network' } })
    expect(n).toBe(1)
  })

  it('leaves a failure on a page that never went as it is', async () => {
    let n = 0
    fetched = async () => {
      n++
      throw new TypeError('Failed to fetch')
    }
    await expect(sendHeld(answer)).rejects.toBeInstanceOf(ApiError)
    expect(n).toBe(1)
  })
})
