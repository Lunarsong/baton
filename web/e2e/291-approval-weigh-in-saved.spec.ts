// A weigh-in on an approval shows it was saved (BAT-209), as a decision's
// does: ines leans on lead's approval from the ticket's page; the card then
// holds her saved leaning with Change, and Send waits until her words
// differ. Pressing the key again sends nothing. A tab that never heard of
// it sends the same words, which the server takes as nothing new, and says
// Already sent. Dark and light; axe on each.
import AxeBuilder from '@axe-core/playwright'
import { expect, test } from './support/fixtures'
import { approvalWeighIn, graphite, leaningsOn, shot } from './support/weighIn'

test.use({ demo: false })

test('a weigh-in on an approval stays on its card with Change, and the same words are not sent twice @webkit', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(180_000)
  const { ticket: t, ines } = await approvalWeighIn(lead.web)
  await graphite(ines, 'dark')
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  let sends = 0
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/approval/lean')) sends++
  })
  const stale = await context.newPage()
  await stale.route(`**/v1/tickets/${t}/approval/lean`, async (r) => (await stale.unroute(`**/v1/tickets/${t}?*`), r.continue()))
  await stale.goto(`/t/${t}`)
  const old = stale.getByTestId('approval-weigh')
  await expect(old.getByTestId('approval-lean-state')).toHaveText('Choose approve or send back.')
  // From here its reads fail, so it never hears of her leaning.
  await stale.route(`**/v1/tickets/${t}?*`, (r) => r.abort())

  await page.goto(`/t/${t}`)
  const card = page.getByTestId('approval-weigh')
  const says = card.getByTestId('approval-lean-state')
  const line = card.getByTestId('approval-lean-line')
  const send = card.getByTestId('approval-lean-send')
  await card.getByTestId('approval-lean-approve').click()
  await line.fill('The codes match the shop’s.')
  await line.press('ControlOrMeta+Enter')
  await expect(says).toHaveText('You lean approve. lead sees it with your name; change it until it is answered.')
  await expect(line).toHaveValue('The codes match the shop’s.')
  await expect(line).toBeDisabled()
  await expect(send).toBeDisabled()
  expect(await leaningsOn(lead.web, t)).toEqual([expect.objectContaining({ by: 'ines', lean: 'approve', line: 'The codes match the shop’s.' })])
  for (const theme of ['dark', 'light'] as const) {
    await graphite(ines, theme)
    await page.reload()
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await expect(says).toContainText('You lean approve.')
    await expect(card.getByTestId('approval-lean-change')).toBeVisible()
    expect((await new AxeBuilder({ page }).include('[data-testid="approval-weigh"]').analyze()).violations).toEqual([])
    await card.scrollIntoViewIfNeeded()
    await shot(page, `i2-saved-${theme}`)
  }
  await card.getByTestId('approval-lean-change').click()
  await expect(send).toBeDisabled()
  await line.press('ControlOrMeta+Enter')
  await line.fill('The codes match the shop’s, refunds too.')
  await expect(says).toHaveText('You lean approve. Your new reason isn’t sent yet; lead still sees the old one.')
  await expect(send).toBeEnabled()
  await shot(page, 'i2-changing-light')
  await line.fill('The codes match the shop’s.')
  await expect(send).toBeDisabled()
  expect(sends).toBe(1)

  // The tab that never heard of it: nothing new.
  const before = await leaningsOn(lead.web, t)
  await old.getByTestId('approval-lean-approve').click()
  await old.getByTestId('approval-lean-line').fill('The codes match the shop’s.')
  await old.getByTestId('approval-lean-send').click()
  await expect(old.getByTestId('approval-lean-state')).toHaveText('Already sent: you lean approve. lead sees it with your name.')
  expect(await leaningsOn(lead.web, t)).toEqual(before)
})
