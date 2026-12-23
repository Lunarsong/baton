// An answer held for the undo window, in the places the other specs leave
// out (BAT-217): a batch left for the list, a ticket's card closed, a
// phone's Decide where another card is opened, a Dashboard row drawn again
// by Group by, and sign-out. Each goes once and is said; after Undo none
// goes. The Dashboard says the same of a decision as of an approval.
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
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
  await expect(toast(page)).toContainText('2 sent.')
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
  await expect(toast(page)).toContainText(`Sent: ${w.a}, A`)
  expect(await w.answers(w.a)).toBe(1)
  await expect(row).toHaveAttribute('data-state', 'answered')
})

test('on a phone’s Decide, opening another card sends the one held, under its own decision @phone', async ({ leadPage: page, lead }) => {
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
  await expect(toast(page)).toContainText(`Sent: ${w.a}, B`)
  await expect(page.getByTestId('undo')).toHaveCount(0)
  await shot(page, 'r-queue-left-dark')
  expect([await w.answers(w.a), await w.answers(w.b)]).toEqual([1, 0])
})

test.describe(() => {
  test.use({ demo: false })
  test('held on the Dashboard, an answer outlives Group by: the tab closes and it goes once @desktop @webkit', async ({ context, leadPage: page, lead, browserName }) => {
    want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
    const w = await two(lead.web)
    want(await lead.web.call('POST', `/v1/decisions/${w.b}/answers`, { kind: 'option', option: 'A', expected_version: (await decision(lead.web, w.b)).version, idempotency_key: `e2e:${w.b}` }), 201, 'decision.answer')
    const tab = await context.newPage()
    await tab.goto('/')
    const row = tab.locator(`li[data-object="${w.a}"]`)
    await row.getByTestId('needs-row-link').click()
    await row.getByTestId('option').nth(1).click()
    await row.getByTestId('send').click()
    await expect(tab.getByTestId('needs-sent')).toContainText(`Sending ${w.a} in`)
    await expect(row).toBeHidden()
    await shot(tab, 'r-decision-sending-dark')
    await tab.getByTestId('needs-group').getByText('Project', { exact: true }).click()
    await expect(tab.getByTestId('needs-sent')).toContainText(`Sending ${w.a} in`)
    expect(await w.state(w.a)).toBe('open')
    await tab.close(browserName === 'webkit' ? {} : { runBeforeUnload: true })
    await expect.poll(() => w.state(w.a)).toBe('answered')
    expect(await w.answers(w.a)).toBe(1)
  })
})

test('signing out sends what is held, before the session ends @desktop @webkit', async ({ leadPage: page, lead }) => {
  const w = await two(lead.web)
  await page.goto(`/d/${w.a}`)
  await page.getByTestId('decision-card').getByTestId('option').nth(1).click()
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await page.getByTestId('account-menu').click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login/)
  await expect(toast(page)).toContainText(`Sent: ${w.a}, B`)
  expect(await w.answers(w.a)).toBe(1)
})
