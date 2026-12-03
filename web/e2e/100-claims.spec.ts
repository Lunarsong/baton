// Slice 3's board (plan section 6; board-3.html; BAT-D43; BAT-138, the
// owner's BAT-D81): a held card says so in a chip in its flag row, the
// lease's time left in words beside its ring, naming the holder when it is
// not an assignee; the host and the lease are in the chip's hover text and
// accessible name. A card nobody holds has no chip. Each claim badge says
// what it means, and a stale ticket reads as stale on the board, unheld on
// the ticket and a Check row on the Dashboard, from served reads (R266).
import { badgeWorld, heldTicket, oneHeld, serveBadges } from './support/claims'
import { boardReady, expect, test } from './support/fixtures'
import { openTicket } from './support/ticket'

test('@desktop a held card says so in a chip in its flag row, the lease in words beside its ring, and its foot shows the assignees only', async ({ leadPage: page, lead }) => {
  const { impl, held, free } = await oneHeld(lead.web)
  // Assigned to lead before impl-1 claims it: its holder is not its assignee.
  const other = await heldTicket(lead.web, impl, 'Check the gift-card balance before a refund', ['lead'])
  await page.goto('/w/PA/board')
  await boardReady(page)
  const card = page.locator(`[data-testid="card"][data-key="${held}"]`)
  // Its holder claimed it, so is its assignee: the chip says "held", the host and the lease in its name.
  const chip = card.getByTestId('card-held')
  await expect(chip).toHaveText(/^held · \d+ min$/)
  await expect(chip).toHaveAttribute('title', /^Held by impl-1 on box-b, lead’s agent; lease \d+ min left$/)
  await expect(chip).toHaveAccessibleName(/^Held by impl-1 on box-b, lead’s agent; lease \d+ min left$/)
  await expect(card.getByRole('img', { name: /^Held by impl-1/ })).toHaveCount(1)
  // The ring beside the minutes, nearly full.
  expect(Number(await chip.locator('circle[data-fill]').getAttribute('data-fill'))).toBeGreaterThan(80)
  // No holder line: the agent shows once, in the foot, with the age.
  await expect(card.getByTestId('card-holder')).toHaveCount(0)
  await expect(card.locator('[data-handle]')).toHaveCount(1)
  await expect(card.getByTestId('card-assignees').locator('[data-handle="impl-1"]')).toBeVisible()
  const chipY = (await chip.boundingBox())!.y
  expect(chipY).toBeLessThan((await card.getByTestId('card-assignees').boundingBox())!.y)
  // A holder that is not an assignee is named in its chip, never in the foot.
  const otherCard = page.locator(`[data-testid="card"][data-key="${other}"]`)
  await expect(otherCard.getByTestId('card-held')).toHaveText(/^held by impl-1 · \d+ min$/)
  await expect(otherCard.locator('[data-handle]')).toHaveCount(1)
  await expect(otherCard.getByTestId('card-assignees').locator('[data-handle="lead"]')).toBeVisible()
  await expect(page.locator(`[data-testid="card"][data-key="${free}"]`).getByTestId('card-held')).toHaveCount(0)
})

// R266: no spec can wait out stale_active_s (an hour at least, on the
// server's real clock), so the stale ticket is drawn from served reads:
// the e2e server's own board.get, snapshot.get and needs.get, edited in
// flight by serveBadges, which leaves the event stream alone.
test('@desktop each claim badge, from a served read, says what it means on the board, the ticket and the Dashboard', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const w = await badgeWorld(lead.web)
  await serveBadges(page, w)
  await page.goto('/w/PA/board')
  await boardReady(page)
  const card = (k: string) => page.locator(`[data-testid="card"][data-key="${k}"]`)
  const idle = card(w.idle).getByTestId('card-idle')
  await expect(idle).toHaveText(/^idle holder · 1 h 2\d min$/)
  await expect(idle).toHaveAttribute('title', /^No progress for 1 h 2\d min: past its idle limit, so its renewals stopped$/)
  const stale = card(w.stale).getByTestId('card-stale')
  await expect(stale).toHaveText('stale · 3 days')
  await expect(stale).toHaveAttribute('title', 'No substantive change in 3 days')
  await expect(card(w.unheld).getByTestId('card-unheld')).toHaveAttribute('title', "Active, with no live claim and no open wait: it is in the ready lists of its assignees and its last claim's role")
  await expect(card(w.stranded).getByTestId('card-stranded')).toHaveText('stranded')
  await expect(card(w.parked).getByTestId('card-parked')).toHaveText(`parked on ${w.held}`)
  await expect(card(w.selfReviewed).getByTestId('card-self-reviewed')).toHaveText('self-reviewed')
  // One word for one thing (R170): the stale card is not also unheld, and
  // the parked card names its wait once, in its parked badge.
  await expect(card(w.stale).getByTestId('card-unheld')).toHaveCount(0)
  await expect(card(w.parked)).not.toContainText(`Waiting on ${w.held}`)
  // impl-1's two claims at its limit of 2, on its lane's head and its chip.
  const lane = page.getByTestId('lane').filter({ has: page.getByTestId('lane-head').filter({ hasText: 'impl-1' }) })
  await expect(lane.getByTestId('lane-claims')).toHaveText('2/2 claims · at its limit')
  await expect(page.getByTestId('agent-chip').filter({ hasText: 'impl-1' }).getByTestId('agent-claims')).toHaveText('2/2 claims')

  // The stale ticket: nobody holds it, in the ready lists, its last claim released 3 days ago.
  await openTicket(page, w.stale)
  const line = page.getByTestId('hold-line')
  await expect(line.getByTestId('hold-holder')).toHaveText('Nobody holds it')
  await expect(line).toContainText('Active, waiting on nothing: in the ready lists of implementer. Released by impl-1 3 d ago.')

  // The Dashboard: lead's Check row for it, worded as needs-3.html draws it.
  await page.goto('/')
  const row = page.locator(`[data-testid="needs-check-row"][data-source="stale"]`)
  await expect(row.getByRole('link', { name: `${w.stale} has not changed in 1 day` })).toHaveAttribute('href', `/t/${w.stale}`)
  await expect(row.getByTestId('needs-row-why')).toHaveText('assigned to impl-1, and nobody is working on it')
  await expect(row).toContainText(`you can ask impl-1 or pick it up, on ${w.stale}`)
})
