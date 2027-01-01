// @vitest-environment jsdom
// Server admin on the old text of redactions in the database's files
// (BAT-32): one quiet line while there is nothing to do, and a notice with
// how many wait, why, and what to do about it while somebody has to. Only a
// count of 0 says that none is left.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import type { components } from '../api/schema'
import { clearCache } from '../api/useApi'
import { dayClock } from '../lib/format'
import { ToastProvider } from '../ui/Toast'
import { ServerAdminPage } from './ServerAdmin'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
vi.mock('../session', () => {
  const me = { person: { handle: 'lead', operator: true }, memberships: [] }
  return { useMe: () => me, useSession: () => ({ me, isAdmin: () => false, membership: () => undefined }) }
})

type Figures = components['schemas']['DatabaseFigures']
let database: Figures
let reads = 0
let stopped = false
let host: HTMLElement
let root: ReturnType<typeof createRoot>

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  clearCache()
  reads = 0
  stopped = false
  // The page's other reads never answer: this is about the one.
  vi.spyOn(api, 'GET').mockImplementation(((path: string) => {
    if (path !== '/v1/admin/storage') return new Promise(() => {})
    reads++
    if (stopped) return Promise.reject(new TypeError('Failed to fetch'))
    const store = { kind: 'disk', free_bytes: 182e9, min_free_bytes: 5e9, stored_bytes: 0 }
    return Promise.resolve({ data: { store, database, workspaces: [], total: 0 }, response: new Response(null, { status: 200 }) })
  }) as never)
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  vi.restoreAllMocks()
  vi.useRealTimers()
})
async function draw(d: Figures) {
  database = d
  await act(async () =>
    root.render(
      <MemoryRouter initialEntries={['/admin']}>
        <ToastProvider>
          <ServerAdminPage />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
}
const line = () => host.querySelector('[data-testid="database-line"]')?.textContent
const notice = () => host.querySelector('[data-testid="database-owed"]')
const words = () => [...(notice()?.querySelectorAll('p') ?? [])].map((p) => p.textContent)
const command = () => host.querySelector('[data-testid="clear-command"]')?.textContent

describe('Server admin on the old text of redactions', () => {
  it.each<[string, Figures, string]>([
    ['none waits', { old_text: 'soon', size_bytes: 318e6, not_cleared: 0 }, 'Database 318 MB · no old text of redactions left in its file'],
    ['two wait for the clear that comes by itself', { old_text: 'soon', size_bytes: 318e6, not_cleared: 2 }, 'Database 318 MB · the old text of 2 redactions leaves its file on its own, usually within a minute'],
    ['edited lint rules’ old text waits', { old_text: 'soon', size_bytes: 318e6, not_cleared: 1, rule_edits: 1 }, 'Database 318 MB · the old text of edited lint rules or allowed texts leaves its file on its own, usually within a minute'],
    ['none waits, and the next has to be cleared by hand', { old_text: 'by_hand', size_bytes: 700e6, not_cleared: 0 }, 'Database 700 MB · no old text of redactions left in its file · too large to clear the next while people work'],
    ['none waits, and there is no room for the next', { old_text: 'no_space', size_bytes: 318e6, not_cleared: 0 }, 'Database 318 MB · no old text of redactions left in its file · too little room on the disk to clear the next'],
    ['none waits, and the last try failed', { old_text: 'failing', failing_since: 1, size_bytes: 318e6, not_cleared: 0 }, 'Database 318 MB · no old text of redactions left in its file · clearing it failed when it was last tried'],
    ['PostgreSQL, where Baton cannot tell', { old_text: 'server' }, 'PostgreSQL’s own files may keep redacted text for a time that Baton can’t see; Baton’s README says how to shorten it, under Security notes'],
  ])('one quiet line: %s', async (_, d, want) => {
    await draw(d)
    expect(line()).toBe(want)
    expect(notice()).toBeNull()
    expect(command()).toBeUndefined()
  })

  it('too large to clear beside people: how many, why, and the command to copy', async () => {
    await draw({ old_text: 'by_hand', size_bytes: 700e6, not_cleared: 1, command: 'baton redaction clear --data /srv/baton' })
    expect(words()).toEqual([
      'The old text of 1 redaction is still in the database file',
      'The file, 700 MB, is too large to clear while people work. Stop the server, run this on its computer, and start the server again.',
    ])
    expect(command()).toBe('baton redaction clear --data /srv/baton')
    expect(notice()!.querySelector('button')!.getAttribute('aria-label')).toBe('Copy command to clear it')
    expect(line()).toBeUndefined()
  })

  it('too large, after an edit of a lint rule: what is still there', async () => {
    await draw({ old_text: 'by_hand', size_bytes: 700e6, not_cleared: 1, rule_edits: 1, command: 'baton redaction clear --data /srv/baton' })
    expect(words().slice(0, 2)).toEqual(['The old text of edited lint rules or allowed texts is still in the database file', 'Baton can’t tell whether it held redacted words: if it didn’t, this can wait.'])
  })

  it('too large and too little room: the room comes first', async () => {
    await draw({ old_text: 'by_hand', size_bytes: 700e6, not_cleared: 3, command: 'baton redaction clear --data /srv/baton', need_bytes: 1.4e9, free_bytes: 0.9e9, folder: '/srv/baton' })
    expect(words()).toEqual([
      'The old text of 3 redactions is still in the database file',
      'The file, 700 MB, is too large to clear while people work. First make room: clearing it needs 1.4 GB free on the disk that holds /srv/baton, 500 MB more than there is.',
      'Then stop the server, run this on its computer, and start the server again.',
    ])
    expect(command()).toBe('baton redaction clear --data /srv/baton')
  })

  it('too little room: how much and where, and no command', async () => {
    await draw({ old_text: 'no_space', size_bytes: 318e6, not_cleared: 2, need_bytes: 636e6, free_bytes: 0, folder: '/srv/baton' })
    expect(words()).toEqual([
      'The old text of 2 redactions is still in the database file',
      'Clearing it needs 636 MB free on the disk that holds /srv/baton, 636 MB more than there is. Make room, and Baton clears it on its own about a minute later.',
    ])
    expect(command()).toBeUndefined()
  })

  it('failing: since when, that Baton goes on, where the reason is, and the command', async () => {
    const since = new Date()
    since.setHours(0, 2, 0, 0)
    await draw({ old_text: 'failing', failing_since: since.getTime(), size_bytes: 318e6, not_cleared: 2, command: 'baton redaction clear --data /srv/baton' })
    expect(words()).toEqual([
      'The old text of 2 redactions is still in the database file',
      `Clearing it has failed since ${dayClock(since.getTime(), Date.now())}. Baton goes on trying on its own, and the server’s log says why it fails.`,
      'To clear it now, stop the server, run this on its computer, and start the server again.',
    ])
    expect(command()).toBe('baton redaction clear --data /srv/baton')
  })

  it('keeps the command in sight while the server is stopped to run it, and says when none is left once it is back', async () => {
    await draw({ old_text: 'by_hand', size_bytes: 700e6, not_cleared: 1, command: 'baton redaction clear --data /srv/baton' })
    stopped = true
    const before = reads
    await act(async () => void (await vi.advanceTimersByTimeAsync(30_000)))
    expect(reads).toBeGreaterThan(before)
    expect(command()).toBe('baton redaction clear --data /srv/baton')
    stopped = false
    database = { old_text: 'by_hand', size_bytes: 690e6, not_cleared: 0 }
    await act(async () => void (await vi.advanceTimersByTimeAsync(15_000)))
    expect(notice()).toBeNull()
    expect(line()).toContain('no old text of redactions left')
  })

  it('reads again while some wait, so that it says when none is left, and then no more', async () => {
    await draw({ old_text: 'soon', size_bytes: 318e6, not_cleared: 1 })
    expect(line()).toContain('1 redaction leaves')
    database = { old_text: 'soon', size_bytes: 318e6, not_cleared: 0 }
    const before = reads
    await act(async () => void (await vi.advanceTimersByTimeAsync(15_000)))
    expect(reads).toBe(before + 1)
    expect(line()).toContain('no old text of redactions left')
    await act(async () => void (await vi.advanceTimersByTimeAsync(60_000)))
    expect(reads).toBe(before + 1)
  })
})
