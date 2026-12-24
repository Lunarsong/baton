// An answer held for the undo window, in the places the other specs leave
// out (BAT-217): a batch left for the list, a ticket's card closed, a
// phone's Decide where another card is opened, a Dashboard row drawn again
// by Group by, and sign-out. Each counts on, goes once and is said; after Undo none
// goes, and what sign-out cuts never goes in the next session. The Dashboard says the same of a decision as of an approval.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { config, propose, proposal } from './support/approve'
import { decision, queueItems, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket } from './support/ticket'
import { shot } from './support/weighIn'

async function two(lead: WebClient) {
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await newTicket(lead, 'Gift card codes at checkout', { goal: 'Codes at checkout.' })
  const a = await raise(impl.session, { question: 'Which rounding mode do receipts use?', urgency: 'urgent', blocks: [ticket] })
  const b = await raise(impl.session, { question: 'Do gift cards apply before shipping?', urgency: 'high' })
  return { ticket, a: a.key as string, b: b.key as string, state: async (d: string) => (await decision(impl.session, d)).state, answers: async (d: string) => ((await decision(impl.session, d)).answers ?? []).length }
}
const toast = (page: Page) => page.getByTestId('toast')

test('a batch left for the list while it is held goes once and a toast counts it; after Undo nothing goes @desktop @webkit', async ({ leadPage: page, lead }) => {
  const w = await two(lead.web)
  await page.goto('/decide')
  await expect(queueItems(page)).toHaveCount(2)
  const batch = async () => {
    await page.getByTestId('batch-toggle').click()
    for (const k of [w.a, w.b]) await page.locator(`[data-testid="decision-card"][data-key="${k}"]`).getByTestId('option').first().click()
    await page.getByTestId('batch-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('undo')).toBeVisible()
  }
  await batch()
  await page.getByTestId('undo').click()
  await page.getByTestId('batch-toggle').click()
  await expect(queueItems(page)).toHaveCount(2)
  expect([await w.state(w.a), await w.state(w.b)]).toEqual(['open', 'open'])
  await batch()
  await page.getByTestId('batch-toggle').click()
  await expect(page.getByTestId('held-words')).toContainText('Sending 2 answers, in')
  await expect(toast(page)).toContainText('Sent: 2 answers.', { timeout: 15_000 })
  expect([await w.answers(w.a), await w.answers(w.b)]).toEqual([1, 1])
  await expect(queueItems(page)).toHaveCount(0)
})

test('a ticket’s decision card closed while its answer is held sends it once and says so; after Undo it does not @desktop @webkit', async ({ leadPage: page, lead }) => {
  const w = await two(lead.web)
  await openTicket(page, w.ticket)
  const row = page.getByTestId('block-decision').filter({ hasText: w.a })
  const card = page.getByTestId('in-place-dialog')
  const hold = async () => {
    await row.getByTestId('block-answer').click()
    await card.getByTestId('option').first().click()
    await card.getByTestId('send').click()
    await expect(page.getByTestId('undo')).toBeVisible()
  }
  const close = () => page.keyboard.press('Escape')
  await hold()
  await page.getByTestId('undo').click()
  await close()
  await expect(card).toHaveCount(0)
  expect(await w.state(w.a)).toBe('open')
  await hold()
  await close()
  await expect(card).toHaveCount(0)
  await expect(page.getByTestId('held-words')).toContainText(`Sending ${w.a}, A`)
  await expect(toast(page)).toContainText(`Sent: ${w.a}, A`, { timeout: 15_000 })
  expect(await w.answers(w.a)).toBe(1)
  await expect(row).toHaveAttribute('data-state', 'answered')
})

test('on a phone’s Decide, opening another card leaves the one held counting, and it goes under its own decision @phone', async ({ leadPage: page, lead }) => {
  const w = await two(lead.web)
  await page.goto('/decide')
  const card = page.getByTestId('queue-card')
  await expect(card).toHaveAttribute('data-key', w.a)
  const other = (k: string) => page.locator(`[data-testid="decide-row"][data-key="${k}"]`)
  await card.getByTestId('option').nth(1).tap()
  await page.getByTestId('send').tap()
  await expect(page.getByTestId('undo')).toBeVisible()
  await shot(page, 'r-queue-held-dark')
  await other(w.b).getByRole('link').first().click()
  await expect(card).toHaveAttribute('data-key', w.b)
  await expect(page.getByTestId('held-words')).toContainText(`Sending ${w.a}, B`)
  await expect(page.getByTestId('undo')).toHaveCount(0)
  await shot(page, 'r-queue-left-dark')
  await expect(toast(page)).toContainText(`Sent: ${w.a}, B`, { timeout: 15_000 })
  expect([await w.answers(w.a), await w.answers(w.b)]).toEqual([1, 0])
})

test.describe(() => {
  test.use({ demo: false })
  test('held on the Dashboard, an answer outlives Group by: the tab closes and it goes once @desktop @webkit', async ({ context, leadPage: _, lead, browserName }) => {
    want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
    const w = await two(lead.web)
    // Start here holds the first; this one is in its section, which Group by draws again.
    const tab = await context.newPage()
    await tab.goto('/')
    const row = tab.locator(`li[data-object="${w.b}"]`)
    await row.getByTestId('needs-row-link').click()
    await row.getByTestId('option').nth(1).click()
    await row.getByTestId('send').click()
    await expect(tab.getByTestId('needs-sent')).toContainText(`Sending ${w.b} in`)
    await expect(row).toBeHidden()
    await shot(tab, 'r-decision-sending-dark')
    await tab.getByTestId('needs-group').getByText('Project', { exact: true }).click()
    await expect(tab.getByTestId('needs-sent')).toContainText(`Sending ${w.b} in`)
    expect(await w.state(w.b)).toBe('open')
    await tab.close(browserName === 'webkit' ? {} : { runBeforeUnload: true })
    await expect.poll(() => w.state(w.b)).toBe('answered')
    expect(await w.answers(w.b)).toBe(1)
  })
})

test('signing out sends what is held, before the session ends, and the sign-in page says nothing of it @desktop @webkit', async ({ leadPage: page, lead }) => {
  const w = await two(lead.web)
  await page.goto(`/d/${w.a}`)
  await page.getByTestId('decision-card').getByTestId('option').nth(1).click()
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await page.getByTestId('account-menu').click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login/)
  await expect(page.getByLabel('Password')).toBeVisible()
  expect(await w.answers(w.a)).toBe(1)
  // It went: the sign-in page has nothing to say of it.
  await expect(toast(page)).toHaveCount(0)
  await expect(page.getByTestId('login-unconfirmed')).toHaveCount(0)
})

