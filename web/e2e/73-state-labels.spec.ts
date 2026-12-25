// A state's label (slice 2d plan, sections 6 and 7: one stateLabel helper
// labels the board, the move dialog, the ticket header and the Dashboard): a
// labelled state is named by its label wherever a person reads it, and by
// its key only where it has none.
import { want } from './support/api'
import { config } from './support/approve'
import { column, expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { openTicket } from './support/ticket'

test('a labelled state is named by its label on the board, in the move dialog and its toast, and in the Dashboard', async ({ leadPage: page, lead }, info) => {
  const before = await config(lead.web)
  const c = structuredClone(before.config)
  for (const s of c.workflow.states) {
    if (s.name === 'backlog') s.label = 'Inbox'
    if (s.name === 'ready') s.label = 'Up next'
    if (s.name === 'awaiting-approval') s.label = 'Sign-off'
  }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: c }), 200, 'config.change')
  const t = await goalTicket(lead.web, 'Name the ready column')

  // The board's column header (a phone's board shows a column at a time).
  if (!info.project.name.includes('phone')) {
    await page.goto('/w/PA/board')
    await expect(column(page, 'ready')).toContainText('Up next')
  }

  // The move dialog names the move by its target's label, and so does its toast.
  await openTicket(page, t)
  await page.getByTestId('move-ticket').click()
  const picker = page.getByRole('dialog', { name: `Move ${t}` })
  await expect(picker).toContainText('Now in Inbox.')
  await expect(picker.locator('[data-item="ready"]')).toContainText('Move to Up next')
  await expect(picker.locator('[data-item="ready"]')).not.toContainText('Move to ready')
  await picker.locator('[data-item="ready"]').click()
  await expect(page.getByTestId('toast').filter({ hasText: `${t} moved to Up next.` })).toBeVisible()

  // The Dashboard: the demo's PA-6 waits for lead's approval, in Sign-off.
  await page.goto('/')
  const approval = page.locator('[data-kind="approval"]').getByTestId('needs-row-meta').first()
  await expect(approval.getByTestId('needs-row-type')).toHaveText(/^Task ·\s*Sign-off$/)
  await expect(approval).not.toContainText('awaiting-approval')
})
