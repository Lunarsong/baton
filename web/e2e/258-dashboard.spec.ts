// The Dashboard (BAT-244, D115 A): home at /, with Waiting on you, Your
// tickets and Decisions; /decide redirects to the Decisions view with its
// filters; Decide leaves the nav and the phone's Menu, and the nav keeps one
// count. Your tickets reads each workspace's ticket.list (created_by=me,
// assignee=me) and filters by Not done, Done or Any, All, Assigned or
// Filed, and the State and Type menus. Desktop and phone, with axe.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo } from './support/needs'
import { key } from './support/ticket'

test.use({ demo: false })

async function picture(page: any, name: string) {
  const dir = process.env.C65_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled', fullPage: true })
}

async function world(lead: any) {
  for (const [k, n] of [['PA', 'Project A'], ['PB', 'Project B']]) want(await lead.web.call('POST', '/v1/workspaces', { key: k, name: n, admin: 'lead' }), 201, 'workspace.create ' + k)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const file = async (as: any, ws: string, title: string, type: string, assignees: string[] = []) =>
    (want(await as.call('POST', `/v1/workspaces/${ws}/tickets`, { type, title, assignees, summary: { goal: title + '.' }, idempotency_key: key('t') }), 201, 'ticket.create ' + title) as { ticket: { key: string } }).ticket.key
  const ready = await file(lead.web, 'PA', 'Gift card balance shows the wrong currency', 'bug')
  await moveTo(lead.web, ready, 'ready')
  const backlog = await file(lead.web, 'PA', 'Search orders by the customer’s email', 'task')
  const closed = await file(lead.web, 'PA', 'Receipts as PDFs with the shop’s logo', 'task')
  await moveTo(lead.web, closed, 'wont-fix', { fields: { wont_fix_reason: 'Receipts stay text this quarter.' } })
  const assigned = await file(impl.session, 'PA', 'Confirm the rate limit for balance checks', 'task', ['lead'])
  const both = await file(lead.web, 'PB', 'Rotate the staging database password', 'task', ['lead'])
  // Someone else's ticket, never listed.
  await file(impl.session, 'PA', 'Order search is slow at peak hours', 'bug')
  await raise(impl.session, { question: 'Should a partial refund go back to the gift card first?', addressee: 'lead', urgency: 'high', about: [ready] })
  return { ready, backlog, closed, assigned, both }
}

async function axe(page: any) {
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa']).analyze()
  expect(r.violations.map((v: any) => `${v.id}: ${v.nodes.map((n: any) => n.target).join(' ')}`)).toEqual([])
}

test('The Dashboard: three tabs, Your tickets and its filters, Decisions, and /decide with its filters', async ({ lead, leadPage: page }) => {
  test.setTimeout(180_000)
  const k = await world(lead)
  const phone = page.viewportSize()!.width < 700
  const rows = page.getByTestId('your-ticket')

  // Waiting on you: the page this was, under the Dashboard's tabs; the nav
  // names the Dashboard with the one count and has no Decide.
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1, name: 'Dashboard' })).toBeVisible()
  const tabs = page.getByRole('tablist', { name: 'Dashboard' })
  await expect(tabs.getByRole('tab', { selected: true })).toHaveText(new RegExp(phone ? '^Waiting' : '^Waiting on you'))
  await expect(tabs.getByRole('tab', { name: /Tickets|Your tickets/ })).toContainText('4')
  await expect(page.getByTestId('nav-decide')).toHaveCount(0)
  if (phone) {
    await expect(page.getByTestId('phone-needs')).toContainText('Dashboard')
    await page.getByRole('button', { name: /Menu/ }).click()
    await expect(page.locator('#appbar-nav')).toBeVisible()
    await expect(page.locator('#appbar-nav').getByRole('link', { name: 'Decide' })).toHaveCount(0)
    await page.keyboard.press('Escape')
  } else {
    await expect(page.getByTestId('nav-needs')).toContainText('Dashboard')
  }
  await expect(page.getByTestId('needs-count')).toHaveText(/^[1-9]/)
  await axe(page)

  // Your tickets: A's rows, Not done first.
  await tabs.getByRole('tab', { name: /Tickets|Your tickets/ }).click()
  await expect(page).toHaveURL(/\/\?view=tickets$/)
  await expect(rows).toHaveCount(4)
  await expect(rows.filter({ hasText: k.both })).toContainText('Filed, assigned')
  await expect(rows.filter({ hasText: k.assigned })).toContainText('Assigned')
  await expect(rows.filter({ hasText: k.both })).toContainText('Project B')
  const status = page.getByRole('tablist', { name: 'Status' })
  await expect(status.getByRole('tab', { name: /Not done/ })).toContainText('4')
  await expect(status.getByRole('tab', { name: /^Done/ })).toContainText('1')
  await axe(page)
  await status.getByRole('tab', { name: /^Done/ }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText(k.closed)
  // Each state by its name, never its key, as Finished shows it.
  await expect(rows.first()).toContainText("won't fix")
  await picture(page, 'your-tickets-done')
  await status.getByRole('tab', { name: 'Any' }).click()
  await expect(rows).toHaveCount(5)
  const whose = page.getByRole('tablist', { name: 'Yours as' })
  await whose.getByRole('tab', { name: 'Assigned' }).click()
  await expect(rows).toHaveCount(2)
  await whose.getByRole('tab', { name: 'Filed' }).click()
  await expect(rows).toHaveCount(4)
  await whose.getByRole('tab', { name: 'All' }).click()
  // The State and Type menus, on the grouped picker.
  await page.getByTestId('your-type').getByTestId('picker-open').click()
  await page.getByRole('option', { name: /^bug/ }).click()
  await page.keyboard.press('Escape')
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText(k.ready)
  await page.getByTestId('your-state').getByTestId('picker-open').click()
  await page.getByRole('option', { name: /^Backlog/ }).click()
  await page.keyboard.press('Escape')
  await expect(rows).toHaveCount(0)

  // Decisions: the decision list whole, its own tabs under the Dashboard's.
  await tabs.getByRole('tab', { name: 'Decisions' }).click()
  // On a phone the view opens its first card (?open=), as Decide always has.
  await expect(page).toHaveURL(/\/\?view=decisions(&open=[^&]+)?$/)
  await expect(page.getByTestId('decide-page')).toBeVisible()
  const inner = page.getByRole('tablist', { name: 'Decisions' })
  await expect(inner.getByRole('tab', { name: /Answer/ })).toContainText('1')
  await inner.getByRole('tab', { name: 'Decided' }).click()
  await expect(page).toHaveURL(/view=decisions/)
  await expect(page).toHaveURL(/tab=decided/)
  await axe(page)

  // Every old address into Decide lands on the Decisions view, its filters kept.
  await page.goto('/decide?tab=decided&q=refund&ws=PA')
  await expect(page.getByTestId('decide-page')).toBeVisible()
  expect(new URL(page.url()).search).toBe('?view=decisions&tab=decided&q=refund&ws=PA')
  await page.goto('/decide?tab=approve')
  await expect(page).toHaveURL(/\/\?view=decisions&tab=approve$/)
  await expect(page.getByRole('tablist', { name: 'Decisions' }).getByRole('tab', { selected: true })).toHaveText(/^Approve/)
})
