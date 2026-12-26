// Playwright spec 300-ticket-step (BAT-182, BAT-D125): a ticket's page says
// where the ticket stands in its project's plan, on a step, on none or on
// one since dropped, and a person who may edit the plan moves it onto an
// open step from there. A move the server refuses says why in the row, and
// the choices are then read again. A viewer sees the step and no control;
// nor does anyone once the project is finished.
//
// TICKET_STEP_SHOTS names a folder for the pictures: 1280, 960 and 390
// pixels, light and dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { child, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test, type Lead } from './support/fixtures'
import { key, setLook } from './support/ticket'

const SHOTS = process.env.TICKET_STEP_SHOTS
const STEPS = ['Enter a gift card at checkout', 'Gift card balance on the account page', 'Refunds go back to the gift card', 'Support can look a gift card up']

/** A project being built whose plan has four open steps, and a ticket under it on none. */
async function world(lead: Lead) {
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  const arc = await newArc(lead.web, 'Gift cards at checkout')
  await shape(lead.web, planner, arc, STEPS)
  want(await move(lead.web, arc, 'building'), 200, 'approve plan')
  const items = async (): Promise<any[]> => want(await lead.web.call('GET', `/v1/tickets/${arc}/items?state=all&limit=50`), 200, 'item.list').items
  const settle = async (n: number, change: Record<string, unknown>) => {
    const it = (await items()).find((i) => i.text === STEPS[n - 1])
    want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${it.id}`, { expected_version: it.version, ...change, idempotency_key: key('settle') }), 200, 'item.update')
  }
  const ticket = await child(lead.web, arc, 'Balance page is blank for a card with no uses')
  const stepOf = async () => {
    const on = want(await lead.web.call('GET', `/v1/tickets/${ticket}`), 200, 'ticket.get').ticket.fields?.from_item
    return on ? (await items()).find((i) => i.id === on).text : undefined
  }
  return { arc, ticket, settle, stepOf }
}

const rowOf = (page: Page) => page.getByTestId('summary-from-plan')

test('a person puts a ticket on a step of its project’s plan, moves it, and is told why a move is refused', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await world(lead)
  await page.goto(`/t/${w.ticket}`)
  const row = rowOf(page)
  await expect(row).toContainText(`On no step of ${w.arc}’s plan`)
  const put = row.getByRole('button', { name: 'Put it on a step…' })
  await put.click()
  const choices = row.getByTestId('plan-step-choice')
  await expect(choices).toHaveText(STEPS.map((t, i) => `${i + 1}${t}`))
  // The whole list is on the screen, and nothing of the page is wider than it.
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)
  for (const c of await choices.all()) await expect(c).toBeInViewport({ ratio: 1 })
  expect((await new AxeBuilder({ page }).include('[data-testid="summary-from-plan"]').analyze()).violations).toEqual([])
  if (SHOTS) {
    mkdirSync(SHOTS, { recursive: true })
    const wide = (page.viewportSize()?.width ?? 0) > 500
    for (const theme of ['light', 'dark'] as const)
      for (const width of wide ? [1280, 960] : [390]) {
        await page.setViewportSize({ width, height: 844 })
        await setLook(lead, theme, { page })
        await put.click()
        await choices.nth(1).hover()
        await page.screenshot({ path: join(SHOTS, `${width}-ticket-${theme}.png`) })
      }
  }
  if (!(await choices.first().isVisible())) await put.click()
  await choices.nth(1).click()
  await expect(row).toContainText(`${w.arc} · step 2 of 4`)
  await expect(row).toContainText(STEPS[1]!)
  expect(await w.stepOf()).toBe(STEPS[1])

  // Moved on: its own step is not among the choices.
  const again = row.getByRole('button', { name: 'Move…' })
  await again.click()
  await expect(choices).toHaveText([`1${STEPS[0]}`, `3${STEPS[2]}`, `4${STEPS[3]}`])

  // Step 3 is done meanwhile: the server refuses, the row says why, and the choices are read again.
  await w.settle(3, { state: 'done', fields: { confidence: 'verified', evidence: [{ url: 'https://git.example.com/shop/pulls/9' }] } })
  await choices.nth(1).click()
  await expect(row.getByRole('alert')).toContainText('done')
  expect(await w.stepOf()).toBe(STEPS[1])
  await again.click()
  await expect(choices).toHaveText([`1${STEPS[0]}`, `4${STEPS[3]}`])
  await choices.nth(1).click()
  await expect(row).toContainText(`${w.arc} · step 4 of 4`)
  await expect(row.getByRole('alert')).toHaveCount(0)
  if (SHOTS) await page.screenshot({ path: join(SHOTS, `${page.viewportSize()!.width}-ticket-on-a-step.png`) })

  // Its step dropped, the ticket moves off it from here too.
  await w.settle(4, { state: 'dropped', reason: 'Support already finds it by the order.' })
  await page.reload()
  await expect(row).toContainText(`On a dropped step of ${w.arc}’s plan`)
  await again.click()
  await choices.first().click()
  await expect(row).toContainText(`${w.arc} · step 1 of 3`)
  expect(await w.stepOf()).toBe(STEPS[0])
})

test('a viewer sees a ticket’s step and no way to move it, and no one is offered a step of a finished project', async ({ browser, leadPage, lead, baton }, info) => {
  test.setTimeout(150_000)
  const w = await world(lead)
  const viewer = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([viewer.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto(`/t/${w.ticket}`)
  await expect(rowOf(page)).toContainText(`On no step of ${w.arc}’s plan`)
  await expect(rowOf(page).getByRole('button')).toHaveCount(0)
  await ctx.close()

  await leadPage.goto(`/t/${w.ticket}`)
  await expect(rowOf(leadPage).getByRole('button', { name: 'Put it on a step…' })).toBeVisible()
  want(await move(lead.web, w.arc, 'dropped', { reason: 'The card partner left.' }), 200, 'drop the project')
  await leadPage.reload()
  await expect(leadPage.getByTestId('summary')).toBeVisible()
  await expect(leadPage.getByTestId('detail-from-plan')).toHaveCount(0)
  await expect(rowOf(leadPage)).toHaveCount(0)
})
