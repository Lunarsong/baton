// Playwright test 8 (plan section 9): a human-only move to wont-fix asks for
// the reason. The agent that tries the same move is refused with who_can,
// and the ticket page attributes each change with its full identity line.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { pickMove } from './support/ticket'

test('a human-only move to wont-fix asks for the reason @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = (await lead.web.call('GET', '/v1/tickets/PA-2')).body.ticket
  expect(t.state).toBe('backlog')

  // The agent is refused: human-only, and who_can names the web session and lead.
  const refused = await impl.session.call('POST', '/v1/tickets/PA-2/transition', { expected_version: t.version, to: 'wont-fix', fields: { wont_fix_reason: 'Duplicate of PA-1' } })
  expect(refused.status).toBe(403)
  expect(refused.body.code).toBe('human_only')
  expect(refused.body.who_can.credential).toBe('web_session')
  expect(refused.body.who_can.actors).toContain('lead')

  // An agent edit first, so the page has an agent's identity line to show.
  want(await impl.session.call('PATCH', '/v1/tickets/PA-2', { expected_version: t.version, title: 'Docs: list the keyboard shortcuts' }), 200, 'ticket.update')

  await page.goto('/t/PA-2')
  // The header's Move (round 1, R1-19).
  await pickMove(page, 'PA-2', 'wont-fix', async (picker) => {
    await expect(picker.locator('[data-item="wont-fix"]')).toContainText("Move to Won't fix")
    await expect(picker.locator('[data-item="wont-fix"]')).toContainText('human-only')
  })

  const dialog = page.getByRole('dialog', { name: "Move PA-2 to Won't fix" })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('This move needs one more field: Won’t fix reason.')
  await expect(dialog.getByRole('textbox')).toHaveCount(1)
  // Nothing typed: the dialog says what is missing and sends nothing.
  await dialog.getByRole('button', { name: "Move to Won't fix" }).click()
  await expect(dialog).toContainText('Required.')
  await dialog.getByLabel('Won’t fix reason').fill('Duplicate of PA-1')
  await dialog.getByRole('button', { name: "Move to Won't fix" }).click()
  await expect(dialog).toBeHidden()

  await expect(page.getByTestId('ticket-state')).toContainText("Won't fix")
  // Details names who as ticket.html's Details do, the full identity line in its title
  // (the owner's report F3).
  await expect(page.getByTestId('last-change')).toContainText('by lead')
  await expect(page.getByTestId('last-change')).toHaveAttribute('title', /lead \(human, web\)/)
  // The activity attributes each change: the agent's with its role, host and session.
  const activity = page.getByTestId('activity')
  await expect(activity).toContainText("moved from Backlog to Won't fix, setting won’t fix reason")
  await expect(activity).toContainText('lead (human, web)')
  await expect(activity).toContainText(`impl-1 (implementer) on box-b · session s_…${impl.sessionId.slice(-4)}`)

  const after = (await lead.web.call('GET', '/v1/tickets/PA-2', undefined, { full: true })).body.ticket
  expect(after.state).toBe('wont-fix')
  expect(after.fields.wont_fix_reason).toBe('Duplicate of PA-1')
})
