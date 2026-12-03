// The asker's Reply to an answer (R268), from You asked or under the answer
// on the ticket: the composer opens as a note holding "@<answerer> ", the
// cursor after it. Posted, the note shows on the ticket naming the
// answerer, the question stays answered by them, You asked's count drops
// by one, and the answerer's wait (event.list, addressed_to=me, as baton
// wait reads it) wakes for the note through the mention.
import type { Page } from '@playwright/test'
import { want, type BearerClient, type WebClient } from './api'
import { expect } from './fixtures'
import { counts } from './needs'

/** Where a wait of this client's would start: the head of what is addressed to it. */
export async function waitCursor(c: BearerClient): Promise<string> {
  let after: string | undefined
  for (;;) {
    // An empty page is held open for wait's seconds (60 unless sent).
    const r = want(await c.call('GET', '/v1/events', undefined, { addressed_to: 'me', after, limit: 200, wait: 1 }), 200, 'event.list')
    after = r.next_after
    if (!r.has_more) return after ?? ''
  }
}

/** The composer Reply opened on ticket t: titled for the answerer, a note holding "@<answerer> ", focused, the cursor after it and no member list open. */
export async function opensAsNote(page: Page, answerer: string, t: string) {
  const composer = page.getByRole('dialog')
  await expect(composer.getByRole('heading', { level: 2 })).toHaveText(`Reply to ${answerer} on ${t}`)
  await expect(composer.getByLabel('Type')).toHaveValue('note')
  const text = composer.locator('textarea[name=body]')
  await expect(text).toHaveValue(`@${answerer} `)
  await expect(text).toBeFocused()
  const end = answerer.length + 2
  expect(await text.evaluate((t: HTMLTextAreaElement) => [t.selectionStart, t.selectionEnd])).toEqual([end, end])
  await expect(composer.getByRole('listbox')).toHaveCount(0)
  return composer
}

/** Types and posts the reply in the composer Reply opened, and checks what follows (R268). */
export async function postsReply(page: Page, lead: WebClient, answerer: { handle: string; session: BearerClient }, t: string, q: string, a: string) {
  const words = 'thanks. Did it include November’s too?'
  const before = (await counts(lead)).answers
  const cursor = await waitCursor(answerer.session)
  const composer = await opensAsNote(page, answerer.handle, t)
  // Typed where the cursor is: after the mention.
  await page.keyboard.type(words)
  await expect(composer.locator('textarea[name=body]')).toHaveValue(`@${answerer.handle} ${words}`)
  await composer.getByTestId('composer-add').click()
  await expect(composer).toBeHidden()
  // The answerer's wait wakes for the note, through the mention.
  const woke = want(await answerer.session.call('GET', '/v1/events', undefined, { addressed_to: 'me', after: cursor, wait: 5 }), 200, 'event.list').events as { type: string; object: string; why?: string; actor?: { handle?: string } }[]
  const note = woke.find((e) => e.type === 'entry.appended' && e.actor?.handle === 'lead')
  expect(note, `the answerer's wait read ${JSON.stringify(woke)}`).toBeDefined()
  expect(note!.why).toBe('a mention')
  const posted = want(await lead.call('GET', `/v1/tickets/${t}/entries/${note!.object}`), 200, 'entry.get').entry
  expect([posted.type, posted.body]).toEqual(['note', `@${answerer.handle} ${words}`])
  // On the ticket, naming the answerer.
  const shown = page.locator(`#entry-${note!.object}`)
  await expect(shown).toContainText(words)
  await expect(shown.locator(`a[href="/team?ws=PA&open=${answerer.handle}"]`)).toHaveCount(1)
  // The question still answered by the answerer's answer; You asked's count down by one.
  const question = want(await lead.call('GET', `/v1/tickets/${t}/entries/${q}`), 200, 'entry.get').entry
  expect([question.state, question.resolution?.entry]).toEqual(['answered', a])
  const answer = want(await lead.call('GET', `/v1/tickets/${t}/entries/${a}`), 200, 'entry.get').entry
  expect(answer.created?.by?.handle).toBe(answerer.handle)
  expect((await counts(lead)).answers).toBe(before - 1)
}
