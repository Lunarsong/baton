// @vitest-environment jsdom
// A question's or an approval's row, open on the Dashboard (BAT-211): what
// refuses a move, or an Undo of an answer, is said in the web's words.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { ApiError, networkProblem, type ProblemDoc } from '../../api/client'
import { ToastProvider } from '../../ui/Toast'
import { InPlaceContext, type InPlace, type SentLine } from './inPlace'
import { OpenTicket } from './OpenTicket'

const { flow, box, move } = vi.hoisted(() => ({ flow: { onConflict: (..._a: unknown[]) => {} }, box: { onAdded: () => {} }, move: vi.fn() }))
vi.mock('../../components/MoveFlow', () => ({ useMoveFlow: (o: typeof flow) => (Object.assign(flow, o), { open: false, node: null, review: () => {} }) }))
vi.mock('../ticket/Composer', () => ({ useQuestionsToMe: () => ({ rows: [], at: 0 }), InlineComposer: (p: typeof box) => (Object.assign(box, p), null) }))
vi.mock('../ticket/SummaryPanel', () => ({ SummaryPanel: () => null }))
vi.mock('./rows', () => ({ moveQuestion: move }))
vi.mock('../../api/queries', async (orig) => {
  const read = { data: { ticket: { key: 'PA-1', title: 'Codes', state: 'ready', version: 3 }, current: { summary: { version: 1 } } }, reload: async () => {} }
  return { ...((await orig()) as object), getEntry: async () => ({ state: 'answered', version: 2 }), useConfig: () => ({ data: undefined }), useTicket: () => read, useMembers: () => ({}) }
})
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'ines', kind: 'human' } }, membership: () => ({ access: 'member', roles: [] }), isAdmin: () => false }
  return { ...((await orig()) as object), useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let done = () => {}
afterEach(() => done())

const refused: ProblemDoc = { ...networkProblem(new Error('x')), status: 409, code: 'version_conflict', detail: 'PA-1 is in an arc that moved on.', fix: 'Read the arc again.' }

async function mount() {
  const said: SentLine[] = []
  const ip = { open: 'r1', leaving: new Set(), drafts: new Set(), drafted: () => {}, leave: (_: string, l: SentLine) => said.push(l), say: (l: SentLine) => said.push(l), drop: () => {}, back: () => {}, hold: () => {}, ready: () => {} } as unknown as InPlace
  const host = document.createElement('div')
  const root = createRoot(host)
  done = () => act(() => root.unmount())
  await act(async () => root.render(<MemoryRouter><ToastProvider><InPlaceContext.Provider value={ip}><OpenTicket id="r1" ticket="PA-1" ws="PA" question={{ id: 'en_1', asker: 'impl-1', at: 1, text: 'Which code?' }} /></InPlaceContext.Provider></ToastProvider></MemoryRouter>))
  return { host, said }
}

it('a move someone else’s change refused', async () => {
  const { host } = await mount()
  act(() => flow.onConflict({}, refused, false))
  expect(host.querySelector('[data-testid="toast"]')!.textContent).toContain('PA-1 is in a project that moved on. Read the project again.')
})

it('an Undo of an answer that was refused', async () => {
  const { said } = await mount()
  await act(async () => box.onAdded())
  move.mockRejectedValue(new ApiError(refused))
  await act(async () => said[0].undo!())
  expect(said.at(-1)!.words).toBe('impl-1’s question on PA-1 stays answered: PA-1 is in a project that moved on. Read the project again.')
})
