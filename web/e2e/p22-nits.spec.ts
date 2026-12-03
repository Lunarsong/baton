// Playwright test p22 (the polish batch, round 0's second stage; the audit's
// and the critique's cheap nits): a refused Grant says why in the error
// style and puts the cursor there (C-34); a decision whose options have no
// explanation has no empty Explanation column (F24); the tokens page gives
// its command as a block to copy (F28); a Decide row says nothing of what
// it does not block or when it is not due (F22).
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { answer, OPTIONS, queueItems, raise } from './support/decision'
import { expect, test } from './support/fixtures'

test('a refused Grant marks the permissions it needs, in the error style, with the cursor there', async ({ leadPage: page, lead }) => {
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, provisioning_grants: true } }), 200, 'config.change')
  await page.goto('/w/PA/admin/grants')
  await page.getByTestId('grant-new').click()
  const form = page.getByTestId('grant-form')
  await form.getByTestId('grant-grantee').fill('coord-1')
  for (const name of ['read', 'write']) await form.getByRole('checkbox', { name, exact: true }).uncheck()
  await page.getByTestId('grant-submit').click()
  const group = form.getByRole('group', { name: 'Permissions, at most' })
  await expect(group).toHaveAttribute('aria-invalid', 'true')
  await expect(group).toContainText('Choose at least one permission.')
  await expect(form.getByRole('checkbox', { name: 'read', exact: true })).toBeFocused()
  // Each permission says what it does.
  await expect(form.getByRole('checkbox', { name: 'decide', exact: true })).toHaveAccessibleDescription('Answers the decisions its roles cover; decisions only humans may answer stay refused.')
})

test('a decision with no explanations has no Explanation column; a Decide row leaves out what it does not block', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  // Options with no explanation at all, as an agent may send them.
  const options = [
    { key: 'A', label: 'The shop font', trade_off: 'Matches the till' },
    { key: 'B', label: 'A monospace font', trade_off: 'Columns line up' },
  ]
  const d = await raise(impl.session, { question: 'Which receipt font?', options: options as unknown as typeof OPTIONS })
  // Waiting: the row, or on a phone the open card (R121b), says nothing of
  // what it does not block or when it is not due.
  await page.goto('/decide')
  const row = queueItems(page).filter({ hasText: d.key })
  await expect(row).toBeVisible()
  await expect(row).not.toContainText('blocks no ticket')
  await expect(row).not.toContainText('no deadline')
  await expect(row.getByTestId('row-delay')).toHaveCount(0)

  // Answered, its page lists the request: no empty Explanation column.
  want(await answer(lead.web, d.key, { kind: 'option', option: 'A' }), 201, 'decision.answer')
  await page.goto(`/d/${d.key}`)
  if (test.info().project.name === 'phone') {
    // A phone stacks the options as the card does, with no columns at all
    // (round 3, R3-71).
    await expect(page.getByRole('list', { name: "The request's options" }).getByRole('listitem')).toHaveCount(options.length)
  } else {
    const table = page.getByRole('region', { name: "The request's options" })
    await expect(table.getByRole('columnheader')).toHaveText(['Option', 'Trade-off'])
  }
})

test('the tokens page gives its command as one line to copy @desktop', async ({ leadPage: page }) => {
  await page.goto('/me/tokens')
  const command = page.getByTestId('tokens-command')
  await expect(command).toHaveText('baton session start --token-file FILE --host-label LABEL')
  // One line: as tall as one line of text, however narrow.
  expect((await command.boundingBox())!.height).toBeLessThan(40)
})
