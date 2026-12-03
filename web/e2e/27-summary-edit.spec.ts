// Playwright test 27 (slice 2a plan, sections 6 and 7): editing the summary
// in place. Edit gives the four fields with Write and Preview and the
// characters left; a save names only what changed and shows at once in the
// top screen and in the history's revisions; Esc asks before it drops a
// change. A conflict works as the ticket's edit form does
// (19-conflict.spec.ts): a live "changed while you were editing" notice, a
// refused save naming who, and Reload, which keeps the draft of every field
// the user changed. A verified status without evidence shows the fix
// before anything is sent; No tag takes the tag off a status it keeps
// (status_confidence "none"); and a move into ready asks for the goal.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { editSummary, newTicket, openTicket, pickMove } from './support/ticket'

test('edit, preview, save: only the changed field is sent, and the page shows it @webkit', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Summary: edit in place', { goal: 'Order totals follow the decided rule.', status: 'Reproduced the rounding.', next_step: 'Fix the rounding.' })
  await openTicket(page, ticket)
  await expect(page.getByTestId('summary-goal')).toContainText('Order totals follow the decided rule.')
  // The revision is in the summary's foot, as ticket.html draws it (the
  // owner's report F3).
  await expect(page.getByTestId('summary-foot')).toContainText('revision 1')

  await page.getByTestId('edit-summary').click()
  const editor = page.getByTestId('summary-editor')
  await expect(editor).toBeVisible()
  // One primary per view (R92): Save summary while the summary is edited; Move steps back.
  await expect(page.getByTestId('move-ticket')).toHaveAttribute('data-variant', 'secondary')
  await expect(page.locator('main [data-variant="primary"]:visible')).toHaveCount(1)
  await expect(editor.getByTestId('left-goal')).toHaveText('263 of 300 characters left. Markdown.')
  await editor.getByLabel('Status', { exact: true }).fill('Fixed in **9c41e7a**; CI running.')
  await expect(editor.getByTestId('left-status')).toContainText('567 of 600 characters left.')
  await editor.getByRole('tab', { name: 'Preview' }).click()
  await expect(editor.getByTestId('summary-preview').locator('strong')).toHaveText('9c41e7a')
  await editor.getByRole('tab', { name: 'Write' }).click()

  // A save names only the status, so a goal changed by someone else meanwhile is not overwritten.
  const requests: unknown[] = []
  page.on('request', (r) => {
    if (r.method() === 'PATCH' && r.url().endsWith(`/v1/tickets/${ticket}/summary`)) requests.push(r.postDataJSON())
  })
  await editor.getByTestId('summary-save').click()
  await expect(editor).toBeHidden()
  expect(requests).toHaveLength(1)
  expect(Object.keys(requests[0] as object).sort()).toEqual(['expected_version', 'idempotency_key', 'status'])
  await expect(page.getByTestId('summary-status')).toContainText('Fixed in 9c41e7a; CI running.')
  await expect(page.getByTestId('summary-status').locator('strong')).toHaveText('9c41e7a')
  await expect(page.getByTestId('summary-foot')).toContainText('revision 2')
  const revision = page.getByTestId('summary-revision').first()
  await expect(revision).toContainText('Status')
  await expect(revision).toContainText('Fixed in 9c41e7a; CI running.')
  const s = want(await lead.web.call('GET', `/v1/tickets/${ticket}/summary`), 200, 'summary.get').summary
  expect(s).toMatchObject({ version: 2, goal: 'Order totals follow the decided rule.', status: 'Fixed in **9c41e7a**; CI running.', next_step: 'Fix the rounding.' })

  // Esc with a change asks first; keeping the edit keeps the text; a second Esc then discards.
  await page.getByTestId('edit-summary').click()
  await editor.getByLabel('Next step').fill('Resolve F3, then move to in-review.')
  await editor.getByLabel('Next step').press('Escape')
  await expect(editor.getByTestId('summary-discard')).toContainText('Discard your changes to next step?')
  await editor.getByRole('button', { name: 'Keep editing' }).click()
  await expect(editor.getByLabel('Next step')).toHaveValue('Resolve F3, then move to in-review.')
  await editor.getByLabel('Next step').press('Escape')
  await editor.getByRole('button', { name: 'Discard' }).click()
  await expect(editor).toBeHidden()
  await expect(page.getByTestId('summary-next_step')).toContainText('Fix the rounding.')
})

