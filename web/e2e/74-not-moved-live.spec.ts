// Playwright test 74 (slice 2d plan, section 6; R106, R175, R183's FC5): a
// Not moved notice that appears live follows R175. While the pointer is on
// the timeline, the agent's entry that flags the ticket waits behind "n new
// entries", and so do the notice under the header and the header's mark:
// nothing moves under the pointer. Show brings them in together. With the
// pointer and the focus away, the next flag shows at once with its entry.
import { agentOn, want } from './support/api'
import { claimAndRelease, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket } from './support/ticket'

test('a Not moved notice that appears live waits with the new entries while the pointer is on the timeline @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const ticket = await newTicket(lead.web, 'Not moved: live', { goal: 'Nothing moves under the reader.' })
  // impl-1 has held the claim and handed off, its release moving the ticket
  // back to Ready (BAT-D50 B), so its note there is work (R386).
  await claimAndRelease(impl.session, ticket)
  await append(lead.web, ticket, { type: 'note', body: 'The lead’s note, which the pointer rests on.' })
  await openTicket(page, ticket)
  const entries = page.locator('[data-entry]')
  const leads = page.locator('[data-entry]', { hasText: 'The lead’s note' })
  await expect(entries).toHaveCount(2)
  await expect(page.getByTestId('ticket-not-moved-notice')).toHaveCount(0)

  // The pointer on the timeline: impl-1's note flags the ticket. It no
  // longer holds the claim, so the note is also work without a claim.
  await leads.hover()
  const at = (await leads.boundingBox())!.y
  await append(impl.session, ticket, { type: 'note', body: 'Drafted the wording.' })
  await expect(page.getByTestId('new-entries')).toHaveText('1 new entry: show')
  await expect.poll(async () => want(await lead.web.call('GET', `/v1/tickets/${ticket}`, undefined, { view: 'current' }), 200, 'ticket.get').current.flags?.behind?.reasons).toEqual(['working_unmoved', 'working_unheld'])
  // The header has read the flag by the time the pill shows; give a late read its moment.
  await page.waitForTimeout(500)
  await expect(page.getByTestId('ticket-not-moved-notice')).toHaveCount(0)
  await expect(page.getByTestId('ticket-not-moved')).toHaveCount(0)
  expect((await leads.boundingBox())!.y, 'the entry under the pointer has not moved').toBe(at)

  // Show brings the entry and the notice in together.
  await page.getByTestId('new-entries').click()
  await expect(entries).toHaveCount(3)
  await expect(page.getByTestId('ticket-not-moved-notice')).toContainText("Not moved: an agent worked on this but hasn't moved it; worked on without a claim. The newest change is impl-1's.")
  await expect(page.getByTestId('ticket-not-moved')).toBeVisible()
  // Across the page under the header, as ticket-2d.html draws it, not in the title's column alone.
  const head = (await page.getByTestId('ticket-head').boundingBox())!
  const notice = (await page.getByTestId('ticket-not-moved-notice').boundingBox())!
  expect(Math.abs(notice.width - head.width), 'the notice is as wide as the header').toBeLessThan(2)

  // A move clears it; with the pointer and the focus away, the next flag shows at once with its entry.
  want(await move(lead.web, ticket, 'in-progress', {}), 200, `${ticket} to in-progress`)
  await expect(page.getByTestId('ticket-not-moved-notice')).toHaveCount(0)
  await page.mouse.move(0, 0)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await claimAndRelease(impl.session, ticket)
  await append(impl.session, ticket, { type: 'note', body: 'Wrote the second draft.' })
  await expect(page.getByTestId('ticket-not-moved-notice')).toContainText("Not moved: an agent worked on this but hasn't moved it; worked on without a claim. The newest change is impl-1's.")
  await expect(page.locator('[data-entry]', { hasText: 'Wrote the second draft.' })).toHaveCount(1)
  await expect(page.getByTestId('new-entries')).toHaveCount(0)
})
