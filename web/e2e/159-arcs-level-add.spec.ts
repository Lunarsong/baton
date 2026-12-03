// Playwright spec 159-arcs-level-add (ruling R273; arcs results B2-G26 and
// G27): an arcs level shows where the other powers show. Add agent lists a
// connection's level among the powers it confirms, worded as "arcs · Edit",
// when it extends that connection and when it makes a separate one. The
// enrolment card shows a level asked for among the permissions, as asked,
// narrowable to a lower level or none, and Approve confirms what it shows.
// The server confirms every power a connection will hold, the levels too.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, connectionPath, humanOn, want } from './support/api'
import { askToEnrol, propose, proposal, request, type Asked } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

test('Add agent confirms the arcs level of a connection it extends', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'decide', 'arcs'])
  await page.goto('/team?ws=ATLAS')
  const dialog = page.getByTestId('add-agent')
  const confirm = dialog.getByTestId('permission-confirm')

  // Extended: box-p's level applies in ATLAS too, so Add confirms it with decide.
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  await dialog.locator('[data-agent="plan-1"][role="option"]').click()
  await dialog.getByTestId('add-agent-next').click()
  await expect(dialog.locator('[data-testid="add-agent-join"][data-agent="plan-1"]')).toHaveAttribute('data-way', 'extend')
  await expect(dialog.getByTestId('add-agent-arcs')).toHaveText('projects · Edit, as box-p holds it: it applies in Atlas too. Change it in Team’s projects column.')
  await dialog.getByTestId('add-agent-add').click()
  await expect(confirm).toContainText('Give plan-1')
  const listed = await confirm.locator('li').allTextContents()
  const extended = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === connectionPath('plan-1', plan.connectionId, '/workspaces'))
  await dialog.getByTestId('permission-confirm-give').click()
  const res = await extended
  expect([res.status(), res.request().postDataJSON().confirm]).toEqual([200, ['decide', 'arcs']])
  expect(listed).toEqual([
    'decide: plan-1 may answer the decisions its roles cover. Decisions only humans may answer stay refused.',
    'projects · Edit: plan-1 may change the focus itself, with nobody’s approval. Each change is a focus version that names it.',
  ])
  await expect(dialog).toBeHidden()
  await expect(page.getByText('plan-1 is in ATLAS.')).toBeVisible()
})

// R274: only the workspace's admin gives a connection's arcs level there, an
// operator included, so extending one at a level is refused 403
// access_required. Add agent says so in words, its fix naming the admins.
test('Add agent says in words that only the workspace’s admin extends a connection at an arcs level, naming them', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'decide', 'arcs'])
  const ada = await humanOn(lead.web, 'PA', 'ada', 'member')
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'ada' }), 201, 'workspace.create ATLAS')
  const dialog = page.getByTestId('add-agent')
  const refused = async () => {
    await page.goto('/team?ws=ATLAS')
    await page.getByRole('button', { name: 'Add agent', exact: true }).click()
    await dialog.locator('[data-agent="plan-1"][role="option"]').click()
    await dialog.getByTestId('add-agent-next').click()
    await expect(dialog.locator('[data-testid="add-agent-join"][data-agent="plan-1"]')).toHaveAttribute('data-way', 'extend')
    await dialog.getByTestId('add-agent-add').click()
    const extended = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === connectionPath('plan-1', plan.connectionId, '/workspaces'))
    await dialog.getByTestId('permission-confirm-give').click()
    expect((await extended).status()).toBe(403)
    const notice = dialog.locator('[data-code="access_required"]')
    await expect(notice).toBeVisible()
    return notice.locator('p').allTextContents()
  }
  const detail = 'Only an admin of Atlas gives a projects level there: plan-1’s connection on box-p holds projects · Edit, which would apply in Atlas too.'

  // Not a member of ATLAS, the operator is told its admins all the same
  // (R276); a member of it, the same.
  expect(await refused()).toEqual([detail, 'Ask ada, Atlas’s admin, to add plan-1.'])
  want(await ada.call('POST', '/v1/workspaces/ATLAS/members', { handle: 'lead', access: 'member' }), 201, 'member.add lead')
  expect(await refused()).toEqual([detail, 'Ask ada, Atlas’s admin, to add plan-1.'])
  await axe(page)
  const conns = want(await lead.web.call('GET', '/v1/connections?agent=plan-1'), 200, 'connection.list').connections
  expect(conns.map((c: { workspaces: string[] }) => c.workspaces)).toEqual([['PA']])
})

