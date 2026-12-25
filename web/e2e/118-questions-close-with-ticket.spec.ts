// Open questions close with the ticket (R209, BAT-54): a move into a done
// or closed state closes them, each a line reading "closed with the ticket"
// with who moved it, to which state and when; the toast counts them; they
// leave the Dashboard. A reopen opens them again, and its toast says so.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, pickMove, setLook } from './support/ticket'

const TO_LEAD = 'Run scripts/export.sh for October and tell me when it is done.'
const TO_IMPL = 'What is the exact command?'

// The scene: impl-1 asks lead, and lead asks impl-1, on one ticket.
async function scene(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const toLead = await append(impl.session, t, { type: 'question', body: TO_LEAD, fields: { addressee: 'lead' } })
  const toImpl = await append(lead.web, t, { type: 'question', body: TO_IMPL, fields: { addressee: 'impl-1' } })
  return { t, toLead, toImpl }
}

// lead's Dashboard Answer count, as the server counts it.
async function answers(lead: Lead): Promise<number> {
  return want(await lead.web.call('GET', '/v1/needs?fields=counts'), 200, 'needs.get').counts.answer
}

async function close(page: Page, t: string) {
  await pickMove(page, t, 'wont-fix')
  const dialog = page.getByRole('dialog', { name: `Move ${t} to Won't fix` })
  await dialog.getByLabel('Won’t fix reason').fill('Done by hand last week')
  await dialog.getByRole('button', { name: "Move to Won't fix" }).click()
  await expect(dialog).toBeHidden()
}

async function reopen(page: Page, t: string) {
  await pickMove(page, t, 'ready')
  const dialog = page.getByRole('dialog', { name: `Move ${t} to Ready` })
  await dialog.getByLabel('Reason').fill('The export failed again')
  await dialog.getByRole('button', { name: 'Move to Ready' }).click()
  await expect(dialog).toBeHidden()
}

const line = (page: Page, id: string) => page.locator(`[data-testid="collapsed-entry"][data-entry="${id}"]`)

test('a close closes the open questions with the ticket, they leave the Dashboard, and a reopen opens them again', async ({ leadPage: page, lead }) => {
  const { t, toLead, toImpl } = await scene(lead)
  const before = await answers(lead)
  await page.goto(`/t/${t}`)
  await close(page, t)
  await expect(page.getByRole('status').filter({ hasText: `${t} moved to` })).toContainText('2 open questions closed with it.')
  for (const id of [toLead, toImpl]) {
    const why = line(page, id).getByTestId('collapsed-why')
    await expect(why).toHaveText(/^closed with the ticket when lead moved it to Won't fix · \d\d:\d\d\s*$/)
    // Whole: neither the state nor the time is cut off.
    expect(await why.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  }
  // Expanded, the question names who closed it, and when.
  await line(page, toLead).getByTestId('expand').click()
  await expect(page.getByText(/closed by lead, \d{4}-\d\d-\d\d \d\d:\d\d/).first()).toBeVisible()
  expect(await answers(lead)).toBe(before - 1)
  await page.goto('/')
  await expect(page.getByText(TO_LEAD)).toHaveCount(0)

  await page.goto(`/t/${t}`)
  await reopen(page, t)
  await expect(page.getByRole('status').filter({ hasText: `${t} moved to` })).toContainText('2 questions opened again with it.')
  await expect(line(page, toLead)).toHaveCount(0)
  await expect(page.locator(`[data-testid="entry"][data-entry="${toLead}"]`)).toContainText('open')
  expect(await answers(lead)).toBe(before)
})

// The owner's view, lead's, in Slate light and Graphite dark (R209 item 3).
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`questions close with the ticket screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const { t, toLead } = await scene(lead)
    await setLook(lead, look, { page, path: `/t/${t}` })
    const q = page.locator(`[data-entry="${toLead}"]`).first()
    await q.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('01-person-ticket-questions-open')
    await close(page, t)
    await expect(page.getByRole('status').filter({ hasText: `${t} moved to` })).toBeVisible()
    await q.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('02-person-moved-toast')
    const expand = line(page, toLead).getByTestId('expand')
    if (await expand.count()) {
      await expand.click()
      await shot('03-person-question-expanded')
    }
    await page.goto('/')
    await expect(page.getByRole('heading').first()).toBeVisible()
    await shot('04-person-needs-me')
    await page.goto(`/t/${t}`)
    await reopen(page, t)
    await expect(page.getByRole('status').filter({ hasText: `${t} moved to` })).toBeVisible()
    await page.locator(`[data-entry="${toLead}"]`).first().evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('05-person-reopened-toast')
    const history = page.getByTestId('history')
    await history.locator('summary').click()
    await expect(history).toContainText("moved from Won't fix to Ready")
    await history.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('06-person-history')
  })
}
