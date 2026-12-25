// Pictures and files for slice 4's specs (76 to 83, 110 to 112), made at
// test time by B3's tools/demofiles (receipts, screenshots, a log with a
// home path, a PNG whose text chunk holds one, a photo with a location), so
// no fixture is committed and every picture's pixels differ.
import { execFile } from 'node:child_process'
import { mkdtempSync, readFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'
import type { Page } from '@playwright/test'
import { want, type BearerClient, type UploadFile, type WebClient } from './api'
import { repoDir } from './env'

const run = promisify(execFile)
let made: Promise<string> | undefined

/** The demo's files, written once per worker. */
export function demoDir(): Promise<string> {
  made ??= (async () => {
    const dir = mkdtempSync(join(process.env.BATON_E2E_FILES ?? tmpdir(), 'pictures-'))
    await run('go', ['run', './tools/demofiles', '--out', dir], { cwd: repoDir })
    return dir
  })()
  return made
}

const TYPES: Record<string, string> = { png: 'image/png', jpg: 'image/jpeg', log: 'text/plain', gz: 'application/gzip' }

/** One of the demo's files, as an upload takes it. */
export async function demoFile(name: string, as = name): Promise<UploadFile> {
  const bytes = readFileSync(join(await demoDir(), name))
  return { name: as.replace(/^.*\//, ''), bytes, type: TYPES[name.replace(/^.*\./, '')] ?? 'application/octet-stream' }
}

/** Uploads a demo file to a ticket; the attachment's id. */
export async function attach(c: WebClient | BearerClient, ticket: string, name: string, as?: string, form?: { meta?: Record<string, string>; entry?: string }): Promise<string> {
  return want(await c.upload(ticket, await demoFile(name, as), form), 201, `attachment.upload ${name}`).attachment.id
}

/** Waits until an attachment's thumbnail is made: its state is ready. */
export async function ready(c: WebClient | BearerClient, ticket: string, id: string): Promise<void> {
  for (let i = 0; i < 100; i++) {
    const a = want(await c.call('GET', `/v1/tickets/${ticket}/attachments/${id}`), 200, 'attachment.get').attachment
    if (a.state === 'ready') return
    await new Promise((r) => setTimeout(r, 100))
  }
  throw new Error(`${id}'s thumbnail was not made in 10 s`)
}

/**
 * Pastes a file into an element as a browser does: a paste event whose
 * clipboard holds the file (and no text), dispatched on the element.
 */
export async function pasteFile(page: Page, selector: string, file: UploadFile): Promise<void> {
  await page.locator(selector).first().evaluate(
    (el, f) => {
      const bytes = Uint8Array.from(atob(f.b64), (c) => c.charCodeAt(0))
      const dt = new DataTransfer()
      dt.items.add(new File([bytes], f.name, { type: f.type }))
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
    },
    { b64: Buffer.from(file.bytes).toString('base64'), name: file.name, type: file.type ?? 'image/png' },
  )
}
