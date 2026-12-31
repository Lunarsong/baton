// @vitest-environment jsdom
// Check's row of an agent a workspace's admin made (BAT-322): Undo… asks
// first, then disables the account as it is now.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import type { CheckRow } from '../api/types'
import { ToastProvider } from '../ui/Toast'
import { MadeAgentUndo } from './MadeAgent'

const sent: { path: string; body: object }[] = []
let disabled = false
vi.mock('../api/client', async (orig) => ({
  ...((await orig()) as object),
  call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
  api: {
    GET: vi.fn(async () => ({ data: { agent: { handle: 'rev-13', version: 4, disabled } } })),
    PATCH: vi.fn(async (_: string, i: { params: { path: { handle: string } }; body: object }) => (sent.push({ path: i.params.path.handle, body: i.body }), { data: {} })),
  },
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let unmount = () => {}
afterEach(() => {
  unmount()
  sent.length = 0
  disabled = false
})

const row = { id: 'e0.42', source: 'agent_made', workspace: 'PA', object: 'rev-13', by: 'pat', at: 1 } as CheckRow
const draw = async (r: CheckRow) => {
  const host = document.body.appendChild(document.createElement('div'))
  const root = createRoot(host)
  const onChanged = vi.fn()
  await act(async () => root.render(<ToastProvider><MadeAgentUndo r={r} onChanged={onChanged} /></ToastProvider>))
  unmount = () => (act(() => root.unmount()), host.remove())
  const press = (text: string) =>
    act(async () => {
      ;[...document.querySelectorAll('button')].find((b) => b.textContent!.startsWith(text))!.click()
      await new Promise((r) => setTimeout(r))
    })
  return { host, onChanged, press }
}

it('asks, saying who answers for it and what stays, and disables it as it is now', async () => {
  const { host, onChanged, press } = await draw(row)
  await press('Undo…')
  expect(sent).toEqual([])
  expect(document.querySelector('dialog')!.textContent).toContain('pat made rev-13 for PA and answers for it. Disabling it ends its sessions and its connections at once.')
  expect(document.querySelector('dialog')!.textContent).toContain('Its tickets stay where they are, assigned to it. What it wrote stays, and its name is not free again. You can enable it later on Server admin, and its connections then need a new code.')
  await press('Disable rev-13')
  expect(sent).toEqual([{ path: 'rev-13', body: { expected_version: 4, disabled: true, idempotency_key: expect.stringMatching(/^web:/) } }])
  expect([onChanged.mock.calls.length, host.querySelector('dialog')]).toEqual([1, null])
})

it('writes nothing for one disabled since, says so, and takes its row away', async () => {
  disabled = true
  const { host, onChanged, press } = await draw({ ...row, workspace: '' })
  await press('Undo…')
  expect(document.querySelector('dialog')!.textContent).toContain('pat made rev-13 and answers for it.')
  await press('Disable rev-13')
  expect([sent, onChanged.mock.calls.length]).toEqual([[], 1])
  expect(host.textContent).toContain('rev-13 was disabled already.')
})
