// @vitest-environment jsdom
// A decision answered, and its card left while the answer counts (BAT-217):
// it counts on with the toasts, never on another decision's card. The card
// that opens on it next has it back: held, with its Undo, while it counts;
// its words, once undone or refused; marked, when the decision moved since.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { DecisionView } from '../../api/types'
import { ApiError, networkProblem } from '../../api/client'
import { hasDraft } from '../../lib/drafts'
import { sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { useSingleCard, type SingleCard } from './useCard'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { unblocked: [], entries_created: [] } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let done = () => {}
beforeEach(() => void vi.useFakeTimers())
afterEach(() => {
  done()
  sessionOver()
  post.mockClear()
  vi.useRealTimers()
})

const decision = (key: string, version = 4, state = 'open') => ({ key, version, state, options: [{ key: 'A', label: 'Code first' }, { key: 'B', label: 'Gift card first' }] }) as unknown as DecisionView

let card: SingleCard | undefined
const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
/** The decision's page, B picked with a comment on PA-D3 and Send pressed; show() goes to another decision, or to a page with none. */
async function answered(comment = 'As we said.') {
  function Page({ d, comment, onSent }: { d: DecisionView; comment?: string; onSent?: (sent: string) => void }) {
    card = useSingleCard(d, 'answer', onSent && ((_, sent) => onSent(sent)), comment)
    return null
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const show = (d?: DecisionView, comment?: string, onSent?: (sent: string) => void) => act(async () => root.render(<MemoryRouter><ToastProvider>{d && <Page d={d} comment={comment} onSent={onSent} />}</ToastProvider></MemoryRouter>))
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  await show(decision('PA-D3'))
  act(() => card!.setState({ draft: { ...card!.state.draft, mode: 'option', option: 'B', comment } }))
  act(() => card!.send())
  expect(card!.waiting).toBe(true)
  const q = (id: string) => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)
  return { show, q, undo: () => act(async () => q('held-undo')!.click()) }
}

it('words typed and not sent are asked about before a link leaves them; once pressed, or taken out, nothing is (R361)', async () => {
  const { show } = await answered()
  expect(hasDraft()).toBe(false)
  await show(decision('PA-D4'))
  const type = (more: object) => act(() => card!.setState({ draft: { ...card!.state.draft, ...more } }))
  type({ mode: 'option', option: 'A' })
  expect(hasDraft()).toBe(false)
  for (const field of ['comment', 'text', 'reasoning', 'evidence']) {
    type({ [field]: 'Only if' })
    expect(hasDraft(), field).toBe(true)
    type({ [field]: '' })
    expect(hasDraft(), field).toBe(false)
  }
  // A leaning's card rests while its words are as saved, or on their way (BAT-314).
  type({ comment: 'As saved.' })
  act(() => card!.rest(true))
  expect(hasDraft()).toBe(false)
  act(() => card!.rest(false))
  expect(hasDraft()).toBe(true)
})

it('Undo gives the words back, and they are held again (BAT-314)', async () => {
  await answered()
  expect(hasDraft()).toBe(false)
  await act(async () => card!.undo())
  expect(card!.state.draft.comment).toBe('As we said.')
  expect(hasDraft()).toBe(true)
})

it('counts on as the page goes to the next decision, whose card is its own; then a toast says it was sent', async () => {
  const { show, q } = await answered()
  await show(decision('PA-D4'))
  expect(post).not.toHaveBeenCalled()
  expect(q('held-words')!.textContent).toBe('Sending PA-D3, B: Gift card first · with a comment, in 10 s.')
  expect([card!.waiting, card!.state.draft.mode, card!.state.draft.comment]).toEqual([false, '', ''])
  await pass(10_000)
  expect(post).toHaveBeenCalledTimes(1)
  expect(post.mock.calls[0][1]).toMatchObject({ params: { path: { key: 'PA-D3' } }, body: { option: 'B', expected_version: 4 }, keepalive: true })
  expect(q('toast')!.textContent).toContain('Sent: PA-D3, B: Gift card first')
  expect([card!.state.ack, card!.state.draft.mode]).toEqual([undefined, ''])
})

it('back on it while it counts, the card is held with its words, and has the reply', async () => {
  const { show, q } = await answered()
  await show()
  await pass(3_000)
  await show(decision('PA-D3'))
  expect([card!.waiting, Math.ceil(card!.msLeft / 1000), card!.state.draft.option, card!.state.draft.comment, q('held-line')]).toEqual([true, 7, 'B', 'As we said.', null])
  await pass(7_000)
  expect(post).toHaveBeenCalledTimes(1)
  expect([!!card!.state.ack, card!.waiting, card!.canSend]).toEqual([true, false, false])
})

it('undone with the toasts, its card opens on the words as they were, ready to send', async () => {
  const { show, undo } = await answered()
  await show()
  await undo()
  await show(decision('PA-D3'))
  expect([card!.waiting, card!.state.draft.option, card!.state.draft.comment, card!.state.mark, card!.canSend]).toEqual([false, 'B', 'As we said.', undefined, true])
  // The card's now: left again, it opens afresh.
  await show()
  await show(decision('PA-D3'))
  expect(card!.state.draft.mode).toBe('')
  expect(post).not.toHaveBeenCalled()
})

it.each([
  ['amended', 5, 'open'],
  ['answered', 5, 'answered'],
])('undone, and the decision %s meanwhile: its card has the words, marked, and sends none until it is read again', async (mark, version, state) => {
  const { show, undo } = await answered()
  await show()
  await undo()
  await show(decision('PA-D3', version, state))
  expect([card!.state.mark, card!.state.draft.comment, card!.canSend]).toEqual([mark, 'As we said.', false])
})

it('back on it while it counts, the decision moved since: it is stopped, marked, its words kept', async () => {
  const { show, q } = await answered()
  await show()
  await show(decision('PA-D3', 5))
  expect([card!.waiting, card!.state.mark, card!.state.draft.option]).toEqual([false, 'amended', 'B'])
  expect(q('held-line')).toBeNull()
  await pass(15_000)
  expect(post).not.toHaveBeenCalled()
})

it('no answer heard with its page gone: its card says so, and sent again it goes under the same key', async () => {
  const { show, q } = await answered()
  post.mockRejectedValueOnce(new ApiError(networkProblem(new Error('x'))))
  await show()
  await pass(10_000)
  expect(q('held-back')!.getAttribute('href')).toBe('/d/PA-D3')
  await show(decision('PA-D3'))
  expect(card!.state.outcome).toBeDefined()
  expect(card!.state.draft.comment).toBe('As we said.')
  act(() => card!.send())
  await pass(10_000)
  const keys = post.mock.calls.map((c) => (c[1] as { body: { idempotency_key: string } }).body.idempotency_key)
  expect(keys).toHaveLength(2)
  expect(new Set(keys).size).toBe(1)
})

it('words carried to its card from the ticket’s composer join those it was undone with', async () => {
  const { show, undo } = await answered()
  await show()
  await undo()
  await show(decision('PA-D3'), 'And the card number stays hidden.')
  expect([card!.state.draft.option, card!.state.draft.comment]).toEqual(['B', 'As we said.\n\nAnd the card number stays hidden.'])
})

it('words carried to its card while it counts are not in what is sent, so the composer is not told they were', async () => {
  const { show } = await answered()
  const sent: string[] = []
  await show()
  await show(decision('PA-D3'), 'And the card number stays hidden.', (x) => sent.push(x))
  expect([card!.waiting, card!.state.draft.comment]).toEqual([true, 'As we said.'])
  await pass(10_000)
  expect(sent).toEqual([''])
})

it('words carried to its card while it counts join the draft once it is undone there, and are in what is sent then', async () => {
  const { show } = await answered()
  const sent: string[] = []
  await show()
  await show(decision('PA-D3'), 'And the card number stays hidden.', (x) => sent.push(x))
  act(() => void card!.undo())
  expect([card!.waiting, card!.state.draft.comment]).toEqual([false, 'As we said.\n\nAnd the card number stays hidden.'])
  // Taken out by hand, then sent and undone again: they do not come back.
  act(() => card!.setState({ ...card!.state, draft: { ...card!.state.draft, comment: 'As we said.' } }))
  act(() => card!.send())
  act(() => void card!.undo())
  expect(card!.state.draft.comment).toBe('As we said.')
  act(() => card!.setState({ ...card!.state, draft: { ...card!.state.draft, comment: 'As we said.\n\nAnd the card number stays hidden.' } }))
  act(() => card!.send())
  await pass(10_000)
  expect(post.mock.calls.at(-1)![1]).toMatchObject({ body: { comment: 'As we said.\n\nAnd the card number stays hidden.' } })
  expect(sent).toEqual(['As we said.\n\nAnd the card number stays hidden.'])
})

it('words carried to its card while it counts join the draft once it is refused there', async () => {
  const { show } = await answered()
  const sent: string[] = []
  await show()
  await show(decision('PA-D3'), 'And the card number stays hidden.', (x) => sent.push(x))
  post.mockRejectedValueOnce(new ApiError(networkProblem(new Error('x'))))
  await pass(10_000)
  expect(card!.state.outcome).toBeDefined()
  expect(card!.state.draft.comment).toBe('As we said.\n\nAnd the card number stays hidden.')
  expect(sent).toEqual([])
})

it('words carried to its card and taken out by hand before Send are not told as sent, though other words stay', async () => {
  const { show, undo } = await answered()
  const sent: string[] = []
  await show()
  await undo()
  await show(decision('PA-D3'), 'And the card number stays hidden.', (x) => sent.push(x))
  act(() => card!.setState({ ...card!.state, draft: { ...card!.state.draft, comment: 'As we said.' } }))
  act(() => card!.send())
  await pass(10_000)
  expect(post.mock.calls.at(-1)![1]).toMatchObject({ body: { comment: 'As we said.' } })
  expect(sent).toEqual([''])
})

it.each(['aid', 'sai'])('"%s" is only part of a word of the comment, not words carried that it has', async (words) => {
  const { show, undo } = await answered()
  const sent: string[] = []
  await show()
  await undo()
  await show(decision('PA-D3'), words, (x) => sent.push(x))
  expect(card!.state.draft.comment).toBe(`As we said.\n\n${words}`)
  act(() => card!.setState({ ...card!.state, draft: { ...card!.state.draft, comment: 'As we said.' } }))
  act(() => card!.send())
  await pass(10_000)
  expect(sent).toEqual([''])
})

it('words carried that go on from those the card has take their place, said once', async () => {
  const { show, undo } = await answered()
  await show()
  await undo()
  await show(decision('PA-D3'), 'As we said. And the card number stays hidden.')
  expect(card!.state.draft.comment).toBe('As we said. And the card number stays hidden.')
})

it('a comment the words carried begin with only by part of a word stays, above them', async () => {
  const { show, undo } = await answered('Go')
  await show()
  await undo()
  await show(decision('PA-D3'), 'Good, ship it.')
  expect(card!.state.draft.comment).toBe('Go\n\nGood, ship it.')
})
