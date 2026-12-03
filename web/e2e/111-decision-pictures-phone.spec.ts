// Playwright test 111 (slice 4 plan, sections 6 and 7; R133; ruling 22;
// decision-pictures-phone.html): answering on a phone. Decide's Answer tab
// draws the card inline: Links come after the options (R467), each with its
// picture; each option's strip is 112 × 70; a picture opens full screen,
// Back to the card its one close, Previous and Next stepping on, Next
// naming the next set at a set's end and kept within the screen; an image
// pasted into the comment goes with the answer's pictures; the sent card
// shows the comment and its pictures, then Next.
import { decision, undoWindow } from './support/decision'
import { pictureDecision } from './support/decisionPictures'
import { expect, test } from './support/fixtures'
import { demoFile, pasteFile } from './support/pictures'

test('answering a decision with pictures on a phone @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const { d, ids } = await pictureDecision(lead.web, { context: true })
  await page.goto('/decide')
  await expect(page.getByTestId('queue-card')).toHaveAttribute('data-key', d.key)
  const card = page.getByTestId('queue-card').getByTestId('decision-card')

  // Links after the options (R467).
  const look = await card.getByTestId('look-first').boundingBox()
  const lastOption = await card.locator('[data-testid="option"]').last().boundingBox()
  expect(look!.y).toBeGreaterThanOrEqual(lastOption!.y + lastOption!.height - 1)
  await expect(card.getByTestId('look-picture')).toBeVisible()
  // The picture takes the icon's place, so the kind in words starts the
  // host's line (decision-pictures-phone.html).
  await expect(card.getByTestId('look-host').first()).toContainText(/^Mock-up/)

  // 112 × 70 on a phone: the one kit value (R148).
  const fr = await card.locator(`button[data-picture="${ids['a-desktop.png']}"] > span`).first().boundingBox()
  expect(Math.round(fr!.width)).toBe(112)
  expect(Math.round(fr!.height)).toBe(70)

  // Full screen, Back to the card.
  await card.locator(`button[data-picture="${ids['b-desktop.png']}"]`).click()
  const viewer = page.getByTestId('decision-viewer')
  await expect(viewer).toContainText('Option B · 1 of 2')
  expect((await viewer.boundingBox())!.width).toBeGreaterThanOrEqual(389)
  // Next names the next picture within a set (bat9 ask 3, B: "The FAQ
  // page ›"); at a set's end it names the next set
  // (decision-pictures-phone.html view 3: "C’s pictures").
  const next = viewer.getByRole('button', { name: /^Next/ })
  await expect(next).toHaveText('On a phone ›')
  await viewer.getByRole('button', { name: /^Previous/ }).click()
  await expect(viewer).toContainText('Option A · 2 of 2')
  await expect(next).toHaveText('B’s pictures ›')
  await next.click()
  await expect(viewer).toContainText('Option B · 1 of 2')
  await next.click()
  await expect(viewer).toContainText('Option B · 2 of 2')
  // The viewer's sets follow the card: the context, the options, then the
  // Links (R416, R467). Nothing goes past the screen's edges.
  await expect(next).toHaveText('Links ›')
  const nb = (await next.boundingBox())!
  expect(nb.x + nb.width).toBeLessThanOrEqual(390)
  await viewer.getByRole('button', { name: 'Back to Card' }).click()
  await card.getByTestId('look-picture').click()
  await expect(viewer).toContainText('Links · 1 of 1')
  await expect(next).toBeDisabled()
  expect((await viewer.getByRole('button', { name: 'Back to Card' }).boundingBox())!.x).toBeGreaterThanOrEqual(0)
  await viewer.getByRole('button', { name: 'Back to Card' }).click()
  await expect(viewer).toHaveCount(0)

  // Answer B with a comment and a picture pasted into it.
  await card.locator('[data-testid="option"][data-option="B"]').click()
  const add = card.getByTestId('add-comment')
  if (await add.isVisible()) await add.click()
  const comment = card.getByTestId('comment')
  await comment.fill('B. The phone layout reads well.')
  await pasteFile(page, '[data-testid="queue-card"] [data-testid="comment"]', await demoFile('receipt-after.png'))
  await expect(card.getByTestId('answer-picture')).toHaveCount(1, { timeout: 15_000 })
  await expect(comment).toHaveValue('B. The phone layout reads well.')
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect(card.getByTestId('sent-pictures').locator('button')).toHaveCount(1)
  await expect(card.getByTestId('sent-next')).toBeVisible()
  expect((await decision(lead.web, d.key)).answers[0].images).toHaveLength(1)
})
