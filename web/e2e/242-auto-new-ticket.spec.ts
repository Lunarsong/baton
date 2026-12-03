// Playwright spec 242-auto-new-ticket (BAT-225): New ticket's Assignees
// starts at Automatic. The line under it follows the draft as the person
// writes: not sure with one similar ticket, then the board's pick once a
// fuller goal matches two tickets impl-2 worked on (assignee.suggest ranks
// the same title, goal and type as ticket.create, so the preview and the
// pick agree); State turns to Ready, and Create
// sends assign auto with no assignees. The toast and the ticket's line say
// what the server picked; the line's Change opens the Assign dialog, and a
// pick by hand drops the line. A named pick sends its assignees and no
// assign auto; Backlog with Automatic says the board picks nobody. Where
// the move into Ready needs a role the person does not hold, State's hint
// says, by assignee.suggest's files_in, that it files in Backlog and why,
// and Create files it there. Graphite dark and light, axe on the form, the
// open picker and the ticket's line.
//
// W1_SHOTS names a folder for the pictures beside the design's
// assign-newt-C and assign-tkt-C (w1-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page, Request } from '@playwright/test'
import { want } from './support/api'
import { config } from './support/approve'
import { assignWorld, ticketWithPaths, toDone, workOn, type AssignWorld } from './support/assign'
import { expect, test } from './support/fixtures'
import { moveTo } from './support/needs'
import { openPicker, pickIn } from './support/picker'
import { setLook, type Theme } from './support/ticket'

const shots = process.env.W1_SHOTS
const TITLE = 'Gift card balance is wrong after a partial refund'
// A goal that matches one ticket impl-2 worked on: the board is not sure.
const UNSURE_GOAL = 'The gift card balance is right after a partial refund.'
// A goal that matches two: the board is sure of impl-2.
const GOAL = 'The gift card balance shows the right amount after a partial refund.'

/** One more gift card ticket impl-2 worked on, so that a draft with a goal can be sure. */
async function oneMore(lead: Parameters<typeof assignWorld>[0], w: AssignWorld): Promise<void> {
  const t = await ticketWithPaths(lead, 'Gift card balance shows the old amount after a refund is paid', 'The gift card balance shows the new amount after a refund.', ['giftcards/balance.go'])
  await moveTo(lead, t, 'ready')
  await workOn(t, [w.impl2])
  await toDone(lead, t)
}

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

const hint = (picker: Locator) => picker.locator('[id$="-hint"]')

/** The body of the next ticket.create the page sends. */
function created(page: Page): Promise<Record<string, unknown>> {
  return page
    .waitForRequest((r: Request) => r.method() === 'POST' && /\/v1\/workspaces\/PA\/tickets$/.test(r.url()))
    .then((r) => r.postDataJSON() as Record<string, unknown>)
}

