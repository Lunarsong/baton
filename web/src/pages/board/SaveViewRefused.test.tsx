// @vitest-environment jsdom
// R457 (BAT-211): Save view's refusal reads the API's arc as a project.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { beforeAll, expect, it, vi } from 'vitest'
import { NO_FILTER } from '../../lib/boardFilter'
import type { View, ViewState } from '../../lib/views'
import { SaveViewDialog } from './SavedViews'

vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as typeof import('../../api/client')
  const refused = new real.ApiError({ type: 'about:blank', title: 'Invalid', status: 422, code: 'validation_failed', detail: 'filter.arc names PA-9, which is not an arc.' } as import('../../api/client').ProblemDoc)
  return { ...real, call: vi.fn(async () => Promise.reject(refused)) }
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

it("says the server's arc as a project when the save is refused", async () => {
  const picked: View = { id: 'v_1', owner: 'pat', name: 'Stuck work', filter: { q: 'cart' }, version: 1 }
  const state: ViewState = { filter: { ...NO_FILTER, q: 'cart' }, lanes: '' }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<SaveViewDialog ws="PA" wsName="Project A" state={state} laneWords="" picked={picked} me="pat" admin={false} onClose={() => {}} onSaved={() => {}} />))
  await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="board-save-new"]')!.click())
  await act(async () => {})
  expect(document.body.textContent).toContain('filter.arc names PA-9, which is not a project.')
  act(() => root.unmount())
  host.remove()
})
