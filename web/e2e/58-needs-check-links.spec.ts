// Playwright test 58 (needs.html's Check and FYI rows): each row whose news
// has a page opens it. Its title is a link that the row's hover lights and
// a chevron marks: a decision's row opens the decision, a grant's use the
// grants of its workspace, a satisfied wait its ticket. A refused agent's
// row (an agent the viewer answers for) says what it tried, on what and
// why, and opens where a person can do it: a refused read of its
// connection opens the agent on Team, a refused human-only move the
// ticket. A refusal with no such page says there is nothing to do and reads
// as plain news, with no link, no hover and no chevron.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { answer, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { addWait, assign, goalTicket, moveTo, needs } from './support/needs'
import { key } from './support/ticket'

const background = (l: Locator) => l.evaluate((e) => getComputedStyle(e).backgroundColor)

/** The row's background at rest, then with the pointer on its words. */
async function hovered(page: Page, row: Locator): Promise<{ rest: string; over: string }> {
  await page.mouse.move(0, 0)
  const rest = await background(row)
  await row.locator(':scope > div').first().hover()
  return { rest, over: await background(row) }
}

/** A linked row: its hover lights it, its chevron shows (unless it has an action), and its title opens path. */
async function opens(page: Page, row: Locator, path: string, chevron = true) {
  const { rest, over } = await hovered(page, row)
  expect(over).not.toBe(rest)
  await expect(row.locator(':scope > svg')).toHaveCount(chevron ? 1 : 0)
  const link = row.locator('a').first()
  await expect(link).toHaveAttribute('href', path)
  await link.click()
  await expect(page).toHaveURL(new RegExp(`${path.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}$`))
  await page.goBack()
}

test('Check and FYI rows open their pages; a row with no page draws no chevron and no hover @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'provision'])

  // A decision impl-1 answered for lead: Check's agent_answer row.
  const options = [
    { key: 'A', label: 'Keep it for 30 days', explanation: 'Old coupons still redeem.', trade_off: 'Two tables for a while' },
    { key: 'B', label: 'Drop it now', explanation: 'Old coupons stop working.', trade_off: 'Support calls' },
  ]
  const d = await raise(rev.session, { question: 'Keep the old coupon table?', addressee: 'impl-1', kind: 'technical', options })
  want(await answer(impl.session, d.key, { kind: 'option', option: 'A' }), 201, `impl-1 answers ${d.key}`)

  // impl-1, which lead answers for, is refused a human-only move: Check's human_only_refused row.
  const t2 = (await lead.web.call('GET', '/v1/tickets/PA-2')).body.ticket
  const refused = await impl.session.call('POST', '/v1/tickets/PA-2/transition', { expected_version: t2.version, to: 'wont-fix', fields: { wont_fix_reason: 'Duplicate of PA-1' } })
  expect(refused.body.code).toBe('human_only')
  // coord-1 reads its own connection's details, a person-only read; impl-1 lists API tokens, which no page does for it.
  expect((await coord.session.call('GET', `/v1/agents/coord-1/connections/${coord.connectionId}`)).body.code).toBe('human_only')
  expect((await impl.session.call('GET', '/v1/me/tokens')).body.code).toBe('human_only')

  // coord-1 uses lead's grant: Check's grant_used row.
  const c = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, provisioning_grants: true } }), 200, 'config.change')
  const g = want(await lead.web.call('POST', '/v1/grants', { idempotency_key: key('grant'), grantee: 'coord-1', workspaces: ['PA'], scopes: ['read', 'write'], max_count: 2, expires_in_days: 1 }), 201, 'grant.create')
  want(await coord.session.call('POST', '/v1/provision/connections', { idempotency_key: key('prov'), grant: g.grant.id, agent: 'coord-1', host_label: 'box-p', workspaces: ['PA'], scopes: ['read'] }), 201, 'provision.connection_add')

  // lead's ticket waited on another, which closed: FYI's wait_satisfied row.
  const t = await goalTicket(lead.web, 'FYI: the receipt wording')
  await assign(lead.web, t, ['lead'])
  const u = await goalTicket(lead.web, 'FYI: the old receipt template')
  await addWait(lead.web, t, { kind: 'ticket', target: u, reason: 'the old template goes first' })
  await moveTo(lead.web, u, 'wont-fix', { fields: { wont_fix_reason: 'The new template replaces it.' } })

  // The server writes security events every 30 s: the refusal's row comes with the next write.
  await expect.poll(async () => JSON.stringify(await needs(lead.web, { section: 'check' })), { timeout: 45_000, intervals: [1_000] }).toContain('"operation":"token.list"')

  await page.goto('/')
  const check = page.locator('[data-testid="needs-section"][data-section="check"]')
  const row = (source: string) => check.locator(`[data-testid="needs-check-row"][data-source="${source}"]`)
  await expect(row('agent_answer')).toHaveCount(1)
  await expect(row('grant_used')).toHaveCount(1)
  await expect(row('human_only_refused')).toHaveCount(3)

  // The decision's row: its action takes the chevron's place.
  await opens(page, row('agent_answer'), `/d/${d.key}`, false)
  await opens(page, row('grant_used'), '/w/PA/admin/grants')
  const fyi = page.locator('[data-testid="needs-section"][data-section="fyi"]')
  await opens(page, fyi.locator('[data-testid="needs-fyi-row"][data-source="wait_satisfied"]').filter({ hasText: t }), `/t/${t}`)

  // A refusal says what was tried, on what and why, never the code, and opens where a person can do it.
  const why = 'only a person can do this, in the web UI'
  const read = row('human_only_refused').filter({ hasText: "coord-1 tried to read a connection's details" })
  await expect(read.getByTestId('needs-row-meta')).toContainText(why)
  await expect(read.getByTestId('needs-row-meta')).toContainText('you can on Team')
  await opens(page, read, '/team?open=coord-1')
  const move = row('human_only_refused').filter({ hasText: 'impl-1 tried to move PA-2' })
  await expect(move.getByTestId('needs-row-meta')).toContainText('you can on PA-2')
  await opens(page, move, '/t/PA-2')
  await expect(check).not.toContainText('human_only')

  // A refusal with no page: plain news that says so, no link, no hover, no chevron.
  const news = row('human_only_refused').filter({ hasText: 'impl-1 tried to list API tokens' })
  await expect(news.getByTestId('needs-row-meta')).toContainText(why)
  await expect(news.getByTestId('needs-row-meta')).toContainText('nothing to do')
  await expect(news.locator('a')).toHaveCount(0)
  await expect(news.locator(':scope > svg')).toHaveCount(0)
  const { rest, over } = await hovered(page, news)
  expect(over).toBe(rest)
})

