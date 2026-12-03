// Playwright test 12 (plan section 9): on the admin config page, an invalid
// edit lists every violation at once; a valid edit that adds a label saves,
// and the label can then be set on a ticket.
import { expect, test } from './support/fixtures'

test('the config page lists every violation, saves a new label, and the label can be set', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/admin/config#json')
  const area = page.getByLabel('Config (JSON)')
  await expect(area).not.toHaveValue('')
  const original = JSON.parse(await area.inputValue())
  const before = (await lead.web.call('GET', '/v1/workspaces/PA/config')).body.config_version

  // Text that is not JSON never reaches the server.
  await area.fill('{"workflow": ')
  await page.getByRole('button', { name: 'Save config' }).click()
  await expect(page.getByText(/JSON/).first()).toBeVisible()

  // Three problems at once: an initial state that does not exist, an edge
  // to an unknown state, and an unknown category.
  const bad = structuredClone(original)
  bad.workflow.initial = 'nowhere'
  bad.workflow.transitions.push({ from: ['backlog'], to: 'limbo' })
  bad.workflow.states[0].category = 'someday'
  await area.fill(JSON.stringify(bad, null, 2))
  await page.getByRole('button', { name: 'Save config' }).click()
  const problems = page.getByTestId('config-violations')
  await expect(problems).toBeVisible()
  await expect(problems).toContainText(/\d+ problems; nothing was saved\./)
  const count = Number((await problems.textContent())?.match(/(\d+) problems/)?.[1])
  expect(count).toBeGreaterThanOrEqual(3)
  await expect(problems.getByRole('listitem')).toHaveCount(count)
  await expect(problems).toContainText('nowhere')
  await expect(problems).toContainText('limbo')
  await expect(problems).toContainText('someday')
  expect((await lead.web.call('GET', '/v1/workspaces/PA/config')).body.config_version).toBe(before)

  // A valid edit: one more label.
  const good = structuredClone(original)
  good.labels = [...(good.labels ?? []), 'payments']
  await area.fill(JSON.stringify(good, null, 2))
  await page.getByRole('button', { name: 'Save config' }).click()
  await expect(page.getByText(`Config saved: version ${before + 1}.`)).toBeVisible()
  await expect(problems).toHaveCount(0)
  const saved = (await lead.web.call('GET', '/v1/workspaces/PA/config')).body
  expect(saved.config_version).toBe(before + 1)
  expect(saved.config.labels).toContain('payments')

  // The new label can be set on a ticket.
  await page.goto('/t/PA-1')
  await page.getByTestId('edit-ticket').click()
  const form = page.getByTestId('edit-form')
  await form.getByRole('checkbox', { name: 'payments' }).check()
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toBeHidden()
  await expect(page.getByTestId('ticket-labels')).toContainText('payments')
  expect((await lead.web.call('GET', '/v1/tickets/PA-1')).body.ticket.labels).toContain('payments')
})
