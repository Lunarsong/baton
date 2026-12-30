// @vitest-environment jsdom
// A hand-off whose reply was lost is handed off again as the same request
// (BAT-233): its key and its versions, though the first may have moved the
// ticket's; once its words change, it is a new one with the versions now.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { ApiError, networkProblem } from '../../api/client'
import type { HandoffWriteBody } from '../../api/types'
import { InlineComposer } from './Composer'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { handoff: 'e_1', event_seq: 9 } }))
let version = 3
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: async () => ({ data: { items: [] } }) } }
})
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: undefined }), useTicket: (k?: string) => ({ data: k ? { ticket: { key: k, version, state: 'in-progress' }, current: { summary: { version } } } : undefined, reload: async () => undefined }) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [{ workspace: 'PA', roles: [], access: 'member' }] }, membership: () => ({ roles: [], access: 'member' }) }
  return { ...real, useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let done = () => {}
afterEach(() => {
  done()
  post.mockClear()
})

/** A hand-off written in the composer, with a summary edit; what draws, types and sends it. */
async function written() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const draw = () =>
    act(async () =>
      root.render(
        <MemoryRouter>
          <InlineComposer ticket="PA-7" config={undefined} members={[]} asker={{ handle: 'lead', roles: [], human: true }} onAdded={() => undefined} questions={[]} />
        </MemoryRouter>,
      ),
    )
  await draw()
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  const set = (sel: string, value: string) =>
    act(() => {
      const el = host.querySelector<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(sel)!
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')!.set!.call(el, value)
      el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
    })
  act(() => host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!.focus())
  set('select[name="type"]', 'handoff')
  set('[name="stopped_at"]', 'The export runs; refunds are next.')
  act(() => host.querySelector<HTMLInputElement>('[data-testid="handoff-summary-on"]')!.click())
  set('[name="ho-status"]', 'Export running.')
  const send = () => act(async () => host.querySelector<HTMLFormElement>('form')!.requestSubmit())
  return { draw, set, send }
}
const bodies = () => post.mock.calls.map((c) => (c[1] as { body: HandoffWriteBody }).body)

it('hands off again with the key and versions of the first try, and anew once its words change', async () => {
  const { draw, set, send } = await written()
  post.mockRejectedValue(new ApiError(networkProblem(new Error('offline'))))
  await send()
  version = 4
  await draw()
  await send()
  set('[name="stopped_at"]', 'The export runs; refunds are done.')
  await send()
  expect(post.mock.calls[0][0]).toBe('/v1/tickets/{key}/handoff')
  expect(bodies()).toHaveLength(3)
  expect(bodies()[1]).toEqual(bodies()[0])
  expect(bodies()[2].idempotency_key).not.toBe(bodies()[0].idempotency_key)
})

// BAT-318: handed off once told that the summary was redacted, and the reply lost.
it('says again that its writer has seen a redaction, in the same request, after a lost reply', async () => {
  const { draw, send } = await written()
  post.mockRejectedValueOnce(new ApiError({ ...networkProblem(new Error('')), code: 'text_redacted', status: 409 }))
  await send()
  post.mockRejectedValueOnce(new ApiError(networkProblem(new Error('offline'))))
  await send()
  version = 5
  await draw()
  await send()
  expect(bodies().map((b) => b.summary?.over_redacted)).toEqual([undefined, true, true])
  expect(bodies()[2]).toEqual(bodies()[1])
  expect(bodies()[1].idempotency_key).not.toBe(bodies()[0].idempotency_key)
})
