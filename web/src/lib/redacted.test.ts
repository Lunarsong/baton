// @vitest-environment jsdom
import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearCache, forgetOnClear, useApi } from '../api/useApi'
import type { FeedEvent } from '../api/types'
import { tellHearers } from './feed'
import { overRedacted, redactedUnder, redactedWithin, redactionsCounted, useOnRedaction, useRedactions } from './redacted'

const event = (type: string, seq = 1, object = 'x') => ({ seq, type, workspace: 'PA', at: 1, object }) as unknown as FeedEvent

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

describe('a redaction told of twice is read for once (ui_redaction_once)', () => {
  const feed = (...ids: string[]) => act(async () => tellHearers(ids.map((id, i) => event('redaction.applied', i + 1, id))))
  const count = (n: number, last: string) => act(async () => redactionsCounted(n, last))

  it('whichever of the feed and the counts tells first', async () => {
    const p = await page()
    await count(3, 'rd_03')
    await feed('rd_04')
    await count(4, 'rd_04')
    expect(p.read()).toBe(1)
    await count(5, 'rd_05')
    await feed('rd_05')
    expect(p.read()).toBe(2)
    await p.leave()
  })

  it('and reads for another made between them, one the feed did not bring', async () => {
    const p = await page()
    await count(3, 'rd_03')
    // rd_04 is of another workspace: only the counts tell of it, with rd_05.
    await feed('rd_05')
    await count(5, 'rd_05')
    expect(p.read()).toBe(2)
    // rd_06 is counted while rd_07, which the feed brought, is not yet.
    await feed('rd_07')
    await count(6, 'rd_06')
    expect(p.read()).toBe(4)
    await count(7, 'rd_07')
    expect(p.read()).toBe(4)
    await p.leave()
  })

  it('and reads for one the first counts held already, which the page may have been read before', async () => {
    const p = await page()
    await count(3, 'rd_03')
    await feed('rd_03')
    expect(p.read()).toBe(1)
    // It is not taken for the next one, which the feed does not bring.
    await count(4, 'rd_04')
    expect(p.read()).toBe(2)
    await p.leave()
  })
})

describe('what is read again goes four at a time (ui_redaction_few)', () => {
  it('and each read is made once the one before it answers', async () => {
    let now = 0
    let most = 0
    const answer: (() => void)[] = []
    const slow = vi.fn(async () => {
      most = Math.max(most, ++now)
      await new Promise<void>((ok) => answer.push(ok))
      now--
    })
    function Page() {
      for (const k of ['a', 'b', 'c', 'd', 'e', 'f', 'g']) useApi(k, slow)
      return null
    }
    const root = createRoot(document.createElement('div'))
    await act(async () => root.render(createElement(Page)))
    await act(async () => answer.splice(0).forEach((ok) => ok()))
    most = 0
    await act(async () => tellHearers([event('redaction.applied')]))
    while (answer.length) await act(async () => answer.splice(0).forEach((ok) => ok()))
    expect([slow.mock.calls.length, most]).toEqual([14, 4])
    await act(async () => root.unmount())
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

describe('a draft of lists that is open as its text is redacted (ui_redacted_editor)', () => {
  const gone = 'redacted by lead, 1 Dec: a token'
  const was = { rows: [{ name: 'pay', hint: 'Marblewren pays.' }, { name: 'Marblewren pays.', hint: 'Once.' }] }
  const now = { rows: [{ name: 'pay', hint: gone }, { name: 'Marblewren pays.', hint: 'Once.' }] }
  it('takes the text as redacted where its row is by now, and in no other member', () => {
    const draft = { rows: [{ name: 'new', hint: 'Mine.' }, was.rows[1]!, { name: 'pay', hint: 'Marblewren pays.' }] }
    expect(redactedWithin(was, now, draft)).toEqual({ draft: { rows: [{ name: 'new', hint: 'Mine.' }, was.rows[1], { name: 'pay', hint: gone }] }, told: false })
  })
  it('keeps what was typed over it, and says so; a row taken out says nothing', () => {
    const typed = { rows: [{ name: 'pay', hint: 'Marblewren pays by post.' }, was.rows[1]!] }
    expect(redactedWithin(was, now, typed)).toEqual({ draft: typed, told: true })
    expect(redactedWithin(was, now, { rows: [was.rows[1]!] })).toEqual({ draft: { rows: [was.rows[1]] }, told: false })
  })
})

describe('a save over a text shown as redacted (ui_over_redacted)', () => {
  it('says so once its editor holds the marker, and nothing while it holds the words', () => {
    const marker = 'redacted by lead, 30 Dec: a name'
    expect(overRedacted('The key is Marblewren.', undefined, false)).toEqual({})
    expect(overRedacted('The key is Marblewren.', marker)).toEqual({ over_redacted: true })
    expect(overRedacted([{ ref: { url: marker } }])).toEqual({ over_redacted: true })
    expect(overRedacted(`${marker}${' and more'.repeat(20)}`), 'longer than a marker is').toEqual({})
  })
})