test('Add agent confirms the arcs level a separate connection keeps, with the other powers', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  await agentOn(lead.web, 'PA', 'plan-2', 'box-q', 'coordinator', ['read', 'write', 'decide', 'arcs_propose'])
  await page.goto('/team?ws=ATLAS')
  const dialog = page.getByTestId('add-agent')
  const confirm = dialog.getByTestId('permission-confirm')

  // Separate: write taken away, the new connection keeps the level, which Add confirms with decide.
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  await dialog.locator('[data-agent="plan-2"][role="option"]').click()
  await dialog.getByTestId('add-agent-next').click()
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="plan-2"]')
  await part.getByRole('checkbox', { name: 'write', exact: true }).uncheck()
  await expect(part).toHaveAttribute('data-way', 'separate')
  await expect(part.getByTestId('add-agent-arcs')).toHaveText('projects · Propose only, as box-q holds it: the separate connection keeps it. Change it in Team’s projects column.')
  await dialog.getByTestId('add-agent-add').click()
  await expect(confirm).toContainText('Give plan-2')
  await axe(page)
  const listed = await confirm.locator('li').allTextContents()
  const made = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/v1/agents/plan-2/connections')
  await dialog.getByTestId('permission-confirm-give').click()
  const out = await made
  const body = out.request().postDataJSON()
  expect([out.status(), [...body.scopes].sort(), body.confirm]).toEqual([201, ['arcs_propose', 'decide', 'read'], ['decide', 'arcs_propose']])
  expect(listed).toEqual([
    'decide: plan-2 may answer the decisions its roles cover. Decisions only humans may answer stay refused.',
    'projects · Propose only: plan-2 may propose a change to the focus as a diff. Someone at edit level approves, changes or denies it.',
  ])
  await expect(page.getByRole('dialog', { name: 'Enrol box-q-atlas' })).toBeVisible()
  const conns = want(await lead.web.call('GET', '/v1/connections?agent=plan-2'), 200, 'connection.list').connections
  expect(conns.map((c: { host_label: string; workspaces: string[]; scopes: string[] }) => [c.host_label, [...c.workspaces].sort(), [...c.scopes].sort()]).sort()).toEqual([
    ['box-q', ['PA'], ['arcs_propose', 'decide', 'read', 'write']],
    ['box-q-atlas', ['ATLAS'], ['arcs_propose', 'decide', 'read']],
  ])
})

