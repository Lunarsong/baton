import { afterEach, expect, it, vi } from 'vitest'
import { api, setCSRFToken } from '../api/client'
import { sessionOver } from './heldSend'
import { saveView } from './saveView'

const ok = (body: unknown) => ({ data: body, response: new Response('{}') }) as never
const conflict = () => ({ error: { type: 'urn:baton:problem:version_conflict', title: 'Conflict', status: 409, code: 'version_conflict', detail: 'Stale.' }, response: new Response('{}', { status: 409 }) }) as never

/** handle's account on the server, at version: me.update takes that version only, and adds one. */
function account(handle: string, version: number) {
  const a = { version, handle, stored: [] as unknown[], sent: [] as number[] }
  vi.spyOn(api, 'PATCH').mockImplementation((async (_: string, o: { body: { expected_version: number } }) => {
    const { expected_version, ...change } = o.body
    a.sent.push(expected_version)
    await new Promise((r) => setTimeout(r, 20))
    if (expected_version !== a.version) return conflict()
    a.version++
    a.stored.push(change)
    return ok({ person: { handle: a.handle, version: a.version }, event_seq: a.version })
  }) as never)
  vi.spyOn(api, 'GET').mockImplementation((async () => ok({ person: { handle: a.handle, version: a.version } })) as never)
  return a
}

afterEach(() => {
  setCSRFToken('')
  vi.restoreAllMocks()
})

it('two choices made at once are both stored, in order, the second against the version the first left', async () => {
  const a = account('lead', 3)
  const me = { handle: 'lead', version: 3 }
  await Promise.all([saveView(me, { needs_group: 'project' }), saveView(me, { needs_group: 'kind' })])
  expect(a.stored).toEqual([{ needs_group: 'project' }, { needs_group: 'kind' }])
  expect(a.sent).toEqual([3, 4])
})

it('an account changed elsewhere since the page read it: the version is read again and the choice goes once more', async () => {
  const a = account('maya', 9)
  const me = { handle: 'maya', version: 3 }
  await saveView(me, { fold_steps: 'all_but_active' })
  expect(a.sent).toEqual([3, 9])
  expect(a.stored).toEqual([{ fold_steps: 'all_but_active' }])
})

it('never saves to the account of someone else who signed in since', async () => {
  const a = account('noor', 9)
  const me = { handle: 'noor', version: 3 }
  a.handle = 'sam'
  await expect(saveView(me, { needs_group: 'project' })).rejects.toMatchObject({ code: 'version_conflict' })
  expect(a.stored).toEqual([])
})

it('a refused choice is told, and the next still goes', async () => {
  const a = account('omar', 3)
  const me = { handle: 'omar', version: 3 }
  vi.mocked(api.PATCH).mockResolvedValueOnce({ error: { type: 'about:blank', title: 'No', status: 422, code: 'validation_failed', detail: 'No.' }, response: new Response('{}', { status: 422 }) } as never)
  const first = saveView(me, { needs_group: 'project' })
  const next = saveView(me, { needs_group: 'kind' })
  await expect(first).rejects.toMatchObject({ code: 'validation_failed' })
  await next
  expect(a.stored).toEqual([{ needs_group: 'kind' }])
})

it('a save whose reply comes once someone else has signed in here holds back none of theirs, and the one behind it is never sent', async () => {
  const a = account('rita', 3)
  const rita = { handle: 'rita', version: 3 }
  setCSRFToken('t1', 'rita')
  let reply = () => {}
  vi.mocked(api.PATCH).mockImplementationOnce((() => new Promise((r) => (reply = () => r(ok({ person: { handle: 'rita', version: 4 }, event_seq: 4 }))))) as never)
  void saveView(rita, { needs_group: 'project' })
  void saveView(rita, { needs_group: 'kind' })
  await new Promise((r) => setTimeout(r))
  sessionOver()
  setCSRFToken('t2', 'sam')
  Object.assign(a, { handle: 'sam', version: 8 })
  reply()
  await saveView({ handle: 'sam', version: 8 }, { fold_steps: 'finished' })
  expect(a.stored).toEqual([{ fold_steps: 'finished' }])
  expect(a.sent).toEqual([8])
})

it('a save still behind another as its person signs out is never sent', async () => {
  const a = account('vera', 3)
  const vera = { handle: 'vera', version: 3 }
  setCSRFToken('t1', 'vera')
  let reply = () => {}
  vi.mocked(api.PATCH).mockImplementationOnce((() => new Promise((r) => (reply = () => r(ok({ person: { handle: 'vera', version: 4 }, event_seq: 4 }))))) as never)
  const first = saveView(vera, { needs_group: 'project' })
  void saveView(vera, { needs_group: 'kind' })
  await new Promise((r) => setTimeout(r))
  sessionOver()
  setCSRFToken('')
  reply()
  await first
  await new Promise((r) => setTimeout(r, 30))
  expect(a.sent).toEqual([])
})
