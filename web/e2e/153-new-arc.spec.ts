// Playwright spec 153-new-arc (arcs plan section 6 and 7, a05-new-arc):
// /w/PA/arcs/new as docs/design/arcs/new-arc.html draws it. The brief's
// sections go where B2-G5 and R257 put them: the title, the summary's goal
// and its notes under headings, fields.no_gos one per line, the parent and
// the labels. Shape this files the arc and moves it to To shape; Save as
// idea leaves it in Idea; the four the planner needs come before Shape
// this; the draft is kept in this browser; below edit there is no Shape
// this, and a viewer is refused.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { config } from './support/approve'
import { arcsWorld } from './support/arcs'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

async function withLabels(lead: WebClient) {
  const c = await config(lead)
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, labels: ['checkout', 'guests'] } }), 200, 'config.change labels')
}

/** The arc a key names, with its summary. */
async function arcOf(lead: WebClient, key: string) {
  const r = want(await lead.call('GET', `/v1/tickets/${key}`, undefined, { view: 'current' }), 200, 'ticket.get')
  return { ...r.ticket, summary: r.current?.summary ?? {} }
}

const keyOf = (page: Page) => decodeURIComponent(new URL(page.url()).pathname.split('/t/')[1])

test('full: Shape this files the brief where it belongs and sends it to To shape; the draft is kept until then', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  await withLabels(lead.web)
  await page.goto('/w/PA/arcs')
  await page.getByTestId('arcs-new').click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs\/new$/)
  await expect(page.getByTestId('na-saved')).toHaveText('Kept in this browser as you write')
  await page.getByTestId('na-title').fill('Guest checkout')
  await page.getByTestId('na-why').fill('First-time customers can pay without making an account.')
  await page.getByTestId('na-needs').fill('- Pay with only an email address\n- A receipt by email')
  await page.getByTestId('na-nogos').fill('- No password before paying\n\n- No change to how members check out')
  await page.getByTestId('na-done').fill('A first-time customer pays without an account.')
  await page.getByTestId('na-nice').fill('~ Offer an account after paying')
  await page.getByTestId('na-size').selectOption('A week or two')
  await page.getByTestId('na-parent').selectOption(w.checkout)
  await page.getByTestId('na-labels').getByLabel('checkout').check()
  // Where it goes: inside the arc in Now 1, one of the six places while it is shaped.
  await expect(page.getByTestId('na-place')).toContainText(`Inside ${w.checkout}: Now 1`)
  await expect(page.getByTestId('na-capacity')).toContainText('1 of the 6 places')
  await expect(page.getByTestId('na-saved')).toContainText('Draft saved at')
  await axe(page)

  // The draft is kept in this browser across a reload.
  await page.reload()
  await expect(page.getByTestId('na-title')).toHaveValue('Guest checkout')
  await expect(page.getByTestId('na-parent')).toHaveValue(w.checkout)
  // Each box shows all it holds, a phone's narrow ones too (new-arc 390): none scrolls.
  for (const id of ['na-why', 'na-needs', 'na-nogos', 'na-done']) {
    expect(await page.getByTestId(id).evaluate((e) => e.scrollHeight - e.clientHeight), id).toBeLessThanOrEqual(1)
  }
  // On a phone the buttons stay at the bottom of the screen while the form scrolls under them.
  if (info.project.name === 'phone') {
    await page.evaluate(() => window.scrollTo(0, 0))
    const box = (await page.getByTestId('na-shape').boundingBox())!
    expect(box.y + box.height).toBeLessThanOrEqual(page.viewportSize()!.height)
  }

  await page.getByTestId('na-shape').click()
  await expect(page).toHaveURL(/\/t\//)
  const a = await arcOf(lead.web, keyOf(page))
  // The config's arc type, arc when the config names none (config.get's schema).
  expect(a.type).toBe((await config(lead.web)).config.arc_type ?? 'arc')
  expect(a.state).toBe('to-shape')
  expect(a.title).toBe('Guest checkout')
  expect(a.parent).toBe(w.checkout)
  expect(a.labels).toEqual(['checkout'])
  expect(a.fields.no_gos).toEqual(['No password before paying', 'No change to how members check out'])
  expect(a.summary.goal).toBe('First-time customers can pay without making an account.')
  expect(a.summary.notes).toBe(
    '## Needs\n- Pay with only an email address\n- A receipt by email\n\n## Done when\nA first-time customer pays without an account.\n\n## Nice-to-haves\n~ Offer an account after paying\n\n## Rough size\nA week or two',
  )
  // Filed, the draft is gone.
  await page.goto('/w/PA/arcs/new')
  await expect(page.getByTestId('na-title')).toHaveValue('')
})

test('the four come before Shape this; Save as idea needs only the name and leaves the arc in Idea', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  // A link's Part of that names no open arc reads No other arc, and is not sent (a.parent below).
  await page.goto('/w/PA/arcs/new?parent=PA-999')
  await expect(page.getByTestId('na-parent')).toHaveValue('')
  await page.getByTestId('na-shape').click()
  await expect(page.getByTestId('na-title')).toHaveAttribute('aria-invalid', 'true')
  await page.getByTestId('na-title').fill('Faster repeat checkout')
  await page.getByTestId('na-done').fill('A member pays in one step.')
  await page.getByTestId('na-shape').click()
  await expect(page.getByTestId('na-missing')).toHaveText('Shape this asks for Needs and No-gos first.')
  await expect(page).toHaveURL(/\/arcs\/new\?parent=PA-999$/)
  // A no-go over 120 bytes is said before anything is filed.
  await page.getByTestId('na-nogos').fill('x'.repeat(121))
  await expect(page.getByTestId('na-nogos')).toHaveAttribute('aria-invalid', 'true')
  await page.getByTestId('na-nogos').fill('')
  await page.getByTestId('na-save-idea').click()
  await expect(page).toHaveURL(/\/t\//)
  const a = await arcOf(lead.web, keyOf(page))
  expect(a.state).toBe('idea')
  expect(a.parent).toBeUndefined()
  expect(a.summary.notes).toBe('## Done when\nA member pays in one step.')
})

test('levels: below edit there is no Shape this and Save as idea files it; a viewer is refused', async ({ lead, browser, baton }, info) => {
  test.setTimeout(90_000)
  for (const access of ['member', 'viewer'] as const) {
    const web = await humanOn(lead.web, 'PA', access === 'member' ? 'sam' : 'vic', access)
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const page = await ctx.newPage()
    await page.goto('/w/PA/arcs/new')
    if (access === 'viewer') {
      await expect(page.getByTestId('na-refused')).toContainText('Viewers can’t file projects or tickets')
      await axe(page)
    } else {
      await expect(page.getByTestId('na-level')).toContainText('Shape this needs the projects permission at edit level')
      await expect(page.getByTestId('na-shape')).toHaveCount(0)
      await page.getByTestId('na-title').fill('Receipts in the guest’s language')
      await page.getByTestId('na-save-idea').click()
      await expect(page).toHaveURL(/\/t\//)
      expect((await arcOf(lead.web, keyOf(page))).state).toBe('idea')
    }
    await ctx.close()
  }
})
