// Playwright test 57 (board-2c.html's ticket panel; ruling R163, C-G1): the
// panel's Waits and Items heads offer Add and Add item, as the ticket page's
// do, and each opens the ticket page's own dialog over the panel. A wait and
// an item added there show in the panel at once, the panel stays open, and
// focus comes back inside it. It runs at 1280 and at 390.
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'

test('the ticket panel adds a wait and an item from its Waits and Items heads', async ({ leadPage: page, lead }) => {
  const t = await goalTicket(lead.web, 'Panel add: the ticket')
  const other = await goalTicket(lead.web, 'Panel add: what it waits on')
  await page.goto(`/w/PA/board?peek=${t}`)
  const pk = page.getByTestId('ticket-peek')
  const inPanel = () => page.evaluate(() => !!document.activeElement?.closest('[data-testid="ticket-peek"]'))

  // A wait, from the Waits head's Add.
  const waits = pk.getByTestId('waits-block')
  await expect(waits.getByTestId('waits-add')).toHaveText('Add')
  await waits.getByTestId('waits-add').click()
  const wait = page.getByTestId('add-wait')
  await wait.getByTestId('add-wait-target').fill(other)
  await wait.getByTestId('add-wait-send').click()
  await expect(wait).toHaveCount(0)
  await expect(pk).toBeVisible()
  await expect(waits.getByTestId('wait-row')).toHaveCount(1)
  await expect(waits.getByTestId('wait-row')).toContainText(other)
  await expect.poll(inPanel).toBe(true)
  const stored = want(await lead.web.call('GET', `/v1/tickets/${t}/waits?state=open`), 200, 'wait.list').waits
  expect(stored.map((w: { target: string }) => w.target)).toEqual([other])

  // An item, from the Items head's Add item.
  const items = pk.getByTestId('items-block')
  await expect(items.getByTestId('items-add')).toHaveText('Add item')
  await items.getByTestId('items-add').click()
  const item = page.getByTestId('add-item')
  await item.getByTestId('add-item-text').fill('Name the cap on the receipt')
  await item.getByTestId('add-item-send').click()
  await expect(item).toHaveCount(0)
  await expect(pk).toBeVisible()
  await expect(items.getByTestId('item')).toHaveCount(1)
  await expect(items.getByTestId('item')).toContainText('Name the cap on the receipt')
  await expect.poll(inPanel).toBe(true)
})
