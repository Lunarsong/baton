// Playwright test 236 (BAT-209; readability plan, section 4): a weigh-in's
// saved leaning. ines, asked to weigh in on PA-D4, leans B; on her next
// visit the card shows B with Change and Send waits, since nothing differs
// from what lead sees. Change, then A: Send is ready and the bar says it is
// not sent yet; back to B, Send waits again. A second tab that never heard
// of her leaning sends B again: the server records nothing and the bar
// says "Already sent". Graphite dark, then light; axe on each state.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { commentBox, decision } from './support/decision'
import { expect, test } from './support/fixtures'
import { readabilityWorld } from './support/readability'
import { key } from './support/ticket'

test.use({ demo: false })

const axe = async (page: Page) => expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

/** The person's own look, Graphite in a theme, as Settings saves it. */
async function look(c: WebClient, theme: 'dark' | 'light') {
  const me = want(await c.call('GET', '/v1/auth/session'), 200, 'auth.session').person
  if (me.theme !== theme || me.palette !== 'graphite') want(await c.call('PATCH', '/v1/me', { expected_version: me.version, theme, palette: 'graphite' }), 200, 'me.update')
}

test('a weigh-in’s saved leaning shows with Change, Send waits while the card says it, and a stale tab’s same leaning is Already sent @webkit', async ({ leadPage: page, lead, baton, context }) => {
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  const ines = await humanOn(lead.web, 'PA', 'ines', 'member', ['designer'])
  const d0 = await decision(lead.web, w.D4)
  want(await lead.web.call('POST', `/v1/decisions/${w.D4}/share`, { level: 'weigh_in', to: ['ines'], expected_version: d0.version, idempotency_key: key('share') }), 200, 'decision.share')
  await look(ines, 'dark')
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  const card = page.getByTestId('decision-card')
  const bar = page.getByTestId('lean-bar')
  const send = bar.getByTestId('lean-send')
  const pick = (k: string) => card.locator(`[data-testid="option"][data-option="${k}"]`).click()

  // A second tab, open before she leans, whose reads of PA-D4 stay as they
  // were until it sends: it never hears of her leaning.
  const stale = await context.newPage()
  const held = new Map<string, { status: number; headers: Record<string, string>; body: Buffer }>()
  let hold = true
  await stale.route((u) => u.pathname.startsWith(`/v1/decisions/${w.D4}`), async (r) => {
    const req = r.request()
    if (req.method() === 'POST') hold = false
    if (req.method() !== 'GET' || !hold) return r.continue()
    if (!held.has(req.url())) {
      const res = await r.fetch()
      held.set(req.url(), { status: res.status(), headers: res.headers(), body: await res.body() })
    }
    await r.fulfill(held.get(req.url())!)
  })
  await stale.goto(`/d/${w.D4}`)
  await expect(stale.getByTestId('lean-bar')).toBeVisible()

  await page.goto(`/d/${w.D4}`)
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('html')).toHaveAttribute('data-palette', 'graphite')
  await expect(bar).not.toHaveAttribute('data-saved', /.+/)
  await pick('B')
  await (await commentBox(card)).fill('It fits the guide.')
  await expect(send).toBeEnabled()
  await send.click()
  await expect(bar).toContainText('You lean B.')

  // Her next visit: B is saved and shown, with Change; Send waits.
  await page.reload()
  await expect(bar).toHaveAttribute('data-saved', 'shown')
  // The words it starts with are saved: leaving it loses nothing, so nothing asks (BAT-314).
  await expect.poll(() => page.evaluate(() => window.dispatchEvent(new Event('beforeunload', { cancelable: true })))).toBe(true)
  await expect(bar).toContainText('You lean B. lead sees it with your name; change it until it is answered.')
  await expect(bar.getByTestId('lean-change')).toBeVisible()
  await expect(send).toBeDisabled()
  await expect(card.locator('[data-testid="option"][data-option="B"] input')).toBeChecked()
  await axe(page)

  // Change, then A: ready to send, not sent yet; back to B: nothing to send.
  await bar.getByTestId('lean-change').click()
  await expect(bar).toHaveAttribute('data-saved', 'changing')
  await expect(bar.getByTestId('lean-change')).toHaveCount(0)
  await pick('A')
  await expect(send).toBeEnabled()
  await expect(bar).toContainText('You lean A, not sent yet; lead still sees B.')
  await axe(page)
  await pick('B')
  await expect(send).toBeDisabled()

  // The stale tab sends B again: the server records nothing new, and its bar says so after its reread.
  await expect(stale.getByTestId('lean-bar')).not.toHaveAttribute('data-saved', /.+/)
  await stale.locator('[data-testid="decision-card"] [data-testid="option"][data-option="B"]').click()
  await (await commentBox(stale.getByTestId('decision-card'))).fill('It fits the guide.')
  const leaned = stale.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith(`/v1/decisions/${w.D4}/lean`))
  await stale.getByTestId('lean-send').click()
  const reply = await (await leaned).json()
  expect(reply).toMatchObject({ unchanged: true, event_seq: 0 })
  await expect(stale.getByTestId('lean-bar')).toContainText('Already sent: you lean B. lead sees it with your name.')
  await expect(stale.getByTestId('lean-send')).toBeDisabled()
  const after = await decision(lead.web, w.D4)
  expect(after.leanings).toEqual([expect.objectContaining({ by: 'ines', option: 'B' })])
  await stale.close()

  // Light.
  await look(ines, 'light')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
  await expect(bar).toHaveAttribute('data-saved', 'shown')
  await axe(page)
})