test('a summary changed while editing: a live notice, a refused save naming who, and Reload keeping my fields', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const ticket = await newTicket(lead.web, 'Summary: a conflict', { goal: 'Totals follow the rule.', status: 'Reproduced.', next_step: 'Fix it.' })
  await openTicket(page, ticket)
  await page.keyboard.press('e')
  const editor = page.getByTestId('summary-editor')
  await editor.getByLabel('Status', { exact: true }).fill('Fixed, as lead saw it.')

  // The agent edits the next step meanwhile; the page hears of it at once.
  await editSummary(impl.session, ticket, { next_step: 'Run the checkout suite.' })
  await expect(editor.getByTestId('summary-changed-under')).toContainText('The summary changed while you were editing (now version 2, by impl-1 on box-b)')
  await expect(editor.getByLabel('Status', { exact: true })).toHaveValue('Fixed, as lead saw it.')

  await editor.getByTestId('summary-save').click()
  await expect(editor.getByTestId('summary-conflict')).toContainText('The summary changed since you loaded it: impl-1 on box-b edited the summary.')
  await editor.getByTestId('summary-reload').click()
  // My status stays; their next step comes in.
  await expect(editor.getByLabel('Status', { exact: true })).toHaveValue('Fixed, as lead saw it.')
  await expect(editor.getByLabel('Next step')).toHaveValue('Run the checkout suite.')
  await editor.getByLabel('Status', { exact: true }).press('ControlOrMeta+Enter')
  await expect(editor).toBeHidden()
  const s = want(await lead.web.call('GET', `/v1/tickets/${ticket}/summary`), 200, 'summary.get').summary
  expect(s).toMatchObject({ version: 3, status: 'Fixed, as lead saw it.', next_step: 'Run the checkout suite.', goal: 'Totals follow the rule.' })
})

test('a verified status needs evidence, and the form says so before sending', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Summary: verified needs evidence', { goal: 'Totals follow the rule.' })
  await openTicket(page, ticket)
  await page.getByTestId('edit-summary').click()
  const editor = page.getByTestId('summary-editor')
  await editor.getByLabel('Status', { exact: true }).fill('50 of 50 runs pass.')
  await editor.getByLabel('Status confidence').selectOption('verified')
  await expect(editor.getByText('A verified tag needs evidence')).toBeVisible()
  let sent = 0
  page.on('request', (r) => {
    if (r.method() === 'PATCH' && r.url().includes('/summary')) sent++
  })
  await editor.getByTestId('summary-save').click()
  await expect(editor).toBeVisible()
  expect(sent).toBe(0)
  await editor.getByLabel('Status evidence').fill('https://ci.example.org/runs/8812')
  await editor.getByTestId('summary-save').click()
  await expect(editor).toBeHidden()
  await expect(page.getByTestId('summary-status')).toContainText('verified')
  const s = want(await lead.web.call('GET', `/v1/tickets/${ticket}/summary`), 200, 'summary.get').summary
  expect(s).toMatchObject({ status_confidence: 'verified', status_evidence: [{ url: 'https://ci.example.org/runs/8812' }] })
})

test('No tag takes the tag off a status it keeps, with its evidence', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Summary: take the tag off', {
    goal: 'Totals follow the rule.',
    status: '50 of 50 runs pass.',
    status_confidence: 'verified',
    status_evidence: [{ url: 'https://ci.example.org/runs/8812' }],
  })
  await openTicket(page, ticket)
  await expect(page.getByTestId('summary-status')).toContainText('verified')
  await page.getByTestId('edit-summary').click()
  const editor = page.getByTestId('summary-editor')
  await editor.getByLabel('Status confidence').selectOption('')
  await editor.getByLabel('Status evidence').fill('')
  const requests: Record<string, unknown>[] = []
  page.on('request', (r) => {
    if (r.method() === 'PATCH' && r.url().endsWith(`/v1/tickets/${ticket}/summary`)) requests.push(r.postDataJSON())
  })
  await editor.getByTestId('summary-save').click()
  await expect(editor).toBeHidden()
  expect(requests).toHaveLength(1)
  expect(requests[0]).toMatchObject({ status_confidence: 'none', status_evidence: [] })
  await expect(page.getByTestId('summary-status')).toContainText('50 of 50 runs pass.')
  await expect(page.getByTestId('summary-status')).not.toContainText('verified')
  const s = want(await lead.web.call('GET', `/v1/tickets/${ticket}/summary`), 200, 'summary.get').summary
  expect(s.status_confidence).toBeUndefined()
  expect(s).toMatchObject({ version: 2, status: '50 of 50 runs pass.', status_evidence: [] })
})

test('a move into ready asks for the goal, and sends it with the move', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Summary: ready needs a goal')
  await openTicket(page, ticket)
  // No summary at all is one line (the owner's report F3).
  await expect(page.getByTestId('summary-empty')).toContainText('No summary yet.')
  // The header's Move (round 1, R1-19).
  await pickMove(page, ticket, 'ready')
  const dialog = page.getByRole('dialog', { name: `Move ${ticket} to ready` })
  await expect(dialog).toContainText('summary goal')
  await dialog.getByLabel('Summary goal').fill('The basket survives a timed-out session.')
  await dialog.getByRole('button', { name: 'Move to ready' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByTestId('ticket-state')).toContainText('ready')
  await expect(page.getByTestId('summary-goal')).toContainText('The basket survives a timed-out session.')
  const got = want(await lead.web.call('GET', `/v1/tickets/${ticket}?view=current`), 200, 'ticket.get')
  expect(got.ticket.state).toBe('ready')
  expect(got.current.summary.goal).toBe('The basket survives a timed-out session.')
})
