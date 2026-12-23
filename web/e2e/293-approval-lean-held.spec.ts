// A weigh-in on an approval, sent from its Dashboard row, has the same Undo
// as one on a decision (BAT-230; R471): Sending with Undo while the row is
// off the list, nothing sent after Undo and the words kept; then Sent, once
// the server has it. Held as she leaves the Dashboard, it goes at once and a
// toast says so. Dark and light.
import { expect, test } from './support/fixtures'
import { approvalWeighIn, CODES, graphite, leaningsOn, shot } from './support/weighIn'

test.use({ demo: false })

test('a weigh-in on an approval waits in its row with Undo, then says Sent; left while held, it goes and a toast says so @webkit', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  const { ticket: t, ines } = await approvalWeighIn(lead.web)
  await graphite(ines, 'dark')
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto('/')
  const row = page.locator(`li[data-ticket="${t}"][data-open-id]`)
  const line = page.getByTestId('needs-sent')
  const weigh = row.getByTestId('approval-weigh')
  await expect(row).toContainText(CODES)
  await row.getByTestId('needs-row-link').click()
  await weigh.getByTestId('approval-lean-send_back').click()
  await weigh.getByTestId('approval-lean-line').fill('The codes differ from the shop’s.')
  await weigh.getByTestId('approval-lean-send').click()
  await expect(line).toContainText(`Sending your leaning on ${t} in`)
  await expect(line).toContainText('send back')
  await expect(row).toBeHidden()
  await shot(page, 'i4-sending-dark')
  await line.getByTestId('needs-sent-undo').click()
  await expect(line).toHaveText(`Not sent: ${t} is back in the list.`)
  await expect(weigh.getByTestId('approval-lean-line')).toHaveValue('The codes differ from the shop’s.')
  await shot(page, 'i4-undone-dark')
  expect(await leaningsOn(lead.web, t)).toEqual([])

  // Sent again, and let run.
  await weigh.getByTestId('approval-lean-send').click()
  await expect(line).toContainText(`Sent: your leaning on ${t}, send back. It left the list.`, { timeout: 15_000 })
  expect(await leaningsOn(lead.web, t)).toEqual([expect.objectContaining({ by: 'ines', lean: 'send_back', line: 'The codes differ from the shop’s.' })])
})

test('left while it is held, a weigh-in on an approval counts on, then goes and a toast says so', async ({ lead, leadPage: page, baton, context }) => {
  const { ticket: t, ines } = await approvalWeighIn(lead.web)
  await graphite(ines, 'light')
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto('/')
  const row = page.locator(`li[data-ticket="${t}"][data-open-id]`)
  await row.getByTestId('needs-row-link').click()
  await row.getByTestId('approval-lean-approve').click()
  await row.getByTestId('approval-lean-send').click()
  await expect(page.getByTestId('needs-sent')).toContainText(`Sending your leaning on ${t} in`)
  await shot(page, 'i4-sending-light')
  expect(await leaningsOn(lead.web, t)).toEqual([])
  // To a page that shows nothing of it: the ticket's own would have it on its card.
  await page.evaluate(() => { history.pushState(null, '', '/me'); dispatchEvent(new PopStateEvent('popstate')) })
  await expect(page.getByTestId('held-words')).toContainText(`Sending your leaning on ${t}, approve`)
  await expect(page.getByTestId('toast')).toContainText(`Sent: your leaning on ${t}, approve.`, { timeout: 15_000 })
  await shot(page, 'i4-left-light')
  expect(await leaningsOn(lead.web, t)).toEqual([expect.objectContaining({ by: 'ines', lean: 'approve' })])
})
