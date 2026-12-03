// Playwright spec 203-focus-capacity (BAT-165): Agents at once, the
// workspace's capacity (the config's limits.workspace), set where the focus
// is set and on Config without the JSON. In Change focus an admin's select
// is saved with the focus's Save, the config first, in one confirmation; a
// refusal of the config keeps the draft and says which. On Config the
// Capacity card saves it alone (R391). A member reads it in both places.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { arcsWorld, changeFocus, focusOf } from './support/arcs'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

async function config(lead: WebClient): Promise<{ config_version: number; config: { limits?: { workspace?: number }; assign_on_claim?: boolean } & Record<string, unknown> }> {
  return want(await lead.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
}
const capacity = async (lead: WebClient) => (await config(lead)).config.limits?.workspace ?? 0

test('Change focus: an admin sets No limit alone, then 4 with a focus change; the config is saved first, in one confirmation', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  await page.goto('/w/PA/arcs/focus')
  const sel = page.getByTestId('fc-capacity')
  const why = page.getByTestId('fc-capacity-why')
  await expect(sel).toHaveValue('6')
  await expect(sel).toHaveAccessibleName('Agents at once')
  await expect(why).toContainText('New work stops past 6 agents')
  await expect(page.locator('section[aria-labelledby="fc-limits-h"] a')).toHaveCount(0)

  // No limit: the line says so, and The changes lists it as one change.
  await sel.selectOption('0')
  await expect(why).toHaveText('How many agents work on projects at once; planners count too while they shape. With no limit, any number may work at once.')
  const review = page.getByTestId('fc-review')
  await expect(review.getByTestId('fc-count')).toHaveText('1')
  await expect(review.getByTestId('fc-changes')).toContainText('Capacity6 agents at once')
  await expect(review.getByTestId('fc-changes')).toContainText('Capacityno limit')
  await expect(review).toContainText(`Saves Agents at once in the config; the focus stays at version ${v}.`)
  // The draft is kept in this browser, Agents at once with it.
  await page.reload()
  await expect(sel).toHaveValue('0')
  await axe(page)
  await expect(page.getByTestId('fc-save')).toBeEnabled()
  await page.getByTestId('fc-save').click()
  await expect(page.getByRole('status').filter({ hasText: 'Agents at once' })).toContainText(/Agents at once is no limit, config version \d+\. New work follows it from the next claim\./)
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  expect(await capacity(lead.web)).toBe(0)
  expect((await focusOf(lead.web)).version).toBe(v)
  // Arcs' Agents now says the same line, true for no limit.
  await expect(page.getByTestId('arcs-agents')).toContainText('With no limit, any number may work at once.')
  await expect(page.getByTestId('arcs-agents')).not.toContainText('stops new work past its limit')

  // Then 4, with Arcs in Now at most 4: both in one Save, one confirmation.
  await page.goto('/w/PA/arcs/focus')
  await expect(sel).toHaveValue('0')
  await sel.selectOption('4')
  await page.getByTestId('fc-now-max').selectOption('4')
  await expect(why).toContainText('New work stops past 4 agents')
  await expect(review.getByTestId('fc-effects')).toContainText('Capacity goes from no limit to 4')
  await expect(review.getByTestId('fc-count')).toHaveText('2')
  await expect(page.getByTestId('fc-save')).toBeEnabled()
  await page.getByTestId('fc-save').click()
  await expect(page.getByRole('status').filter({ hasText: 'Agents at once' })).toContainText(new RegExp(`Saved version ${v + 1}, and Agents at once is 4, config version \\d+\\. Agents hear it on their next call\\.`))
  expect(await capacity(lead.web)).toBe(4)
  expect((await focusOf(lead.web)).now_max).toBe(4)
})

test('Change focus: a refusal of the config keeps the draft and says which; Save again saves both', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  await page.goto('/w/PA/arcs/focus')
  await page.getByTestId('fc-capacity').selectOption('3')
  await page.getByTestId('fc-now-max').selectOption('4')
  await expect(page.getByTestId('fc-save')).toBeEnabled()
  // Another session changes the config meanwhile.
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, assign_on_claim: false } }), 200, 'config.change meanwhile')
  await page.getByTestId('fc-save').click()
  await expect(page.getByTestId('fc-save-refused')).toContainText('Agents at once was not saved, so the focus was not either. Your draft is kept.')
  await expect(page).toHaveURL(/\/w\/PA\/arcs\/focus$/)
  await expect(page.getByTestId('fc-capacity')).toHaveValue('3')
  expect(await capacity(lead.web)).toBe(6)
  expect((await focusOf(lead.web)).version).toBe(v)
  // The config read again, Save saves both, the meanwhile change kept.
  await page.getByTestId('fc-save').click()
  await expect(page.getByRole('status').filter({ hasText: 'Agents at once' })).toContainText(`Saved version ${v + 1}, and Agents at once is 3`)
  expect(await capacity(lead.web)).toBe(3)
  expect((await config(lead.web)).config.assign_on_claim).toBe(false)
})

