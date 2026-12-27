// Slice 3's lanes (plan section 6; board-3.html), beside slice 1's
// 17-lanes, which keeps the three earlier modes: lanes by holder are the
// default once anything is held, a lane per holder with its claims, then
// Nobody holds; lanes by team put a card under its holder's role.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { heldTicket, oneHeld } from './support/claims'
import { boardReady, expect, test } from './support/fixtures'

test('@desktop lanes by holder by default once a ticket is held, and by team', async ({ leadPage: page, lead }) => {
  const { held, free } = await oneHeld(lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  const lanes = page.getByRole('combobox', { name: 'Lanes', exact: true })
  await expect(lanes).toHaveValue('holder')
  // The board opens at its top, its keyboard cursor on the first lane's
  // first card, not on the first column's card further down.
  await expect(page.locator(`[data-card-link="${held}"]`)).toBeFocused()
  expect(await page.evaluate(() => window.scrollY)).toBe(0)
  const heads = page.getByTestId('lane-head')
  const impl = heads.filter({ hasText: 'impl-1 (agent)' })
  await expect(impl.getByTestId('lane-claims')).toHaveText('1 claim')
  await expect(heads.last()).toContainText('Nobody holds')
  await expect(page.getByRole('region', { name: /In progress, impl-1 \(agent\)/ }).locator(`[data-key="${held}"]`)).toBeVisible()
  await expect(page.getByRole('region', { name: /Backlog, Nobody holds/ }).locator(`[data-key="${free}"]`)).toBeVisible()

  await lanes.selectOption('team')
  await expect(heads.first()).toContainText('implementer')
  await expect(heads.first().getByTestId('lane-claims')).toHaveText('1 claim')
  await expect(heads.last()).toContainText('No team')
  // The choice is kept in this browser.
  await page.reload()
  await boardReady(page)
  await expect(lanes).toHaveValue('team')
})

// Limits shown (slice 3 plan, section 6, Elsewhere; workflow-limits.html):
// the workflow editor's Limits and timings tab, as lead, who administers PA.
// The lease at 20 minutes says it was 15 and that holders renew every 6 min
// 40 s; reviewer's limit at 2 says it was 1. A lease of 0.5 minutes is
// refused by config.validate's schema: the field says why and what is
// allowed, the bar counts the problem, names the lease and turns Review and
// save off; text that is no number says what to type. An agent's limit is
// added from the members, the coordinator taken off who may take over, and
// the save's review words each section; the stored config holds the values.
// The workspace's line counts the claim impl-1 holds ("1 held now"), and the
// save's confirm says when each section applies, with no word of new moves.
const field = (page: Page, f: string) => page.getByTestId(`lt-field-${f}`)
const row = (page: Page, key: string) => page.getByTestId(`lt-row-${key}`)

test('limits and timings: was, the lease’s renewal, a refused value, a typo, an added agent, the takeover roles and the save', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await heldTicket(lead.web, impl, 'Keep the cart when the session renews')
  const before = await config(lead.web)
  const c = structuredClone(before.config)
  delete c.timings
  delete c.grants?.claim_takeover
  c.limits = { roles: { reviewer: 1 } }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: c }), 200, 'config.change')

  await page.goto('/w/PA/admin/workflow?tab=limits')
  const tab = page.getByTestId('wf-limits')
  await expect(tab).toBeVisible()
  // The tab is not about the columns: no map above it.
  await expect(page.getByTestId('wf-map')).toHaveCount(0)
  await expect(tab.getByRole('heading', { name: 'Claim limits' })).toBeVisible()
  // The workspace's line counts the live claims, as its limit does.
  await expect(tab.locator('#lt-ws-hint')).toHaveText('Set on Config’s Capacity card. 1 held now.')
  await expect(field(page, 'timings.lease_s')).toHaveValue('15')
  await expect(row(page, 'lease_s')).toContainText('Holders renew every 5 minutes, a third of it')
  await expect(page.getByTestId('lt-row-fixed')).toContainText('8 hours')

  // The lease at 20 says what it was and when holders renew.
  await field(page, 'timings.lease_s').fill('20')
  await expect(row(page, 'lease_s')).toContainText('was 15')
  await expect(row(page, 'lease_s')).toContainText('Holders renew every 6 min 40 s, a third of it')
  await field(page, 'limits.roles.reviewer').fill('2')
  await expect(tab.getByText('was 1', { exact: true })).toBeVisible()
  const bar = page.getByTestId('wf-bar')
  await expect(bar).toContainText('2 changes · checked: nothing stops a save')

  // 0.5 minutes is 30 seconds: the schema refuses it.
  await field(page, 'timings.lease_s').fill('0.5')
  await expect(field(page, 'timings.lease_s')).toHaveAttribute('aria-invalid', 'true')
  await expect(row(page, 'lease_s')).toContainText('A lease is at least 1 minute and at most 2 hours. 30 seconds is too short for a holder to renew.')
  await expect(bar).toContainText('checked: 1 problem stops a save, the lease')
  await expect(page.getByTestId('wf-review-open')).toBeDisabled()
  await expect(page.getByTestId('wf-review-open')).toHaveAttribute('aria-describedby', 'lt-timings-lease_s-err')

  // Text that is no number says what to type, and the save stays off.
  await field(page, 'timings.lease_s').fill('ten')
  await expect(row(page, 'lease_s')).toContainText('Type a number of minutes, like 15.')
  await expect(page.getByTestId('wf-review-open')).toBeDisabled()
  await field(page, 'timings.lease_s').fill('20')
  await expect(bar).toContainText('nothing stops a save')

  // An agent's limit, added from the members; the coordinator taken off.
  await page.getByTestId('lt-add-agents').click()
  await page.getByRole('button', { name: 'impl-1', exact: true }).click()
  await expect(field(page, 'limits.agents.impl-1')).toBeFocused()
  await field(page, 'limits.agents.impl-1').fill('2')
  await page.getByRole('button', { name: 'Remove coordinator' }).click()
  await expect(page.getByTestId('lt-takeover')).toContainText('None: no agent may take over.')
  await expect(bar).toContainText('3 changes · checked: nothing stops a save')

  // The review words each section; the save stores them.
  await page.getByTestId('wf-review-open').click()
  const sheet = page.getByTestId('wf-review')
  await expect(sheet).toContainText('Timings: Lease 15 minutes (the default) → 20 minutes')
  await expect(sheet).toContainText('Claim limits: the role reviewer 1 → 2; the agent impl-1 none → 2')
  await expect(sheet).toContainText('Grants: who may take over coordinator (the default) → none')
  // Who may take over is authority, so the save asks to be confirmed (R169 F16).
  await page.getByTestId('wf-save').click()
  // The confirm says when each applies (R226 item 10), and no moves change.
  const confirm = page.getByTestId('wf-confirm')
  await expect(confirm.getByTestId('wf-confirm-applies')).toHaveText('The claim limits apply at each agent’s next claim. The timings apply from each claim’s next renewal. Who may take over changes at once.')
  await expect(confirm).not.toContainText('agents meet the new moves')
  await page.getByTestId('wf-confirm-save').click()
  await expect(bar).toHaveCount(0)
  const after = (await config(lead.web)).config
  expect(after.timings).toEqual({ lease_s: 1200 })
  expect(after.limits).toEqual({ roles: { reviewer: 2 }, agents: { 'impl-1': 2 } })
  expect(after.grants.claim_takeover).toEqual([])
  await expect(field(page, 'timings.lease_s')).toHaveValue('20')
})
