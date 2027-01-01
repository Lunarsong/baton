// @vitest-environment jsdom
// Lint's one line on the old text of a workspace's redactions (BAT-323): how
// many are still in the database file, why, and who can do what, to an admin
// who may not see Server admin; nothing once none is left, nor on PostgreSQL.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import type { components } from '../api/schema'
import { clearCache } from '../api/useApi'
import { dayClock } from '../lib/format'
import { OldTextLine } from './OldText'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

type Old = components['schemas']['RedactionOldText']

let old: Old
let reads: number
let host: HTMLElement
let root: ReturnType<typeof createRoot>
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  clearCache()
  reads = 0
  vi.spyOn(api, 'GET').mockImplementation((() => {
    reads++
    return Promise.resolve({ data: { workspace: 'PA', stored_bytes: 0, quota_bytes: 1, as_of_seq: 1, old_text: old }, response: new Response(null, { status: 200 }) })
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
async function draw(o: Old, runsServer: boolean) {
  old = o
  await act(async () =>
    root.render(
      <MemoryRouter>
        <OldTextLine ws="PA" runsServer={runsServer} />
      </MemoryRouter>,
    ),
  )
  return host.textContent
}

describe('Lint on the old text of redactions', () => {
  const since = new Date(2026, 9, 1, 9, 5).getTime()
  it.each<[Old, string, string]>([
    [
      { state: 'soon', not_cleared: 1 },
      'The old text of 1 redaction is still in Baton’s database file: Baton clears it on its own, usually within a minute.',
      'The old text of 1 redaction is still in Baton’s database file: Baton clears it on its own, usually within a minute. Server admin says when none is left.',
    ],
    [
      { state: 'by_hand', not_cleared: 2 },
      'The old text of 2 redactions is still in Baton’s database file: too large to clear while people work. Ask a person who runs this server to clear it; Server admin shows them how.',
      'The old text of 2 redactions is still in Baton’s database file: too large to clear while people work. Stop the server and run the command that Server admin shows.',
    ],
    [
      { state: 'no_space', not_cleared: 2 },
      'The old text of 2 redactions is still in Baton’s database file: the disk has too little room to clear it. Ask a person who runs this server to make room; Baton then clears it on its own.',
      'The old text of 2 redactions is still in Baton’s database file: the disk has too little room to clear it. Make the room that Server admin names; Baton then clears it on its own.',
    ],
    [
      { state: 'failing', not_cleared: 2, failing_since: since },
      `The old text of 2 redactions is still in Baton’s database file: clearing it has failed since ${dayClock(since, Date.now())}. Baton goes on trying; a person who runs this server can clear it, and Server admin shows them how.`,
      `The old text of 2 redactions is still in Baton’s database file: clearing it has failed since ${dayClock(since, Date.now())}. Baton goes on trying; Server admin shows how to clear it yourself.`,
    ],
    [
      { state: 'soon', not_cleared: 1, rule_edits: 1 },
      'The old text of edited lint rules or allowed texts is still in Baton’s database file: Baton clears it on its own, usually within a minute.',
      'The old text of edited lint rules or allowed texts is still in Baton’s database file: Baton clears it on its own, usually within a minute. Server admin says when none is left.',
    ],
    [
      { state: 'soon', not_cleared: 2, rule_edits: 1 },
      'The old text of 1 redaction and edited lint rules or allowed texts is still in Baton’s database file: Baton clears it on its own, usually within a minute.',
      'The old text of 1 redaction and edited lint rules or allowed texts is still in Baton’s database file: Baton clears it on its own, usually within a minute. Server admin says when none is left.',
    ],
    [
      { state: 'by_hand', not_cleared: 1, rule_edits: 1 },
      'The old text of edited lint rules or allowed texts is still in Baton’s database file: too large to clear while people work. Ask a person who runs this server to clear it; Server admin shows them how. Baton can’t tell whether it held redacted words: if it didn’t, this can wait.',
      'The old text of edited lint rules or allowed texts is still in Baton’s database file: too large to clear while people work. Stop the server and run the command that Server admin shows. Baton can’t tell whether it held redacted words: if it didn’t, this can wait.',
    ],
    [{ state: 'soon', not_cleared: 0 }, '', ''],
    [{ state: 'by_hand', not_cleared: 0 }, '', ''],
    [{ state: 'server' }, '', ''],
  ])('%o', async (o, admin, operator) => {
    expect(await draw(o, false)).toBe(admin)
    expect(host.querySelector('a')).toBeNull()
    expect(await draw(o, true)).toBe(operator)
    expect(host.querySelector('a')?.getAttribute('href') ?? '').toBe(operator && '/admin#workspaces')
  })

  it('reads again while some wait, goes once none does, and then reads no more', async () => {
    expect(await draw({ state: 'soon', not_cleared: 1 }, false)).toContain('1 redaction')
    old = { state: 'soon', not_cleared: 0 }
    const before = reads
    await act(async () => void (await vi.advanceTimersByTimeAsync(15_000)))
    expect(reads).toBe(before + 1)
    expect(host.textContent).toBe('')
    await act(async () => void (await vi.advanceTimersByTimeAsync(60_000)))
    expect(reads).toBe(before + 1)
  })
})