test('a batch of approvals that sign-out cuts sends no more of it in the next session, and says what did not go @desktop', async ({ leadPage: page, lead }) => {
  const mo = await humanOn(lead.web, 'PA', 'mo', 'admin')
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const base = await config(lead.web)
  const keys: string[] = []
  for (const l of ['one', 'two', 'three']) keys.push(await propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: { ...base.config, labels: [...base.config.labels, l] } }, { ws: 'PA' }, `Label ${l}.`))
  // A slow server: each is stored at once and answered four seconds later, so sign-out's five end within the second.
  // The first is refused, so it is not one that went.
  let first = true
  await page.route(/\/v1\/proposals\/[^/]+\/deny$/, async (route) => {
    const refused = first
    first = false
    const response = refused ? undefined : await route.fetch()
    await new Promise((r) => setTimeout(r, 4000))
    await route.fulfill(refused ? { status: 409, contentType: 'application/problem+json', json: { type: 'about:blank', title: 'Conflict', status: 409, code: 'request_closed', detail: 'It closed meanwhile.', fix: '', retryable: false } } : { response })
  })
  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  const batch = page.getByTestId('approve-batch')
  const deny = batch.getByText('Deny', { exact: true })
  await expect(deny).toHaveCount(3)
  for (let i = 0; i < 3; i++) await deny.nth(i).click()
  for (let i = 0; i < 3; i++) await batch.locator('textarea').nth(i).fill('Not now.')
  await page.getByTestId('approve-batch-send-bar').getByTestId('send').click()
  await page.getByTestId('account-menu').click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login/, { timeout: 10_000 })
  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Password', { exact: true }).fill(lead.password)
  await page.getByRole('button', { name: /^Sign in/ }).click()
  await expect(page).not.toHaveURL(/\/login/)
  await expect(toast(page)).toHaveText(/^Signed out before all were sent: 1 of 3 went\. Not approved or denied: PA-P\d, PA-P\d\.$/, { timeout: 10_000 })
  await page.waitForTimeout(500)
  const states = await Promise.all(keys.map(async (k) => (await proposal(mo, k)).state))
  expect(states.sort()).toEqual(['denied', 'pending', 'pending'])
})

test('a proposal’s denial, and a batch of them, whose page is left counts on, then goes and says so @desktop', async ({ leadPage: page, lead }) => {
  const mo = await humanOn(lead.web, 'PA', 'mo', 'admin')
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const base = await config(lead.web)
  const keys: string[] = []
  for (const l of ['one', 'two', 'three']) keys.push(await propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: { ...base.config, labels: [...base.config.labels, l] } }, { ws: 'PA' }, `Label ${l}.`))
  const leave = () => page.getByRole('link', { name: /^Dashboard/ }).first().click()
  await page.goto(`/p/${keys[0]}`)
  await page.getByTestId('choose-deny').click()
  await page.getByTestId('deny-reason').fill('Not now.')
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await leave()
  await expect(toast(page)).toHaveText(`Sent: your denial of ${keys[0]}.`, { timeout: 15_000 })
  expect((await proposal(mo, keys[0])).state).toBe('denied')

  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  const batch = page.getByTestId('approve-batch')
  const deny = batch.getByText('Deny', { exact: true })
  await expect(deny).toHaveCount(2)
  for (let i = 0; i < 2; i++) await deny.nth(i).click()
  for (let i = 0; i < 2; i++) await batch.locator('textarea').nth(i).fill('Not now.')
  await page.getByTestId('approve-batch-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await leave()
  await expect(toast(page)).toHaveText('Sent: your answers to 2 approvals.', { timeout: 15_000 })
  expect((await proposal(mo, keys[2])).state).toBe('denied')
})
