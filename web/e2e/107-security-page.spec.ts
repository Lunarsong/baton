// Playwright test 107 (slice 3 plan, section 6, Elsewhere; security.html):
// five failed sign-ins to lead's account from an address new to it. Server
// admin's Security tab (/admin#security) lists them as one row, who, from
// where, what and how many times, opening lead's own sign-in activity; the
// Kind select filters it out and the Workspaces tab holds the accounts.
// The next page says so in a banner that Dismiss hides; opening the
// sign-in activity from it shows the burst in the warning's tone under the
// notice, Change password goes to the password, and That was me reads the
// bell's row, so the notice and the bell's dot go. A refusal is worded from
// what was tried and on what (R226 item 8). At A13's default limits, which
// every other test's server raises to the maximum (R242), a credential's
// 121st write in a minute is refused with 429 rate_limited.
import type { Page } from '@playwright/test'
import type { Baton } from './support/server'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { ticketVersion } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

/** The address the failures come from: new to lead, a documentation range. */
const AWAY = '198.51.100.23'

/** Five wrong passwords for lead from AWAY, as a proxy the server trusts names it. */
async function failFive(baton: Baton) {
  // The stream counts a minute's failures as one row: begin before its 51st second.
  const s = new Date().getSeconds()
  if (s > 50) await new Promise((r) => setTimeout(r, (61 - s) * 1000))
  for (let i = 0; i < 5; i++) {
    const r = await fetch(`${baton.apiUrl}/v1/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: baton.apiUrl, 'X-Forwarded-For': AWAY },
      body: JSON.stringify({ handle: 'lead', password: `not-the-password-${i}-of-five` }),
    })
    expect(r.status, 'a wrong password is refused').toBe(401)
  }
}

/** The stream writes its buckets every 30 seconds: wait for the burst to reach the reads. */
async function flushed(web: WebClient) {
  await expect
    .poll(
      async () => {
        const r = await web.call('GET', '/v1/notifications')
        return ((r.body?.notifications ?? []) as { kind: string; new?: boolean }[]).some((n) => n.kind === 'sign_in_failed' && n.new)
      },
      { timeout: 50_000, intervals: [2_000] },
    )
    .toBe(true)
}

async function securityRows(page: Page) {
  const list = page.getByRole('table', { name: 'Security events' })
  await expect(list).toBeVisible()
  return list.getByTestId('sec-row')
}

test('Server admin’s Security tab lists the failed sign-ins in words, filters them by kind, and opens the account’s activity', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  await failFive(baton)
  await flushed(lead.web)

  await page.goto('/admin#security')
  const tabs = page.getByRole('tablist', { name: 'Server admin shows' })
  await expect(tabs.getByRole('tab', { name: 'Security' })).toHaveAttribute('aria-selected', 'true')
  await expect(tabs.getByRole('tab', { name: /Workspaces/ })).toHaveAttribute('aria-selected', 'false')
  await expect(page.getByTestId('security-events')).toContainText('What Baton refused or caught on this server, newest first. Kept 90 days.')
  const rows = await securityRows(page)
  await expect(rows).toHaveCount(1)
  const row = rows.first()
  await expect(row.getByRole('cell').nth(0)).toHaveText(/^\d\d:\d\d$/)
  // The avatar's initial is hidden from a screen reader; the words follow it.
  await expect(row.getByRole('cell').nth(1)).toHaveText(/^L?lead’s account$/)
  await expect(row.getByRole('cell').nth(2)).toHaveText(AWAY)
  await expect(row.getByRole('cell').nth(3)).toHaveText('Failed sign-in: wrong password.')
  await expect(row.getByRole('cell').nth(4)).toHaveText('Times: 5')
  await expect(page.getByTestId('sec-shown')).toHaveText('1 row · 5 events')
  await expect(row).toHaveAttribute('href', '/me#signins')

  // Lint holds none of them; Failed sign-ins holds the row again.
  await page.getByTestId('sec-kind').selectOption({ label: 'Lint' })
  await expect(rows).toHaveCount(0)
  await expect(page.getByTestId('sec-shown')).toHaveText('0 rows · 0 events')
  await expect(page.getByTestId('security-events')).toContainText('Nothing refused or caught in the last 24 hours.')
  await page.getByTestId('sec-kind').selectOption({ label: 'Failed sign-ins' })
  await expect(rows).toHaveCount(1)

  // The other tab is the accounts and workspaces, at /admin.
  await tabs.getByRole('tab', { name: /Workspaces/ }).click()
  await expect(page).toHaveURL(/\/admin$/)
  await expect(page.getByRole('heading', { name: 'Accounts' })).toBeVisible()
  await expect(page.getByRole('table', { name: 'Security events' })).toHaveCount(0)
  // A tab keeps the address's query, which finds an account.
  await page.goto('/admin?q=lead#security')
  await tabs.getByRole('tab', { name: /Workspaces/ }).click()
  await expect(page).toHaveURL(/\/admin\?q=lead$/)
  await tabs.getByRole('tab', { name: 'Security' }).click()
  await expect(page).toHaveURL(/\/admin\?q=lead#security$/)

  await page.goto('/admin#security')
  await (await securityRows(page)).first().click()
  await expect(page).toHaveURL(/\/me#signins$/)
  await expect(page.getByTestId('signins')).toBeVisible()

  // From the bell: its row is read on the way, and the section still opens with the notice.
  await page.goto('/')
  await page.getByTestId('bell').click()
  await page.getByTestId('bell-list').locator('[data-testid="bell-row"][href="/me#signins"]').click()
  await expect(page).toHaveURL(/\/me#signins$/)
  // Once the bell has read the row again, read, the notice still stands.
  await expect(page.getByTestId('bell')).not.toHaveAttribute('data-dot')
  await expect(page.getByTestId('signins').getByTestId('signin-notice')).toContainText('5 failed sign-ins to your account from')
})

test('the next page says so in a banner; the sign-in activity opens with the notice, and That was me clears it and the bell’s dot', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  await failFive(baton)
  await flushed(lead.web)

  await page.goto('/')
  const banner = page.getByTestId('signin-banner')
  await expect(banner).toContainText('5 failed sign-ins to your account while you were away, from an address new to you.')
  await banner.getByTestId('signin-banner-dismiss').click()
  await expect(banner).toHaveCount(0)
  await page.reload()
  await expect(page.getByTestId('bell')).toHaveAttribute('data-dot', 'true')
  await expect(banner).toHaveCount(0)

  // In a browser that has not dismissed it, it opens the sign-in activity.
  await page.evaluate(() => localStorage.clear())
  await page.reload()
  await banner.getByTestId('signin-banner-open').click()
  await expect(page).toHaveURL(/\/me#signins$/)
  await expect(banner).toHaveCount(0)
  const section = page.getByTestId('signins')
  await expect(section.getByRole('heading', { name: 'Sign-in activity' })).toBeVisible()
  const notice = section.getByTestId('signin-notice')
  await expect(notice).toContainText(new RegExp(`^5 failed sign-ins to your account from ${AWAY.replace(/\./g, '\\.')}, an address new to you, today \\d\\d:\\d\\d( to \\d\\d:\\d\\d)?\\. If that was not you, change your password\\.`))
  const burst = section.getByTestId('signin-list').locator('li[data-tone="warn"]')
  await expect(burst).toHaveCount(1)
  await expect(burst).toContainText('5 failed sign-ins')
  await expect(burst).toContainText(`${AWAY} · new to you · today`)
  await expect(section).toContainText('Baton remembers the last 8 addresses you signed in from. From those, a wrong password never locks you out.')

  await notice.getByTestId('signin-change-password').click()
  await expect(page.getByLabel('Current password')).toBeFocused()

  await notice.getByTestId('signin-that-was-me').click()
  await expect(notice).toHaveCount(0)
  await expect(page.getByTestId('bell')).not.toHaveAttribute('data-dot')
  await page.goto('/')
  await expect(banner).toHaveCount(0)
})

test('a refusal is worded from what was tried and on what, as security.html words it', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Let support void a gift card')
  const refused = await impl.session.call('POST', `/v1/tickets/${t}/transition`, { expected_version: await ticketVersion(impl.session, t), to: 'wont-fix', fields: { wont_fix_reason: 'Support has a tool for it.' } })
  expect(refused.body.code).toBe('human_only')
  // The stream writes its buckets every 30 seconds.
  await expect
    .poll(async () => JSON.stringify((await lead.web.call('GET', '/v1/security-events')).body ?? {}), { timeout: 50_000, intervals: [2_000] })
    .toContain('"operation":"ticket.transition"')

  await page.goto('/admin#security')
  const row = (await securityRows(page)).filter({ hasText: `Tried to move ${t}` })
  await expect(row).toHaveCount(1)
  await expect(row.getByRole('cell').nth(3)).toHaveText(`Tried to move ${t}: only a person can do this, in the web UI.`)
})

test.describe('at A13’s default limits', () => {
  test.use({ defaultRates: true })

  test('a credential’s 121st write in a minute is refused with 429 rate_limited', async ({ lead }) => {
    // ops's web session is a fresh credential: its invitation and membership were lead's writes.
    const ops = await humanOn(lead.web, 'PA', 'ops', 'member')
    const create = (i: number) => ops.call('POST', '/v1/workspaces/PA/tickets', { title: `Rate check ${i}`, type: 'task', priority: 'normal' })
    // The allowance refills evenly, one write every 500 ms at 120 a minute, so
    // the 121 go close together: their refusal is the 121st unless they took
    // longer to arrive, and each 500 ms they took may let one more through.
    // Not all at once: a write waits 5 s at most for those before it.
    const t0 = Date.now()
    const replies: Awaited<ReturnType<typeof create>>[] = []
    for (let i = 0; i < 121; i += 30) replies.push(...(await Promise.all(Array.from({ length: Math.min(30, 121 - i) }, (_, j) => create(i + j)))))
    let taken = replies.filter((r) => r.status === 201).length
    let refused = replies.find((r) => r.status === 429)
    expect(replies.filter((r) => r.status !== 201 && r.status !== 429)).toEqual([])
    while (!refused && taken < 200) {
      const r = await create(taken)
      if (r.status === 429) refused = r
      else {
        want(r, 201, 'ticket.create')
        taken++
      }
    }
    const took = Date.now() - t0
    expect(taken).toBeGreaterThanOrEqual(120)
    expect(taken, `writes taken in ${took} ms`).toBeLessThanOrEqual(120 + Math.floor(took / 500))
    expect(refused?.body).toMatchObject({ code: 'rate_limited', retryable: true })
    expect(refused?.body.detail).toContain('This credential passed 120 writes a minute; nothing was done.')
    expect(refused?.body.retry_after_ms).toBeGreaterThan(0)
    expect(refused?.body.retry_after_ms).toBeLessThanOrEqual(500)
  })
})
