// An operator archives a workspace from Server admin, and restores it (R364,
// BAT-133): Archive… asks first, in the house dialog, naming what archiving
// does; the workspace leaves the lists and the switcher; the Archived list
// shows it, with when, and Restore. A page in a workspace archived while
// someone is in it shows the workspace_archived refusal with its fix, and
// the switcher drops it.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, newTicket, setLook } from './support/ticket'

/** The switcher's option for a workspace, open or not. */
const option = (page: Page, key: string) => page.locator(`[role="listbox"][aria-label="Workspaces"] [role="option"][data-value="${key}"]`)

async function noAxeViolations(page: Page) {
  const r = await new AxeBuilder({ page }).analyze()
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
}

const FIX = 'An operator restores it on Server admin; until then it takes no writes and no sessions, and only operators read it.'

test('an operator archives a workspace from Server admin, asked first, and restores it from the Archived list', async ({ leadPage: page, lead }) => {
  await page.goto('/admin')
  const rows = page.getByTestId('admin-workspace')
  await expect(rows.getByRole('link', { name: 'PA', exact: true })).toBeVisible()
  await expect(option(page, 'PA')).toHaveCount(1)
  await expect(page.getByTestId('archived-workspaces')).toHaveCount(0)

  // Archive… asks first, and Cancel archives nothing.
  await page.getByRole('button', { name: 'Archive PA…' }).click()
  const ask = page.getByRole('dialog', { name: 'Archive PA?' })
  await expect(ask).toBeVisible()
  await expect(ask).toContainText('Project A (PA) leaves every list: the workspace switcher, the Dashboard, the digest and notices.')
  await expect(ask).toContainText('Its agents’ sessions there end, and no new session can name it.')
  await expect(ask).toContainText('Writes in it are refused; operators can still read it.')
  await expect(ask).toContainText('Its history stays whole, and an operator can restore it from the Archived list on this page.')
  await noAxeViolations(page)
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toHaveCount(0)
  expect(want(await lead.web.call('GET', '/v1/workspaces?archived=true'), 200, 'workspace.list').workspaces).toEqual([])
  await expect(rows.getByRole('link', { name: 'PA', exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Archive PA…' }).click()
  await ask.getByRole('button', { name: 'Archive PA' }).click()
  await expect(ask).toHaveCount(0)
  await expect(page.getByText('PA is archived.')).toBeVisible()
  // It leaves the list and the switcher at once, without a reload.
  await expect(option(page, 'PA')).toHaveCount(0)
  await expect(option(page, 'BASIC')).toHaveCount(1)
  await expect(rows.getByRole('link', { name: 'PA', exact: true })).toHaveCount(0)
  // The Archived list shows it, with when it was archived, and Restore.
  const archived = page.getByTestId('archived-workspaces')
  const row = archived.locator('tr, [role="row"], li').filter({ hasText: 'Project A' }).first()
  await expect(row).toContainText('PA')
  const at = want(await lead.web.call('GET', '/v1/workspaces?archived=true'), 200, 'workspace.list').workspaces
  expect(at.map((w: { key: string }) => w.key)).toEqual(['PA'])
  await expect(archived.getByTestId('archived-at')).toHaveAttribute('datetime', new Date(at[0].archived_at).toISOString())
  await noAxeViolations(page)

  // Restore brings it back to the list and the switcher.
  await archived.getByRole('button', { name: 'Restore PA' }).click()
  await expect(page.getByText('PA is restored.')).toBeVisible()
  await expect(rows.getByRole('link', { name: 'PA', exact: true })).toBeVisible()
  await expect(option(page, 'PA')).toHaveCount(1)
  await expect(page.getByTestId('archived-workspaces')).toHaveCount(0)
  expect(want(await lead.web.call('GET', '/v1/workspaces?archived=true'), 200, 'workspace.list').workspaces).toEqual([])
})

test('a page in a workspace archived while someone is in it shows the refusal with the fix, and the switcher drops it', async ({ leadPage: page, lead, context, baton }) => {
  const member = await humanOn(lead.web, 'PA', 'mo', 'member')
  // The operator is writing a ticket in PA when another operator's archive lands.
  await page.goto('/w/PA/new')
  await page.getByLabel('Title').fill('Check the totals before the release')
  await expect(option(page, 'PA')).toHaveCount(1)
  want(await lead.web.call('POST', '/v1/workspaces/PA/archive', {}), 200, 'workspace.archive')
  await page.getByRole('button', { name: 'Create ticket' }).click()
  const refusal = page.getByRole('alert').filter({ hasText: 'The workspace PA is archived.' })
  await expect(refusal).toHaveAttribute('data-code', 'workspace_archived')
  await expect(refusal).toContainText(FIX)
  await expect(refusal).not.toContainText('/v1/')
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  // The refusal drops it from the switcher.
  await expect(option(page, 'PA')).toHaveCount(0)
  await noAxeViolations(page)

  // A member's page in it: the read is refused, with the fix, and nothing to try again.
  await context.clearCookies()
  await context.addCookies([member.browserCookie(baton.url)])
  await page.goto('/w/PA/board')
  const state = page.getByTestId('error-state').first()
  await expect(state).toHaveAttribute('data-code', 'workspace_archived')
  await expect(state).toContainText('The workspace PA is archived.')
  await expect(state).toContainText(FIX)
  await expect(page.getByTestId('try-again')).toHaveCount(0)
  await expect(option(page, 'PA')).toHaveCount(0)
  await noAxeViolations(page)
})

/** A day as the banner says it: "11 Nov", with the year when it is not this one. */
function day(at: number): string {
  const d = new Date(at)
  const month = d.toLocaleString('en-GB', { month: 'short' }).slice(0, 3)
  return d.getFullYear() === new Date().getFullYear() ? `${d.getDate()} ${month}` : `${d.getDate()} ${month} ${d.getFullYear()}`
}

// An archived workspace's pages say so, to an operator, its only reader
// (R397, BAT-150): the board's banner with Restore, the Archived chip in the
// switcher (not on a phone's tile-only switcher) and beside the other pages'
// titles, no +, the board's mark reads Archived, and Config offers no way
// into the editor. Restore on the banner restores it, as Server admin's
// does, and the board becomes live.
test('an archived workspace says so: the board’s banner with Restore, the chip elsewhere, no +', async ({ leadPage: page, lead }, info) => {
  const phone = info.project.name === 'phone'
  const key = await newTicket(lead.web, 'Check the totals before the release')
  want(await lead.web.call('POST', '/v1/workspaces/PA/archive', {}), 200, 'workspace.archive')
  const at = want(await lead.web.call('GET', '/v1/workspaces?archived=true'), 200, 'workspace.list').workspaces[0].archived_at

  await page.goto('/w/PA/board')
  const banner = page.getByTestId('archived-banner')
  await expect(banner).toHaveText(`Project A is archived: read-only since ${day(at)}.Restore`)
  const switcher = page.getByTestId('workspace-switcher')
  await expect(switcher).toHaveAttribute('aria-label', 'Switch workspace: PA · Project A, archived')
  // The chip sits in the switcher's name: shown beside it on a desktop; on a
  // phone the name, chip and all, gives way to the tile alone.
  await expect(switcher.getByTestId('archived-chip')).toHaveCount(1)
  const nameBox = (await page.getByTestId('workspace-switcher-name').boundingBox())!
  if (phone) expect(nameBox.width).toBeLessThanOrEqual(1)
  else await expect(switcher.getByTestId('archived-chip')).toBeVisible()
  await expect(option(page, 'PA')).toHaveCount(0)
  await expect(page.getByTestId('live-mark')).toHaveText('Archived')
  await expect(page.locator('[data-quick-actions]')).toHaveCount(0)
  await expect.soft(page).toHaveTitle(/PA board \(archived\) · Baton$/)
  await noAxeViolations(page)

  // A ticket: the chip after the crumbs; no banner, no +.
  await page.goto(`/t/${key}`)
  await expect(page.getByTestId('ticket-crumbs').getByTestId('archived-chip')).toBeVisible()
  await expect(banner).toHaveCount(0)
  await expect(page.locator('[data-quick-actions]')).toHaveCount(0)
  await expect.soft(page).toHaveTitle(new RegExp(`${key} Check the totals before the release \\(archived\\) · Baton$`))

  // Config: the chip by its title, Restore, and no way into the editor.
  await page.goto('/w/PA/admin/config')
  await expect(page.locator('main h1').getByTestId('archived-chip')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Restore Project A' })).toBeVisible()
  await expect(page.getByTestId('config-workflow')).toHaveCount(0)
  await expect(page.getByTestId('cfg-open-editor')).toHaveCount(0)
  await expect.soft(page).toHaveTitle(/PA config \(archived\) · Baton$/)
  await noAxeViolations(page)

  // The board's Workflow link opens the editor read-only: its words say
  // the workspace is archived, as the banner does, with Restore.
  const words = `is archived: read-only since ${day(at)}.`
  await page.goto('/w/PA/admin/workflow')
  await expect.soft(page.getByTestId('wf-readonly')).toHaveText(`How tickets move on PA’s board. PA ${words}`)
  await expect.soft(page.getByRole('button', { name: 'Restore Project A' })).toBeVisible()
  await expect.soft(page).toHaveTitle(/PA workflow \(archived\) · Baton$/)

  // Config's JSON says so too; Restore there, and the focus goes to the
  // page's main region, not to its body, as the button goes.
  await page.goto('/w/PA/admin/config#json')
  await expect.soft(page.getByText(`PA ${words}`)).toBeVisible()
  await page.getByRole('button', { name: 'Restore Project A' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText('PA is restored.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Restore Project A' })).toHaveCount(0)
  await expect.soft.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('main')
  await expect.soft(page).toHaveTitle(/PA config · Baton$/)

  // Archived again, the board open in two tabs. Restore on one's banner:
  // restored, the board is live again, and the focus is on the main region.
  want(await lead.web.call('POST', '/v1/workspaces/PA/archive', {}), 200, 'workspace.archive')
  await page.goto('/w/PA/board')
  const other = await page.context().newPage()
  await other.goto('/w/PA/board')
  await expect(other.getByTestId('archived-banner')).toBeVisible()
  await banner.getByRole('button', { name: 'Restore' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText('PA is restored.')).toBeVisible()
  await expect(banner).toHaveCount(0)
  await expect(page.getByTestId('live-mark')).toHaveText('Live')
  await expect(page.locator('[data-quick-actions]')).toHaveCount(1)
  await expect(switcher.getByTestId('archived-chip')).toHaveCount(0)
  await expect(switcher).toHaveAttribute('aria-label', 'Switch workspace: PA · Project A')
  await expect.soft.poll(() => page.evaluate(() => document.activeElement?.id)).toBe('main')
  await expect.soft(page).toHaveTitle(/PA board · Baton$/)
  expect(want(await lead.web.call('GET', '/v1/workspaces?archived=true'), 200, 'workspace.list').workspaces).toEqual([])

  // The other tab's Restore answers that PA is not archived: it reads the
  // workspace and the board again, and catches up.
  await other.getByTestId('archived-banner').getByRole('button', { name: 'Restore' }).click()
  await expect.soft(other.getByTestId('archived-banner')).toHaveCount(0)
  await expect.soft(other.getByTestId('live-mark')).toHaveText('Live')
  await expect.soft(other.locator('[data-quick-actions]')).toHaveCount(1)
  await expect.soft(other.getByText('is not archived')).toHaveCount(0)
  await expect.soft(other).toHaveTitle(/PA board · Baton$/)
  await other.close()
})

// The pictures (BATON_SCREENS): the operator's view, Slate light and Graphite dark.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`archive and restore screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    await setLook(lead, look, { page, path: '/admin' })
    await page.locator('#workspaces').scrollIntoViewIfNeeded()
    await shot('02-operator-server-admin-archive')
    await page.getByRole('button', { name: 'Archive PA…' }).click()
    await expect(page.getByRole('dialog', { name: 'Archive PA?' })).toBeVisible()
    await shot('03-operator-archive-question')
    await page.getByRole('dialog').getByRole('button', { name: 'Archive PA' }).click()
    await expect(page.getByTestId('archived-workspaces')).toBeVisible()
    // The toast and the phone's add button would cover the row: let the toast go, and centre the list.
    await page.getByText('PA is archived.').waitFor({ state: 'hidden', timeout: 15_000 }).catch(() => {})
    await page.getByTestId('archived-workspaces').evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('04-operator-archived-list-restore')
    want(await lead.web.call('POST', '/v1/workspaces/PA/restore', {}), 200, 'workspace.restore')
    await page.goto('/w/PA/new')
    await page.getByLabel('Title').fill('Check the totals before the release')
    want(await lead.web.call('POST', '/v1/workspaces/PA/archive', {}), 200, 'workspace.archive')
    await page.getByRole('button', { name: 'Create ticket' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'archived' })).toBeVisible()
    await page.getByRole('alert').filter({ hasText: 'archived' }).scrollIntoViewIfNeeded()
    await shot('05-operator-page-in-archived-workspace')
  })

  // An archived workspace's board, a ticket and Config (R397), in Graphite dark.
  test(`archived workspace pages screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out || theme !== 'graphite-dark', 'captures run with BATON_SCREENS, in Graphite dark')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const key = await newTicket(lead.web, 'Check the totals before the release')
    await setLook(lead, look, { page, path: '/admin' })
    want(await lead.web.call('POST', '/v1/workspaces/PA/archive', {}), 200, 'workspace.archive')
    await page.goto('/w/PA/board')
    await expect(page.getByTestId('archived-banner')).toBeVisible()
    await expect(page.getByTestId('live-mark')).toHaveText('Archived')
    await shot('06-operator-archived-board')
    await page.goto(`/t/${key}`)
    await expect(page.getByTestId('ticket-crumbs').getByTestId('archived-chip')).toBeVisible()
    await shot('07-operator-archived-ticket')
    await page.goto('/w/PA/admin/config')
    await expect(page.locator('main h1').getByTestId('archived-chip')).toBeVisible()
    await shot('08-operator-archived-config')
  })
}
