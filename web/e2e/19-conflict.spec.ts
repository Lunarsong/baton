// Version conflicts in the browser (plan section 6): a 409 version_conflict
// says who changed the object since it was read and offers to reload: the
// ticket's edit form, and the config page. Not one of section 9's numbered
// tests.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'

test('a stale edit says who changed the ticket, and a stale config offers to reload', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')

  // The edit form holds version v; the agent changes the ticket meanwhile.
  await page.goto('/t/PA-2')
  await page.getByTestId('edit-ticket').click()
  const form = page.getByTestId('edit-form')
  await form.getByLabel('Title').fill('Docs: the shortcuts, as lead wrote them')
  const t = (await lead.web.call('GET', '/v1/tickets/PA-2')).body.ticket
  want(await impl.session.call('PATCH', '/v1/tickets/PA-2', { expected_version: t.version, title: 'Docs: the shortcuts, as the agent wrote them' }), 200, 'ticket.update')
  // The page hears of the change at once; the form keeps the user's edit and its version.
  await expect(form.getByTestId('changed-under')).toContainText(`PA-2 changed while you were editing (now version ${t.version + 1}, by impl-1 on box-b)`)
  await expect(form.getByLabel('Title')).toHaveValue('Docs: the shortcuts, as lead wrote them')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByRole('alert')).toContainText('PA-2 changed since you loaded it: impl-1 on box-b edited it.')
  await form.getByRole('button', { name: 'Reload PA-2' }).click()
  await expect(form).toBeHidden()
  await expect(page.getByRole('heading', { level: 1, name: 'Docs: the shortcuts, as the agent wrote them' })).toBeVisible()
  expect((await lead.web.call('GET', '/v1/tickets/PA-2')).body.ticket.title).toBe('Docs: the shortcuts, as the agent wrote them')

  // The config page: another save lands first; this one is refused and offers to reload.
  await page.goto('/w/PA/admin/config#json')
  const area = page.getByLabel('Config (JSON)')
  await expect(area).not.toHaveValue('')
  const cfg = (await lead.web.call('GET', '/v1/workspaces/PA/config')).body
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, labels: [...cfg.config.labels, 'billing'] } }),
    200,
    'config.change',
  )
  const mine = JSON.parse(await area.inputValue())
  mine.labels = [...mine.labels, 'payments']
  await area.fill(JSON.stringify(mine, null, 2))
  await page.getByRole('button', { name: 'Save config' }).click()
  const conflict = page.getByTestId('config-conflict')
  // lead's page and lead's API call share one web session, so the change is marked lead's own.
  await expect(conflict).toContainText('The config changed since you loaded it: you, in another tab or an earlier request, changed the config.')
  await conflict.getByRole('button', { name: 'Reload the config' }).click()
  await expect(conflict).toHaveCount(0)
  await expect(area).toHaveValue(/"billing"/)
  await expect(area).not.toHaveValue(/"payments"/)
})
