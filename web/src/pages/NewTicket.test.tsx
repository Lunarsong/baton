// @vitest-environment jsdom
// New ticket's Create with pictures held in the browser (BAT-64): the create
// sends the description without its held references, then sends the held
// pictures the description still cites and points it at them in one summary
// edit. A held picture whose reference the writer deleted by hand is let go,
// never stored on the ticket, as a post keeps only what it cites.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { uploadAttachment } from '../api/upload'
import { ToastProvider } from '../ui/Toast'
import { NewTicketPage } from './NewTicket'

vi.mock('../api/upload', () => ({ uploadAttachment: vi.fn() }))
const upload = vi.mocked(uploadAttachment)
const post = vi.fn(async (..._a: unknown[]) => ({ data: { ticket: { key: 'PA-9', version: 1 } } }))
const patch = vi.fn(async (..._a: unknown[]) => ({ data: { summary: { version: 2 } } }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), PATCH: (...a: unknown[]) => patch(...a), GET: vi.fn() } }
})
const config = { workflow: { initial: 'triage', states: [{ name: 'triage' }], transitions: [] }, types: ['task'], priorities: ['normal'], fields: {} }
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: { config }, loading: false }), useMembers: () => ({ data: { members: [] } }) }
})
vi.mock('./Templates', () => ({ useTemplates: () => ({ data: { templates: [] } }), templateName: (k: string) => k }))
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const STORED = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const HELD = /!\[Screenshot [^\]]*\]\(attachment:at_0000000000[0-9A-HJKMNP-TV-Z]{16}\)/
let cleanup: (() => void)[] = []
beforeEach(() => {
  upload.mockReset()
  upload.mockResolvedValue({ attachment: { id: STORED, state: 'ready' } } as never)
  post.mockClear()
  patch.mockClear()
  const made = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:held')
  cleanup.push(() => made.mockRestore())
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter initialEntries={['/w/PA/new']}>
        <ToastProvider>
          <Routes>
            <Route path="/w/:ws/new" element={<NewTicketPage />} />
            <Route path="/t/:key" element={<p data-testid="made">made</p>} />
          </Routes>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

/** Types into a field as a person does: React reads the value through its own setter. */
function type(el: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  act(() => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

function paste(el: HTMLTextAreaElement) {
  const e = new Event('paste', { bubbles: true, cancelable: true })
  const png = new File([new Uint8Array([137, 80, 78, 71])], 'image.png', { type: 'image/png' })
  Object.defineProperty(e, 'clipboardData', { value: { files: [png], getData: () => '' } })
  el.dispatchEvent(e)
}

const settle = () =>
  act(async () => {
    for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0))
  })

async function fill(host: HTMLElement) {
  type(host.querySelector<HTMLInputElement | HTMLTextAreaElement>('[name="title"]')!, 'Pictures before the ticket exists')
  const notes = host.querySelector<HTMLTextAreaElement>('[data-testid="new-notes"]')!
  type(notes, 'The receipt after the fix: ')
  notes.setSelectionRange(notes.value.length, notes.value.length)
  await act(async () => paste(notes))
  await settle()
  expect(notes.value).toMatch(new RegExp(`^The receipt after the fix: ${HELD.source}$`))
  return notes
}

async function create(host: HTMLElement) {
  act(() => [...host.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent?.includes('Create ticket'))!.click())
  await settle()
  expect(host.querySelector('[data-testid="made"]')).not.toBeNull()
}

const createBody = () => (post.mock.calls[0][1] as { body: { summary?: { notes?: string } } }).body

describe('New ticket, Create with a held picture', () => {
  it('creates with the description less its held reference, sends the picture, then points the description at it', async () => {
    const host = mount()
    await fill(host)
    await create(host)
    expect(post.mock.calls[0][0]).toBe('/v1/workspaces/{ws}/tickets')
    expect(createBody().summary).toEqual({ notes: 'The receipt after the fix: ' })
    expect(upload).toHaveBeenCalledTimes(1)
    expect(upload.mock.calls[0][0].ticket).toBe('PA-9')
    expect(patch).toHaveBeenCalledTimes(1)
    const sent = (patch.mock.calls[0][1] as { body: { notes: string } }).body.notes
    expect(sent).toMatch(new RegExp(`^The receipt after the fix: !\\[Screenshot [^\\]]*\\]\\(attachment:${STORED}\\)$`))
  })

  it('lets a held picture go when its reference was deleted by hand, and stores nothing on the ticket', async () => {
    const host = mount()
    const notes = await fill(host)
    type(notes, 'The receipt after the fix: no picture after all.')
    expect(host.querySelector('[data-testid="upload-chip"]')?.getAttribute('data-state')).toBe('held')
    await create(host)
    expect(createBody().summary).toEqual({ notes: 'The receipt after the fix: no picture after all.' })
    expect(upload).not.toHaveBeenCalled()
    expect(patch).not.toHaveBeenCalled()
  })
})
