// Playwright test 123 (R225; BAT-70): The Dashboard under load. A busy server
// reads what it can: when Check and FYI are not read in time, the Dashboard shows
// every other section, and Check and FYI each show one line, that they were
// not read in time because the server is busy, with Retry, which reads that
// section alone. The bar counts what was read and marks it partial. You
// asked, not read, shows its line where its fold goes, under Decide.
//
// The busy server is played here by rewriting the real server's answer to
// every needs.get but a section's, as the server answers when a part runs
// out; a section's read, which Retry sends, reaches the server as it is. The
// server's own partial read is tested on both engines in internal/needs
// (TestNeedsUnderLoad).
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { needs, needsWorld } from './support/needs'
import { rewrite } from './support/rewrite'
import { LOOKS, lookName, setLook } from './support/ticket'

/** Answers every needs.get but a section's as a busy server does when the parts named run out. */
async function busy(page: Page, parts: string[]) {
  await page.route(/\/v1\/needs(\?|$)/, async (route) => {
    if (new URL(route.request().url()).searchParams.get('section')) return route.continue()
    await rewrite(route, (body) => {
      const c = body.counts
      if (parts.includes('check')) {
        c.total -= c.check
        c.check = 0
        c.fyi = 0
      }
      if (parts.includes('asked')) c.asked = 0
      body.unread = parts
      for (const sec of body.sections ?? []) {
        if (parts.includes(sec.section)) {
          Object.assign(sec, { count: 0, more: 0 })
          delete sec.checks
          delete sec.elsewhere
        }
        if (sec.section === 'decide' && parts.includes('asked')) delete sec.asked
      }
    })
  })
}

const section = (page: Page, name: string) => page.locator(`[data-testid="needs-section"][data-section="${name}"]`)

test('a busy server: Check and FYI each say they were not read, Retry reads that section alone, and the count is marked partial; You asked the same, once, under Answer', async ({ leadPage: page, lead, baton }, info) => {
  test.setTimeout(120_000)
  await needsWorld(baton, lead)
  const read = await needs(lead.web)
  const whole = read.counts
  expect(whole.check).toBeGreaterThan(0)
  await busy(page, ['check', 'fyi'])
  await page.goto('/')
  await expect(page.getByTestId('needs')).toBeVisible()

  // What was read shows: Decide's rows, and You asked under it.
  // Start here's row is on its card, so its section counts one less (R464).
  await expect(section(page, 'decide')).toHaveAttribute('data-count', String(whole.decide - (read.start?.row.section === 'decide' ? 1 : 0)))
  await expect(page.getByTestId('needs-asked')).toBeVisible()
  // Check and FYI: one line each, with Retry; never "Nothing to check."
  const check = section(page, 'check')
  const fyi = section(page, 'fyi')
  for (const [sec, name] of [
    [check, 'Check'],
    [fyi, 'FYI'],
  ] as const) {
    await expect(sec).toHaveAttribute('data-unread', 'true')
    await expect(sec).toHaveText(`${name} Not read in time: the server is busy.Retry`)
    // A warning, not an empty section: the kit's warning notice, Retry a button.
    await expect(sec.getByTestId('needs-unread')).toHaveAttribute('data-tone', 'warning')
    await expect(sec.getByTestId('needs-retry')).not.toHaveAttribute('data-variant', 'link')
  }
  await expect(page.getByText('Nothing to check.')).toHaveCount(0)

  // The bar counts what was read, marked partial, and says what it left out;
  // so does the tab's title, "(3+)".
  const partial = `${whole.total - whole.check}+`
  await expect(page).toHaveTitle(new RegExp(`^\\(${partial.replace('+', '\\+')}\\) `))
  if (info.project.name === 'phone') {
    const bar = page.getByTestId('phone-needs')
    await expect(bar).toHaveAttribute('aria-label', `Dashboard, ${partial}`)
    await expect(bar).toHaveAttribute('data-partial', 'true')
    await expect(bar).toHaveAttribute('title', /Check not read: the server is busy$/)
  } else {
    const count = page.getByTestId('needs-count')
    await expect(count).toHaveText(partial)
    await expect(count).toHaveAttribute('data-partial', 'true')
    await expect(page.getByTestId('nav-needs')).toHaveAttribute('title', /Check not read: the server is busy$/)
  }

  // Retry reads Check alone: its rows show and the line goes; FYI waits for its own.
  const asked = page.waitForRequest((r) => r.url().includes('/v1/needs?') && new URL(r.url()).searchParams.get('section') !== null)
  await check.getByTestId('needs-retry').click()
  const sent = new URL((await asked).url()).searchParams
  expect(sent.get('section')).toBe('check')
  await expect(check).not.toHaveAttribute('data-unread', 'true')
  await expect(check).toHaveAttribute('data-count', String(whole.check))
  await expect(check.getByTestId('needs-check-row').first()).toBeVisible()
  await expect(fyi).toHaveAttribute('data-unread', 'true')

  // You asked, not read: one line where its fold goes, under Answer, with
  // Retry; Decide draws none (R250); the count stays whole.
  await page.unroute(/\/v1\/needs(\?|$)/)
  await busy(page, ['asked'])
  await page.reload()
  const line = section(page, 'answer').getByTestId('needs-asked-unread')
  await expect(line).toHaveText('You askedNot read in time: the server is busy.Retry')
  await expect(page.getByTestId('needs-asked-unread')).toHaveCount(1)
  await expect(page.getByTestId('needs-asked')).toHaveCount(0)
  await expect(page.getByTestId(info.project.name === 'phone' ? 'phone-needs' : 'needs-count')).toHaveAttribute('data-partial', 'false')
  await line.getByTestId('needs-asked-retry').click()
  await expect(line).toHaveCount(0)
  // The one Retry read Decide's part too: its decision shows there.
  await section(page, 'decide').getByTestId('needs-asked').click()
  await expect(page.getByTestId('needs-asked-row').filter({ hasText: 'Can the support tool show the whole code to verified staff?' })).toBeVisible()
})

// The captures: the owner's (lead's) view of the Dashboard with Check and FYI
// unread, and after Retry of Check.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`Dashboard busy screens, ${theme}`, async ({ leadPage: page, lead, baton }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    await needsWorld(baton, lead)
    await busy(page, ['check', 'fyi'])
    await setLook(lead, look, { page, path: '/' })
    await expect(section(page, 'check')).toHaveAttribute('data-unread', 'true')
    await page.waitForTimeout(400)
    await page.screenshot({ path: join(dir, '01-needs-check-unread.png'), fullPage: true })
    await section(page, 'check').getByTestId('needs-retry').click()
    await expect(section(page, 'check').getByTestId('needs-check-row').first()).toBeVisible()
    // From the top, so the whole page's capture draws the bar at the top.
    await page.evaluate(() => window.scrollTo(0, 0))
    await page.waitForTimeout(400)
    await page.screenshot({ path: join(dir, '02-needs-check-retried.png'), fullPage: true })
  })
}
