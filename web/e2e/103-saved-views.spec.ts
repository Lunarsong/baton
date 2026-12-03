// Slice 3's saved views (board-3.html; plan section 6): the View select, the
// filter bar that shows what the board keeps, Save view…, a changed view,
// Everything, a link that names a view, Changed since in the address, and
// a view an admin shared with the workspace.
import { humanOn, want } from './support/api'
import { boardReady, expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

const card = (page: import('@playwright/test').Page, title: string) => page.getByTestId('card').filter({ hasText: title })

test('@desktop a view keeps the filter, says when it changed, and its link brings it back', async ({ leadPage: page, lead }) => {
  await newTicket(lead.web, 'Name the quokka refund', { goal: 'The receipt names the refund.' })
  await page.waitForTimeout(1100)
  const since = new Date().toISOString()
  await newTicket(lead.web, 'Send the wombat email', { goal: 'The email goes from the new sender.' })
  const ops = await humanOn(lead.web, 'PA', 'ops', 'admin')
  want(await ops.call('POST', '/v1/workspaces/PA/views', { name: 'Review queue', filter: { q: 'wombat' }, shared: true, idempotency_key: `v-${Date.now()}` }), 200, 'view.save')

  await page.goto('/w/PA/board')
  await boardReady(page)
  const select = page.getByTestId('board-view')
  await expect(select).toHaveValue('')
  await expect(page.getByTestId('board-filterbar')).toHaveCount(0)
  // The shared view is listed under the workspace, by its owner.
  await expect(select.locator('optgroup[label^="Shared in"] option')).toHaveText(['Review queue · by ops'])

  await page.getByTestId('board-search').fill('quokka')
  const bar = page.getByTestId('board-filterbar')
  await expect(bar.getByTestId('board-fchip')).toHaveText(['Words: quokka'])
  await bar.getByTestId('board-save-view').click()
  const dialog = page.getByTestId('board-save-dialog')
  await expect(dialog).toContainText('It keeps:')
  await expect(dialog).toContainText('Words: quokka')
  await expect(dialog.getByTestId('board-save-share')).toBeVisible()
  await dialog.getByTestId('board-save-name').fill('Refunds')
  await dialog.getByTestId('board-save-new').click()
  await expect(dialog).toHaveCount(0)
  await expect(page).toHaveURL(/view=v_/)
  const id = new URL(page.url()).searchParams.get('view') ?? ''
  await expect(select).toHaveValue(id)
  await expect(select.locator('optgroup[label="Yours"] option')).toHaveText(['Refunds'])
  await expect(bar).toContainText('Refunds')
  await expect(bar.getByTestId('board-save-view')).toHaveCount(0)

  // Changed: the bar says so, and offers Save view… with Replace.
  await page.getByTestId('board-search').fill('quokka refund')
  await expect(bar).toContainText('Changed from Refunds')
  await expect(select).toHaveAttribute('title', 'View: Refunds · changed')
  await bar.getByTestId('board-save-view').click()
  await expect(dialog).toContainText('You changed Refunds. Replace it, or save this as a new view.')
  await dialog.getByTestId('board-save-replace').click()
  await expect(dialog).toHaveCount(0)
  await expect(bar).not.toContainText('Changed from')

  // Everything shows every card; a link that names the view brings its filter back.
  await select.selectOption('')
  await expect(page).not.toHaveURL(/view=/)
  await expect(card(page, 'Send the wombat email')).toBeVisible()
  await page.goto(`/w/PA/board?view=${id}`)
  await boardReady(page)
  await expect(page.getByTestId('board-search')).toHaveValue('quokka refund')
  await expect(card(page, 'Name the quokka refund')).toBeVisible()
  await expect(card(page, 'Send the wombat email')).toHaveCount(0)

  // Changed since, from the address: only the tickets changed at or after it; its chip removes it.
  await page.goto(`/w/PA/board?since=${encodeURIComponent(since)}`)
  await boardReady(page)
  await expect(card(page, 'Send the wombat email')).toBeVisible()
  await expect(card(page, 'Name the quokka refund')).toHaveCount(0)
  const chip = bar.getByTestId('board-fchip').filter({ hasText: 'Changed since:' })
  await chip.getByRole('button').click()
  await expect(card(page, 'Name the quokka refund')).toBeVisible()
  await expect(page).not.toHaveURL(/since=/)
})

test('@phone Changed since and Save view… are in the filters', async ({ leadPage: page, lead }) => {
  await newTicket(lead.web, 'Name the quokka refund', { goal: 'The receipt names the refund.' })
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(page.getByTestId('board-filterbar')).toHaveCount(0)
  await expect(page.getByTestId('board-view')).toBeVisible()
  await page.getByTestId('board-search').fill('quokka')
  await page.getByTestId('board-filter').click()
  await expect(page.getByLabel('Changed since')).toBeVisible()
  await page.getByTestId('board-save-view').click()
  await expect(page.getByTestId('board-save-dialog')).toContainText('Words: quokka')
})
