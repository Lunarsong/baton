// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { sessionOver } from '../lib/heldSend'
import { api, ApiError, setCSRFToken, setUnauthenticatedHandler } from './client'
import { uploadAttachment, uploadPath } from './upload'

// A stand-in XMLHttpRequest that records what it was given and answers as
// each test says.
interface Sent {
  method: string
  url: string
  headers: Record<string, string>
  body: FormData
}
let sent: Sent[] = []
let answers: { status: number; body: unknown }[] = []
// held, when set, keeps each answer until the test sends it.
let held: (() => void)[] | undefined

class FakeXHR {
  upload = { onprogress: null as null | ((e: { lengthComputable: boolean; loaded: number; total: number }) => void), onload: null as null | (() => void) }
  status = 0
  statusText = ''
  responseText = ''
  withCredentials = false
  onload: null | (() => void) = null
  onerror: null | (() => void) = null
  ontimeout: null | (() => void) = null
  onabort: null | (() => void) = null
  private s: Partial<Sent> = { headers: {} }
  open(method: string, url: string) {
    this.s.method = method
    this.s.url = url
  }
  setRequestHeader(k: string, v: string) {
    this.s.headers![k] = v
  }
  abort() {
    queueMicrotask(() => this.onabort?.())
  }
  send(body: FormData) {
    this.s.body = body
    sent.push(this.s as Sent)
    const a = answers.shift() ?? { status: 201, body: {} }
    const answer = (f: () => void) => (held ? held.push(f) : queueMicrotask(f))
    answer(() => {
      this.upload.onprogress?.({ lengthComputable: true, loaded: 50, total: 100 })
      this.upload.onprogress?.({ lengthComputable: true, loaded: 100, total: 100 })
      this.status = a.status
      this.statusText = String(a.status)
      this.responseText = typeof a.body === 'string' ? a.body : JSON.stringify(a.body)
      this.onload?.()
    })
  }
}

const ack = { attachment: { id: 'at_7K2F', sha256: '9f86d081884c', size: 4, state: 'pending' }, event_seq: 12 }

beforeEach(() => {
  sent = []
  answers = []
  held = undefined
  vi.stubGlobal('XMLHttpRequest', FakeXHR)
})
afterEach(() => {
  vi.unstubAllGlobals()
  setCSRFToken('')
  setUnauthenticatedHandler(() => {})
})

function file() {
  return new Blob([new Uint8Array([137, 80, 78, 71])], { type: 'image/png' })
}

