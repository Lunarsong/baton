// Playwright test 330 (BAT-185; BAT-D131's option A): what agents decided
// without the viewer is on the Ratify tab, one card for each agent, in its
// number and in no other. Each line says where it can be seen and when it
// stands; Confirm, Confirm all and Change… wait out their undo window where
// they were pressed; a card of many is folded; and the decision's own page
// says that nothing waits, and takes a change in words. Dark, then light;
// axe on both; the keys.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { decision } from './support/decision'
import { expect, test } from './support/fixtures'
import { key, openTicket, scrollsSideways, setLook } from './support/ticket'

test.use({ demo: false })

const CALLS: [string, string][] = [
  ['Receipts older than two years open as PDF only', 'pull request 47'],
  ['A gift card’s balance is read once a minute, not on each page', 'pull request 49'],
  ['The plain-text email keeps the last four characters of the code', 'pull request 52'],
]

/** The undo window from now on, on the page that is open. */
const undoWindow = (page: Page, ms: number) => page.evaluate((m) => void ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = m), ms)

test('what agents decided without the viewer is confirmed, changed or left to stand, and never waits on them @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const phone = test.info().project.name === 'phone'
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer', ['read', 'write', 'decide'])
  const ticket = async (title: string) => want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title, priority: 'normal', idempotency_key: key('t') }), 201, 'ticket').ticket.key as string
  const record = async (who: typeof impl, decided: string, source: string, on: string) =>
    want(await who.session.call('POST', '/v1/workspaces/PA/decisions/record-own', { kind: 'technical', decided, why: 'The simplest that keeps what was asked.', source, tickets: [on], unrelated_to_all: true, idempotency_key: key('own') }), 201, 'record').decision.key as string
  const mine: string[] = []
  const on: string[] = []
  for (const [d, source] of CALLS) {
    on.push(await ticket(`Work on ${source}`))
    mine.push(await record(impl, d, source, on.at(-1)!))
  }
  await setLook(lead, { theme: 'dark', palette: 'graphite' }, { page, path: '/decide?tab=ratify' })
  const card = (by: string) => page.locator(`[data-testid="own-card"][data-agent="${by}"]`)
  const row = (k: string) => page.locator(`[data-testid="own-row"][data-key="${k}"]`)
  const tab = page.getByRole('tab', { name: /^Ratify/ }).or(page.getByRole('radio', { name: /^Ratify/ })).or(page.getByRole('button', { name: /^Ratify/ })).first()

  await expect(card('impl-1').getByRole('heading')).toHaveText('3 decided without you, by impl-1')
  await expect(card('impl-1').getByTestId('own-words')).toHaveText('Nothing waits on you. Each stands by itself after 7 days.')
  // The newest first, each with its ticket, where it can be seen and its day.
  await expect(card('impl-1').getByTestId('own-row')).toHaveCount(3)
  expect(await card('impl-1').getByTestId('own-row').evaluateAll((es) => es.map((e) => (e as HTMLElement).dataset.key))).toEqual([...mine].reverse())
  await expect(row(mine[2]).getByTestId('own-line')).toHaveText(new RegExp(`^${on[2]} · pull request 52 · stands on \\d{1,2} [A-Z][a-z]{2}$`))
  // In the tab's number, and in no other.
  await expect(tab).toContainText('3')
  expect((want(await lead.web.call('GET', '/v1/needs?fields=counts'), 200, 'needs') as { counts: { ratify: number } }).counts.ratify).toBe(0)
  await expect(page.getByTestId('tab-explanation')).toContainText('Each stands by itself')
  await expect(page.getByTestId('decide-empty')).toHaveCount(0)
  expect(await scrollsSideways(page)).toBe(false)
  const axe = async () => expect((await new AxeBuilder({ page }).include('[data-testid="own-records"]').analyze()).violations).toEqual([])
  await axe()
  if (process.env.OWN_SHOTS) {
    if (!phone) await page.setViewportSize({ width: 1280, height: 620 })
    await page.screenshot({ path: `${process.env.OWN_SHOTS}/page-${test.info().project.name}.png` })
  }

  // Undo takes the focus where Confirm was, and u stops it.
  await undoWindow(page, 10_000)
  await row(mine[0]).getByTestId('own-confirm').click()
  await expect(row(mine[0]).getByTestId('own-held')).toHaveText(/^Confirming in \d+ s$/)
  await expect(row(mine[0]).getByTestId('own-undo')).toBeFocused()
  await axe()
  if (phone) await row(mine[0]).getByTestId('own-undo').click()
  else await page.keyboard.press('u')
  await expect(row(mine[0]).getByTestId('own-confirm')).toBeVisible()
  expect((await decision(lead.web, mine[0])).ratification).toBe('pending')
  await undoWindow(page, 0)
  await row(mine[0]).getByTestId('own-confirm').click()
  await expect(row(mine[0])).toHaveCount(0)
  await expect(tab).toContainText('2')
  expect((await decision(lead.web, mine[0])).ratification).toBe('ratified')

  // A change is words, says what it does not do, and replaces the answer.
  await row(mine[1]).getByTestId('own-change').click()
  await expect(page.getByTestId('own-change-text')).toBeFocused()
  await expect(row(mine[1]).getByTestId('own-change-form')).toContainText(`Your words take its place on ${on[1]}, and impl-1 is told. It undoes nothing by itself`)
  await expect(row(mine[1]).getByTestId('own-change-send')).toBeDisabled()
  await page.getByTestId('own-change-text').fill('Read it on each page, but only once signed in.')
  await axe()
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/change-${test.info().project.name}.png` })
  await page.keyboard.press('Control+Enter')
  await expect(row(mine[1])).toHaveCount(0)
  const changed = await decision(lead.web, mine[1])
  expect([changed.ratification, changed.effective_answer.text, changed.effective_answer.by.handle]).toEqual(['overridden', 'Read it on each page, but only once signed in.', 'lead'])

  // Another agent's many are one line until they are opened; Confirm all takes them in one press.
  const many: string[] = []
  for (let i = 0; i < 6; i++) many.push(await record(rev, `Check ${i + 1} runs before the build`, `pull request 6${i}`, on[0]))
  await setLook(lead, { theme: 'light', palette: 'graphite' }, { page, path: '/decide?tab=ratify' })
  await undoWindow(page, 0)
  await expect(card('rev-1').getByRole('heading')).toHaveText('6 decided without you, by rev-1')
  await expect(card('rev-1').getByTestId('own-row')).toHaveCount(0)
  await axe()
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/many-${test.info().project.name}.png` })
  await card('rev-1').getByTestId('own-show').click()
  await expect(card('rev-1').getByTestId('own-row')).toHaveCount(6)
  if (!phone) {
    await page.keyboard.press('j')
    await expect(row(many[5]).getByRole('link')).toBeFocused()
    await page.keyboard.press('j')
    await expect(row(many[4]).getByRole('link')).toBeFocused()
  }
  await card('rev-1').getByTestId('own-confirm-all').click()
  await expect(card('rev-1')).toHaveCount(0)
  for (const k of many) expect((await decision(lead.web, k)).ratification).toBe('ratified')

  // The decision's own page: what it is, and a change in words.
  await row(mine[2]).getByRole('link').click()
  // Who decided it is said once, in its card; its title is what was decided.
  await expect(page.getByTestId('own-lead')).toHaveText(/^Nothing waits on you: it stands by itself on \d{1,2} [A-Z][a-z]{2}\.$/)
  await expect(page.getByTestId('decision-sub')).toContainText('decided · not confirmed yet')
  await expect(page.getByTestId('card-asked')).toHaveText(/impl-1 decided this without asking · /)
  await expect(page.getByTestId('ratify-answer')).toHaveText('WhyThe simplest that keeps what was asked.Source: pull request 52')
  await expect(page.getByTestId('decision-page')).toContainText('this is written on it; it does not wait')
  const facts = page.getByTestId('decision-facts')
  await expect(facts).toContainText('technical: agents may decide it.')
  await expect(facts).toContainText(/Who confirms itlead\. If nobody confirms or changes it by .+, it stands\./)
  await expect(facts).not.toContainText(/Asked|Addressed/)
  await expect(page.getByTestId('decision-page').getByRole('button', { name: 'Confirm', exact: true })).toBeVisible()
  expect((await new AxeBuilder({ page }).include('[data-testid="decision-page"]').analyze()).violations).toEqual([])
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/own-page-${test.info().project.name}.png`, fullPage: true })
  await undoWindow(page, 0)
  await page.getByTestId('action-override').click()
  const send = page.getByRole('button', { name: 'Send the change' })
  await expect(send).toBeDisabled()
  await page.getByTestId('override-text').fill('Keep all eight.')
  await send.click()
  await expect(page.getByTestId('card-result').or(page.getByText('Changed · your words stand instead')).first()).toBeVisible()
  expect((await decision(lead.web, mine[2])).effective_answer.text).toBe('Keep all eight.')

  // Settled, it stays the agent's own: on its page, on its ticket and under Decided.
  const settled = async (k: string, end: string, words: RegExp) => {
    await page.goto(`/d/${k}`)
    await expect(page.getByTestId('decision-sub')).toHaveText(new RegExp(`${k}decided.*${end}`))
    await expect(page.getByTestId('own-lead')).toHaveCount(0)
    await expect(page.getByTestId('decision-answers')).toContainText('What was decided')
    await expect(page.getByTestId('decision-answers')).toContainText(words)
    await expect(page.getByTestId('decision-page')).not.toContainText(/asked|answered|ratif|overr|Ask again/i)
  }
  await settled(mine[0], 'confirmed', /impl-1.+decided this without asking.+lead.+confirmed it/s)
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/confirmed-${test.info().project.name}.png`, fullPage: true })
  await settled(mine[2], 'changed', /impl-1.+decided this without asking.+lead.+changed it.+Keep all eight\./s)
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/changed-${test.info().project.name}.png`, fullPage: true })
  await openTicket(page, on[2])
  const entries = page.getByTestId('decision-entry')
  await expect(entries.filter({ hasText: `${mine[2]} decided without asking` })).toContainText('The plain-text email keeps the last four characters of the code')
  await expect(entries.filter({ hasText: `${mine[2]} changed` })).toContainText('Keep all eight.')
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/ticket-${test.info().project.name}.png`, fullPage: true })
  const later = await record(impl, 'The old template goes with the next release', 'pull request 70', on[2])
  await openTicket(page, on[2])
  if (phone) await page.getByRole('tab', { name: /^Decisions/ }).click()
  const block = page.locator(`[data-testid="block-decision"][data-key="${later}"]`)
  await expect(block).toContainText('decided · not confirmed yet')
  await expect(block.getByTestId('block-answer-line')).toContainText('decided it without asking · pull request 70')
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/block-${test.info().project.name}.png` })
  await page.goto('/decide?tab=decided')
  const decided = page.locator(`[data-testid="decided-row"][data-key="${mine[2]}"]`)
  await expect(decided).toContainText('decided by impl-1')
  await expect(decided.getByTestId('decided-answer')).toContainText('changed it')
  if (process.env.OWN_SHOTS) await page.screenshot({ path: `${process.env.OWN_SHOTS}/decided-${test.info().project.name}.png` })
  want(await lead.web.call('POST', `/v1/decisions/${later}/answers`, { kind: 'ratify', expected_version: 1, idempotency_key: key('ok') }), 200, 'confirm')

  // Nothing is left: the tab says so.
  await page.goto('/decide?tab=ratify')
  await expect(page.getByTestId('decide-empty')).toContainText('Nothing to ratify.')
})
