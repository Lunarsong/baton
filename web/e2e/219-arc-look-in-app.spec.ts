// Playwright test 219 (R410, BAT-D99 C): a second look at an arc inside the
// app, with no reload. Lead opens the arc (the first look), goes to the Arcs
// page by the app bar, impl-1 changes two of the arc's tickets, and the row
// says "2 changed since you looked". Clicking its title opens the arc: the
// head says the same, both tickets are marked changed, and the look moves
// the marker past them, so a fresh Arcs page says nothing changed. The arc's
// read from the first visit stays in the page's cache; the second visit
// reads the arc again rather than take its look from that read.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { child, heldChild, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { addWait } from './support/needs'
import { append } from './support/ticket'

test.use({ demo: false })

const nowRow = (page: Page, k: string) => page.getByTestId('lane-now').locator(`[data-testid="arc-row"][data-key="${k}"]`)
const look = (page: Page) => page.waitForResponse((r) => r.url().endsWith('/v1/read-markers') && r.request().method() === 'POST')

async function mainNav(page: Page) {
  const menu = page.getByRole('button', { name: 'Menu' })
  // The bar as drawn, with the one or the other.
  await expect(menu.or(page.getByRole('navigation', { name: 'Main' })).first()).toBeVisible()
  if ((await menu.isVisible()) && (await menu.getAttribute('aria-expanded')) !== 'true') await menu.click()
  return page.getByRole('navigation', { name: 'Main' })
}

test('a second look inside the app counts what changed since the first, and moves the marker past it', async ({ lead, leadPage: page }) => {
  const web = lead.web
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const planner = await agentOn(web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  const arc = await newArc(web, 'Checkout that takes gift cards')
  await shape(web, planner, arc, ['Totals for gift cards'])
  want(await move(web, arc, 'building', { place: 'now:1' }), 200, 'approve the arc into Now 1')
  const held = await heldChild(web, impl, arc, 'Gift card totals')
  const extra = await child(web, arc, 'Gift card balance in the order email')

  const first = look(page)
  await page.goto(`/t/${arc}`)
  const seen = (await first).request().postDataJSON().seq as number
  await expect(page.getByTestId('arc-strip').getByTestId('arc-hill')).toBeVisible()

  // To the Arcs page inside the app; then impl-1 changes two of the arc's tickets.
  await (await mainNav(page)).getByRole('link', { name: 'Projects', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  await append(impl.session, held, { type: 'status', body: 'Totals add up with two cards.' })
  await addWait(impl.session, extra, { kind: 'actor', target: 'lead', reason: 'which email shows the balance' })
  await expect(nowRow(page, arc).getByTestId('arc-since')).toHaveText('2 changed since you looked', { timeout: 15000 })

  // Into the arc by its title, inside the app.
  const second = look(page)
  await nowRow(page, arc).getByRole('link', { name: 'Checkout that takes gift cards' }).click()
  expect((await second).request().postDataJSON().seq as number).toBeGreaterThan(seen)
  await expect(page.getByTestId('arc-strip').getByTestId('arc-since')).toHaveText('2 changed since you looked')
  const plan = page.getByTestId('arc-plan')
  for (const k of [held, extra]) await expect(plan.locator(`[data-testid="arc-child"][data-key="${k}"]`).getByTestId('arc-child-changed')).toHaveText('changed')

  // The look moved the marker past both changes: a fresh Arcs page counts none.
  await page.goto('/w/PA/arcs')
  await expect(nowRow(page, arc).getByTestId('arc-hill')).toBeVisible()
  await expect(nowRow(page, arc).getByTestId('arc-since')).toHaveCount(0)
})
