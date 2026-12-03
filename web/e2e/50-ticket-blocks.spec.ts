// Playwright test 50 (slice 2c plan, sections 5, 6 and 7; C4; DC-G3, DC-G4,
// R146; R65; ticket-2c.html): the ticket's blocks at their caps. Waits show
// four one-line rows and a count that opens the rest in place, each row
// opening to its whole words; Items show as many whole items as fit six
// lines, then "n more"; the links line holds the parent, children, what it
// blocks and its links. The description's marks are drawn unlike a check
// box, with a line saying they are text. The composers add a wait, an item
// and a link; a wait that would close a loop is refused with its path, and
// nothing is stored.
import { agentOn, want } from './support/api'
import { headSeq } from './support/decision'
import { expect, test } from './support/fixtures'
import { addItem, addLink, addWait, goalTicket } from './support/needs'
import { editSummary, openTicket, scrollsSideways } from './support/ticket'

const onPhone = () => test.info().project.name === 'phone'

test('Waits, Items and the links line at their caps, each within its lines', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const t = await goalTicket(lead.web, 'Blocks: a ticket with every block at its cap')
  await editSummary(lead.web, t, { notes: 'Before it ships:\n\n- [x] Read the terms page on gift cards\n- [ ] Ask support which carts were refused' })
  // Six waits: four rows, then a count naming the two it leaves out.
  for (let i = 0; i < 4; i++) await addWait(lead.web, t, { kind: 'ticket', target: await goalTicket(lead.web, `Blocks: a ticket it waits on, ${i + 1}`) })
  await addWait(impl.session, t, { kind: 'actor', target: 'lead', reason: 'confirm the rounding rule for the cap' })
  await addWait(lead.web, t, { kind: 'role', target: 'reviewer', reason: 'name the cap in the terms page' })
  // Eight items, four of them with what done means.
  for (let i = 0; i < 8; i++) await addItem(lead.web, t, { text: `Item ${i + 1}: a step of the work`, owner: i % 2 ? 'impl-1' : 'lead', ...(i < 4 ? { done_when: `the check for step ${i + 1} passes` } : {}) })
  // A parent, a child, what it blocks and links.
  const parent = await goalTicket(lead.web, 'Blocks: the parent')
  const child = await goalTicket(lead.web, 'Blocks: a child')
  await addLink(lead.web, t, { kind: 'child-of', target: parent })
  await addLink(lead.web, child, { kind: 'child-of', target: t })
  const blocked = await goalTicket(lead.web, 'Blocks: a ticket that waits on this one')
  await addLink(lead.web, blocked, { kind: 'blocked-by', target: t })
  await addLink(lead.web, t, { kind: 'relates-to', target: await goalTicket(lead.web, 'Blocks: a related ticket') })
  await addLink(lead.web, t, { kind: 'external', url: 'https://git.example.org/shop/pulls/52', url_kind: 'pull_request' })

  await openTicket(page, t)
  // Waits: four rows, each one line, then the count, which opens the rest in place.
  const waits = page.getByTestId('waits-block')
  await expect(waits.getByTestId('wait-row')).toHaveCount(4)
  if (!onPhone()) for (const row of await waits.getByTestId('wait-row').all()) expect((await row.boundingBox())!.height).toBeLessThanOrEqual(45)
  await expect(waits.getByTestId('waits-more')).toHaveText('2 more: a person, owed by you; a role, owed by role reviewer')
  // Its words wrap within the block, never cut at its edge.
  const more = (await waits.getByTestId('waits-more').boundingBox())!
  const block = (await waits.boundingBox())!
  expect(more.x).toBeGreaterThanOrEqual(block.x)
  expect(more.x + more.width).toBeLessThanOrEqual(block.x + block.width)
  expect(await waits.getByTestId('waits-more').evaluate((b) => b.scrollWidth - b.clientWidth)).toBeLessThanOrEqual(1)
  await waits.getByTestId('waits-more').click()
  await expect(waits.getByTestId('wait-row')).toHaveCount(6)
  // A row opens in place to its whole words.
  const actor = waits.locator('[data-testid="wait-row"][data-kind="actor"]')
  await actor.getByRole('button', { name: /show all of it/ }).click()
  await expect(actor.getByTestId('wait-full')).toContainText('confirm the rounding rule for the cap')
  await expect(actor.getByTestId('wait-full')).toContainText('added by impl-1')
  // A ticket wait names what closes it.
  const ticketWait = waits.locator('[data-testid="wait-row"][data-kind="ticket"]').first()
  await ticketWait.getByRole('button', { name: /show all of it/ }).click()
  await expect(ticketWait.getByTestId('wait-full')).toContainText('closes when')

  // Items: as many whole items as fit six lines (two with Done when, one without), then "n more".
  const items = page.getByTestId('items-block')
  await expect(items.getByTestId('item')).toHaveCount(3)
  await expect(items.getByTestId('items-more')).toHaveText('5 more items')
  await expect(items.getByTestId('items-count')).toHaveText('0/8')
  await items.getByTestId('item-box').first().check()
  await expect(items.getByTestId('items-count')).toHaveText('1/8')

  // The links line under the facts.
  const line = page.getByTestId('links-line')
  await expect(line.getByTestId('link-parent')).toContainText(`Child of ${parent}`)
  await expect(line.getByTestId('link-children')).toContainText('1 child')
  await expect(line.getByTestId('link-blocks')).toContainText(`blocks ${blocked}`)
  await expect(line.locator('[data-testid="link-ticket"][data-kind="relates-to"]')).toBeVisible()
  await expect(line.getByTestId('link-page')).toContainText('pull request')

  // The description's marks are text, drawn unlike a check box, and say so.
  const marks = page.getByTestId('summary-notes').locator('[data-task]')
  await expect(marks).toHaveCount(2)
  // The words keep the row's width, the line about the marks under them.
  const words = page.getByTestId('summary-notes').locator('[data-field="notes"]')
  await expect(words.getByText('Read the terms page on gift cards')).toBeVisible()
  expect((await words.boundingBox())!.width).toBeGreaterThan(onPhone() ? 200 : 400)
  expect((await page.getByTestId('marks-note').boundingBox())!.y).toBeGreaterThan((await words.boundingBox())!.y)
  // A done mark is a tick with no box; an open one a small dashed square; neither reacts to the pointer.
  const done = await marks.first().evaluate((m) => ({ edge: getComputedStyle(m).borderTopColor, events: getComputedStyle(m).pointerEvents, fill: getComputedStyle(m).backgroundColor }))
  expect(done).toEqual({ edge: 'rgba(0, 0, 0, 0)', events: 'none', fill: 'rgba(0, 0, 0, 0)' })
  expect(await marks.nth(1).evaluate((m) => getComputedStyle(m).borderTopStyle)).toBe('dashed')
  await expect(page.getByTestId('marks-note')).toHaveText('These marks are part of the text. The ticket’s items, which can be ticked, are under Items.')
  expect(await scrollsSideways(page)).toBe(false)
})

