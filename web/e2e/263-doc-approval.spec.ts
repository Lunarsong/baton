// A document's edit as the person asked to approve it meets it (BAT-253): a
// row of the Dashboard that says what it is and why, its review one press
// away with the change drawn as the document is, never as markdown or JSON,
// and then approved. /p/KEY opens the same review; a document the page
// cannot read leaves the proposal to read and act on.
import { want } from './support/api'
import { proposed } from './support/docProposal'
import { expect, test } from './support/fixtures'

const TEXT = '## Rules\n\nWe round **each line**.\n\n| Case | Rounds |\n| --- | --- |\n| Tax | up |\n| Discount | down |\n\n## Finding an order later\n\n1. Read the number.\n2. Send the email.\n\n## Old rules\n\nOrders from before keep their total.\n'
const EDIT = TEXT.replace('| Discount | down |', '| Discount | up |\n| Refund | up |')
  .replace('1. Read the number.', '1. Read the number.\n2. Check the `email`.')
  .replace('2. Send', '3. Send')
  .replace(/\n## Old rules[^]*$/, '\n## Saved cards\n\nNot for guests.\n')

test('From the Dashboard: the row says what it is, the review draws the change as the document is, and Approve saves it', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const d = await proposed(lead.web, 'box-263a', { from: TEXT, text: EDIT, sections: () => ['h1', 'h2', 'h3', 'h4'] })
  await page.goto('/')
  const row = page.getByRole('listitem').filter({ hasText: d.proposal }).first()
  await expect(row).toContainText('Change to the document "Guest checkout: the design"')
  await expect(row).toContainText('document change')
  await expect(row).toContainText('why: A guest opens the order')
  await row.getByTestId('needs-row-link').click()

  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${d.key}\\?proposal=${d.proposal}$`))
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Change to the document “Guest checkout: the design”')
  await expect(page.getByTestId('doc-proposal-meta')).toContainText('changes 2 sections, adds 1 and removes 1')
  await expect(page.getByTestId('doc-proposal-why')).toContainText('plan-1, an agent, made this change.')

  // In the text, at either width: one text with both sides' words.
  await page.getByTestId('doc-proposal-mode').getByText('In the text').click()
  const section = (name: string) => page.getByTestId('doc-proposal-section').filter({ has: page.getByText(name, { exact: true }) })
  const rules = section('Rules').getByRole('table')
  await expect(rules.getByRole('row')).toHaveCount(4)
  await expect(rules.getByRole('row').filter({ hasText: 'Discount' }).locator('del')).toContainText('down')
  await expect(rules.getByRole('row').filter({ hasText: 'Discount' }).locator('ins')).toContainText('up')
  await expect(section('Rules').locator('strong')).toHaveText('each line')
  await expect(section('Finding an order later').locator('ol > li')).toHaveCount(3)
  await expect(section('Finding an order later').locator('code')).toHaveText('email')
  expect(await page.getByRole('main').innerText(), 'no markdown on the page').not.toMatch(/\*\*|\|\s*-{3}|^#{1,6} |`/m)
  // A section is numbered as the new version has it; a removed one has no place there.
  await expect(section('Saved cards')).toContainText(/^3Saved cards/)
  await expect(section('Old rules')).toContainText(/^Old rulesremoved/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'the page does not scroll sideways').toBeLessThanOrEqual(0)

  const bar = page.getByTestId('proposal-send-bar')
  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  await expect(page.getByTestId('doc-proposal-why')).toHaveCount(0)
  await expect(page.getByTestId('approve-next')).toBeVisible()
  const doc = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${d.key}`), 200, 'doc.read') as { version: number }
  expect(doc.version).toBe(2)
})

test('/p/KEY opens the review, Back goes where it came from, and a document that cannot be read leaves the proposal to act on', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-263b')
  const review = new RegExp(`/w/PA/docs/${d.key}\\?proposal=${d.proposal}$`)
  await page.goto('/w/PA/docs')
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await page.goto(`/p/${d.proposal}`)
  await expect(page).toHaveURL(review)
  await expect(page.getByTestId('doc-proposal-section')).toHaveCount(1)
  await page.goBack()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)

  await page.route((u) => u.pathname === `/v1/workspaces/PA/docs/${d.key}`, (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Internal Server Error', status: 500, code: 'internal', detail: 'The document could not be read.' }) }))
  await page.goto(`/p/${d.proposal}`)
  await expect(page.getByText('The document could not be read, so its changes cannot be shown beside it.')).toBeVisible()
  await expect(page).toHaveURL(review)
  await expect(page.getByTestId('proposal-doc-text').getByRole('heading', { name: 'Finding an order later' })).toBeVisible()
  await expect(page.getByTestId('proposal-doc-text')).not.toContainText('##')
  await expect(page.getByTestId('proposal-send-bar').getByRole('button', { name: 'Approve' })).toBeVisible()
})
