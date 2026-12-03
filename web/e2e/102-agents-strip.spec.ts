// The Agents strip (plan section 6; board-3.html; BAT-D42): above the
// lanes, a chip per agent holding claims, its claims and when it was last
// seen, opening its row on Team (R102).
import type { Page, Response } from '@playwright/test'
import { agentOn, want } from './support/api'
import { oneHeld } from './support/claims'
import { boardReady, expect, test } from './support/fixtures'

test('@desktop the Agents strip sits above the lanes, a chip per agent linking to Team', async ({ leadPage: page, lead }) => {
  await oneHeld(lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  const strip = page.getByRole('navigation', { name: 'Agents' })
  const chip = strip.getByTestId('agent-chip')
  await expect(chip).toHaveCount(1)
  await expect(chip).toContainText('impl-1')
  await expect(chip.getByTestId('agent-claims')).toHaveText('1 claim')
  await expect(chip).toHaveAttribute('href', '/team#member-impl-1')
  const stripY = (await strip.boundingBox())!.y
  const boardY = (await page.getByTestId('board').boundingBox())!.y
  expect(stripY).toBeLessThan(boardY)
  // The chip opens Team at the agent's row.
  await chip.click()
  await expect(page).toHaveURL(/\/team#member-impl-1$/)
  await expect(page.locator('#member-impl-1')).toBeInViewport()
})

test('@desktop a board where nothing is held shows no strip and no lanes', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(page.getByRole('navigation', { name: 'Agents' })).toHaveCount(0)
  await expect(page.getByRole('combobox', { name: 'Lanes', exact: true })).toHaveValue('none')
})

// Team (slice 3 plan, section 6; team-3.html): Team's grid
// with claim, as lead, who administers PA. A connection with write holds
// claim by write: its cell says so and is no control. lead takes write away
// from two connections: one keeps its claim box ticked, the other has claim
// unticked too. The review says Keeps claim and Loses claim, and the save
// sends claim for the one that keeps it. The key and the save bar sit after
// role="table" (BAT-40).
/** The answer to the next connection.update_batch the page sends. */
function batch(page: Page): Promise<Response> {
  return page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/v1/connections/updates')
}

test('claim by write; taking write away keeps claim ticked unless it is taken too; the review and the save say so', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  for (const [handle, host] of [['impl-1', 'box-a'], ['impl-2', 'box-c']]) await agentOn(lead.web, 'PA', handle, host, 'implementer', ['read', 'write'])

  await page.goto('/team?view=connections')
  const grid = page.getByTestId('team-grid')
  await expect(grid).toBeVisible()
  const row = (host: string) => grid.locator(`[data-testid="grid-row"][data-host="${host}"]`)
  const claim = (host: string) => row(host).locator('[data-scope="claim"]')
  const write = (host: string) => row(host).locator('[data-scope="write"] input')

  // With write, claim is by write: words, no control.
  for (const h of ['box-a', 'box-c']) {
    await expect(claim(h).getByTestId('grid-by-write')).toBeVisible()
    await expect(claim(h).locator('input')).toHaveCount(0)
  }

  // Taking write away leaves claim a box, ticked; on box-c lead unticks it too.
  await write('box-a').uncheck()
  await expect(claim('box-a').locator('input')).toBeChecked()
  await write('box-c').uncheck()
  await claim('box-c').locator('input').uncheck()
  await expect(page.getByTestId('grid-save')).toContainText('3 changes on 2 connections')

  // BAT-40: the key and the save bar are after the table, not inside it.
  const table = page.locator('[role="table"]')
  await expect(table.getByTestId('grid-bar')).toHaveCount(0)
  await expect(table.getByTestId('grid-key')).toHaveCount(0)
  await expect(page.getByTestId('grid-bar')).toBeVisible()

  // The review says which keeps claim and which loses it.
  await page.getByTestId('grid-review').click()
  const review = page.getByTestId('grid-review-dialog')
  const line = (host: string) => review.getByTestId('grid-review-row').filter({ hasText: `on ${host}` })
  await expect(line('box-a').getByTestId('grid-review-claim')).toContainText('Keeps claim:')
  await expect(line('box-c').getByTestId('grid-review-claim')).toContainText('Loses claim:')

  // The save sends claim for box-a, and neither write nor claim for box-c.
  const sent = batch(page)
  await page.getByTestId('grid-save-now').click()
  const answer = await sent
  expect(answer.status()).toBe(200)
  const updates = answer.request().postDataJSON().updates as { scopes: string[] }[]
  expect(updates.map((u) => [...u.scopes].sort())).toEqual(expect.arrayContaining([['claim', 'read'], ['read']]))
  const listed = want(await lead.web.call('GET', '/v1/connections'), 200, 'connection.list')
  const scopes = Object.fromEntries((listed.connections ?? []).map((c: { host_label: string; scopes: string[] }) => [c.host_label, [...c.scopes].sort()]))
  expect(scopes['box-a']).toEqual(['claim', 'read'])
  expect(scopes['box-c']).toEqual(['read'])
})
