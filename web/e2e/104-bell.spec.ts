// Slice 3's bell (R194; bell-3.html views 5 to 7): beside the Dashboard's one
// count, the person's own notifications. A small dot while anything is new,
// never a number; the label and the list's heading say how many are new. A
// row that arrives while the list is open waits behind an "n new" pill;
// Mark all read reads them all and the dot goes.
import { humanOn, want, type WebClient } from './support/api'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

let n = 0
const idem = () => `bell-${Date.now()}-${++n}`

/** A ticket in PA that lead claims, as a person starting work. */
async function claimed(lead: WebClient, title: string): Promise<{ key: string; claim: string; version: number }> {
  const key = await newTicket(lead, title, { goal: `${title}, as support expects.` })
  want(await move(lead, key, 'ready'), 200, 'ticket.transition to ready')
  const c = want(await lead.call('POST', `/v1/tickets/${key}/claim`, { idempotency_key: idem() }), 200, 'claim.take') as { claim: string; version: number }
  return { key, claim: c.claim, version: c.version }
}

async function takeOver(ops: WebClient, t: { key: string; claim: string; version: number }, reason: string) {
  want(await ops.call('POST', `/v1/tickets/${t.key}/claim/takeover`, { expected_claim_id: t.claim, expected_claim_version: t.version, reason, idempotency_key: idem() }), 200, 'claim.takeover')
}

test('the bell shows a dot and no number while a notification is new, holds an arrival behind its pill, and Mark all read clears it', async ({ leadPage: page, lead }) => {
  const ops = await humanOn(lead.web, 'PA', 'ops', 'admin')
  const first = await claimed(lead.web, 'Name the refund on the receipt')
  const second = await claimed(lead.web, 'Send the receipt email')
  await page.goto('/')
  const bell = page.getByTestId('bell')
  await expect(bell).toHaveAttribute('aria-label', 'Notifications')
  await expect(bell).not.toHaveAttribute('data-dot')

  await takeOver(ops, first, 'Release is at 16:00')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(bell).toHaveAttribute('aria-label', 'Notifications, 1 new')
  await expect(bell).toHaveAttribute('title', 'Notifications, 1 new')
  await expect(bell).toHaveAttribute('data-dot', 'true')
  await expect(bell).toHaveText('')

  await bell.click()
  const list = page.getByTestId('bell-list')
  await expect(list.getByRole('heading', { name: 'Notifications, 1 new' })).toBeVisible()
  const rows = list.getByTestId('bell-row')
  await expect(rows).toHaveCount(1)
  // Who did it first, as bell-3.html words it: lead's claim still renewed, so the takeover was forced.
  await expect(rows.first()).toContainText(`ops took over ${first.key} from you, forced`)
  await expect(rows.first()).toContainText('“Release is at 16:00”')
  await expect(rows.first()).toContainText('New')
  await expect(rows.first()).toHaveAttribute('href', `/t/${first.key}`)

  // A row arriving while the list is open waits behind the pill.
  await takeOver(ops, second, 'The email needs the new sender')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(list.getByTestId('bell-pill')).toHaveText('1 new')
  await expect(rows).toHaveCount(1)
  // Mark all read reads the rows shown, not the one behind the pill.
  await list.getByTestId('bell-read-all').click()
  await expect(rows.first()).not.toHaveAttribute('data-new')
  await expect(bell).toHaveAttribute('aria-label', 'Notifications, 1 new')
  await expect(bell).toHaveAttribute('data-dot', 'true')
  await list.getByTestId('bell-pill').click()
  await expect(rows).toHaveCount(2)
  await expect(rows.first()).toContainText(second.key)
  await expect(rows.first()).toHaveAttribute('data-new', 'true')
  await expect(rows.nth(1)).not.toHaveAttribute('data-new')

  await list.getByTestId('bell-read-all').click()
  await expect(bell).toHaveAttribute('aria-label', 'Notifications')
  await expect(bell).not.toHaveAttribute('data-dot')
  await expect(list.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible()
  await expect(list.getByTestId('bell-read-all')).toHaveCount(0)
  await expect(list.locator('[data-new]')).toHaveCount(0)
  await expect(rows).toHaveCount(2)

  // A row opens where the person acts, and Esc gives focus back to the bell.
  await page.keyboard.press('Escape')
  await expect(list).toHaveCount(0)
  await expect(bell).toBeFocused()
  await bell.click()
  await rows.nth(1).click()
  await expect(page).toHaveURL(new RegExp(`/t/${first.key}$`))
})

test('nothing new: no dot, and the empty list says what would come here', async ({ leadPage: page }) => {
  await page.goto('/')
  const bell = page.getByTestId('bell')
  await expect(bell).toBeVisible()
  await bell.click()
  const list = page.getByTestId('bell-list')
  await expect(list).toContainText('No notifications. Items for you that are overdue, urgent or due within a day')
  await expect(list.getByRole('link', { name: 'Sign-in activity' })).toHaveAttribute('href', '/me#signins')
  const box = await list.boundingBox()
  const width = page.viewportSize()?.width ?? 0
  expect(box && box.x >= 0 && box.x + box.width <= width).toBeTruthy()
})