describe('uploadAttachment', () => {
  it('posts the parts in order to the ticket on the page’s origin, with the UI’s headers', async () => {
    setCSRFToken('csrf-abc')
    answers.push({ status: 201, body: ack })
    const out = await uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'Screenshot 10:41.png', entry: 'e_1', meta: { revision: '9c41e7a' } })
    expect(out.attachment.id).toBe('at_7K2F')
    expect(sent[0].method).toBe('POST')
    expect(sent[0].url).toBe('/v1/tickets/PA-9/attachments')
    expect(sent[0].headers['Baton-Client']).toBe('web')
    expect(sent[0].headers['X-CSRF-Token']).toBe('csrf-abc')
    expect([...sent[0].body.keys()]).toEqual(['entry', 'meta', 'file'])
    expect(JSON.parse(String(sent[0].body.get('meta')))).toEqual({ revision: '9c41e7a' })
    expect((sent[0].body.get('file') as File).name).toBe('Screenshot 10:41.png')
  })

  it('reports progress, then that every byte is sent', async () => {
    answers.push({ status: 201, body: ack })
    const seen: number[] = []
    let checking = false
    await uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png', onProgress: (s, t) => seen.push(s / t), onSent: () => (checking = true) })
    expect(seen).toEqual([0.5, 1])
    expect(checking).toBe(true)
  })

  it('throws the refusal as an ApiError with the server’s words', async () => {
    answers.push({ status: 422, body: { type: 'x', title: 'Refused', status: 422, code: 'redaction_lint', detail: 'Its metadata holds a home-directory path.', fix: 'Save it without its metadata.' } })
    const e = await uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png' }).catch((x) => x)
    expect(e).toBeInstanceOf(ApiError)
    expect((e as ApiError).code).toBe('redaction_lint')
    expect((e as ApiError).problem.fix).toBe('Save it without its metadata.')
  })

  it('opens the sign-in page on a 401', async () => {
    answers.push({ status: 401, body: { type: 'x', title: 'Unauthenticated', status: 401, code: 'unauthenticated', detail: 'Sign in.', fix: '' } })
    let opened = false
    setUnauthenticatedHandler(() => (opened = true))
    await uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png' }).catch(() => undefined)
    expect(opened).toBe(true)
  })

  it('is not sent again as someone else who signed in on this browser (ui_same_person)', async () => {
    setCSRFToken('csrf-old', 'lead')
    const get = vi.spyOn(api, 'GET').mockResolvedValue({ data: { csrf_token: 'csrf-new', person: { handle: 'ines' } }, response: new Response() } as never)
    answers.push({ status: 403, body: { type: 'x', title: 'Forbidden', status: 403, code: 'csrf_failed', detail: 'No.', fix: '' } }, { status: 201, body: ack })
    let over = ''
    setUnauthenticatedHandler((p) => (over = p.code))
    await expect(uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png' })).rejects.toBeInstanceOf(ApiError)
    get.mockRestore()
    expect(sent).toHaveLength(1)
    expect(over).toBe('session_ended')
  })

  it('that waited its turn past its session never goes in the next one', async () => {
    held = []
    const file = () => ({ ticket: 'PA-9', file: new Blob(['x']), filename: 'a.txt' })
    const first = [uploadAttachment(file()), uploadAttachment(file())]
    const third = uploadAttachment(file()).catch((e) => e)
    await new Promise((r) => setTimeout(r, 0))
    sessionOver()
    setCSRFToken('csrf-new', 'ines')
    answers.push({ status: 201, body: ack }, { status: 201, body: ack })
    held.splice(0).forEach((go) => go())
    await Promise.all(first)
    expect(await third).toBeInstanceOf(ApiError)
    expect(sent).toHaveLength(2)
  })

  it('in flight as someone else signs in here, its form hears nothing: what would follow it is not theirs', async () => {
    held = []
    setCSRFToken('csrf-old', 'lead')
    let heard = false
    void uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png' }).finally(() => (heard = true))
    await new Promise((r) => setTimeout(r, 0))
    setCSRFToken('csrf-new', 'ines')
    answers.push({ status: 201, body: ack }, { status: 201, body: ack })
    held.splice(0).forEach((go) => go())
    await new Promise((r) => setTimeout(r, 0))
    expect(heard).toBe(false)
    // Its turn is free again.
    held = undefined
    await expect(uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png' })).resolves.toEqual(ack)
  })

  it('stops with an AbortError when cancelled before it is sent', async () => {
    const c = new AbortController()
    c.abort()
    const e = await uploadAttachment({ ticket: 'PA-9', file: file(), filename: 'a.png', signal: c.signal }).catch((x) => x)
    expect((e as DOMException).name).toBe('AbortError')
    expect(sent).toHaveLength(0)
  })

  it('sends two at once, as the server takes from one person; a third waits its turn, and a cancelled one passes it on', async () => {
    held = []
    const file = () => ({ ticket: 'PA-9', file: new Blob(['x']), filename: 'a.txt' })
    const cancel = new AbortController()
    const first = uploadAttachment(file())
    const second = uploadAttachment(file())
    const third = uploadAttachment({ ...file(), signal: cancel.signal })
    const fourth = uploadAttachment(file())
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toHaveLength(2)
    cancel.abort()
    held.shift()!()
    await expect(first).resolves.toBeDefined()
    await expect(third).rejects.toMatchObject({ name: 'AbortError' })
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toHaveLength(3)
    held.shift()!()
    held.shift()!()
    await expect(second).resolves.toBeDefined()
    await expect(fourth).resolves.toBeDefined()
  })

  it('names the ticket in the path, escaped', () => {
    expect(uploadPath('PA-9')).toBe('/v1/tickets/PA-9/attachments')
  })
})
