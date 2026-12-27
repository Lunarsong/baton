// Playwright test p18 (the polish batch, round 0's second stage; ruling
// R102, the owner's answer to BAT-D5; R121b, the blend's team.html): one Team page
// for the people and agents the viewer works with. People and agents are
// listed together, a row opens to its detail, an agent's to its
// connections, chips, a search and Sort narrow and order the list, the
// workspace switcher scopes it with All workspaces, Waiting for you offers
// Deny and "Review and approve", which opens each request's card, the
// Members route leads here, and an outside agent's other workspaces are
// counted, never named (R109e).
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { askToEnrol } from './support/approve'
import { openManage } from './support/bar'
import { chooseWorkspace, expect, expectWorkspace, test } from './support/fixtures'
import { openEnrol } from './support/team'

const row = (page: Page, handle: string) => page.locator(`[data-testid="team-row"][data-row="${handle}"]`)

test('people and agents in one list, with chips, a search, and an agent opening to its connections', async ({ leadPage: page, lead, isMobile }) => {
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  // A second connection whose code was never used: impl-1 has two things pending, that code and
  // box-a's confirmation (connection.add does not confirm for the human who adds it; lead has not yet).
  want(await lead.web.call('POST', '/v1/agents/impl-1/connections', { host_label: 'box-b', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')

  // The Members route leads to Team, scoped to PA.
  await page.goto('/w/PA/admin/members')
  await expect(page).toHaveURL(/\/team\?ws=PA$/)
  // The page's name is its heading; its scope, PA, is the line under it (round 1, R1-10).
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
  await expect(page.getByTestId('page-sub')).toContainText('PA · Project A')
  await expect(page.getByText('Who works in PA · Project A, with their access and roles there, and where each agent connects from.')).toBeVisible()
  const impl = row(page, 'impl-1')
  await expect(row(page, 'lead')).toBeVisible()
  // The Agent tag beside the face (the owner's report F3).
  await expect(impl).toContainText('Agent')
  // What waits, by kind, a tag each beside the name (R1-47, R2-40, R121b).
  await expect(impl.getByTestId('team-tag')).toHaveText(['1 for you to confirm', '1 code not used yet'])
  // team.html's columns: the workspace's tile and the agent's role, its connections counted, a chevron.
  await expect(impl.locator('td[data-label="Access"]')).toHaveText('PA implementer')
  await expect(impl.locator('td[data-label="Connections"]')).toHaveText('2 connections')
  await expect(impl.locator('td[data-label="Last seen"]')).toHaveText('just now')
  await expect(impl.getByRole('button')).toHaveCount(1)

  // Chips: one choice, its count beside it, kept in the address.
  const chips = page.getByTestId('team-chips')
  await expect(chips.getByRole('radio', { name: /Everyone/ })).toHaveAttribute('aria-checked', 'true')
  await chips.getByRole('radio', { name: /Agents/ }).click()
  await expect(page).toHaveURL(/chip=agents/)
  await expect(row(page, 'lead')).toHaveCount(0)
  await expect(impl).toBeVisible()
  await chips.getByRole('radio', { name: /Pending/ }).click()
  await expect(impl).toBeVisible()
  await expect(row(page, 'lead')).toHaveCount(0)
  await chips.getByRole('radio', { name: /People/ }).click()
  await expect(impl).toHaveCount(0)
  await expect(row(page, 'lead')).toBeVisible()

  // The search finds by handle or name, and nothing matching says so.
  await chips.getByRole('radio', { name: /Everyone/ }).click()
  await page.getByTestId('team-search').fill('impl')
  await expect(impl).toBeVisible()
  await expect(row(page, 'lead')).toHaveCount(0)
  await page.getByTestId('team-search').fill('nobody-by-this-name')
  await expect(page.getByTestId('team-empty')).toContainText('Nobody matches.')
  await page.getByTestId('team-empty').getByRole('button', { name: 'Show everyone' }).click()
  await expect(row(page, 'lead')).toBeVisible()

  // The agent's row opens to its connections with its chevron, and closes again.
  const toggle = impl.getByTestId('team-row-toggle')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(toggle).toHaveAccessibleName('impl-1: details and connections')
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await expect(page).toHaveURL(/open=impl-1/)
  const opened = page.locator('[data-testid="team-connections"][data-agent="impl-1"]')
  // What waits is said once, on each connection's card; the list over them
  // holds only requests to connect, which have no card (round 3, R3-57).
  await expect(opened.getByTestId('team-pending-list')).toHaveCount(0)
  await expect(opened.locator('[data-testid="connection"][data-host="box-b"]').getByTestId('connection-status')).toContainText('waiting for enrolment')
  const boxA = opened.locator('[data-testid="connection"][data-host="box-a"]')
  await expect(boxA.getByTestId('connection-status')).toHaveText('in use now')
  await expect(boxA.getByTestId('connection-workspaces')).toHaveText('PA')
  await expect(boxA.locator('[data-held]')).toHaveText(['See tickets, read', 'Change tickets, write'])
  await expect(boxA).toContainText('What impl-1 may do in')
  // Which one it is and what it may do side by side, and beneath each other on a phone.
  if (!isMobile) expect((await boxA.boundingBox())!.height, 'a connection card is one row').toBeLessThan(150)
  // The rarer actions are under Details.
  await expect(boxA.getByRole('button', { name: 'Edit permissions of box-a' })).toHaveCount(0)
  await boxA.getByRole('button', { name: 'Details', exact: true }).click()
  await expect(boxA.getByRole('button', { name: 'Edit permissions of box-a' })).toBeVisible()
  await expect(boxA.getByRole('button', { name: 'Disconnect box-a' })).toBeVisible()
  // Its workspace and role, with Edit and Remove, are under the connections.
  const pa = page.locator('[data-testid="team-detail"][data-row="impl-1"] [data-testid="team-membership"][data-ws="PA"]')
  await expect(pa).toContainText('implementer')
  await expect(pa.getByRole('button', { name: 'Edit impl-1 in PA' })).toBeVisible()
  await expect(pa.getByRole('button', { name: 'Remove impl-1 from PA' })).toBeVisible()

  // Axe finds nothing on the page with a row open.
  const r = await new AxeBuilder({ page }).analyze()
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])

  await toggle.click()
  await expect(opened).toHaveCount(0)

  // A press anywhere on a row opens it too, a person's to their workspaces.
  await row(page, 'lead').locator('td[data-label="Access"]').click()
  await expect(page).toHaveURL(/open=lead/)
  const leadDetail = page.locator('[data-testid="team-detail"][data-row="lead"]')
  await expect(leadDetail.getByRole('button', { name: 'Edit lead in PA' })).toBeVisible()
  await expect(leadDetail.getByRole('link', { name: 'lead’s account on Server admin' })).toHaveAttribute('href', '/admin?q=lead')
  await row(page, 'lead').locator('td[data-label="Access"]').click()
  await expect(leadDetail).toHaveCount(0)
})

test('team.html’s head and toolbar: Add agent and Invite a person ask which workspace under All; Sort orders the list; the notes are one line @desktop', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator')
  want(await lead.web.call('POST', '/v1/agents/impl-1/connections', { host_label: 'box-b', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')

  await page.goto('/team')
  // The head's two actions, the secondary first and the one primary last.
  const actions = page.locator('main').getByRole('button', { name: /^(Add agent|Invite a person)$/ })
  await expect(actions).toHaveText(['Add agent', 'Invite a person'])
  // The toolbar: the chips, a compact search and Sort, on one row.
  const chips = (await page.getByTestId('team-chips').boundingBox())!
  const search = (await page.getByTestId('team-search').boundingBox())!
  const sort = (await page.getByTestId('team-sort').boundingBox())!
  expect(Math.abs(search.y - chips.y)).toBeLessThan(8)
  expect(Math.abs(sort.y - chips.y)).toBeLessThan(8)
  expect(search.width).toBeLessThanOrEqual(262)
  // The notes are one quiet line at the foot: the connections lead confirms, and where account actions are.
  await expect(page.getByTestId('team-foot')).toContainText('2 connections wait for you to confirm on your account.')
  await expect(page.getByTestId('team-foot')).toContainText('Disabling an account, resetting a password and the operator flag are in Server admin.')
  // Its links are 32-pixel targets with a mouse (R121c, R129).
  for (const link of await page.getByTestId('team-foot').getByRole('link').all()) expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(32)
  await expect(page.getByTestId('team-choose-ws')).toHaveCount(0)

  // Sort: people first, then the agents, the one seen last first; or by handle.
  await expect(page.getByTestId('team-sort')).toHaveValue('seen')
  const agentsShown = async () => (await page.getByTestId('team-row').evaluateAll((rs) => rs.map((r) => r.getAttribute('data-row')))).filter((h) => h === 'impl-1' || h === 'coord-1')
  expect(await agentsShown()).toEqual(['coord-1', 'impl-1'])
  await page.getByTestId('team-sort').selectOption('handle')
  await expect(page).toHaveURL(/sort=handle/)
  const handles = await page.getByTestId('team-row').evaluateAll((rs) => rs.map((r) => r.getAttribute('data-row')!))
  expect(handles).toEqual([...handles].sort((a, b) => a.localeCompare(b)))

  // Invite a person, under All: it asks which workspace. An operator's new handle makes the account and its link, shown once.
  await page.getByRole('button', { name: 'Invite a person' }).click()
  const invite = page.getByRole('dialog', { name: 'Invite a person' })
  await invite.getByLabel('Workspace').selectOption('PA')
  await invite.getByLabel('Handle').fill('qa-1')
  await invite.getByLabel('Access').selectOption('viewer')
  await invite.getByRole('button', { name: 'Invite' }).click()
  const link = page.getByRole('dialog', { name: 'Invitation for qa-1' })
  await expect(link.getByTestId('person-link')).toContainText('/invite#')
  await link.getByRole('button', { name: 'Done' }).click()
  await expect(row(page, 'qa-1').locator('td[data-label="Workspaces and access"]')).toHaveText('PA viewer')
  const member = want(await lead.web.call('GET', '/v1/workspaces/PA/members/qa-1'), 200, 'member.get').member
  expect(member).toMatchObject({ kind: 'human', access: 'viewer' })

  // Add agent's A new agent…, under All: it asks which workspace; another agent joins it with a role, then gets its connection.
  const enrol = await openEnrol(page)
  await enrol.getByLabel('Workspace').selectOption('BASIC')
  await enrol.getByLabel('Agent', { exact: true }).selectOption({ label: 'Another agent, not in BASIC yet…' })
  await enrol.getByLabel("Agent's handle").fill('impl-1')
  await enrol.getByLabel('Role').fill('implementer')
  await enrol.getByLabel('Host label').fill('box-z')
  await enrol.getByRole('button', { name: 'Add connection' }).click()
  const code = page.getByRole('dialog', { name: 'Enrol box-z' })
  await expect(code.getByTestId('enrolment-code')).toBeVisible()
  await code.getByRole('button', { name: 'Done' }).click()
  await expect(row(page, 'impl-1').locator('td[data-label="Workspaces and access"]')).toHaveText(/BASIC implementer/)
  const connections = want(await lead.web.call('GET', '/v1/connections?limit=200'), 200, 'connection.list').connections
  expect(connections.find((c: { host_label: string }) => c.host_label === 'box-z')).toMatchObject({ agent: 'impl-1', workspaces: ['BASIC'] })
})

// Round 3, R3-01: a crowded Team table fits its frame at 1280 and 1440,
// closed and with agents opened: nothing is cut, and it never scrolls sideways.
test('a crowded Team table fits its frame, closed and opened @desktop', async ({ leadPage: page, lead, baton }) => {
  await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose', 'provision'])
  want(await lead.web.call('POST', '/v1/agents/coord-1/connections', { host_label: 'box-p', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  want(await lead.web.call('POST', '/v1/agents/impl-1/connections', { host_label: 'box-b', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
  await askToEnrol(baton, { agent: 'impl-1', host: 'box-t', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
  await askToEnrol(baton, { agent: 'impl-1', host: 'box-r', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
  for (const width of [1280, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    for (const url of ['/team?ws=PA', '/team?ws=PA&open=coord-1,impl-1']) {
      await page.goto(url)
      await expect(row(page, 'impl-1').getByTestId('team-tag').filter({ hasText: '2 requests' })).toBeVisible()
      if (url.includes('open')) await expect(page.locator('[data-testid="team-connections"][data-agent="impl-1"]')).toBeVisible()
      const [scroll, client] = await page.locator('table').evaluate((t) => [t.parentElement!.scrollWidth, t.parentElement!.clientWidth])
      expect(scroll, `the table at ${width} (${url})`).toBeLessThanOrEqual(client)
    }
  }
  // The opened agent's own Add a connection reads whole, its target said to a screen reader (R2-83).
  await expect(page.getByRole('button', { name: 'Add a connection for impl-1' })).toBeVisible()
})

test('the switcher scopes Team, with All workspaces; Team keeps the workspace in use @desktop', async ({ leadPage: page }) => {
  await page.goto('/team')
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
  await expectWorkspace(page, '*')
  await expect(page.getByRole('combobox', { name: 'Switch workspace: All workspaces' })).toBeVisible()
  // An operator's All is every account on the server, each with its workspaces.
  await expect(page.getByText('Everyone with an account on this Baton server, and the workspaces each is in.')).toBeVisible()
  await expect(row(page, 'lead')).toContainText('PA')
  await expect(row(page, 'lead')).toContainText('BASIC')

  await chooseWorkspace(page, 'PA')
  await expect(page).toHaveURL(/\/team\?ws=PA$/)
  // The page's name is its heading; its scope, PA, is the line under it (round 1, R1-10).
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
  await expect(page.getByTestId('page-sub')).toContainText('PA · Project A')
  await chooseWorkspace(page, '*')
  await expect(page).toHaveURL(/\/team$/)

  // From a board, Team opens on that board's workspace; All workspaces
  // chosen on a board is the workspace list (slice 2c plan, section 6).
  await page.goto('/w/BASIC/board')
  // The link reads the switcher's workspace once the workspace list is read.
  await openManage(page)
  await expect(page.getByTestId('nav-team')).toHaveAttribute('href', '/team?ws=BASIC')
  await page.getByTestId('nav-team').click()
  await expect(page).toHaveURL(/\/team\?ws=BASIC$/)
  await page.goto('/w/PA/board')
  await chooseWorkspace(page, '*')
  await expect(page).toHaveURL(/\/workspaces$/)

  // Team's Agents chip, from the address, with every agent opened.
  await page.goto('/team?ws=PA&chip=agents&open=all')
  await expect(page.getByTestId('team-chips').getByRole('radio', { name: /Agents/ })).toHaveAttribute('aria-checked', 'true')
})

test('Waiting for you lists the requests the viewer could approve, each with Deny and Review and approve, which opens its card', async ({ leadPage: page, lead, baton }) => {
  const ask = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, host: 'box-k' })
  const other = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-q' })
  await page.goto('/team')
  // One panel, its count the accent chip of what waits on the viewer.
  // Its heading names the count after a comma, with no space before it.
  await expect(page.getByRole('heading', { name: 'Waiting for you, 2', exact: true })).toBeVisible()
  await expect(page.getByTestId('waiting-count')).toHaveText('2')
  const item = page.locator(`[data-testid="team-waiting-item"][data-id="${ask.id}"]`)
  await expect(item).toContainText('coord-1 (a new agent) asks to connect from box-k')
  // The shared row's own line (round 2, R2-63), after the request's kind.
  await expect(item.getByTestId('team-waiting-line')).toContainText(/Connection request · PA( as coordinator)? · read, write · asked /)
  // The agent asking to join has a row of its own in the list, its face dashed.
  const asking = row(page, 'coord-1')
  await expect(asking.locator('[data-pending]')).toHaveText('C1')
  await expect(asking.getByTestId('team-tag')).toHaveText('Asking to join')
  await expect(asking.locator('td[data-label="Workspaces and access"]')).toHaveText('PA requested')
  await expect(asking.locator('td[data-label="Last seen"]')).toHaveText('never')
  await expect(asking.locator('td[data-label="Connections"]')).toHaveText('box-k')

  // Deny asks for the reason, then denies; nothing is approved from the row.
  await page.locator(`[data-testid="team-waiting-item"][data-id="${other.id}"]`).getByRole('button', { name: /^Deny/ }).click()
  const deny = page.getByRole('dialog', { name: 'Deny coord-2 on box-q' })
  await deny.getByLabel('Reason').fill('Not one of ours')
  await deny.getByRole('button', { name: 'Deny' }).click()
  await expect(deny).toBeHidden()
  await expect(page.locator(`[data-testid="team-waiting-item"][data-id="${other.id}"]`)).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/enrolment-requests/${other.id}`), 200, 'enrolment.get').request.state).toBe('denied')

  // Review and approve opens the request's own card (R53, R64).
  await expect(item.getByRole('link')).toHaveCount(1)
  await item.getByRole('link', { name: /^Review and approve/ }).click()
  await expect(page).toHaveURL(new RegExp(`/approve/${ask.id}$`))
  expect(want(await lead.web.call('GET', `/v1/enrolment-requests/${ask.id}`), 200, 'enrolment.get').request.state).toBe('pending')
})

test('an admin of one workspace sees an outside agent’s other workspaces counted, never named', async ({ page, context, lead, baton }) => {
  // OUTER cannot appear in an id: Crockford's base32 has no O or U.
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'OUTER', name: 'Outer project', admin: 'lead' }), 201, 'workspace.create')
  want(await lead.web.call('POST', '/v1/agents', { handle: 'wide-1' }), 201, 'agent.create')
  for (const ws of ['PA', 'OUTER']) want(await lead.web.call('POST', `/v1/workspaces/${ws}/members`, { handle: 'wide-1', access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  want(await lead.web.call('POST', '/v1/agents/wide-1/connections', { host_label: 'box-w', workspaces: ['PA', 'OUTER'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
  const adm = await humanOn(lead.web, 'PA', 'adm-1', 'admin')
  await context.addCookies([adm.browserCookie(baton.url)])

  for (const path of ['/team?ws=PA&open=wide-1', '/team?open=wide-1']) {
    await page.goto(path)
    const box = page.locator('[data-testid="connection"][data-host="box-w"]')
    await expect(box.getByTestId('connection-workspaces'), path).toHaveText('PA and 1 workspace you are not in')
    await expect(page.getByRole('main'), path).not.toContainText('OUTER')
    await expect(page.getByRole('main'), path).not.toContainText('Outer project')
  }
  // All, for someone who is not an operator, is their own workspaces' members: no account list.
  await expect(page.getByText('Everyone you share a workspace with, and the workspaces each is in.')).toBeVisible()
})

test('on a phone an agent and its connections are one card, and nothing scrolls sideways @phone', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await page.goto('/team?ws=PA&open=impl-1')
  const impl = row(page, 'impl-1')
  const opened = page.locator('[data-testid="team-connections"][data-agent="impl-1"]')
  await expect(opened.locator('[data-testid="connection"][data-host="box-a"]')).toBeVisible()
  // The detail sits right under its row, with no gap between the two.
  const a = (await impl.boundingBox())!
  const b = (await opened.locator('xpath=ancestor::tr').boundingBox())!
  expect(Math.abs(b.y - (a.y + a.height))).toBeLessThanOrEqual(1)
  // The panel fills its card (round 3: the desktop's fitted detail must not collapse it on a phone).
  expect((await opened.boundingBox())!.width).toBeGreaterThan(b.width - 40)
  expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false)
  // The chips are 44-pixel targets.
  const chip = (await page.getByTestId('team-chips').getByRole('radio').first().boundingBox())!
  expect(chip.height).toBeGreaterThanOrEqual(44)
  // So are the foot's links and the way to the account on Server admin.
  for (const link of await page.getByTestId('team-foot').getByRole('link').all()) expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  expect((await page.locator('[data-testid="team-detail"][data-row="impl-1"] a[href^="/admin"]').boundingBox())!.height).toBeGreaterThanOrEqual(44)
})

test('team.html’s one primary: Review and approve and Reissue link are quiet buttons; Sort offers last seen, name and kind; Details lists the latest live session @desktop', async ({ leadPage: page, lead, baton }) => {
  // The agent's handle and the host's label at their 40-character limits
  // take the connection's row past its 405 bytes (R181, R182).
  const agent = `impl-1-${'a'.repeat(33)}`
  const host = `box-a-${'b'.repeat(34)}`
  await agentOn(lead.web, 'PA', agent, host, 'implementer', ['read', 'write', 'decide'])
  // Seen after it, so that last seen lists the two the other way round than kind.
  await agentOn(lead.web, 'PA', 'rev-1', 'box-r', 'implementer')
  // lead confirms it: with its three permissions and the confirmation, its row is over its budget.
  const added = want(await lead.web.call('GET', '/v1/connections?limit=200'), 200, 'connection.list').connections.find((c: { host_label: string }) => c.host_label === host)
  want(await lead.web.call('POST', `/v1/agents/${agent}/connections/${added.id}/confirm`, { expected_version: added.version }), 200, 'connection.confirm')
  const ask = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, host: 'box-k' })
  want(await lead.web.call('POST', '/v1/people', { handle: 'new-1' }), 201, 'person.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'new-1', access: 'member', roles: [] }), 201, 'member.add')
  await page.goto('/team')

  // Invite a person is the view's one primary (R92): Review and approve is
  // a quiet button, as team.html draws it, and so is Reissue link.
  const item = page.locator(`[data-testid="team-waiting-item"][data-id="${ask.id}"]`)
  await expect(item.getByRole('link', { name: /^Review and approve/ })).toHaveAttribute('data-variant', 'secondary')
  await expect(page.getByTestId('invitation-reissue')).toHaveAttribute('data-variant', 'secondary')
  await expect(page.locator('main [data-variant="primary"]:visible')).toHaveText(['Invite a person'])
  // A new agent asking to join has the dashed face; an invited person their own.
  await expect(item.locator('[data-pending]')).toHaveText('C1')
  // The panel above and the list are two reads: the list may still be on its way.
  await expect(row(page, 'new-1')).toBeVisible()
  await expect(row(page, 'new-1').locator('[data-pending]')).toHaveCount(0)

  // Sort by kind: people, then agents, then those asking to join, each by handle.
  await expect(page.getByTestId('team-sort').locator('option')).toHaveText(['Sort: last seen', 'Sort: name', 'Sort: kind'])
  await page.getByTestId('team-sort').selectOption('kind')
  await expect(page).toHaveURL(/sort=kind/)
  const listed = await page.getByTestId('team-row').evaluateAll((rs) =>
    rs.map((r) => ({ handle: r.getAttribute('data-row')!, rank: /Asking to join/.test(r.textContent ?? '') ? 2 : r.querySelector('[data-badge="agent"]') ? 1 : 0 })),
  )
  const sorted = [...listed].sort((a, b) => a.rank - b.rank || a.handle.localeCompare(b.handle))
  expect(listed).toEqual(sorted)
  expect(listed.slice(-3).map((r) => r.handle)).toEqual([agent, 'rev-1', 'coord-1'])

  // A connection's list row cut to its budget leaves its latest session
  // out; Details reads the connection whole and lists it.
  const cut = want(await lead.web.call('GET', '/v1/connections?limit=200'), 200, 'connection.list').connections.find((c: { host_label: string }) => c.host_label === host)
  expect(cut.live_sessions).toBe(1)
  expect(cut.latest_session, 'box-a’s row is cut to its budget').toBeUndefined()
  await page.goto(`/team?open=${agent}`)
  const boxA = page.locator(`[data-testid="connection"][data-host="${host}"]`)
  await boxA.getByRole('button', { name: 'Details', exact: true }).click()
  await expect(boxA.getByTestId('live-session')).toHaveCount(1)
  await expect(boxA.getByRole('button', { name: /^Show all/ })).toHaveCount(0)
})
