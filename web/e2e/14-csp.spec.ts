// Playwright test 14 (plan section 9): no content-security-policy violation
// and no request off the origin on any page. The page watch in the fixtures
// fails a test on either, on every page any test opens; this test opens
// every route, with its dialogs, and checks the policy header itself
// (appendix G10).
import { CSP } from './support/uiproxy'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

const signedIn = [
  '/',
  '/w/PA/board',
  '/w/PA/new',
  '/t/PA-1',
  '/w/PA/admin/config',
  '/team',
  '/team?ws=PA&chip=agents&open=all',
  '/w/PA/admin/members',
  '/me',
  '/me/tokens',
  '/admin',
  '/admin/workspaces',
  '/no/such/page',
]

test('every page loads under the content security policy, with nothing from another origin @webkit', async ({ leadPage: page, browser, baton }) => {
  for (const path of signedIn) {
    const r = await page.goto(path)
    expect(r?.status(), path).toBe(200)
    expect(r?.headers()['content-security-policy'], `${path}: the policy header`).toBe(CSP)
    expect(r?.headers()['referrer-policy'], path).toBe('no-referrer')
    await expect(page.getByRole('main'), path).toBeVisible()
    // Long-polls keep the network busy, so let each page's first reads go out instead.
    await page.waitForTimeout(300)
  }

  // The ticket page's own (slice 2a): the summary editor, the composer and an entry's menu.
  await page.goto('/t/PA-1')
  await expect(page.getByTestId('summary')).toBeVisible()
  await page.getByTestId('edit-summary').click()
  await expect(page.getByTestId('summary-editor')).toBeVisible()
  await page.getByTestId('summary-editor').getByRole('tab', { name: 'Preview' }).click()
  await page.getByTestId('summary-editor').getByRole('button', { name: 'Cancel' }).click()
  // The composer at the activity's end (the owner's report F3).
  const composer = page.getByTestId('composer-inline')
  await composer.getByLabel('New entry').fill('A note with **markdown**, a [link](https://docs.example.org) and ![an image](https://cdn.example.org/x.png).')
  await composer.getByRole('tab', { name: 'Preview' }).click()
  await expect(composer.getByTestId('composer-preview')).toContainText('image: an image (cdn.example.org)')
  await composer.getByRole('tab', { name: 'Write' }).click()
  await composer.getByTestId('composer-add').click()
  await expect(composer.getByLabel('New entry')).toHaveValue('')
  await page.getByTestId('entry-menu').first().click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')

  // Dialogs: the shortcut help, adding a connection, creating a token.
  await page.goto('/w/PA/board')
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
  await page.keyboard.press('?')
  await expect(page.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.goto('/team?ws=PA')
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  await expect(page.getByTestId('agent-picker-count')).toContainText('agent')
  await page.keyboard.press('Escape')
  await openEnrol(page)
  await page.keyboard.press('Escape')
  await page.goto('/me/tokens')
  await page.getByRole('button', { name: 'Create token' }).first().click()
  await expect(page.getByRole('dialog', { name: 'Create a personal token' })).toBeVisible()
  await page.keyboard.press('Escape')

  // The pages that need no session, in a browser with none.
  const ctx = await browser.newContext({ baseURL: baton.url })
  const anon = await ctx.newPage()
  const problems: string[] = []
  anon.on('request', (r) => {
    if (!r.url().startsWith(baton.url) && !r.url().startsWith('data:')) problems.push(r.url())
  })
  anon.on('console', (m) => {
    if (m.type() === 'error' && /Content Security Policy/i.test(m.text()) && ctx.browser()?.browserType().name() !== 'webkit') problems.push(m.text())
  })
  for (const path of ['/login', '/setup', '/invite', '/reset', '/w/PA/board']) {
    const r = await anon.goto(path)
    expect(r?.headers()['content-security-policy'], path).toBe(CSP)
    await expect(anon.getByRole('heading').first(), path).toBeVisible()
  }
  await expect(anon).toHaveURL(/\/login\?next=/)
  expect(problems).toEqual([])
  await ctx.close()
})
