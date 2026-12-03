// Playwright spec 155-needs-arcs (arcs plan section 6's Dashboard row): the
// arc rows docs/design/arcs/needs-me-phone.html draws. Under Approve, a plan
// to approve ("Plan for PA-40 …", who planned it, its tickets and steps, when it
// was sent), an outcome to accept, and a focus proposal (its change, its key,
// who proposed it and its reason); each opens its page in full. Under Decide,
// a decision holding a ticket under an arc names the arc. The list's foot says
// the tickets' updates stay on each arc's page. A member below the arcs
// permission's edit level is owed no arc approval.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { propose } from './support/approve'
import { arcsWorld, builtArc, child, focusBody, focusOf, toChecking, type ArcsWorld } from './support/arcs'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

const titleOf = async (lead: WebClient, key: string) => want(await lead.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.title as string

/** plan-1 proposes the gift cards arc out of Next into Now with at least 2 agents; its key. */
async function proposeGifts(lead: WebClient, w: ArcsWorld): Promise<string> {
  const f = await focusOf(lead)
  const b = focusBody(f)
  return propose(w.planner.session, 'PA', 'focus.change', { expected_version: f.version, ...b, now: [...(b.now as object[]), { arc: w.gifts, at_least: 2 }], next: [] }, { ws: 'PA' }, 'Gift cards ship with the release, so the phone app needs them in Now.')
}

const CLOCK = '\\d{2}:\\d{2}'

test('the arc rows: a plan to approve, a focus proposal and a decision under an arc, each opening in full', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const k = await proposeGifts(lead.web, w)
  const held = await child(lead.web, w.checkout, 'Gift card total on the order')
  const asked = await raise(w.impl2.session, { question: 'Can a discount code and a gift card be used on the same order?', addressee: 'lead', blocks: [held] })
  const [invoices, gifts, checkout] = [await titleOf(lead.web, w.invoices), await titleOf(lead.web, w.gifts), await titleOf(lead.web, w.checkout)]

  await page.goto('/')
  const approve = page.locator('[data-testid="needs-section"][data-section="approve"]')
  // The plan: "Plan for KEY title", who planned it, its tickets and steps (none yet), and when it was sent; it opens the arc's page.
  const plan = approve.locator(`[data-testid="needs-row"][data-ticket="${w.invoices}"]`)
  await expect(plan).toHaveAttribute('data-arc-row', 'plan-review')
  await expect(plan.getByTestId('needs-row-link')).toHaveText(`Plan for ${w.invoices} ${invoices}`)
  await expect(plan.getByTestId('needs-row-meta')).toHaveText(new RegExp(`^Planned by plan-\\d: 3 steps, no ticket yet\\s*sent ${CLOCK}$`))
  await expect(plan.getByTestId('needs-row-link')).toHaveAttribute('href', `/t/${w.invoices}`)
  // The focus proposal: its one change, as its own page heads it, then its key, kind, proposer and reason; it opens the proposal's page.
  const fp = approve.locator(`[data-testid="needs-row"][data-object="${k}"]`)
  // The place keeps its number on its line: a no-break space, so a phone never wraps the number alone (B-N3).
  await expect(fp.getByTestId('needs-row-link')).toHaveText(new RegExp(`^${w.gifts} ${gifts} to Now \\d$`))
  await expect(fp.getByTestId('needs-row-meta').first()).toContainText(`${k}focus changeplan-1`)
  await expect(fp.getByTestId('needs-row-why')).toHaveText('Gift cards ship with the release, so the phone app needs them in Now.')
  await expect(fp.getByTestId('needs-row-link')).toHaveAttribute('href', `/w/PA/arcs/focus?proposal=${k}`)
  // The decision: the ticket it holds; the line over its title names the arc that ticket is under, by title (R472).
  const dec = page.locator(`[data-testid="needs-section"][data-section="decide"] [data-testid="needs-row"][data-object="${asked.key}"]`)
  await expect(dec.getByTestId('needs-row-arc')).toHaveText(`holds ${held}`)
  await expect(dec.getByTestId('needs-row-project')).toHaveText(checkout)
  await expect(page.getByTestId('needs-arc-foot')).toHaveText('Updates from the tickets under these projects stay on each project’s page.')
  await axe(page)

  await plan.getByTestId('needs-row-link').click()
  await expect(page).toHaveURL(new RegExp(`/t/${w.invoices}$`))
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Plan review')
  await page.goBack()
  await fp.getByTestId('needs-row-link').click()
  await expect(page.getByTestId('fp-page')).toBeVisible()
})

test('an outcome to accept; a member below the arcs edit level is owed none of it', async ({ leadPage: page, lead, browser, baton }, info) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const b = await builtArc(lead.web, w)
  await toChecking(lead.web, w, b)
  const title = await titleOf(lead.web, b.arc)

  await page.goto('/')
  const out = page.locator(`[data-testid="needs-section"][data-section="approve"] [data-testid="needs-row"][data-ticket="${b.arc}"]`)
  await expect(out).toHaveAttribute('data-arc-row', 'checking')
  await expect(out.getByTestId('needs-row-link')).toHaveText(`Accept the outcome of ${b.arc} ${title}`)
  await expect(out.getByTestId('needs-row-meta')).toHaveText(new RegExp(`^In Checking since ${CLOCK}$`))
  await expect(out.getByTestId('needs-row-link')).toHaveAttribute('href', `/t/${b.arc}`)
  await out.getByTestId('needs-row-link').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Checking')

  // sam, a member at arcs none: no arc approval is owed, so no arc row and no foot.
  const sam = await humanOn(lead.web, 'PA', 'sam', 'member')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([sam.browserCookie(baton.url)])
  const other = await ctx.newPage()
  await other.goto('/')
  await expect(other.getByTestId('needs-list').or(other.getByTestId('needs-nothing'))).toBeVisible()
  await expect(other.locator('[data-arc-row]')).toHaveCount(0)
  await expect(other.getByTestId('needs-arc-foot')).toHaveCount(0)
  await axe(other)
  await ctx.close()
})
