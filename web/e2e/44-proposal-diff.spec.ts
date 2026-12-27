// Playwright test 44 (slice 2b follow-up plan, sections 6 and 7): an
// enrolled agent proposes an admin operation, and a human approves exactly
// what it does. The proposal is listed under Approve on /decide; its card
// gives the operation in words, a config's changes in the words of its
// review (spec 319), the body as fields and JSON; Approve sends the stored body,
// and the server's record names the proposal and its proposer. A stale
// proposal says so and cannot be approved; Deny tells the proposer why.
// Batch mode approves a request and a proposal together, each its own
// command.
import { agentOn, want } from './support/api'
import { askToEnrol, config, propose, proposal, request } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { scrollsSideways } from './support/ticket'

test('a proposed config change, listed under Approve, shows its changes and applies exactly as proposed', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const before = await config(lead.web)
  const wanted = { ...before.config, labels: [...(before.config.labels ?? []), 'web-ui'] }
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: wanted }, { ws: 'PA' }, 'Tickets about the web UI need a label of their own.')
  // Proposing changed nothing.
  expect((await config(lead.web)).config_version).toBe(before.config_version)

  await page.goto('/decide')
  await page.getByRole('tab', { name: /Approve/ }).click()
  await expect(page).toHaveURL(/tab=approve/)
  // A row, on a phone too (decision-2c.html at 390; R161), that opens the proposal's page.
  const row = page.getByTestId('approve-row').filter({ hasText: key })
  await expect(row.getByTestId('approve-row-line')).toContainText('proposed by coord-1 · ')
  await row.getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/p/${key}$`))

  const card = page.getByTestId('proposal-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  await expect(card.getByTestId('proposal-reason')).toHaveText('Tickets about the web UI need a label of their own.')
  // The label as written, not as JSON (BAT-176).
  await expect(card.getByTestId('wf-changes').locator(':scope > li')).toHaveText([/Labels: adds web-ui$/])
  // The version it was made against is a technical detail, with the body as JSON.
  await expect(card.getByTestId('proposal-fields')).toHaveCount(0)
  await card.getByTestId('proposal-json').getByText('Technical details').click()
  await expect(card.getByTestId('proposal-json')).toContainText('"web-ui"')
  await expect(card.getByTestId('proposal-json')).toContainText(`Made against version ${before.config_version}.`)

  // One primary action (ruling R92): Approve is the bar's alone.
  await expect(card.getByTestId('choose-approve')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Approve', exact: true })).toHaveCount(1)
  const bar = page.getByTestId('proposal-send-bar')
  await expect(bar.getByTestId('send-summary')).toContainText('Approve: ')
  await bar.getByTestId('send').click()
  await expect(card.getByTestId('proposal-approved')).toContainText('Approved by lead', { timeout: 10_000 })
  // What it changed stays on the page through the send.
  await expect(card.getByTestId('wf-changes')).toContainText('Labels: adds web-ui')

  // The config is exactly the proposed one; the record names the proposal and its proposer.
  const after = await config(lead.web)
  expect(after.config_version).toBe(before.config_version + 1)
  expect(after.config.labels).toEqual(wanted.labels)
  const p = await proposal(lead.web, key)
  expect(p.state).toBe('approved')
  expect(p.decided.by.handle).toBe('lead')
  // A page of events stops at 16 KB, and a full config.changed carries the
  // whole config, so a page of config.* holds only the first few: the
  // approval's event is read by its seq.
  const [changed] = want(await lead.web.call('GET', '/v1/workspaces/PA/events', undefined, { after: p.result_seq - 1, limit: 1, full: true }), 200, 'event.read').events
  expect(changed?.seq).toBe(p.result_seq)
  expect(changed?.type).toBe('config.changed')
  expect(changed?.actor?.handle).toBe('lead')
  const read = async (types: string) => want(await lead.web.call('GET', '/v1/workspaces/PA/events', undefined, { after: 0, limit: 200, full: true, types }), 200, 'event.read').events
  const approved = (await read('proposal.*')).find((e: any) => e.type === 'proposal.approved' && e.data?.key === key)
  expect(approved?.actor?.handle).toBe('lead')
  // The event names the proposal and its proposer only; proposal.get reads what it did (R253).
  expect(approved?.data).toEqual({ key, operation: 'config.change', state: 'approved', proposer: 'coord-1' })
})

test('a stale proposal says so and cannot be approved; Deny tells the proposer why', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const before = await config(lead.web)
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'handbook'] } }, { ws: 'PA' }, 'A label for handbook tickets.')
  // The config moves another way first.
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'hosting'] } }), 200, 'config.change')

  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  await expect(card.getByTestId('proposal-stale')).toContainText('approving it would apply nothing')
  // Its list is against the config in force, and says so: what was saved since would be undone (BAT-298).
  await expect(card.getByTestId('proposal-against')).toHaveText(`Compared with version ${before.config_version + 1}, in force now. It was made against version ${before.config_version}, so what was saved since shows here as undone.`)
  await expect(card.getByTestId('wf-changes')).toContainText('Labels: adds handbook; takes away hosting')
  // A stale proposal starts at Deny (ruling R92): no Approve on the card or the bar.
  await expect(card.getByTestId('choose-approve')).toHaveCount(0)
  await expect(page.getByTestId('proposal-send-bar').getByTestId('send')).toHaveText('Deny')
  const why = 'Superseded: hosting went in first; propose handbook again on the new config.'
  await card.getByTestId('deny-reason').fill(why)
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  await expect(card.getByTestId('proposal-denied')).toContainText(why, { timeout: 10_000 })
  const p = await proposal(coord.session, key)
  expect(p.state).toBe('denied')
  expect(p.deny_reason).toBe(why)
  expect((await config(lead.web)).config.labels).not.toContain('handbook')
})

test('on a phone the changes fit, with nothing sideways @phone', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const before = await config(lead.web)
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'a-rather-long-label-for-the-phone-check'] } }, { ws: 'PA' })
  await page.goto(`/p/${key}`)
  await expect(page.getByTestId('wf-changes')).toContainText('Labels: adds a-rather-long-label-for-the-phone-check')
  expect(await scrollsSideways(page)).toBe(false)
})

test('batch mode approves a request and a proposal together, each its own command @desktop', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/impl-1'), 200, 'member.get').member
  const key = await propose(coord.session, 'PA', 'member.update', { expected_version: m.version, roles: ['implementer', 'reviewer'] }, { ws: 'PA', handle: 'impl-1' }, 'impl-1 reviews the checkout work too.')
  const ask = await askToEnrol(baton, { agent: 'impl-1', host: 'box-b', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
  void impl

  await page.goto('/decide?tab=approve')
  // The request, the proposal and the demo's ticket waiting for approval
  // (slice 2c plan, section 0), which never joins a batch (ruling 27).
  await expect(page.getByRole('tab', { name: /Approve/ })).toContainText('3')
  const req = page.locator('[data-testid="approve-row"][data-kind="request"]')
  const prop = page.locator('[data-testid="approve-row"][data-kind="proposal"]')
  // Soonest expiry first: the request's 10 minutes before the proposal's 7 days.
  expect(Number(await req.getAttribute('data-row-index'))).toBeLessThan(Number(await prop.getAttribute('data-row-index')))
  // The row's own line, with no repeated handle and host (round 2, R2-63).
  await expect(req.getByTestId('approve-row-line')).toContainText('PA as implementer · read, write · asked ')
  await page.getByTestId('approve-batch-toggle').click()

  const rc = page.getByTestId('request-card')
  await rc.getByTestId('card-code').fill(ask.userCode)
  await rc.getByTestId('tick-existing_agent').check()
  await rc.getByTestId('choose-approve').click()
  const pc = page.getByTestId('proposal-card')
  await pc.getByTestId('choose-approve').click()
  const bar = page.getByTestId('approve-batch-send-bar')
  await expect(bar.getByTestId('send')).toHaveText('Send 2')
  await bar.getByTestId('send').click()
  await expect(page.getByTestId('approve-batch-summary')).toHaveText('2 items done.', { timeout: 10_000 })
  await expect(page.getByTestId('batch-item-ok')).toHaveCount(2)

  expect((await request(lead.web, ask.id)).state).toBe('approved')
  expect(want(await lead.web.call('GET', '/v1/workspaces/PA/members/impl-1'), 200, 'member.get').member.roles).toEqual(['implementer', 'reviewer'])
  expect((await proposal(lead.web, key)).state).toBe('approved')
})

test('leaving the batch with choices made asks first (finding r-38) @desktop', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/impl-1'), 200, 'member.get').member
  const key = await propose(coord.session, 'PA', 'member.update', { expected_version: m.version, roles: ['implementer', 'reviewer'] }, { ws: 'PA', handle: 'impl-1' }, 'impl-1 reviews too.')
  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  await page.getByTestId('proposal-card').getByTestId('choose-approve').click()
  await page.getByTestId('approve-batch-done').click()
  await expect(page.getByTestId('approve-batch-leave')).toContainText('Drop 1 choice')
  await page.getByTestId('approve-batch-keep').click()
  await expect(page.getByTestId('proposal-card').getByTestId('choose-approve')).toHaveAttribute('aria-pressed', 'true')
  await page.getByTestId('approve-batch-done').click()
  await page.getByTestId('approve-batch-drop').click()
  await expect(page.locator('[data-testid="approve-row"][data-kind="proposal"]')).toHaveCount(1)
  expect((await proposal(lead.web, key)).state).toBe('pending')
})
