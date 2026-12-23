// @vitest-environment jsdom
// The Ask dialog's question takes pictures (R249): a pasted picture is held
// in the browser until Ask, then sent to the ticket the question lands on,
// this ticket or the new question ticket, and the question cites it. The new
// question ticket's title leaves the picture's reference out.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MemberView } from '../api/types'
import { ApiError, networkProblem } from '../api/client'
import { uploadAttachment } from '../api/upload'
import { ToastProvider } from '../ui/Toast'
import { AskDialog, type AskDialogProps } from './AskDialog'

vi.mock('../api/upload', () => ({ uploadAttachment: vi.fn() }))
const upload = vi.mocked(uploadAttachment)
const SUGGESTED = { as_of_seq: 1, to: 'impl-1', sure: true, reason: 'on_ticket', n: 0 }
const post = vi.fn(async (path: string, ..._a: unknown[]) => ({
  data: path.endsWith('/tickets') ? { ticket: { key: 'PA-9', version: 1 } } : path.endsWith('/suggest') ? SUGGESTED : { entry: { id: 'en_01JB7K2FBBBBBBBBBBBBBBBBBB' }, assigned: { to: 'impl-1', sure: true, reason: 'on_ticket', n: 0 } },
}))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (p: string, ...a: unknown[]) => post(p, ...a), GET: vi.fn() } }
})
const member = (handle: string, kind: 'human' | 'agent'): MemberView => ({ handle, kind, roles: [], access: kind === 'agent' ? 'agent' : 'member', display_name: handle, version: 1 })
const members = [member('lead', 'human'), member('impl-1', 'agent')]
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    useMembers: () => ({ data: { members } }),
    useTicket: (key?: string) => ({ data: key ? { ticket: { key, title: 'The receipt page', assignees: ['impl-1'] }, current: {} } : undefined }),
  }
})
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [{ workspace: 'PA', roles: [], access: 'member' }] } }
  return { ...real, useSession: () => session }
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