test('the enrolment card shows the arcs level asked, narrows it to a lower one or none, and Approve confirms what it shows', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const card = page.getByTestId('request-card')
  const bar = page.getByTestId('approve-send-bar')
  const open = async (ask: Asked) => {
    await page.goto('/approve')
    await page.getByTestId('approve-code').fill(ask.userCode)
    await page.getByTestId('approve-code-go').click()
    await expect(card).toBeVisible()
  }

  // As asked: the card grants Edit, and Approve confirms it.
  const asked = await askToEnrol(baton, { agent: 'plan-7', newAgent: true, host: 'box-s', scopes: ['read', 'write', 'arcs'] })
  await open(asked)
  await card.getByTestId('tick-new_agent').check()
  const approved = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === `/v1/enrolment-requests/${asked.id}/approve`)
  await bar.getByTestId('send').click()
  const res = await approved
  expect([res.status(), res.request().postDataJSON().confirm]).toEqual([200, ['new_agent', 'arcs']])
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })
  expect([...(await request(lead.web, asked.id)).granted.scopes].sort()).toEqual(['arcs', 'read', 'write'])

  // Narrowed: the level shown among the permissions, chosen down to Propose only.
  const lower = await askToEnrol(baton, { agent: 'plan-8', newAgent: true, host: 'box-t', scopes: ['read', 'write', 'arcs'] })
  await open(lower)
  await expect(card.getByTestId('fact-scopes')).toHaveText('read, write, projects · Edit')
  const level = card.getByRole('group', { name: 'projects' })
  await expect(level.getByRole('radio')).toHaveCount(3)
  await expect(level.getByRole('radio', { name: 'Edit', exact: true })).toBeChecked()
  await expect(card.getByTestId('grant-consequence-arcs')).toHaveText('plan-8 may change the focus itself, with nobody’s approval. Each change is a focus version that names it. Approving gives it.')
  await axe(page)
  await level.getByRole('radio', { name: 'None', exact: true }).check()
  await expect(card.getByTestId('not-granted-arcs')).toContainText('projects · Edit was asked for.')
  await expect(card.getByTestId('grant-consequence-arcs')).toHaveCount(0)
  await level.getByRole('radio', { name: 'Propose only', exact: true }).check()
  await expect(card.getByTestId('not-granted-arcs')).toHaveCount(0)
  await expect(card.getByTestId('narrowed')).toBeVisible()
  await expect(card.getByTestId('grant-consequence-arcs')).toContainText('plan-8 may propose a change to the focus as a diff.')
  await card.getByTestId('tick-new_agent').check()
  const sent = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === `/v1/enrolment-requests/${lower.id}/approve`)
  await bar.getByTestId('send').click()
  const body = (await sent).postDataJSON()
  expect([[...body.scopes].sort(), body.confirm]).toEqual([['arcs_propose', 'read', 'write'], ['new_agent', 'arcs_propose']])
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })
  expect([...(await request(lead.web, lower.id)).granted.scopes].sort()).toEqual(['arcs_propose', 'read', 'write'])
})

test("a proposal that gives a connection an arcs level says what it allows, and its approval confirms the level", async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-3', 'box-u', 'coordinator', ['read', 'write', 'propose'])
  const impl = await agentOn(lead.web, 'PA', 'impl-3', 'box-v', 'implementer')
  const conn = want(await lead.web.call('GET', connectionPath('impl-3', impl.connectionId)), 200, 'connection.get').connection
  const key = await propose(coord.session, 'PA', 'connection.update', { expected_version: conn.version, scopes: ['read', 'write', 'arcs'] }, { handle: 'impl-3', id: impl.connectionId }, 'impl-3 keeps the focus in step with the release.')

  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  await expect(card.getByTestId('proposal-permissions').locator('[data-scope="arcs"]')).toContainText('impl-3 may change the focus itself, with nobody’s approval.')
  // The chip names the level as the grid's chip and Add agent's confirmation do (R273).
  await expect(card.getByTestId('proposal-permissions').locator('[data-scope="arcs"] > span').first()).toHaveText('projects · Edit')
  await axe(page)
  const approved = page.waitForResponse((r) => r.request().method() === 'PATCH' && new URL(r.url()).pathname === connectionPath('impl-3', impl.connectionId))
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  const res = await approved
  expect([res.status(), res.request().postDataJSON().confirm]).toEqual([200, ['arcs']])
  await expect(card.getByTestId('proposal-approved')).toContainText('Approved by lead', { timeout: 10_000 })
  expect((await proposal(lead.web, key)).state).toBe('approved')
  expect([...want(await lead.web.call('GET', connectionPath('impl-3', impl.connectionId)), 200, 'connection.get').connection.scopes].sort()).toEqual(['arcs', 'read', 'write'])
})

