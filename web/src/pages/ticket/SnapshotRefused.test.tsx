// @vitest-environment jsdom
// A ticket's agent snapshot that could not be read: the toast says why in
// the web's words, with the fix.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../../api/client'
import { ToastProvider } from '../../ui/Toast'
import { TicketMenu } from './TicketHeader'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
vi.stubGlobal('navigator', Object.assign(Object.create(navigator), { clipboard: { writeText: async () => {} } }))
afterEach(() => vi.restoreAllMocks())

it('says a refused snapshot in the web’s words', async () => {
  vi.spyOn(api, 'GET').mockResolvedValue({ error: { status: 422, code: 'invalid_reference', title: 'No', detail: 'PA-1 is an arc.', fix: 'Read ticket.get instead.' }, response: new Response(null, { status: 422 }) } as never)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><ToastProvider><TicketMenu ticket="PA-1" /></ToastProvider></MemoryRouter>))
  await act(async () => document.querySelector<HTMLElement>('[data-testid="ticket-menu"] button, button[data-testid="ticket-menu"]')!.click())
  await act(async () => document.querySelector<HTMLElement>('[data-testid="ticket-copy-snapshot"]')!.click())
  expect(document.querySelector('[data-testid="toast"]')!.textContent).toBe('PA-1’s agent snapshot was not copied: PA-1 is a project. Read the ticket\'s page instead.')
  act(() => root.unmount())
  host.remove()
})