test('the composers add a wait, an item and a link; a wait closing a loop is refused with its path, and nothing is stored', async ({ leadPage: page, lead }) => {
  const a = await goalTicket(lead.web, 'Composers: A')
  const b = await goalTicket(lead.web, 'Composers: B')
  await addWait(lead.web, b, { kind: 'ticket', target: a })
  await openTicket(page, a)

  // A wait on B, which waits on A: a loop, refused with its path.
  const head = await headSeq(lead.web)
  await page.getByTestId('waits-add').click()
  const wait = page.getByTestId('add-wait')
  await wait.getByTestId('add-wait-target').fill(b)
  await wait.getByTestId('add-wait-send').click()
  await expect(wait.getByRole('alert')).toContainText(a)
  await expect(wait.getByRole('alert')).toContainText(b)
  expect(await headSeq(lead.web)).toBe(head)
  await wait.getByRole('button', { name: 'Cancel' }).click()
  await page.getByTestId('dialog-discard-confirm').click()

  // An item, with what done means.
  await page.getByTestId('items-add').click()
  const item = page.getByTestId('add-item')
  await item.getByTestId('add-item-text').fill('Name the cap on the receipt')
  await item.getByTestId('add-item-when').fill('the receipt says capped at 50%')
  await item.getByTestId('add-item-send').click()
  await expect(page.getByTestId('items-block').getByTestId('item')).toHaveCount(1)
  await expect(page.getByTestId('items-block')).toContainText('Done when: the receipt says capped at 50%')

  // A link: blocks adds a wait, which shows under Waits on the other ticket.
  await page.getByTestId('links-add').click()
  const link = page.getByTestId('add-link')
  await link.getByTestId('add-link-kind').selectOption('relates-to')
  await link.getByTestId('add-link-target').fill(b)
  await link.getByTestId('add-link-send').click()
  await expect(page.getByTestId('links-line').locator('[data-testid="link-ticket"][data-kind="relates-to"]')).toContainText(b)
  const links = want(await lead.web.call('GET', `/v1/tickets/${b}/links`), 200, 'link.list').links
  expect(links.some((l: { ticket?: string }) => l.ticket === a)).toBe(true)
})