test('an operator outside the workspace sees no Approve on a proposal that gives an arcs level there, and its admin does (R281)', async ({ leadPage: page, lead, baton, browser }) => {
  test.setTimeout(90_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-4', 'box-w', 'coordinator', ['read', 'write', 'propose'])
  const impl = await agentOn(lead.web, 'PA', 'impl-4', 'box-x', 'implementer')
  // ops: an operator and a member of no workspace.
  const ops = await humanOn(lead.web, 'PA', 'ops', 'member')
  const person = want(await lead.web.call('GET', '/v1/people/ops'), 200, 'person.get').person
  want(await lead.web.call('PATCH', '/v1/people/ops', { expected_version: person.version, operator: true }), 200, 'person.update')
  const member = want(await lead.web.call('GET', '/v1/workspaces/PA/members/ops'), 200, 'member.get').member
  want(await lead.web.call('POST', '/v1/workspaces/PA/members/ops/remove', { expected_version: member.version }), 200, 'member.remove')
  const conn = want(await lead.web.call('GET', connectionPath('impl-4', impl.connectionId)), 200, 'connection.get').connection
  const key = await propose(coord.session, 'PA', 'connection.update', { expected_version: conn.version, scopes: ['read', 'write', 'arcs'] }, { handle: 'impl-4', id: impl.connectionId }, 'impl-4 keeps the focus in step with the release.')

  // The operator's reach reads and denies it, but approving an arcs level
  // needs an admin of PA: may_approve is false, so the page offers Deny only.
  const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
  await ctx.addCookies([ops.browserCookie(baton.url)])
  const opsPage = await ctx.newPage()
  await opsPage.goto(`/p/${key}`)
  const opsCard = opsPage.getByTestId('proposal-card')
  await expect(opsCard).toHaveAttribute('data-state', 'pending')
  await expect(opsCard.getByTestId('proposal-cannot-approve')).toHaveText('You can’t approve it; you can deny it.')
  await expect(opsPage.getByTestId('proposal-send-bar').getByTestId('send')).toHaveText('Deny')
  await expect(opsPage.getByTestId('proposal-send-bar').getByTestId('cancel-deny')).toHaveCount(0)
  // proposal.list gives ops the row without may_approve, and the Approve tab leaves it out.
  const listed = want(await ops.call('GET', '/v1/proposals?limit=50'), 200, 'proposal.list').proposals as { key: string; may_approve?: boolean }[]
  expect(listed.find((r) => r.key === key)).toMatchObject({ key })
  expect(listed.find((r) => r.key === key)?.may_approve).toBeUndefined()
  await opsPage.goto('/decide?tab=approve')
  await expect(opsPage.getByTestId('approve-tab').getByText('Nothing waits for your approval.')).toBeVisible()
  await expect(opsPage.locator(`[data-testid="approve-row"][data-id="${key}"]`)).toHaveCount(0)
  await ctx.close()

  // PA's admin may: the Approve tab lists it.
  await page.goto('/decide?tab=approve')
  await expect(page.locator(`[data-testid="approve-row"][data-id="${key}"]`)).toBeVisible()

  // PA's admin may: Approve, with Deny… beside it.
  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  await expect(page.getByTestId('proposal-send-bar').getByTestId('send')).toHaveText('Approve')
  await expect(page.getByTestId('proposal-send-bar').getByTestId('choose-deny')).toBeVisible()
  await expect(card.getByTestId('proposal-cannot-approve')).toHaveCount(0)
})

test('Add agent offers the separate way only to the workspace’s admin, and tells anyone else whom to ask before Add (R278)', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-9', 'box-w', 'coordinator')
  const ada = await humanOn(lead.web, 'PA', 'ada', 'member')
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'ada' }), 201, 'workspace.create ATLAS')
  const dialog = page.getByTestId('add-agent')
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="plan-9"]')
  const write = part.getByRole('checkbox', { name: 'write', exact: true })
  // Changed permissions need a separate connection, so a membership, which only ATLAS's admin adds.
  const changed = async () => {
    await page.goto('/team?ws=ATLAS')
    await page.getByRole('button', { name: 'Add agent', exact: true }).click()
    await dialog.locator('[data-agent="plan-9"][role="option"]').click()
    await dialog.getByTestId('add-agent-next').click()
    await expect(part).toHaveAttribute('data-way', 'extend')
    await write.click()
    await expect(part).toHaveAttribute('data-way', 'separate')
    await expect(part.getByLabel('Its host label')).toHaveCount(0)
    await expect(dialog.getByTestId('add-agent-add')).toBeDisabled()
    return part.getByTestId('add-agent-admin-only').textContent()
  }
  const told = (who: string) => `A separate connection needs plan-9 added as a member, and only an admin of Atlas adds a member there: leave the permissions as box-w holds them, or ask ${who} to add plan-9.`

  // Not a member of ATLAS, the operator reads no admins before a refusal; a member of it is told them.
  expect(await changed()).toBe(told('an admin of Atlas'))
  want(await ada.call('POST', '/v1/workspaces/ATLAS/members', { handle: 'lead', access: 'member' }), 201, 'member.add lead')
  expect(await changed()).toBe(told('ada, Atlas’s admin,'))
  await axe(page)
  // The extension stays theirs: left as they are, the connection gains ATLAS.
  await write.click()
  await expect(part).toHaveAttribute('data-way', 'extend')
  const extended = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === connectionPath('plan-9', plan.connectionId, '/workspaces'))
  await dialog.getByTestId('add-agent-add').click()
  expect((await extended).status()).toBe(200)
  await expect(dialog).toBeHidden()
})

