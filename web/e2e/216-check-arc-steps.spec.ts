// Playwright test 216 (hotfix batch 41c, BAT-188, R408 part 3): an arc in
// Building whose open steps have no ticket is a Check line for the person
// who answers for the agent that planned it. plan-1, lead's agent, shaped
// "Let shoppers pay with gift cards at checkout" (44 characters) into
// twelve steps and lead approved it with no ticket made: lead's Check reads
// "12 steps have no ticket · make tickets from them or settle them" under
// the arc's key, then "Let shoppers pay with gift cards at checkout ·
// Building · plan-1, your agent, planned it", the title whole, with Show, which
// opens the arc at its plan, and Acknowledge, which holds until the count
// rises. On a phone Show and Acknowledge sit under the line's words.
// plan-1 reads the same line in its own Check (needs.get section=check, as
// baton call prints it). HF41C_SHOTS names a folder for the record's
// pictures.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want, agentOn, type AgentSession, type WebClient } from './support/api'
import { newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { key, setLook } from './support/ticket'

test.use({ demo: false })

const STEPS = [
  'Cache each balance for 30 seconds',
  'Validate the card number format',
  'Check the balance before payment',
  'Split a payment across two cards',
  'Hold the amount while paying',
  'Release the hold on a failed payment',
  'Show the remaining balance',
  'Refund to the gift card',
  'List gift cards on the receipt',
  'Email the balance after checkout',
  'Rate limit balance checks',
  'Log each gift card charge',
]

/** Project A: plan-1 shaped PA-1 into twelve steps, lead approved it into Building, and no ticket was made. */
async function world(lead: WebClient): Promise<{ arc: string; plan: AgentSession }> {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const plan = await agentOn(lead, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead, 'Let shoppers pay with gift cards at checkout')
  await shape(lead, plan, arc, STEPS)
  want(await move(lead, arc, 'building'), 200, 'approve plan')
  return { arc, plan }
}

const check = (page: Page) => page.locator('[data-testid="needs-section"][data-section="check"]')
const shots = process.env.HF41C_SHOTS

test('a building arc whose steps have no ticket is a Check line for plan-1’s person, with Show and Acknowledge', async ({ lead, leadPage: page }, info) => {
  const { arc, plan } = await world(lead.web)
  await page.goto('/')
  const sec = check(page)
  await expect(sec).toHaveAttribute('data-count', '1')
  const line = sec.locator('[data-source="steps_without_tickets"]')
  await expect(line).toHaveCount(1)
  await expect(line).toHaveAttribute('data-count', '12')
  await expect(line.getByTestId('needs-arc-title')).toHaveText(`${arc}12 steps have no ticket · make tickets from them or settle them`)
  await expect(line.getByTestId('needs-row-meta')).toHaveText('Let shoppers pay with gift cards at checkoutBuildingplan-1, your agent, planned it')

  // Show and Acknowledge: right of the words at 1280, under them on a phone.
  const show = line.getByRole('link', { name: `Show the plan of ${arc}` })
  const ack = line.getByRole('button', { name: `Acknowledge ${arc}'s steps with no ticket` })
  const meta = (await line.getByTestId('needs-row-meta').boundingBox())!
  const at = (await ack.boundingBox())!
  if (info.project.name === 'phone') expect(at.y).toBeGreaterThan(meta.y + meta.height - 1)
  else expect(at.x).toBeGreaterThan(meta.x + meta.width)
  if (shots) {
    // Graphite dark, as the design's pictures.
    mkdirSync(shots, { recursive: true })
    await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: '/' })
    await expect(line).toHaveCount(1)
    await page.evaluate(() => document.fonts.ready)
    await sec.screenshot({ path: join(shots, `${info.project.name === 'phone' ? '390' : '1280'}-check-built.png`), animations: 'disabled' })
  }

  // plan-1's own Check has the line, with the move it needs, as baton call
  // needs.get section=check prints it.
  const own = want(await plan.session.call('GET', '/v1/needs', undefined, { section: 'check' }), 200, 'needs.get as plan-1')
  const mine = (own.sections?.[0]?.checks ?? []).filter((r: { source: string }) => r.source === 'steps_without_tickets')
  expect(mine).toHaveLength(1)
  expect(mine[0]).toMatchObject({ ticket: arc, count: 12, what: '12 steps have no ticket · make tickets from them or settle them', code: 'planner', state: 'building' })
  if (shots && info.project.name !== 'phone') await terminal(page, own, join(shots, 'term-needs-built.png'))

  await show.click()
  await expect(page).toHaveURL(new RegExp(`/t/${arc}#plan$`))
  await page.goBack()

  // Acknowledging the line takes it out, and says so.
  await check(page).locator('[data-source="steps_without_tickets"]').getByRole('button', { name: `Acknowledge ${arc}'s steps with no ticket` }).click()
  await expect(check(page).locator('[data-source="steps_without_tickets"]')).toHaveCount(0)
  await expect(page.getByTestId('needs-said')).toHaveText(`Acknowledged: ${arc} · 12 steps have no ticket · make tickets from them or settle them.`)
  await page.reload()
  await expect(check(page).locator('[data-source="steps_without_tickets"]')).toHaveCount(0)

  // A thirteenth step with no ticket brings it back.
  want(await lead.web.call('POST', `/v1/tickets/${arc}/items`, { text: 'Show gift cards in order history', idempotency_key: key('item') }), 201, 'item.add')
  await page.reload()
  await expect(check(page).locator('[data-source="steps_without_tickets"]')).toHaveAttribute('data-count', '13')
})

/** The agent's terminal: baton call needs.get section=check, its reply indented as the CLI prints it on a terminal. */
async function terminal(page: Page, reply: unknown, path: string) {
  const t = await page.context().newPage()
  await t.setViewportSize({ width: 1180, height: 400 })
  const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;')
  const text = `<b>$ baton call needs.get section=check</b>\n${esc(JSON.stringify(reply, null, 2))}`
  await t.setContent(`<body style="margin:0;background:#16181d;color:#d6d9e0"><pre style="margin:0;padding:16px 20px;font:13px/1.45 Menlo,monospace">${text}</pre></body>`)
  await t.locator('pre').screenshot({ path })
  await t.close()
}
