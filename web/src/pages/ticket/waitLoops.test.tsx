// @vitest-environment jsdom
// A write kept though it has tickets wait on each other for ever through a
// project says so (BAT-287): the reply's wait_loop words show as a quiet
// toast beside the write's own news, from each page's send that can make
// such a loop: a project's Restore, any other move, a merge, its undoing
// and a new parent.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { Config } from '../../api/types'
import { useMoveFlow, type MoveSubject } from '../../components/MoveFlow'
import { ToastProvider } from '../../ui/Toast'
import { MoveDialog } from '../arcs/ArcActions'
import { AddLinkDialog } from './AddDialogs'
import { DuplicateBanner, MergeDialog } from './Merge'

const words = "PA-1 is a project, finished only when PA-3 is, and PA-3 waits on PA-1: they wait on each other for ever. Cancel PA-3's wait on PA-1 to end this"
const post = vi.fn(async (..._a: unknown[]) => ({
  data: {
    event_seq: 7,
    of: 'PA-4',
    ticket: { key: 'PA-5', version: 4 },
    warnings: [{ code: 'wait_loop', field: 'waits', detail: `${words}: baton call wait.cancel key=PA-3 id=w_1 --body '{"expected_version":1}'.` }],
  },
}))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: vi.fn() } }
})
vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useDecisionQueue: () => ({ data: undefined }) }))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [{ workspace: 'PA', roles: [], access: 'member' }] } }
  return { ...((await orig()) as Record<string, unknown>), useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  document.body.innerHTML = ''
})

function mount(el: ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>{el}</ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
}
const q = <T extends HTMLElement>(id: string) => document.querySelector<T>(`[data-testid="${id}"]`)!
const pause = () => act(async () => void (await new Promise((r) => setTimeout(r, 0))))
function type(el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, value: string) {
  const proto = el instanceof HTMLSelectElement ? HTMLSelectElement : el instanceof HTMLTextAreaElement ? HTMLTextAreaElement : HTMLInputElement
  Object.getOwnPropertyDescriptor(proto.prototype, 'value')!.set!.call(el, value)
  act(() => void el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true })))
}
/** Each toast's words, news alone. */
const news = () => [...document.querySelectorAll('[role="status"] [data-testid="toast"]')].map((t) => t.querySelector('div')?.textContent)

const cfg = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'ready', label: 'Ready', category: 'ready' },
      { name: 'duplicate', label: 'Duplicate', category: 'closed' },
    ],
    transitions: [{ from: ['duplicate'], to: 'ready' }],
  },
} as unknown as Config

describe('a write that has tickets wait on each other for ever', () => {
  it('says so after a project’s Restore', async () => {
    mount(
      <MoveDialog
        t={{ key: 'PA-1', version: 3, title: 'Checkout' } as never}
        open={{ kind: 'back', move: { to: 'idea', label: 'Idea' }, title: 'Restore PA-1', words: ['PA-1 moves to Idea.'], send: 'Restore' }}
        place={undefined}
        onClose={() => {}}
        onDone={() => {}}
      />,
    )
    act(() => q('arc-move-confirm').click())
    await pause()
    expect(news()).toEqual([`${words}.`])
  })

  it('says so after a move from any page', async () => {
    let move: ((t: MoveSubject, to: string) => void) | undefined
    function Harness() {
      const m = useMoveFlow({ config: undefined, onMoved: () => {}, onConflict: () => {} })
      move = m.move
      return <>{m.ui}</>
    }
    vi.useFakeTimers()
    cleanup.push(() => void vi.useRealTimers())
    mount(<Harness />)
    await act(async () => move!({ key: 'PA-1', version: 3, from: 'dropped' }, 'idea'))
    expect(news()).toEqual(['PA-1 moved to idea.', `${words}.`])
    // The move's own news goes by itself; the loop's stays until it is closed.
    act(() => void vi.advanceTimersByTime(10 * 60_000))
    expect(news()).toEqual([`${words}.`])
    act(() => document.querySelector<HTMLButtonElement>('[data-testid="toast"] [aria-label="Dismiss"]')!.click())
    expect(news()).toEqual([])
  })

  it('says so after a merge, and after its undoing', async () => {
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" of="PA-4" onClose={() => {}} onDone={() => {}} />)
    act(() => q('merge-send').click())
    await pause()
    expect(news()).toEqual(['PA-5 is merged into PA-4.', `${words}.`])
    mount(<DuplicateBanner ticket="PA-5" of="PA-4" version={4} events={[]} now={0} cfg={cfg} canWrite onDone={() => {}} />)
    act(() => q('unmerge').click())
    type(q<HTMLTextAreaElement>('unmerge-dialog-reason'), 'Different gift card path.')
    act(() => q('unmerge-dialog-send').click())
    await pause()
    expect(news().slice(2)).toEqual(['PA-5 is unmerged from PA-4.', `${words}.`])
  })

  it('says so after a new parent', async () => {
    mount(<AddLinkDialog ticket="PA-3" onDone={() => {}} onClose={() => {}} />)
    type(q<HTMLSelectElement>('add-link-kind'), 'child-of')
    type(document.querySelector<HTMLInputElement>('[data-testid="add-link"] input')!, 'PA-1')
    act(() => q('add-link-send').click())
    await pause()
    expect(post).toHaveBeenLastCalledWith('/v1/tickets/{key}/links', expect.objectContaining({ body: expect.objectContaining({ kind: 'child-of', target: 'PA-1' }) }))
    expect(news()).toEqual(['The parent is set.', `${words}.`])
  })
})
