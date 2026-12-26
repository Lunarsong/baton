// Playwright test 80 (slice 4 plan, sections 2, 6 and 7; D3; rulings 33 and
// 37): the Lint page, an admin's, after Grants in the app bar. Baton's own
// rules are read only, a picture's location and a picture inside its
// metadata among them; an admin adds a rule, and a pattern that does not
// compile is refused with its fix; Try a text keeps nothing and names the
// rule; Scan finds text and a file stored before the rule, by place and
// never by the text; a member who is not an admin has no Lint.
import AxeBuilder from '@axe-core/playwright'
import { humanOn, want } from './support/api'
import { openManage } from './support/bar'
import { expect, test } from './support/fixtures'
import { append, newTicket } from './support/ticket'

const SECRET = ['partner', 'staging', '7'].join('-')

test('rules, a refused pattern, Try a text and Scan over text and files @desktop', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Lint: the partner’s name', { goal: 'Kept out.' })
  await append(lead.web, ticket, { type: 'note', body: `The receipts match on ${SECRET}.` })
  want(await lead.web.upload(ticket, { name: 'partner.log', bytes: Buffer.from(`build started\nconnecting to ${SECRET}\ndone\n`), type: 'text/plain' }), 201, 'attachment.upload')

  await page.goto('/w/PA/board')
  await (await openManage(page)).getByRole('link', { name: 'Lint', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/PA\/admin\/lint$/)
  const defaults = page.getByTestId('lint-defaults')
  await expect(defaults).toContainText('image-location')
  await expect(defaults).toContainText('image-embedded')
  await expect(defaults.getByRole('button')).toHaveCount(0)

  // A pattern that does not compile is refused at the top, with its fix.
  await page.getByTestId('lint-add-rule').click()
  const dlg = page.getByTestId('lint-rule-dialog')
  await dlg.getByTestId('lint-rule-id').fill('partner')
  await dlg.getByLabel('Kind').selectOption('re2')
  await dlg.getByTestId('lint-rule-pattern').fill('partner-(staging')
  await dlg.getByTestId('lint-rule-reason').fill('The partner’s staging name')
  await dlg.getByTestId('lint-rule-save').click()
  await expect(dlg.getByText('The pattern does not compile.')).toBeVisible()
  await dlg.getByTestId('lint-rule-pattern').fill('partner-staging-[0-9]')
  await dlg.getByTestId('lint-rule-save').click()
  await expect(dlg).toHaveCount(0)
  const row = page.locator('[data-testid="lint-rule"][data-rule="partner"]')
  await expect(row).toContainText('partner-staging-[0-9]')
  await expect(row).toContainText('Pattern')
  // Remove takes the danger's words at rest (lint.html view 1): its colour
  // is the danger token's.
  await page.mouse.move(0, 0)
  const danger = await page.evaluate(() => {
    const e = document.body.appendChild(document.createElement('span'))
    e.style.color = 'var(--danger)'
    const c = getComputedStyle(e).color
    e.remove()
    return c
  })
  await expect(row.getByRole('button', { name: 'Remove rule partner' })).toHaveCSS('color', danger)

  // Try a text: nothing kept, the rule named.
  await page.getByTestId('lint-try-text').fill(`Customer saw ${SECRET} in the old email.`)
  await page.getByTestId('lint-try-check').click()
  await expect(page.getByTestId('lint-try-matches')).toContainText('partner')

  // Scan the rows: the note written before the rule, by place.
  await page.getByTestId('lint-scan-run').click()
  const hits = page.locator('[data-testid="lint-scan-hit"][data-object="entry"]')
  await expect(hits).toHaveCount(1)
  await expect(hits).toContainText('body')
  await expect(page.getByTestId('lint-scan')).not.toContainText(SECRET)
  // Scan the attachments: the log's line.
  await page.getByTestId('lint-scan-scope').selectOption('attachments')
  await page.getByTestId('lint-scan-run').click()
  await expect(page.locator('[data-testid="lint-scan-hit"][data-object="attachment"]')).toContainText('line 2')
  expect((await new AxeBuilder({ page }).include('[data-testid="lint-page"]').analyze()).violations).toEqual([])
})

test('a member who is not an admin has no Lint @desktop', async ({ page, lead, baton, context }) => {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/w/PA/board')
  await expect(page.getByRole('link', { name: 'Board', exact: true })).toBeVisible()
  await expect((await openManage(page)).getByRole('link')).toHaveText(['Team', 'Templates'])
  await page.goto('/w/PA/admin/lint')
  await expect(page.getByText('Only a workspace’s admins see its lint rules.')).toBeVisible()
})
