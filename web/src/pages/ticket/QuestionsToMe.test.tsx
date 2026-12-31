// @vitest-environment jsdom
// The composer's offer follows the questions' states (R209 item 1): a
// question marked answered, reopened or withdrawn appends no entry and
// moves neither the ticket's state nor its version, yet the next read of
// the ticket is at a later event, and the open questions are read again.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import type { EntryRow } from '../../api/types'
import { changesQuestions, useQuestionsToMe } from './Composer'

let open: EntryRow[] = []
vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as Record<string, unknown>), openQuestions: async () => open }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const question: EntryRow = { id: 'e_q1', type: 'question', state: 'open', version: 1, seq: 4, created_at: 1_790_000_060, author: 'impl-2', author_kind: 'agent', addressee: 'lead', excerpt: 'Which port?' }

/** The ticket's read as the page holds it: only `as_of_seq` differs between reads. */
const read = (seq: number) => ({ ticket: { key: 'PA-7', state: 'review', version: 3 }, current: { activity: { total: 5, current: 5 } }, as_of_seq: seq })

function Probe({ at, out }: { at: number; out: { ids: string[] } }) {
  out.ids = useQuestionsToMe(read(at), { handle: 'lead', roles: [] }).rows.map((q) => q.id)
  return null
}

function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const out = { ids: [] as string[] }
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { out, render: (at: number) => act(async () => root.render(<Probe at={at} out={out} />)) }
}

it('a question marked answered leaves the offer at the next read, then comes back when it reopens', async () => {
  const { out, render } = mount()
  open = [question]
  await render(40)
  expect(out.ids).toEqual(['e_q1'])
  // Marked answered: entry.set_state, nothing else on the ticket moves.
  open = []
  await render(41)
  expect(out.ids).toEqual([])
  // Reopened by its asker.
  open = [{ ...question, version: 3 }]
  await render(42)
  expect(out.ids).toEqual(['e_q1'])
})

it('the ticket page reads them again on each event that may ask, answer, mark, reopen, close or supersede one (BAT-160)', () => {
  const asks = (type: string, data?: object) => changesQuestions({ type, data })
  // Marking, reopening and a move's closing or reopening are each an entry.state_set.
  expect([asks('entry.state_set'), asks('redaction.applied'), asks('entry.appended', { type: 'question' }), asks('entry.appended', { type: 'answer' })]).toEqual([true, true, true, true])
  // A corrected question stays open and is superseded by nothing (BAT-325).
  expect(asks('entry.appended', { type: 'correction' })).toBe(true)
  expect(asks('entry.appended', { type: 'status', supersedes: 'e_s1' })).toBe(true)
  expect([asks('entry.appended', { type: 'note' }), asks('ticket.transitioned'), asks('claim.taken')]).toEqual([false, false, false])
})