const STORED = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const HELD = /!\[Screenshot [^\]]*\]\(attachment:at_0000000000[0-9A-HJKMNP-TV-Z]{16}\)/
let cleanup: (() => void)[] = []
beforeEach(() => {
  upload.mockReset()
  upload.mockResolvedValue({ attachment: { id: STORED, state: 'ready' } } as never)
  post.mockClear()
  const made = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:held')
  cleanup.push(() => made.mockRestore())
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(ticket?: string, where: Pick<AskDialogProps, 'ws' | 'workspaces' | 'start' | 'chooseFirst'> = { ws: 'PA' }) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const onClose = vi.fn()
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <AskDialog {...where} ticket={ticket} onClose={onClose} />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { onClose }
}

function type(el: HTMLTextAreaElement, value: string) {
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(el, value)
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

/** Writes the question and pastes a picture after it: held, its reference under a local id. */
async function write() {
  const box = document.querySelector<HTMLTextAreaElement>('[data-testid="ask-text"]')!
  type(box, 'Is this receipt right? ')
  box.setSelectionRange(box.value.length, box.value.length)
  await act(async () => paste(box))
  await settle()
  expect(box.value).toMatch(new RegExp(`^Is this receipt right\\? ${HELD.source}$`))
  expect(document.querySelector('[data-testid="upload-chip"]')?.getAttribute('data-state')).toBe('held')
  expect(document.querySelector('[data-testid="upload-chip"]')?.textContent).toContain('Kept in this browser until you ask')
  expect(upload).not.toHaveBeenCalled()
}

async function ask() {
  act(() => document.querySelector<HTMLButtonElement>('[data-testid="ask-submit"]')!.click())
  await settle()
}

/** To's button, which opens the grouped picker. */
const toButton = () => document.querySelector<HTMLButtonElement>('[data-testid="ask-to"] [data-testid="picker-open"]')!
/** Chooses whom to ask in To's picker. */
function pickTo(value: string) {
  act(() => toButton().click())
  act(() => document.querySelector<HTMLElement>(`[data-testid="ask-to"] [data-testid="picker-option"][data-value="${value}"]`)!.click())
}
const calls = (suffix: string) => post.mock.calls.filter((c) => c[0].endsWith(suffix)).map((c) => (c[1] as { params: { path: Record<string, string> }; body: Record<string, unknown> }))
const CITES = new RegExp(`^Is this receipt right\\? !\\[Screenshot [^\\]]*\\]\\(attachment:${STORED}\\)$`)

describe('the Ask dialog’s first focus (R284, R248)', () => {
  const workspaces = [
    { value: 'PA', label: 'Project A (PA)' },
    { value: 'PB', label: 'Project B (PB)' },
  ]
  it('with a workspace chosen at the start, To takes it, the select showing that workspace', () => {
    mount(undefined, { workspaces, start: 'PB', chooseFirst: false })
    expect(document.querySelector<HTMLSelectElement>('select[name=workspace]')!.value).toBe('PB')
    expect(document.activeElement).toBe(toButton())
  })
  it('with none chosen, the Workspace select takes it', () => {
    mount(undefined, { workspaces, start: 'PA', chooseFirst: true })
    expect(document.activeElement).toBe(document.querySelector('select[name=workspace]'))
  })
})

describe('the Ask dialog, a picture in the question', () => {
  it('on this ticket: Ask sends the held picture to it, then appends the question citing it', async () => {
    const { onClose } = mount('PA-3')
    await write()
    await ask()
    expect(upload).toHaveBeenCalledTimes(1)
    expect(upload.mock.calls[0][0].ticket).toBe('PA-3')
    const [entry] = calls('/entries')
    expect(entry.params.path.key).toBe('PA-3')
    expect(entry.body.body).toMatch(CITES)
    expect(entry.body.fields).toEqual({ assign: 'auto' })
    expect(onClose).toHaveBeenCalled()
  })

  it('on a new question ticket: made first, titled without the reference; the picture goes to it, and the question cites it', async () => {
    mount()
    pickTo('impl-1')
    await write()
    await ask()
    const [made] = calls('/tickets')
    expect(made.body.title).toBe('Is this receipt right?')
    expect(upload).toHaveBeenCalledTimes(1)
    expect(upload.mock.calls[0][0].ticket).toBe('PA-9')
    const [entry] = calls('/entries')
    expect(entry.params.path.key).toBe('PA-9')
    expect(entry.body.body).toMatch(CITES)
  })

  it('lets a held picture go when its reference was deleted by hand', async () => {
    mount('PA-3')
    await write()
    type(document.querySelector<HTMLTextAreaElement>('[data-testid="ask-text"]')!, 'Is this receipt right? No picture after all.')
    await ask()
    expect(upload).not.toHaveBeenCalled()
    expect(calls('/entries')[0].body.body).toBe('Is this receipt right? No picture after all.')
  })

  it('keeps the design’s plain box: the Image button alone, no formatting and no Write or Preview tabs', () => {
    mount('PA-3')
    const editor = document.querySelector('[data-markdown-editor]')!
    expect([...editor.querySelectorAll('[data-testid="md-toolbar"] button')].map((b) => b.getAttribute('data-action'))).toEqual(['image'])
    expect(editor.querySelectorAll('[role="tab"]')).toHaveLength(0)
  })

  it('a retry keeps the ticket the pictures went to: About is locked to it, and the dialog says why', async () => {
    mount('PA-3')
    await write()
    post.mockRejectedValueOnce(new Error('The entry was refused.'))
    await ask()
    expect(upload).toHaveBeenCalledTimes(1)
    const radios = [...document.querySelectorAll<HTMLInputElement>('input[name="ask-about"]')]
    expect(radios.length).toBe(3)
    expect(radios.every((r) => r.disabled)).toBe(true)
    expect(document.querySelector('[data-testid="ask-locked"]')?.textContent).toContain('PA-3')
    // No ticket was made for anyone, so whom it asks may still change.
    expect(toButton().disabled).toBe(false)
    await ask()
    expect(upload).toHaveBeenCalledTimes(1)
    expect(calls('/tickets')).toHaveLength(0)
    const entries = calls('/entries')
    expect(entries.map((e) => e.params.path.key)).toEqual(['PA-3', 'PA-3'])
    expect(entries[1].body.body).toMatch(CITES)
  })

  it('a retry keeps the question ticket it made, pictures or none: About and To are locked to it, and no ticket is left without its question', async () => {
    mount('PA-3')
    act(() => document.querySelector<HTMLInputElement>('[data-testid="ask-about-new"]')!.click())
    pickTo('impl-1')
    type(document.querySelector<HTMLTextAreaElement>('[data-testid="ask-text"]')!, 'Which receipt layout ships?')
    post.mockImplementationOnce(post.getMockImplementation()!).mockRejectedValueOnce(new Error('The entry was refused.'))
    await ask()
    expect(calls('/tickets')).toHaveLength(1)
    const radios = [...document.querySelectorAll<HTMLInputElement>('input[name="ask-about"]')]
    expect(radios.every((r) => r.disabled)).toBe(true)
    expect(document.querySelector('[data-testid="ask-locked"]')?.textContent).toBe('PA-9 is made, so Ask again asks there.')
    // The ticket is assigned to impl-1: the question names the same person (R250).
    expect([toButton().disabled, toButton().textContent]).toEqual([true, 'impl-1'])
    await ask()
    expect(calls('/tickets')).toHaveLength(1)
    expect(calls('/entries').map((e) => e.params.path.key)).toEqual(['PA-9', 'PA-9'])
  })
})

describe('the Ask dialog, To at Automatic (BAT-225)', () => {
  it('starts at Automatic and says whom the server asks on this ticket, and why', async () => {
    mount('PA-3')
    await act(async () => new Promise((r) => setTimeout(r, 450)))
    await settle()
    expect(toButton().textContent).toBe('✦Automatic')
    const [asked] = calls('/suggest')
    expect(asked.body).toEqual({ for: 'PA-3' })
    expect(document.querySelector('[data-testid="ask-dialog"]')!.textContent).toContain("Goes to impl-1: impl-1 is this ticket's only assignee.")
    // Another ticket's search names no addressee while Automatic chooses.
    const words = document.querySelector('[data-testid="ask-dialog"]')!.textContent!
    expect(words).toContain('Find one by key or words, the newest changed first')
    expect(words).not.toContain('@automatic')
  })

  it('a new question ticket is made with assign auto, and the question sends assign auto with no addressee', async () => {
    mount()
    await write()
    await ask()
    expect(calls('/tickets')[0].body).toMatchObject({ assign: 'auto', assignees: [] })
    expect(calls('/entries')[0].body.fields).toEqual({ assign: 'auto' })
  })

  it('with the wait on, sends block, so a question nobody fits goes to any person', async () => {
    mount('PA-3')
    act(() => document.querySelector<HTMLInputElement>('[data-testid="ask-block"]')!.click())
    await write()
    await ask()
    expect(calls('/entries')[0].body.fields).toEqual({ assign: 'auto', block: true })
  })

  it('a wait refused after the question is asked says why in the web’s words, with the fix', async () => {
    mount('PA-3')
    act(() => document.querySelector<HTMLInputElement>('[data-testid="ask-block"]')!.click())
    await write()
    const answers = post.getMockImplementation()!
    post.mockImplementation(async (path, ...a) => {
      if (path.endsWith('/waits')) throw new ApiError({ ...networkProblem(new Error('x')), status: 409, code: 'too_many_waits', detail: 'PA-3 is an arc with 20 waits.', fix: 'Close one first.' })
      return answers(path, ...a)
    })
    await ask()
    post.mockImplementation(answers)
    expect(document.body.textContent).toContain('The question is asked, but its wait was not added: PA-3 is a project with 20 waits. Close one first.')
  })

  it('a chosen addressee goes as the addressee, with no assign', async () => {
    mount('PA-3')
    pickTo('impl-1')
    await write()
    await ask()
    expect(calls('/entries')[0].body.fields).toEqual({ addressee: 'impl-1' })
  })
})

describe('one question is stored once (BAT-233)', () => {
  const lost = () => new ApiError(networkProblem(new Error('offline')))
  const keyOf = (c: { body: Record<string, unknown> }) => c.body.idempotency_key
  const question = (text: string) => type(document.querySelector<HTMLTextAreaElement>('[data-testid="ask-text"]')!, text)
  const anew = () => act(() => document.querySelector<HTMLInputElement>('[data-testid="ask-about-new"]')!.click())

  it('Ask again after a lost reply sends the same question under the same key; once it is changed, under a new one', async () => {
    mount('PA-3')
    question('Which receipt layout ships?')
    post.mockRejectedValueOnce(lost())
    await ask()
    post.mockRejectedValueOnce(lost())
    await ask()
    question('Which receipt layout ships first?')
    await ask()
    const keys = calls('/entries').map(keyOf)
    expect(keys).toHaveLength(3)
    expect(keys[1]).toBe(keys[0])
    expect(keys[2]).not.toBe(keys[0])
  })

  it('Ask again after the question ticket’s reply was lost makes it under the same key', async () => {
    mount('PA-3')
    anew()
    question('Which receipt layout ships?')
    post.mockRejectedValueOnce(lost())
    await ask()
    await ask()
    const keys = calls('/tickets').map(keyOf)
    expect(keys).toHaveLength(2)
    expect(keys[1]).toBe(keys[0])
    expect(calls('/entries')).toHaveLength(1)
  })

  it('Ask pressed twice makes one ticket and asks one question', async () => {
    mount('PA-3')
    anew()
    question('Which receipt layout ships?')
    const form = document.querySelector<HTMLFormElement>('#ask-form')!
    await act(async () => {
      form.requestSubmit()
      form.requestSubmit()
    })
    expect(calls('/tickets')).toHaveLength(1)
    expect(calls('/entries')).toHaveLength(1)
  })
})
