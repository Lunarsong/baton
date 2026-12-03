// A page opened on another loopback name than public_url's (slice 1
// follow-up, from the owner's report): with public_url on localhost, a
// browser that opens http://127.0.0.1:<port> is moved to public_url, path,
// query and fragment kept, so that signing in and writing pass the origin
// check instead of failing with 403 csrf_failed.
import { uiMode } from './support/env'
import { expect, test } from './support/fixtures'

test.use({ publicHost: 'localhost' })

test('a page opened on 127.0.0.1 moves to public_url on localhost, where signing in and writing work @webkit', async ({ browser, baton, lead }) => {
  test.skip(uiMode() !== 'direct', 'baton serves the UI itself only in direct mode')
  const pub = new URL(baton.url)
  expect(pub.hostname).toBe('localhost')
  const alias = `http://127.0.0.1:${pub.port}`

  // A context of its own: the fixtures' page counts any request off
  // public_url's origin as a failure, and the first one here is.
  const ctx = await browser.newContext({ baseURL: baton.url })
  const page = await ctx.newPage()
  const refused: string[] = []
  page.on('response', (r) => {
    if (r.status() === 403) refused.push(`${r.request().method()} ${r.url()}`)
  })

  await page.goto(`${alias}/login?next=%2Fw%2FPA%2Fboard#signin`)
  await expect(page).toHaveURL(`${baton.url}/login?next=%2Fw%2FPA%2Fboard#signin`)

  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Password').fill(lead.password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(`${baton.url}/w/PA/board`)
  await expect(page.getByTestId('board')).toBeVisible()

  // A cookie's write from the page: the theme.
  await page.goto('/me')
  await page.getByRole('radio', { name: 'Light' }).check()
  await expect(page.getByText('Theme: light.')).toBeVisible()

  expect(refused, 'no request refused with 403').toEqual([])
  await ctx.close()
})
