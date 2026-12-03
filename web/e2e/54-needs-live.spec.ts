// Playwright test 54 (slice 2c plan, sections 2 and 6; C5, P-13; R175):
// The Dashboard is live. With lead in five workspaces and a second tab open, an
// agent's wait on lead reaches both tabs within 2 s: the bar's count rises
// at once. With the pointer over the list, the new row waits behind "1 new",
// the accent's pill, so nothing moves under the reader until they ask for
// it. A page that shows no rows shows the new row at once, marked new in
// the accent's tint for a few seconds, still under reduced motion.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { addWait, counts, demoDone, goalTicket } from './support/needs'

/** An element's colours, beside the kit's tokens drawn on a probe. */
async function colours(page: Page, el: Locator, tokens: { background: string; color?: string; border?: string }) {
  const got = await el.evaluate((n) => {
    const c = getComputedStyle(n)
    return { background: c.backgroundColor, color: c.color, border: c.borderTopColor }
  })
  const want = await page.evaluate((t) => {
    const p = document.createElement('span')
    p.style.cssText = `background-color: var(${t.background}); color: var(${t.color ?? '--text'}); border: 1px solid var(${t.border ?? '--border'})`
    document.body.append(p)
    const c = getComputedStyle(p)
    const out = { background: c.backgroundColor, color: c.color, border: c.borderTopColor }
    p.remove()
    return out
  }, tokens)
  return { got, want }
}

test('an agent’s wait reaches lead’s Dashboard within 2 s, in five workspaces with a second tab open @webkit', async ({ leadPage: page, lead, context }) => {
  test.setTimeout(90_000)
  for (const k of ['PB', 'PC', 'PD', 'PE']) want(await lead.web.call('POST', '/v1/workspaces', { key: k, name: `Project ${k.slice(1)}`, admin: 'lead' }), 201, `workspace.create ${k}`)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Live: the rounding rule for the cap')
  const before = (await counts(lead.web)).total
  expect(before).toBeGreaterThan(0)

  // Two tabs on the Dashboard, each live, each with the pointer over its rows.
  const second = await context.newPage()
  for (const p of [page, second]) {
    await p.goto('/')
    await expect(p.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
    await expect(p.getByTestId('needs-count')).toHaveText(String(before))
    await p.getByTestId('needs-row').first().hover()
  }

  // Both tabs, each within 2 s of the wait's reply.
  await addWait(impl.session, t, { kind: 'actor', target: 'lead', reason: 'confirm the rounding rule for the cap' })
  await Promise.all(
    [page, second].flatMap((p) => [
      expect(p.getByTestId('needs-new')).toHaveText('1 new', { timeout: 2_000 }),
      expect(p.getByTestId('needs-count')).toHaveText(String(before + 1), { timeout: 2_000 }),
    ]),
  )

  // "1 new" is needs.html's accent pill: the accent's tint, edge and strong words.
  const pill = await colours(page, page.getByTestId('needs-new'), { background: '--accent-bg', color: '--accent-strong', border: '--accent-edge' })
  expect(pill.got).toEqual(pill.want)

  // The row shows once asked for: on Start here's card, since its wait holds up the ticket (R464).
  const list = page.getByTestId('needs-list')
  await expect(list.locator(`[data-ticket="${t}"]`)).toHaveCount(0)
  await page.getByTestId('needs-new').click()
  await expect(page.getByTestId('needs-start').locator(`[data-ticket="${t}"]`)).toBeVisible()
  await expect(page.getByTestId('needs-new')).toHaveCount(0)
  await second.close()
})

test('a page that shows no rows shows an agent’s new wait at once, marked new for a moment @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Live: the receipt order for gift cards')
  // Nothing waits: the demo's review and approvals done.
  await demoDone(lead.web)
  expect((await counts(lead.web)).total).toBe(0)

  // Reduced motion: the tint does not fade, and is removed after a few seconds.
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
  await expect(page.getByTestId('needs-nothing')).toContainText('Nothing waits on you.')

  // An agent's wait: the row shows within 2 s, with no click and no "n new".
  await addWait(impl.session, t, { kind: 'actor', target: 'lead', reason: 'confirm the receipt order' })
  // It holds up the ticket, so it is Start here's row, on its card (R464).
  const row = page.locator(`[data-testid="needs-start"] [data-ticket="${t}"]`)
  await expect(row).toBeVisible({ timeout: 2_000 })
  await expect(page.getByTestId('needs-nothing')).toHaveCount(0)
  await expect(page.getByTestId('needs-new')).toHaveCount(0)
  await expect(page.getByTestId('needs-count')).toHaveText('1')

  // Marked new: the accent's tint, still, and said once to a screen reader.
  await expect(row).toHaveAttribute('data-fresh', '')
  const tint = await colours(page, row, { background: '--accent-bg' })
  expect(tint.got.background).toBe(tint.want.background)
  await expect(page.getByTestId('needs-arrived')).toHaveText('1 new row shown')
  await expect(row).not.toHaveAttribute('data-fresh', /.*/, { timeout: 6_000 })
  await expect(page.getByTestId('needs-arrived')).toHaveText('')
})