test('Change focus: a refusal of the focus after the config is saved says which; Save again sends only the focus', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  await page.goto('/w/PA/arcs/focus')
  await page.getByTestId('fc-capacity').selectOption('3')
  await page.getByTestId('fc-now-max').selectOption('4')
  await expect(page.getByTestId('fc-save')).toBeEnabled()
  // Another session saves the focus meanwhile.
  await changeFocus(lead.web, (b) => ({ ...b, now_max: 5 }))
  await page.getByTestId('fc-save').click()
  await expect(page.getByTestId('fc-save-refused')).toContainText(/Agents at once was saved as config version \d+; the focus was not\. Your draft is kept\./)
  await expect(page).toHaveURL(/\/w\/PA\/arcs\/focus$/)
  expect(await capacity(lead.web)).toBe(3)
  expect((await focusOf(lead.web)).version).toBe(v + 1)
  await expect(page.getByTestId('fc-capacity')).toHaveValue('3')
  await expect(page.getByTestId('fc-now-max')).toHaveValue('4')
  await page.getByTestId('fc-save').click()
  const done = page.getByRole('status').filter({ hasText: `Saved version ${v + 2}` })
  await expect(done).toContainText(`Saved version ${v + 2}. Agents hear it on their next call.`)
  await expect(done).not.toContainText('Agents at once')
  expect((await focusOf(lead.web)).now_max).toBe(4)
})

test('Config: the Capacity card sets No limit, then 4, without the JSON',async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await arcsWorld(lead.web)
  await page.goto('/w/PA/admin/config#capacity')
  const card = page.getByTestId('cfg-card-capacity')
  const field = card.getByLabel('Agents at once')
  await expect(field).toHaveValue('6')
  await expect(card.getByTestId('cfg-save')).toBeDisabled()
  await field.fill('')
  await expect(card).toContainText('was: 6')
  await axe(page)
  await card.getByTestId('cfg-save').click()
  await expect(page.getByRole('status').filter({ hasText: 'Capacity' })).toContainText(/Capacity: saved as config version \d+\./)
  expect(await capacity(lead.web)).toBe(0)
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('agents at once: no limit')
  await page.getByTestId('cfg-edit-capacity').click()
  await card.getByLabel('Agents at once').fill('4')
  await card.getByTestId('cfg-save').click()
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('agents at once: 4')
  expect(await capacity(lead.web)).toBe(4)
  await page.getByTestId('cfg-json').click()
  await expect(page.getByLabel('Config (JSON)')).toHaveValue(/"workspace": 4/)
})

test('a member reads Agents at once in Change focus and on Config, with no select and no link to the JSON', async ({ lead, browser, baton }, info) => {
  test.setTimeout(120_000)
  await arcsWorld(lead.web)
  const web = await humanOn(lead.web, 'PA', 'mia', 'member')
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/mia'), 200, 'member.get')
  want(await lead.web.call('PATCH', '/v1/workspaces/PA/members/mia', { expected_version: m.member.version, arcs: 'edit' }), 200, 'member.update arcs')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([web.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto('/w/PA/arcs/focus')
  const cap = page.getByTestId('fc-capacity')
  await expect(cap).toContainText('Agents at once')
  await expect(cap).toContainText('6 an admin sets it')
  await expect(page.locator('select[data-testid="fc-capacity"]')).toHaveCount(0)
  await expect(page.locator('section[aria-labelledby="fc-limits-h"] a')).toHaveCount(0)
  await expect(page.getByTestId('fc-capacity-why')).toContainText('New work stops past 6 agents')
  await axe(page)
  await page.goto('/w/PA/admin/config#capacity')
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('agents at once: 6')
  await expect(page.getByTestId('cfg-edit-capacity')).toHaveCount(0)
  await expect(page.getByTestId('cfg-card-capacity').getByLabel('Agents at once')).toHaveCount(0)
  await ctx.close()
})
