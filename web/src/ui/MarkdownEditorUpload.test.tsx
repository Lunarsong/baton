// @vitest-environment jsdom
// Slice 4 (plan section 6; R52; ruling 32): a picture pasted into the shared
// editor uploads under its chip, and only once the server has stored it does
// its reference go in at the caret; a refusal says why and inserts nothing.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { uploadAttachment } from '../api/upload'
import { heldAt, pointHeld, useUploads, withoutHeld, type Upload, type Uploads } from '../lib/uploads'
import { MarkdownEditor } from './MarkdownEditor'

vi.mock('../api/upload', () => ({ uploadAttachment: vi.fn() }))
const upload = vi.mocked(uploadAttachment)

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const ID = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
let cleanup: (() => void)[] = []
beforeEach(() => {
  upload.mockReset()
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(initial: string, ticket: string | undefined) {
  function Harness() {
    const [v, setV] = useState(initial)
    const uploads = useUploads(ticket)
    return <MarkdownEditor label="New entry" testId="body" value={v} onChange={setV} uploader={ticket ? uploads : undefined} />
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Harness />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { host, area: () => host.querySelector('textarea')! }
}

function paste(el: HTMLTextAreaElement, file: File) {
  const e = new Event('paste', { bubbles: true, cancelable: true })
  Object.defineProperty(e, 'clipboardData', { value: { files: [file], getData: () => '' } })
  el.dispatchEvent(e)
}

const png = () => new File([new Uint8Array([137, 80, 78, 71])], 'image.png', { type: 'image/png' })
const settle = () => act(async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve()
})

describe('MarkdownEditor uploads (ui_paste_insert_only)', () => {
  it('inserts the reference at the caret only once the server has stored the picture', async () => {
    let resolve!: (v: unknown) => void
    upload.mockImplementation(() => new Promise((r) => (resolve = r)) as never)
    const { host, area } = mount('On a phone the code sits on its own line:\n', 'PA-9')
    const el = area()
    el.focus()
    el.setSelectionRange(el.value.length, el.value.length)
    await act(async () => paste(el, png()))
    await settle()
    expect(el.value).toBe('On a phone the code sits on its own line:\n')
    expect(host.textContent).toContain('Uploading to PA-9')
    await act(async () => resolve({ attachment: { id: ID, sha256: 'x', size: 4, state: 'ready' }, event_seq: 1 }))
    await settle()
    expect(el.value).toMatch(new RegExp(`^On a phone the code sits on its own line:\\n!\\[Screenshot \\d\\d:\\d\\d\\]\\(attachment:${ID}\\)$`))
    expect(upload.mock.calls[0][0].ticket).toBe('PA-9')
    expect(upload.mock.calls[0][0].filename).toMatch(/^Screenshot \d\d:\d\d\.png$/)
  })
  it('inserts nothing when the upload is refused, and says the rule and the fix', async () => {
    upload.mockRejectedValue(new ApiError({ type: 'x', title: 'Refused', status: 422, code: 'redaction_lint', detail: 'Its metadata holds a home-directory path.', fix: 'Save the picture without its metadata, then paste it.', retryable: false, matches: [{ rule: 'home-path' }] }))
    const { host, area } = mount('Typed.', 'PA-9')
    await act(async () => paste(area(), png()))
    await settle()
    expect(area().value).toBe('Typed.')
    expect(host.textContent).toContain('Not attached: its metadata holds a home-directory path.')
    expect(host.textContent).toContain('home-path')
    expect(host.textContent).toContain('Nothing was added to your text.')
  })
})

describe('MarkdownEditor without a ticket', () => {
  it('says to create the ticket first, and uploads nothing', async () => {
    const { host, area } = mount('Typed.', undefined)
    await act(async () => paste(area(), png()))
    expect(upload).not.toHaveBeenCalled()
    expect(area().value).toBe('Typed.')
    expect(host.textContent).toContain('Create the ticket, then paste images.')
  })
})

// BAT-64: New ticket's description holds a pasted picture in the browser
// until Create, its reference in the text at once and its picture in Preview.
describe('MarkdownEditor with a holding uploader', () => {
  function mountHeld() {
    const box: { up?: Uploads } = {}
    function Harness() {
      const [v, setV] = useState('Before. ')
      const uploads = useUploads(undefined, { hold: true })
      box.up = uploads
      return <MarkdownEditor label="Description" testId="body" value={v} onChange={setV} uploader={uploads} />
    }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<Harness />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    return { host, box, area: () => host.querySelector('textarea')! }
  }

  it('keeps the picture in the browser, its reference in the text and its picture in Preview, then sends it to the ticket made', async () => {
    const made = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:held-1')
    cleanup.push(() => made.mockRestore())
    const { host, box, area } = mountHeld()
    await act(async () => paste(area(), png()))
    await settle()
    expect(upload).not.toHaveBeenCalled()
    const held = /!\[Screenshot [^\]]*\]\(attachment:(at_0000000000[0-9A-HJKMNP-TV-Z]{16})\)/.exec(area().value)
    expect(held, area().value).not.toBeNull()
    const chip = host.querySelector('[data-testid="upload-chip"]')!
    expect(chip.getAttribute('data-state')).toBe('held')
    expect(chip.textContent).toContain('Kept in this browser until you create the ticket')
    act(() => ([...host.querySelectorAll<HTMLElement>('[role="tab"]')].find((t) => t.textContent === 'Preview')!).click())
    expect(host.querySelector(`[data-picture="${held![1]}"] img`)?.getAttribute('src')).toBe('blob:held-1')
    upload.mockResolvedValue({ attachment: { id: ID, state: 'ready' } } as never)
    let out: Upload[] = []
    await act(async () => {
      out = await box.up!.sendHeld('PA-9')
    })
    expect(upload).toHaveBeenCalledTimes(1)
    expect(upload.mock.calls[0][0].ticket).toBe('PA-9')
    expect(out.map((u) => [u.state, u.held, u.ack?.id])).toEqual([['stored', held![1], ID]])
  })

  it('names no ticket on the Image button before the ticket exists', () => {
    const { host } = mountHeld()
    expect(host.querySelector('[data-action="image"]')?.getAttribute('aria-label')).toBe('Image: attach a picture or a file, sent when you create the ticket')
  })

  it('Remove on a held picture takes its reference out of the text', async () => {
    const made = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:held-2')
    cleanup.push(() => made.mockRestore())
    const { host, area } = mountHeld()
    await act(async () => paste(area(), png()))
    await settle()
    expect(area().value).toMatch(/attachment:at_0000000000/)
    act(() => (host.querySelector<HTMLElement>('[data-testid="upload-chip"] button[aria-label^="Remove"]')!).click())
    expect(area().value).toBe('Before. ')
    expect(host.querySelector('[data-testid="upload-chip"]')).toBeNull()
  })
})

describe('pointHeld and withoutHeld', () => {
  const H1 = 'at_0000000000ABCDEFGHJKMNPQRS'
  const H2 = 'at_0000000000TVWXYZ0123456789'
  const text = `Steps:\n\n![Screenshot 10:41](attachment:${H1})\n\n![a \\] b](attachment:${H2}) and ![kept](attachment:${ID})`
  it('takes every held reference out for the create, and leaves a stored one', () => {
    expect(withoutHeld(text)).toBe(`Steps:\n\n\n\n and ![kept](attachment:${ID})`)
  })
  it('points a stored one at its attachment and takes a refused one out', () => {
    const A = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
    expect(pointHeld(text, new Map([[H1, A]]))).toBe(`Steps:\n\n![Screenshot 10:41](attachment:${A})\n\n and ![kept](attachment:${ID})`)
  })
  it('finds one held reference whole, or bare, by its local id', () => {
    const at = heldAt(text, H2)!
    expect(text.slice(at.from, at.to)).toBe(`![a \\] b](attachment:${H2})`)
    const bare = `see attachment:${H1} here`
    const b = heldAt(bare, H1)!
    expect(bare.slice(b.from, b.to)).toBe(`attachment:${H1}`)
    expect(heldAt(text, 'at_0000000000ZZZZZZZZZZZZZZZZ')).toBeUndefined()
  })
})
