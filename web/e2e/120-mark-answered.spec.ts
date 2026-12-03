// Mark answered with what was said (R209 item 2; replies-needs.html view
// B, replies-mark.html): the one asked's Dashboard row names their newest
// entry since the question ("Your status, 14:20: Done.") and Mark answered
// makes it the answer in one click, the toast offering Undo; without one,
// Mark answered… opens the ticket on the question's dialog. The answered
// question's line names what answered it and who marked it, and that
// entry's head names the question it answers.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, setLook } from './support/ticket'

const ASK = 'Run scripts/export.sh for October and tell me when it is done.'
const CMD = 'From the repository’s root: scripts/export.sh --month 2026-10.'

// Two tickets: on the first impl-1 asks lead and lead writes "Done.";
// on the second impl-1 asks lead and rev-1 says how.
async function scene(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const t1 = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q1 = await append(impl.session, t1, { type: 'question', body: ASK, fields: { addressee: 'lead' } })
  await append(lead.web, t1, { type: 'status', body: 'Done.' })
  const t2 = await newTicket(lead.web, 'Export the refunds too', { goal: 'October’s refunds exported beside the orders.' })
  const q2 = await append(impl.session, t2, { type: 'question', body: 'What is the exact command for the refunds?', fields: { addressee: 'lead' } })
  const note = await append(rev.session, t2, { type: 'note', body: CMD })
  return { t1, q1, t2, q2, note }
}

const row = (page: Page, id: string) => page.locator(`li[data-object="${id}"]`)
const line = (page: Page, id: string) => page.locator(`[data-testid="collapsed-entry"][data-entry="${id}"]`)

test('the one asked marks the question answered with their newest entry in one click, and Undo opens it again', async ({ leadPage: page, lead }) => {
  const { t1, q1 } = await scene(lead)
  await page.goto('/')
  const r = row(page, q1)
  await expect(r.getByTestId('needs-latest')).toHaveText(/^Your status, \d\d:\d\d:\s*Done\.$/)
  await r.getByRole('button', { name: /^Mark answered/ }).click()
  const toast = page.getByRole('status').filter({ hasText: `impl-1’s question on ${t1} is answered by your status of` })
  await expect(toast).toBeVisible()
  await expect(r).toHaveCount(0)
  await toast.getByTestId('toast-undo').click()
  await expect(page.getByRole('status').filter({ hasText: `impl-1’s question on ${t1} is open again.` })).toBeVisible()
  await expect(r.getByTestId('needs-latest')).toBeVisible()
})

test('without an entry of theirs since, Mark answered… opens the question’s dialog; the line names what answered it and who marked it', async ({ leadPage: page, lead }) => {
  const { t2, q2, note } = await scene(lead)
  await page.goto('/')
  const r = row(page, q2)
  await expect(r).toBeVisible()
  await expect(r.getByTestId('needs-latest')).toHaveCount(0)
  // Wait on the URL itself, within the test's time, not expect's 5 s (R250),
  // from before the click: the ticket takes ?answered= out once it opens the dialog.
  const opened = page.waitForURL(new RegExp(`/t/${t2}\\?answered=${q2}`))
  await r.getByRole('link', { name: /^Mark answered…/ }).click()
  await opened
  const pick = page.locator(`[data-testid="mark-candidate"][data-entry="${note}"] input`)
  await expect(pick).toBeChecked()
  await page.getByTestId('move-submit').click()
  await expect(page.getByTestId('move-form')).toBeHidden()
  const why = line(page, q2).getByTestId('collapsed-why')
  await expect(why).toHaveText(/^answered by rev-1’s note of \d\d:\d\d · marked by lead, \d\d:\d\d\s*$/)
  // Whole: neither who marked it nor the time is cut off.
  expect(await why.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await expect(page.locator(`[data-testid="entry"][data-entry="${note}"]`).getByTestId('entry-answers')).toHaveText(/^answers impl-1’s question of \d\d:\d\d$/)
  await page.goto('/')
  await expect(row(page, q2)).toHaveCount(0)
})

// The owner's view, lead's, in Slate light and Graphite dark: The Dashboard
// first, then the ticket's page.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`mark answered screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const { t2, q1, q2, note } = await scene(lead)
    await setLook(lead, look, { page, path: '/' })
    await expect(row(page, q1)).toBeVisible()
    await row(page, q1).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('01-person-needs-me-rows')
    const mark = row(page, q1).getByRole('button', { name: /^Mark answered/ })
    if (await mark.count()) {
      await mark.click()
      await expect(page.getByTestId('toast-undo')).toBeVisible()
      await shot('02-person-needs-me-undo-toast')
    }
    await page.goto(`/t/${t2}?answered=${q2}`)
    await page.locator(`[data-entry="${note}"]`).first().waitFor()
    await page.getByTestId('mark-candidate').first().waitFor({ timeout: 5_000 }).catch(() => undefined)
    await shot('03-person-ticket-mark-dialog')
    const submit = page.getByTestId('move-submit')
    if (await submit.count()) {
      await submit.click()
      await expect(page.getByTestId('move-form')).toBeHidden()
    } else {
      // A build without the dialog: the same mark, sent as the API's.
      const { entry } = want(await lead.web.call('GET', `/v1/tickets/${t2}/entries/${q2}`), 200, 'entry.get') as { entry: { version: number } }
      want(await lead.web.call('POST', `/v1/tickets/${t2}/entries/${q2}/state`, { state: 'answered', answer: note, expected_version: entry.version, idempotency_key: `shot-${theme}-${info.project.name}` }), 200, 'entry.set_state')
      await page.goto(`/t/${t2}`)
    }
    await expect(line(page, q2)).toBeVisible()
    await line(page, q2).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await page.locator(`[data-entry="${note}"]`).first().waitFor()
    await shot('04-person-ticket-answered-line')
  })
}
