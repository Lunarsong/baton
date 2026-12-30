// @vitest-environment jsdom
// The composer dialog's title: the asker's Reply names whom it replies to,
// "Reply to impl-2 on PA-7"; opened any other way, it keeps its own.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import { replyStart } from '../needs/asked'
import { Composer, type ComposerStart } from './Composer'

vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: () => new Promise(() => undefined), POST: () => new Promise(() => undefined) } }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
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
})

function titleOf(start: ComposerStart): string {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <Composer ticket="PA-7" start={start} config={undefined} members={[]} asker={{ handle: 'lead', roles: [], human: true }} onAdded={() => undefined} onClose={() => undefined} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host.querySelector('dialog h2')?.textContent ?? ''
}

const ANSWER = { id: 'e_a1', type: 'answer', author: 'impl-2', excerpt: 'All of October.' }

it('names the answerer when Reply opens it, and keeps its own title opened any other way', () => {
  expect(titleOf(replyStart(ANSWER))).toBe('Reply to impl-2 on PA-7')
  expect(titleOf(replyStart(undefined, 'impl-2'))).toBe('Reply to impl-2 on PA-7')
  expect(titleOf(replyStart(undefined))).toBe('Add an entry to PA-7')
  expect(titleOf({ type: 'handoff', moveTo: 'in-review' })).toBe('Add an entry to PA-7')
  expect(titleOf({ type: 'note' })).toBe('Add an entry to PA-7')
  expect(titleOf({ type: 'answer', target: { id: 'e_q1', type: 'question', number: '1', author: 'impl-2', excerpt: 'Which month?' } })).toBe('Reply to the question')
})
