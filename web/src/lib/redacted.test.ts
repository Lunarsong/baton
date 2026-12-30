// @vitest-environment jsdom
import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearCache, forgetOnClear, useApi } from '../api/useApi'
import type { FeedEvent } from '../api/types'
import { tellHearers } from './feed'
import { redactedUnder, redactionsCounted, useOnRedaction, useRedactions } from './redacted'

const event = (type: string, seq = 1) => ({ seq, type, workspace: 'PA', at: 1, object: 'x' }) as unknown as FeedEvent

/** A page with one read of the cache and one it keeps itself; how often each was read. */
async function page() {
  const cached = vi.fn(async () => 'words')
  const own = vi.fn()
  const again = vi.fn()
  function Page() {
    useApi('a.page', cached)
    const n = useRedactions()
    useOnRedaction(again)
    own(n)
    return null
  }
  const root = createRoot(document.createElement('div'))
  await act(async () => root.render(createElement(Page)))
  const start = cached.mock.calls.length
  return { read: () => cached.mock.calls.length - start, again: () => again.mock.calls.length, leave: () => act(async () => root.unmount()) }
}

afterEach(() => clearCache())

describe('a redaction reaches the page (ui_redaction_counted, ui_redaction_heard)', () => {
  it('reads the page again when the counts say one more, never for the first number, the same one or a lower one', async () => {
    const p = await page()
    const say = (n: number | undefined) => act(async () => redactionsCounted(n))
    await say(4)
    await say(4)
    expect([p.read(), p.again()]).toEqual([0, 0])
    await say(5)
    expect([p.read(), p.again()]).toEqual([1, 1])
    // A workspace was archived, then another redaction was made.
    await say(2)
    await say(2)
    expect(p.read()).toBe(1)
    await say(3)
    expect([p.read(), p.again()]).toEqual([2, 2])
    // An older server says none; none is 0.
    await say(undefined)
    expect(p.read()).toBe(2)
    await say(1)
    expect(p.read()).toBe(3)
    await p.leave()
  })

  it('starts from nothing for the next account', async () => {
    await act(async () => redactionsCounted(1))
    clearCache()
    const p = await page()
    await act(async () => redactionsCounted(7))
    expect(p.read()).toBe(0)
    await act(async () => redactionsCounted(8))
    expect(p.read()).toBe(1)
    await p.leave()
  })

  it("reads the page again at once when a page's feed brings one, and for no other event", async () => {
    const p = await page()
    await act(async () => tellHearers([event('entry.appended')]))
    expect(p.read()).toBe(0)
    await act(async () => tellHearers([event('entry.appended'), event('redaction.applied', 2)]))
    expect([p.read(), p.again()]).toEqual([1, 1])
    await p.leave()
  })

  it('forgets what is kept outside the cache, but not what was typed', async () => {
    const kept = vi.fn()
    const typed = vi.fn()
    forgetOnClear(kept)
    forgetOnClear(typed, true)
    await act(async () => tellHearers([event('redaction.applied')]))
    expect([kept.mock.calls.length, typed.mock.calls.length]).toEqual([1, 0])
    clearCache()
    expect([kept.mock.calls.length, typed.mock.calls.length]).toEqual([2, 1])
  })
})

describe('an editor that is open as its text is redacted (ui_redacted_editor)', () => {
  const was = { goal: 'The key is Marblewren.', notes: 'See Marblewren.', status: 'Open.' }
  const now = { goal: 'redacted by lead', notes: 'redacted by lead', status: 'Open.' }

  it('lets go of what nobody typed over, keeps what was typed, and tells of it only where it began from words taken out', () => {
    expect(redactedUnder(was, now, was)).toEqual({ draft: now, told: false })
    expect(redactedUnder(was, now, { ...was, status: 'Done.' })).toEqual({ draft: { ...now, status: 'Done.' }, told: false })
    expect(redactedUnder(was, now, { ...was, goal: 'The key is Marblewren, once.' })).toEqual({ draft: { ...now, goal: 'The key is Marblewren, once.' }, told: true })
  })
})
