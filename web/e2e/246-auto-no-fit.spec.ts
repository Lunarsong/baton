// Playwright spec 246-auto-no-fit (BAT-225): when the board picks nobody,
// New ticket's line says why before Create ("Automatic: nobody yet. No
// agent has worked on a ticket like this yet. ..."), Create still sends
// assign auto, the toast says the ticket is not assigned and why, and the
// ticket's line says what happens instead, with Change, which opens the
// Assign dialog so a person assigns by hand. Without a goal the
// server files the ticket in Backlog (auto_not_ready) and the toast passes
// its words on. A new server with no history needs no setup for any of it.
// Graphite dark and light, axe on the line before Create and on the
// ticket's line.
//
// W1_SHOTS names a folder for the pictures beside the design's
// assign-none-C (w1-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page, Request } from '@playwright/test'
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { setLook, type Theme } from './support/ticket'

const shots = process.env.W1_SHOTS
const TITLE = 'Weekly digest mail lists archived projects'
const NO_HISTORY = 'Not assigned: no agent has worked on a ticket like this yet. Any agent whose role may start it can take it now it is in Ready.'

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const at = `${test.info().project.name}-${page.viewportSize()!.width}`
  await page.screenshot({ path: join(shots, `w1-${name}-${at}.png`), animations: 'disabled' })
}

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

function created(page: Page): Promise<Record<string, unknown>> {
  return page
    .waitForRequest((r: Request) => r.method() === 'POST' && /\/v1\/workspaces\/PA\/tickets$/.test(r.url()))
    .then((r) => r.postDataJSON() as Record<string, unknown>)
}

test('with no agent that fits, the line says why before Create, the toast says the ticket is not assigned, and the ticket’s line says who may take it @webkit', async ({ leadPage: page, lead }) => {
  const form = page.getByTestId('new-ticket')
  const picker = form.getByTestId('new-assignees')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/new' })
    await form.getByLabel('Title').fill(TITLE)
    await form.getByLabel(/^Goal/).fill('The digest lists only live projects.')
    await expect(picker.locator('[id$="-hint"]')).toHaveText(
      'Automatic: nobody yet. No agent has worked on a ticket like this yet. Any agent whose role may start it can take it once it is in Ready.',
    )
    await axe(page, '[data-testid="new-ticket"]')
    await form.getByRole('button', { name: 'Create ticket' }).scrollIntoViewIfNeeded()
    if (theme === 'dark') await shot(page, 'none-newt')
  }
  const sent = created(page)
  await form.getByRole('button', { name: 'Create ticket' }).click()
  expect((await sent).assign).toBe('auto')
  await expect(page.getByRole('status').filter({ hasText: /PA-\d+ created in Ready\. Not assigned: no agent has worked on a ticket like this yet\./ })).toBeVisible()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = /\/t\/(PA-\d+)$/.exec(page.url())![1]

  const line = page.getByTestId('auto-assigned')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    await expect(line).toContainText(NO_HISTORY)
    await expect(line).not.toHaveAttribute('data-sure', /.*/)
    await expect(line.getByTestId('auto-change')).toBeVisible()
    await axe(page, '[data-testid="auto-assigned"]')
    if (theme === 'dark') await shot(page, 'none')
  }
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect([t.state, t.assignees ?? []]).toEqual(['ready', []])

  // Change opens the Assign dialog, so a person assigns by hand; the line then goes.
  await line.getByTestId('auto-change').click()
  const assign = page.getByTestId('assign-form')
  await expect(assign).toBeVisible()
  await axe(page, '[data-testid="assign-form"]')
  await pickIn(assign.getByTestId('assignees-picker'), 'lead')
  await assign.getByTestId('assign-save').click()
  await expect(assign).toBeHidden()
  await expect(line).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.assignees).toEqual(['lead'])
})

test('without a goal Automatic files the ticket in Backlog, and the toast passes the server’s words on', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/new')
  const form = page.getByTestId('new-ticket')
  await form.getByLabel('Title').fill(TITLE)
  await expect(form.getByTestId('new-state').locator('..')).toContainText("Automatic files it in Backlog: ready's required fields are not all filled.")
  const sent = created(page)
  await form.getByRole('button', { name: 'Create ticket' }).click()
  expect((await sent).assign).toBe('auto')
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = /\/t\/(PA-\d+)$/.exec(page.url())![1]
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect(t.state).toBe('backlog')
  await expect(page.getByRole('status').filter({ hasText: new RegExp(`^${key} created\\. \\S`) })).toBeVisible()
})