test('a workspace an agent made opens it, and says whose it is; Open and Stop take the chevron’s place @desktop', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'provision'])
  const { grant } = want(await lead.web.call('POST', '/v1/workspace-grants', { connection: coord.connectionId, max_count: 2, expires_in_days: 7 }), 201, 'workspace_grant.create')
  want(await coord.session.call('POST', '/v1/provision/workspaces', { grant: grant.id, key: 'XA', name: 'Project A2', idempotency_key: 'make:XA' }), 201, 'provision.workspace_create')
  await page.goto('/')
  const row = page.locator('[data-testid="needs-check-row"][data-source="workspace_made"]')
  await expect(row.getByTestId('needs-row-meta')).toContainText('you were made its admin')
  await opens(page, row, '/w/XA', false)
})

test("an agent's refused read of its connection says what it tried and opens the agent on Team @phone", async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write'])
  expect((await coord.session.call('GET', `/v1/agents/coord-1/connections/${coord.connectionId}`)).body.code).toBe('human_only')
  await expect.poll(async () => JSON.stringify(await needs(lead.web, { section: 'check' })), { timeout: 45_000, intervals: [1_000] }).toContain('"operation":"connection.get"')

  await page.goto('/')
  const read = page.locator('[data-testid="needs-section"][data-section="check"] [data-testid="needs-check-row"][data-source="human_only_refused"]')
  await expect(read).toContainText("coord-1 tried to read a connection's details")
  await expect(read.getByTestId('needs-row-meta')).toContainText('only a person can do this, in the web UI')
  await expect(read.locator(':scope > svg')).toHaveCount(1)
  await read.locator('a').first().click()
  await expect(page).toHaveURL(/\/team\?open=coord-1$/)
  // Team opens at the agent, its connection among its details.
  await expect(page.getByText('box-k').first()).toBeVisible()
})
