// Playwright test 303: Escape pressed twice, with nothing between. Chrome
// closes a dialog itself at the second, whatever the page answers. One that
// holds typed text stays all the same, the text kept and the focus back in it;
// and one over the ticket peek closes at the first, the peek at the second.
import { newTicket } from './support/ticket'
import { expect, test } from './support/fixtures'

test('Escape twice loses no typed text, and closes a dialog and then the panel under it', async ({ leadPage: page, lead }) => {
  const key = await newTicket(lead.web, 'Escape twice')
  await page.goto(`/w/PA/board?peek=${key}`)
  const peek = page.getByTestId('ticket-peek')
  const body = peek.getByTestId('composer-inline').locator('textarea[name="body"]')
  await expect(peek).toBeVisible()
  await peek.getByTestId('peek-add-note').click()
  await body.fill('Typed, and not sent.')
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await page.evaluate(() => new Promise((r) => setTimeout(r, 300)))
  await expect(peek).toBeVisible()
  await expect(page.getByTestId('dialog-discard')).toHaveCount(0)
  await expect(body).toHaveValue('Typed, and not sent.')
  await expect(body).toBeFocused()

  await body.fill('')
  await peek.getByTestId('peek-move').click()
  const move = page.getByRole('dialog', { name: `Move ${key}` })
  await expect(move).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(move).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(peek).toHaveCount(0)
})