test('a separate add refused after its membership says so at Cancel, and Remove undoes the membership (R278)', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'plan-10', 'box-x', 'coordinator')
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'BETA', name: 'Beta', admin: 'lead' }), 201, 'workspace.create BETA')
  const refusal = { type: 'urn:baton:problem:validation_failed', title: 'Unprocessable Entity', status: 422, code: 'validation_failed', detail: 'The host label box-x-beta is in use.', fix: 'Choose another host label.', field: 'host_label', retryable: false }
  await page.route('**/v1/agents/plan-10/connections', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify(refusal) }) : route.continue()))
  const dialog = page.getByTestId('add-agent')
  const part = dialog.locator('[data-testid="add-agent-join"][data-agent="plan-10"]')
  const members = async () => (want(await lead.web.call('GET', '/v1/workspaces/BETA/members?limit=200'), 200, 'member.list').members as { handle: string }[]).map((m) => m.handle)
  await page.goto('/team?ws=BETA')
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  await dialog.locator('[data-agent="plan-10"][role="option"]').click()
  await dialog.getByTestId('add-agent-next').click()
  await expect(part).toHaveAttribute('data-way', 'extend')
  await part.getByRole('checkbox', { name: 'write', exact: true }).click()
  await expect(part).toHaveAttribute('data-way', 'separate')
  await expect(part.getByTestId('add-agent-admin-only')).toHaveCount(0)
  const joined = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/v1/workspaces/BETA/members')
  await dialog.getByTestId('add-agent-add').click()
  expect((await joined).status()).toBe(201)
  await expect(dialog.locator('[data-code="validation_failed"]')).toBeVisible()

  // Cancelling says what the refusal left, and offers Remove.
  await page.keyboard.press('Escape')
  await expect(dialog.getByTestId('add-agent-half')).toHaveText('plan-10 is now a member of Beta with no connection: its connection was not made. Remove it from Beta, or keep it for another try.')
  await expect(dialog.getByTestId('add-agent-half')).toBeFocused()
  await expect(dialog.getByRole('button', { name: 'Keep', exact: true })).toBeVisible()
  expect(await members()).toContain('plan-10')
  await axe(page)
  const removed = page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/v1/workspaces/BETA/members/plan-10/remove')
  await dialog.getByTestId('add-agent-remove').click()
  expect((await removed).status()).toBe(200)
  await expect(dialog).toBeHidden()
  expect(await members()).not.toContain('plan-10')
})
