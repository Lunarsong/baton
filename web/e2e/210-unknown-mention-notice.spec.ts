// A save that names a handle naming no member says so (R399): the server
// keeps the text and tells no one, and its answer's unknown_mention brings
// one quiet notice, "@name is not a member here, so nobody was told".
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

test('a note typed with a handle that names no member is posted as typed, and one quiet notice says nobody was told', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Receipts by email', { goal: 'Receipts go out by email.' })
  await page.goto(`/t/${t}`)
  const text = page.getByRole('textbox', { name: 'New entry' })
  await text.click()
  await text.pressSequentially('Over to @ghost for the wording.')
  const res = page.waitForResponse((r) => r.request().method() === 'POST' && /\/v1\/tickets\/[^/]+\/entries$/.test(new URL(r.url()).pathname))
  await page.getByTestId('composer-add').click()
  const answer = await (await res).json()
  expect((await res).request().postDataJSON().type).toBe('note')
  expect((answer.warnings ?? []).map((w: { code: string; field: string }) => `${w.code} ${w.field}`)).toEqual(['unknown_mention body'])
  const notice = page.getByTestId('toast').filter({ hasText: '@ghost is not a member here, so nobody was told.' })
  await expect(notice).toHaveCount(1)
  await expect(notice).toBeVisible()
  await expect(page.locator(`[data-testid="entry"][data-entry="${answer.entry.id}"]`)).toContainText('Over to @ghost for the wording.')
})

test('an arc filed with a handle that names no member in why it matters says so once, as New ticket does', async ({ leadPage: page }) => {
  await page.goto('/w/PA/arcs/new')
  await page.getByTestId('na-title').fill('Receipts by text')
  await page.getByTestId('na-why').fill('@ghost asked for it.')
  const res = page.waitForResponse((r) => r.request().method() === 'POST' && /\/v1\/workspaces\/PA\/tickets$/.test(new URL(r.url()).pathname))
  await page.getByTestId('na-save-idea').click()
  const answer = await (await res).json()
  expect((answer.warnings ?? []).map((w: { code: string; field: string }) => `${w.code} ${w.field}`)).toEqual(['unknown_mention summary.goal'])
  await expect(page).toHaveURL(/\/t\//)
  const notice = page.getByTestId('toast').filter({ hasText: '@ghost is not a member here, so nobody was told.' })
  await expect(notice).toHaveCount(1)
})