test('Automatic names the board’s pick as the person writes, files in Ready, and the ticket says whom it assigned; Change opens the Assign dialog @webkit', async ({ leadPage: page, lead }) => {
  await oneMore(lead.web, await assignWorld(lead.web))
  const form = page.getByTestId('new-ticket')
  const picker = form.getByTestId('new-assignees')

  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/new' })
    await expect(picker.locator('[data-testid="picker-chip"][data-value="@automatic"]')).toBeVisible()
    await expect(form.getByTestId('new-state')).toHaveValue('ready')
    // A bug, as the tickets impl-2 worked on are.
    await form.getByLabel('Type').selectOption('bug')
    await form.getByLabel('Title').fill(TITLE)
    if (theme === 'dark') {
      await form.getByLabel(/^Goal/).fill(UNSURE_GOAL)
      await expect(hint(picker)).toHaveText(
        // plan-1 holds the coordinator role here: Create would ask it.
        'Automatic: nobody yet. The board is not sure (best match impl-2, 1 similar ticket). The coordinator, plan-1, will be asked to assign it.',
      )
      await expect(picker.locator('[data-testid="picker-chip"][data-value="@automatic"]')).toBeVisible()
    }
    await form.getByLabel(/^Goal/).fill(GOAL)
    await expect(hint(picker)).toHaveText(/^Automatic: impl-2 · worked on \d+ similar tickets: PA-\d+/)
    // As design C draws it: the pick in bold, each key a link that opens in a new tab, so the draft stays.
    await expect(hint(picker).locator('b')).toHaveText('impl-2')
    await expect(hint(picker).getByRole('link', { name: /^PA-\d+$/ }).first()).toHaveAttribute('target', '_blank')
    await expect(form.getByTestId('new-state').locator('..')).toContainText('Automatic files it in Ready, where agents see it.')
    await axe(page, '[data-testid="new-ticket"]')
    // The picture frames State, Assignees and Create, as the design does.
    await form.getByRole('button', { name: 'Create ticket' }).scrollIntoViewIfNeeded()
    if (theme === 'dark') await shot(page, 'newt')
    // The open picker: Automatic on top, chosen, its line under it.
    const panel = await openPicker(picker)
    const first = panel.locator('[role="option"]').first()
    await expect(first).toHaveAttribute('data-value', '@automatic')
    await expect(first).toHaveAttribute('aria-selected', 'true')
    await expect(first).toContainText('impl-2')
    await axe(page, '[data-testid="new-ticket"]')
    if (theme === 'dark') await shot(page, 'newt-open')
    await page.keyboard.press('Escape')
    await expect(panel).toHaveCount(0)
  }

  const sent = created(page)
  await form.getByRole('button', { name: 'Create ticket' }).click()
  const body = await sent
  expect(body.assign).toBe('auto')
  expect(body.assignees ?? []).toEqual([])
  await expect(page.getByRole('status').filter({ hasText: /PA-\d+ created in Ready and assigned automatically to impl-2\./ })).toBeVisible()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = /\/t\/(PA-\d+)$/.exec(page.url())![1]
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect([t.state, t.assignees]).toEqual(['ready', ['impl-2']])
  // The ticket's line in Graphite dark, as the design shows it.
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${key}` })

  // The ticket's line: whom and why, the keys links, then Change.
  const line = page.getByTestId('auto-assigned')
  await expect(line).toContainText(/Assigned automatically to impl-2 · worked on \d+ similar tickets/)
  await expect(line.getByRole('link', { name: /^PA-\d+$/ }).first()).toBeVisible()
  await axe(page, '[data-testid="auto-assigned"]')
  await shot(page, 'tkt')
  await line.getByTestId('auto-change').click()
  const assign = page.getByTestId('assign-form')
  await expect(assign).toBeVisible()
  await pickIn(assign.getByTestId('assignees-picker'), 'impl-2')
  await pickIn(assign.getByTestId('assignees-picker'), 'impl-1')
  await assign.getByTestId('assign-save').click()
  await expect(assign).toBeHidden()
  await expect(line).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.assignees).toEqual(['impl-1'])
})

test('a named pick sends its assignees and no assign auto; Backlog with Automatic says the board picks nobody, and Automatic again turns State back to Ready', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  await page.goto('/w/PA/new')
  const form = page.getByTestId('new-ticket')
  const picker = form.getByTestId('new-assignees')
  await form.getByLabel('Title').fill(TITLE)
  await form.getByLabel(/^Goal/).fill(GOAL)

  await form.getByTestId('new-state').selectOption('backlog')
  await expect(hint(picker)).toHaveText('Automatic files a ticket in Ready. In Backlog, the board picks nobody: choose Ready, or name its assignees.')

  // A named pick takes Automatic's place; Automatic again turns State back to ready.
  const chips = () => picker.getByTestId('picker-chip').evaluateAll((cs) => cs.map((c) => c.getAttribute('data-value')))
  await pickIn(picker, 'impl-1')
  expect(await chips()).toEqual(['impl-1'])
  await expect(hint(picker)).toHaveCount(0)
  await pickIn(picker, '@automatic')
  expect(await chips()).toEqual(['@automatic'])
  await expect(form.getByTestId('new-state')).toHaveValue('ready')
  await pickIn(picker, 'impl-1')
  expect(await chips()).toEqual(['impl-1'])
  const sent = created(page)
  await form.getByRole('button', { name: 'Create ticket' }).click()
  const body = await sent
  expect(body.assign).toBeUndefined()
  expect(body.assignees).toEqual(['impl-1'])
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  await expect(page.getByTestId('auto-assigned')).toHaveCount(0)
})

test('a guard that keeps the draft out of Ready: State says it files in Backlog, and why, as the server judges it; Create files it there @webkit', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const e of cfg.workflow.transitions) if (e.to === 'ready') e.guards = { ...(e.guards ?? {}), allowed_roles: ['gatekeeper'] }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: `e2e:242:roles:${Date.now()}`, expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const form = page.getByTestId('new-ticket')
  const state = form.getByTestId('new-state').locator('..')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/new' })
    await expect(form.getByTestId('new-state')).toHaveValue('ready')
    // Before the server's answer, Ready is promised only where it may go.
    await expect(state).toContainText('Automatic files it in Ready if it may move there, where agents see it.')
    await form.getByLabel('Type').selectOption('bug')
    await form.getByLabel('Title').fill(TITLE)
    await form.getByLabel(/^Goal/).fill(GOAL)
    await expect(state).toContainText('Automatic files it in Backlog: the move needs the role gatekeeper. Agents see it once it is in Ready.')
    await axe(page, '[data-testid="new-ticket"]')
    if (theme === 'dark') {
      await form.getByRole('button', { name: 'Create ticket' }).scrollIntoViewIfNeeded()
      await shot(page, 'newt-guard')
    }
  }
  const sent = created(page)
  await form.getByRole('button', { name: 'Create ticket' }).click()
  expect((await sent).assign).toBe('auto')
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = new URL(page.url()).pathname.split('/').pop()!
  expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.state).toBe('backlog')
})
