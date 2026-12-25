// A project whose agent went quiet while it was being shaped (BAT-281): its
// own page shows the ticket page's claim line, says since when and who is
// asked to look at it when, and once the workspace's hours are over that
// nobody has worked on it since, for as long as Check asks. One held shows
// its holder, and one being built, whose tickets carry the work, no line.
// The claim is real and as short as the server allows, 60 seconds.
import { agentOn, want, type WebClient } from './support/api'
import { config } from './support/approve'
import { newArc } from './support/arcs'
import { move, ticketVersion } from './support/decision'
import { expect, test } from './support/fixtures'
import { shot } from './support/shots'
import { key } from './support/ticket'

const LAPSE = 100_000 // a 60 s claim, a reaper's tick, a read
const AT = String.raw`(at \d\d:\d\d|on (Sun|Mon|Tue|Wed|Thu|Fri|Sat)\u00a0\d\d:\d\d)`
const PLANNER = 'planner-of-gift-cards-at-checkout-agent1' // 40 characters, the longest a handle may be

async function quietHours(lead: WebClient, hours: number) {
  const c = await config(lead)
  c.config.timings = { ...c.config.timings, quiet_hours: hours }
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: c.config }), 200, 'config.change')
}

for (const at of ['@desktop', '@phone']) {
  test(`${at} a project whose planner went quiet says so on its page, in its hours and after them`, async ({ leadPage: page, lead }) => {
    test.setTimeout(240_000)
    const width = page.viewportSize()!.width
    const planner = await agentOn(lead.web, 'PA', PLANNER, 'box-b', 'planner')
    const arc = await newArc(lead.web, 'Gift cards at checkout')
    want(await move(lead.web, arc, 'to-shape'), 200, 'to to-shape')
    const take = async (body: Record<string, unknown>) =>
      want(await planner.session.call('POST', `/v1/tickets/${arc}/claim`, { expected_version: await ticketVersion(planner.session, arc), ttl_s: 60, ...body }), 200, 'claim')
    await take({ move_to: 'shaping' })
    want(await planner.session.call('POST', `/v1/tickets/${arc}/items`, { idempotency_key: key('step'), text: 'Shoppers pay with a gift card', done_when: 'A shopper does' }), 201, 'item.add')

    await page.goto(`/t/${arc}`)
    const line = page.getByTestId('hold-line')
    await expect(page.getByTestId('hold-holder')).toContainText(`Held by ${PLANNER}`)
    // No reload: the claim's end comes through the page's own stream.
    const said = page.getByTestId('hold-unheld-meta')
    await expect(said).toHaveText(new RegExp(`^Quiet since \\d\\d:\\d\\d: ${PLANNER}’s claim ran out, and it stays in Shaping; you are asked to look at it ${AT}\\.$`), { timeout: LAPSE })
    await expect(line).toHaveCount(1)
    await expect(page.getByTestId('hold-holder')).toHaveText('Nobody holds it')
    const shots = async (name: string) => {
      for (const theme of ['light', 'dark']) {
        await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
        await shot(page, `quiet-project-${name}-${width}-${theme}`)
      }
    }
    const fits = async () => {
      const b = (await line.boundingBox())!
      expect(b.x).toBeGreaterThanOrEqual(0)
      expect(b.x + b.width).toBeLessThanOrEqual(width)
      expect(await page.evaluate(() => document.documentElement.scrollWidth), "the page's width").toBeLessThanOrEqual(width)
    }
    await fits()
    await shots('quiet')

    // Its hours over: Check asks lead, and the page that its row opens says why.
    await quietHours(lead.web, 0)
    await page.goto('/')
    const row = page.locator('[data-testid="needs-check-row"][data-source="claim_stranded"]')
    await expect(row).toContainText(arc)
    await row.locator('a[href]').first().click()
    await expect(page).toHaveURL(new RegExp(`/t/${arc}`))
    await expect(said).toHaveText(new RegExp(`^Quiet since \\d\\d:\\d\\d: ${PLANNER}’s claim ran out, and nobody has worked on it since; you are asked to look at it\\.$`))
    await fits()
    await shots('asked')

    // Its plan approved, its tickets carry the work: no line once the claim on the project itself runs out.
    await quietHours(lead.web, 4)
    await take({})
    want(await move(planner.session, arc, 'plan-review'), 200, 'to plan-review')
    want(await move(lead.web, arc, 'building'), 200, 'to building')
    await expect(page.getByTestId('hold-holder')).toContainText(`Held by ${PLANNER}`)
    await expect(line).toHaveCount(0, { timeout: LAPSE })
    await page.reload()
    await expect(page.getByTestId('ticket-page')).toBeVisible()
    await expect(page.getByText('Shoppers pay with a gift card').first()).toBeVisible()
    await expect(line).toHaveCount(0)
  })
}
