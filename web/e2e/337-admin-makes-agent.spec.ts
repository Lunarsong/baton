// Playwright spec 337-admin-makes-agent (BAT-322, BAT-D140 A): pat looks
// after Project A and doesn't run the server. In Enrol an agent they make a
// new agent for it and have the command to run at once; a name that is
// another's or reads like it, a full month and a role just lost each say in
// one sentence what to do next, and a new agent is made for one workspace. A
// new agent's own request is approved by pat the same way, and its card says
// before the button when it can't be. lead, who runs the server, reads who
// made which agent in Check, and Undo… disables it; an operator confirms a
// name like another's, in the form and on a proposal. With SHOTS_NEW_AGENT
// set to a folder, the last test pictures each state.
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { askToEnrol, pickup, propose } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test, type Lead } from './support/fixtures'
import type { Baton } from './support/server'
import { settled } from './support/settled'
import { openEnrol } from './support/team'
import { key, scrollsSideways, setLook } from './support/ticket'

const shots = process.env.SHOTS_NEW_AGENT

/** The page, signed in as someone. */
const as = (page: Page, web: WebClient, baton: Baton) => page.context().addCookies([web.browserCookie(baton.url)])

/** Project A with pat, who looks after it, and an agent there. */
async function projectA(lead: Lead): Promise<WebClient> {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await agentOn(lead.web, 'PA', 'rev-12', 'box-a', 'reviewer')
  return pat
}

/** Makes an agent through the API, as an admin's form does. */
const make = (web: WebClient, handle: string, workspace = 'PA', more: object = {}) => web.call('POST', '/v1/agents', { handle, workspace, roles: ['implementer'], idempotency_key: key('make'), ...more })

/** pat's ten for the month. */
async function fullMonth(pat: WebClient, ws = 'PA') {
  for (let n = 0; n < 10; n++) want(await make(pat, `helper-${'abcdefghjk'[n]}`, ws), 201, 'agent.create')
}

/** pat is no longer an admin of the workspace. */
async function loseRole(lead: Lead, ws = 'PA') {
  const { member } = want(await lead.web.call('GET', `/v1/workspaces/${ws}/members/pat`), 200, 'member.get')
  want(await lead.web.call('PATCH', `/v1/workspaces/${ws}/members/pat`, { expected_version: member.version, access: 'member' }), 200, 'member.update')
}

/** Enrol an agent on Team, filled in for a new one. */
async function fillNew(page: Page, name: string, host = 'box-b'): Promise<Locator> {
  await page.goto('/team?ws=PA')
  const add = await openEnrol(page)
  await add.getByLabel("Agent's handle").fill(name)
  await add.getByLabel('Role').fill('reviewer')
  await add.getByLabel('Host label').fill(host)
  return add
}
const press = (add: Locator, name: string) => add.getByRole('button', { name, exact: true }).click()
/** What is said under the name. */
const underName = (add: Locator) => add.locator('div[id$="-error"]')

const has = async (web: WebClient, handle: string) => (await web.call('GET', `/v1/agents/${handle}`)).status === 200

/** No fault for axe within, in either look. */
const axe = async (page: Page, within: string) => {
  await settled(page)
  expect((await new AxeBuilder({ page }).include(within).analyze()).violations).toEqual([])
}

test('an admin makes a new agent for their workspace, and has its command at once', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await as(page, pat, baton)
  for (const theme of ['light', 'dark'] as const) {
    await setLook({ ...lead, web: pat }, theme)
    const add = await fillNew(page, 'rev-13')
    await expect(add).toContainText('A new name makes a new agent, for PA only. You answer for it, and lead sees that you made it.')
    await expect(add.getByLabel('Responsible human')).toHaveValue('pat')
    expect(await scrollsSideways(page)).toBe(false)
    await axe(page, 'dialog[open]')
  }
  const add = page.getByRole('dialog', { name: 'Enrol an agent' })
  await press(add, 'Make the agent')
  const made = page.getByRole('dialog', { name: 'Enrol box-b' })
  await expect(made).toContainText('baton enroll --server')
  await expect(made.getByTestId('enrolment-code')).toHaveText(/^bt_e_/)
  await axe(page, 'dialog[open]')
  await made.getByRole('button', { name: 'Done' }).click()
  await expect(page.locator('[data-testid="team-row"][data-row="rev-13"]')).toContainText('reviewer')
  const { agent } = want(await lead.web.call('GET', '/v1/agents/rev-13'), 200, 'agent.get')
  expect(agent).toMatchObject({ made_by: 'pat', made_for: 'PA' })
  expect(want(await lead.web.call('GET', '/v1/workspaces/PA/members/rev-13'), 200, 'member.get').member).toMatchObject({ access: 'agent', roles: ['reviewer'] })
})

test('a name that is another’s, or reads like it, says so under it, and what to do', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  // One in Project A, which pat sees; two in no workspace of theirs.
  want(await lead.web.call('POST', '/v1/agents', { handle: 'scout-1' }), 201, 'agent.create')
  await as(page, pat, baton)
  const add = await fillNew(page, 'rev-l2')
  const name = add.getByLabel("Agent's handle")
  await press(add, 'Make the agent')
  await expect(underName(add)).toHaveText('rev-l2 reads like rev-12: choose a different name.')
  await expect(name).toBeFocused()
  await axe(page, 'dialog[open]')
  // Typing another name takes the words away; one that pat may not see is not named.
  await name.fill('scout-l')
  await expect(underName(add)).toHaveCount(0)
  await press(add, 'Make the agent')
  await expect(underName(add)).toHaveText('A name that reads like scout-l is in use on this server: choose a different one.')
  await name.fill('scout-1')
  await press(add, 'Make the agent')
  await expect(underName(add)).toHaveText('scout-1 is in use on this server: choose a different name, or add it if it is the agent you mean.')
  expect((await lead.web.call('GET', '/v1/workspaces/PA/members/scout-1')).status).toBe(404)
  // It is the one they mean: it joins, and has its command.
  await press(add, 'Add scout-1')
  await expect(page.getByRole('dialog', { name: 'Enrol box-b' })).toContainText('baton enroll --server')
  expect(want(await lead.web.call('GET', '/v1/workspaces/PA/members/scout-1'), 200, 'member.get').member).toMatchObject({ access: 'agent', roles: ['reviewer'] })
  for (const h of ['rev-l2', 'scout-l']) expect(await has(lead.web, h)).toBe(false)
})

test('an answer that got lost: the agent it made has its command at the next press, and no second one is made', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await as(page, pat, baton)
  const add = await fillNew(page, 'rev-13')
  let lost = false
  await page.route('**/v1/agents', async (route) => {
    if (lost || route.request().method() !== 'POST') return route.fallback()
    lost = true
    await route.fetch()
    await route.abort()
  })
  await press(add, 'Make the agent')
  await expect(add).toContainText('The server could not be reached')
  expect(await has(lead.web, 'rev-13')).toBe(true)
  await add.locator('button[type="submit"]').click()
  await expect(page.getByRole('dialog', { name: 'Enrol box-b' })).toContainText('baton enroll --server')
})

test('a full month and a role just lost each say what to do next', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await fullMonth(pat)
  await as(page, pat, baton)
  const add = await fillNew(page, 'rev-13')
  await press(add, 'Make the agent')
  await expect(underName(add)).toHaveText(/^PA’s admins have made 10 new agents in 30 days, the most they may: make the next one from .+, or ask lead to make it now\.$/)
  await axe(page, 'dialog[open]')
  expect(await has(lead.web, 'rev-13')).toBe(false)
  // While the form is open, pat stops being an admin.
  await loseRole(lead)
  await press(add, 'Make the agent')
  await expect(add).toContainText('You don’t look after Project A now, or it is archived: ask lead to add rev-13.')
  await axe(page, 'dialog[open]')
  expect(await has(lead.web, 'rev-13')).toBe(false)
})

test('someone who looks after two workspaces makes a new agent for one of them', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'pat' }), 201, 'workspace.create')
  await as(page, pat, baton)
  const add = await fillNew(page, 'rev-13')
  await expect(add.getByRole('checkbox', { name: 'PA · Project A' })).toBeChecked()
  await expect(add.getByRole('checkbox', { name: 'PB · Project B' })).toHaveCount(0)
  await expect(add).toContainText('A new agent starts in one workspace: you can add it to another afterwards.')
  await axe(page, 'dialog[open]')
  await press(add, 'Make the agent')
  await expect(page.getByRole('dialog', { name: 'Enrol box-b' })).toContainText('baton enroll --server')
  const { connections } = want(await pat.call('GET', '/v1/connections?limit=200'), 200, 'connection.list')
  expect(connections.find((c: { agent: string }) => c.agent === 'rev-13')?.workspaces.map((w: string | { workspace: string }) => (typeof w === 'string' ? w : w.workspace))).toEqual(['PA'])
  // Why the form offers the one: the agent is made in PA alone, and a connection for PB too is refused.
  const both = await pat.call('POST', '/v1/agents/rev-13/connections', { host_label: 'box-c', workspaces: ['PA', 'PB'], scopes: ['read'], responsible: 'pat', idempotency_key: key('both') })
  expect([both.status, both.body.code, JSON.stringify(both.body)]).toEqual([422, 'invalid_reference', expect.stringContaining('PB')])
})

test('an operator confirms a new name that reads like another one', async ({ leadPage: page, lead }) => {
  await projectA(lead)
  const add = await fillNew(page, 'rev-l2')
  await press(add, 'Make the agent')
  await expect(underName(add)).toHaveText('rev-l2 reads like rev-12: choose a different name, or make it anyway.')
  await axe(page, 'dialog[open]')
  await press(add, 'Make it anyway')
  await expect(page.getByRole('dialog', { name: 'Enrol box-b' })).toContainText('baton enroll --server')
  expect(await has(lead.web, 'rev-l2')).toBe(true)
})

test('an operator who creates an agent in Server admin is asked about its name too @desktop', async ({ leadPage: page, lead }) => {
  await projectA(lead)
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Create account' }).click()
  const create = page.getByRole('dialog', { name: 'Create an account' })
  await create.getByLabel('Kind').selectOption('agent')
  await create.getByLabel('Handle').fill('rev-l2')
  await press(create, 'Create')
  await expect(underName(create)).toHaveText('rev-l2 reads like rev-12: choose a different name, or make it anyway.')
  await axe(page, 'dialog[open]')
  expect(await has(lead.web, 'rev-l2')).toBe(false)
  await press(create, 'Make it anyway')
  await expect(create).toBeHidden()
  expect(await has(lead.web, 'rev-l2')).toBe(true)
})

test('Check tells who runs the server who made which agent, and Undo… disables it', async ({ leadPage: page, baton, lead }) => {
  const pat = await projectA(lead)
  want(await make(pat, 'rev-13'), 201, 'agent.create')
  for (const theme of ['light', 'dark'] as const) {
    await setLook(lead, theme, { page, path: '/' })
    await expect(page.locator('[data-source="agent_made"]')).toContainText('pat made the agent rev-13 for Project A')
    expect(await scrollsSideways(page)).toBe(false)
    await axe(page, '[data-source="agent_made"]')
    await page.getByTestId('needs-made-agent-undo').click()
    await axe(page, 'dialog[open]')
    if (theme === 'light') await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
  }
  const ask = page.getByRole('dialog', { name: 'Disable rev-13?' })
  await expect(ask).toContainText('pat made rev-13 for PA and answers for it. Disabling it ends its sessions and its connections at once.')
  await ask.getByRole('button', { name: 'Disable rev-13' }).click()
  await expect(ask).toBeHidden()
  await expect(page.locator('[data-source="agent_made"]')).toHaveCount(0)
  expect(want(await lead.web.call('GET', '/v1/agents/rev-13'), 200, 'agent.get').agent.disabled).toBe(true)
  // pat, who made it, reads that on Team.
  await as(page, pat, baton)
  await page.goto('/team?ws=PA')
  await expect(page.locator('[data-testid="team-row"][data-row="rev-13"]')).toContainText('disabled')
})

/** The card of a request, opened from its device's link. */
async function openRequest(page: Page, ask: { uriComplete: string }): Promise<Locator> {
  const link = new URL(ask.uriComplete)
  await page.goto(link.pathname + link.search)
  const card = page.getByTestId('request-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  return card
}
/** Ticks what the card asks to be ticked. */
async function tickAll(card: Locator) {
  for (const t of await card.getByTestId('request-warnings').locator('[data-tick] input').all()) await t.check()
}

test('a new agent asks to join, and the workspace’s admin approves it', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await undoWindow(page, 500)
  await as(page, pat, baton)
  const ask = await askToEnrol(baton, { agent: 'rev-13', newAgent: true, host: 'box-b', workspaces: [{ workspace: 'PA', role: 'reviewer' }] })
  let card = await openRequest(page, ask)
  for (const theme of ['light', 'dark'] as const) {
    await setLook({ ...lead, web: pat }, theme)
    card = await openRequest(page, ask)
    await expect(card.getByTestId('request-agent-case')).toHaveText('Approving creates the agent rev-13 and its connection box-b. You answer for it, and lead sees that you made it.')
    await axe(page, '[data-testid="request-card"]')
  }
  expect(await scrollsSideways(page)).toBe(false)
  await tickAll(card)
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await expect(card.getByTestId('request-waiting')).toBeVisible()
  want(await pickup(baton, ask), 201, 'enroll')
  expect(want(await lead.web.call('GET', '/v1/agents/rev-13'), 200, 'agent.get').agent).toMatchObject({ made_by: 'pat', made_for: 'PA' })
})

test('a request for a new agent in two workspaces is approved for one', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'pat' }), 201, 'workspace.create')
  await undoWindow(page, 500)
  await as(page, pat, baton)
  const ask = await askToEnrol(baton, { agent: 'rev-13', newAgent: true, host: 'box-b', workspaces: [{ workspace: 'PA', role: 'reviewer' }, { workspace: 'PB', role: 'reviewer' }] })
  const card = await openRequest(page, ask)
  await tickAll(card)
  const bar = page.getByTestId('approve-send-bar')
  await expect(bar.getByTestId('send')).toBeDisabled()
  await expect(bar.getByTestId('send-problem')).toContainText('one')
  await axe(page, '[data-testid="request-card"]')
  await card.getByRole('checkbox', { name: /PB/ }).uncheck()
  await bar.getByTestId('send').click()
  await expect(card.getByTestId('request-waiting')).toBeVisible()
  expect(want(await lead.web.call('GET', '/v1/workspaces/PA/members/rev-13'), 200, 'member.get').member.roles).toEqual(['reviewer'])
  expect((await lead.web.call('GET', '/v1/workspaces/PB/members/rev-13')).status).toBe(404)
})

test('the card of a request that can only be denied says so before the button', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await as(page, pat, baton)
  const like = await askToEnrol(baton, { agent: 'rev-l2', newAgent: true, host: 'box-b' })
  let card = await openRequest(page, like)
  await expect(card).toContainText('rev-l2 reads like rev-12, so it cannot be approved. Deny it, and have the device ask again with another name.')
  await expect(page.getByTestId('approve-send-bar').getByTestId('send')).toHaveText('Deny')
  await axe(page, '[data-testid="request-card"]')
  await fullMonth(pat)
  const late = await askToEnrol(baton, { agent: 'rev-13', newAgent: true, host: 'box-c' })
  card = await openRequest(page, late)
  await expect(card.getByTestId('request-only-deny')).toContainText(/PA’s admins have made as many new agents as they may in 30 days: ask lead to approve it now, or have the device ask again from .+\./)
  await axe(page, '[data-testid="request-card"]')
})

test('a name taken while the card was open: it is read again, and says so', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await undoWindow(page, 500)
  await as(page, pat, baton)
  const ask = await askToEnrol(baton, { agent: 'rev-13', newAgent: true, host: 'box-b' })
  const card = await openRequest(page, ask)
  await tickAll(card)
  want(await make(lead.web, 'rev-13'), 201, 'agent.create')
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await expect(card.getByTestId('request-blocked')).toContainText('rev-13')
  await expect(page.getByTestId('approve-send-bar').getByTestId('send')).toHaveText('Deny')
  await expect(card).toContainText('Nothing was granted.')
  await expect(card).toContainText('Something changed while this card was open. It was read again, and says what you can do now.')
  await axe(page, '[data-testid="request-card"]')
})

test('a role lost while the card was open: it says whom to ask', async ({ page, baton, lead }) => {
  const pat = await projectA(lead)
  await undoWindow(page, 500)
  await as(page, pat, baton)
  const card = await openRequest(page, await askToEnrol(baton, { agent: 'rev-13', newAgent: true, host: 'box-b' }))
  await tickAll(card)
  await loseRole(lead)
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await expect(card).toContainText('You don’t look after PA now, or it is archived: ask lead to approve it.')
  expect(await has(lead.web, 'rev-13')).toBe(false)
})

test('answered together, a request whose name was taken meanwhile and a proposal of a name like another’s each say what to do', async ({ leadPage: page, baton, lead }) => {
  await projectA(lead)
  await undoWindow(page, 500)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  await propose(coord.session, 'PA', 'agent.create', { handle: 'rev-l2' })
  const ask = await askToEnrol(baton, { agent: 'rev-13', newAgent: true, host: 'box-b' })
  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  const batch = page.getByTestId('approve-batch')
  const [request, proposal] = [batch.getByTestId('request-card'), batch.getByTestId('proposal-card')]
  await request.getByTestId('choose-approve').click()
  await request.getByTestId('card-code').fill(ask.userCode)
  await tickAll(request)
  await proposal.getByTestId('choose-approve').click()
  want(await make(lead.web, 'rev-13'), 201, 'agent.create')
  const send = page.getByTestId('approve-batch-send-bar').getByTestId('send')
  await send.click()
  await expect(request).toContainText('Something changed while this card was open. It was read again, and says what you can do now.')
  await expect(request.getByTestId('request-blocked')).toContainText('rev-13 already exists')
  await expect(proposal).toContainText('rev-l2 reads like rev-12: people may take one for the other.')
  await axe(page, '[data-testid="approve-batch"]')
  await proposal.getByRole('checkbox', { name: 'Make it anyway' }).check()
  await send.click()
  await expect(proposal.getByTestId('batch-item-ok')).toBeVisible()
  expect(await has(lead.web, 'rev-l2')).toBe(true)
})

test('an operator approves a proposed agent whose name reads like another one, once asked', async ({ leadPage: page, lead }) => {
  await projectA(lead)
  await undoWindow(page, 500)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const p = await propose(coord.session, 'PA', 'agent.create', { handle: 'rev-l2' })
  await page.goto(`/p/${p}`)
  const bar = page.getByTestId('proposal-send-bar')
  await bar.getByTestId('send').click()
  await expect(page.locator('main')).toContainText('rev-l2 reads like rev-12')
  expect(await has(lead.web, 'rev-l2')).toBe(false)
  expect(want(await lead.web.call('GET', `/v1/proposals/${p}`), 200, 'proposal.get').proposal.state).toBe('pending')
  await axe(page, 'main')
  await page.getByRole('checkbox', { name: 'Make it anyway' }).check()
  await bar.getByTestId('send').click()
  await expect.poll(() => has(lead.web, 'rev-l2')).toBe(true)
  expect(want(await lead.web.call('GET', `/v1/proposals/${p}`), 200, 'proposal.get').proposal.state).toBe('approved')
})

test('pictures of each state @desktop', async ({ page, baton, lead }) => {
  test.skip(!shots, 'only for pictures')
  test.setTimeout(240_000)
  await undoWindow(page, 500)
  const pat = await projectA(lead)
  await agentOn(lead.web, 'PA', 'impl-2', 'box-a', 'implementer')
  const take = async (name: string, within?: string) => {
    for (const [size, width, height] of [['1280', 1280, 800], ['390', 390, 844]] as const) {
      await page.setViewportSize({ width, height })
      if (within) await page.locator(within).first().scrollIntoViewIfNeeded()
      await settled(page)
      await page.screenshot({ path: join(shots!, `${name}-${size}.png`) })
    }
    await page.setViewportSize({ width: 1280, height: 800 })
  }
  for (const theme of ['dark', 'light'] as const) {
    const t = theme === 'dark' ? '' : '-light'
    const name = theme === 'dark' ? 'rev-13' : 'rev-14'
    await as(page, pat, baton)
    await setLook({ ...lead, web: pat }, theme)
    const add = await fillNew(page, name)
    await take(`a-1-admin-form${t}`)
    await add.getByLabel("Agent's handle").fill('rev-l2')
    await press(add, 'Make the agent')
    await underName(add).waitFor()
    await take(`e-name-like${t}`)
    await add.getByLabel("Agent's handle").fill(name)
    await press(add, 'Make the agent')
    await page.getByTestId('enrolment-code').waitFor()
    await take(`a-2-admin-made${t}`)
    await as(page, lead.web, baton)
    await setLook(lead, theme, { page, path: '/' })
    const row = page.locator('[data-source="agent_made"]').filter({ hasText: name })
    await row.waitFor()
    await take(`a-3-operator-check${t}`, '[data-source="agent_made"]')
    await row.getByTestId('needs-made-agent-undo').click()
    await take(`a-4-operator-undo${t}`)
    await page.getByRole('dialog').getByRole('button', { name: `Disable ${name}` }).click()
    await row.waitFor({ state: 'detached' })
  }
  await as(page, pat, baton)
  for (const theme of ['dark', 'light'] as const) {
    await setLook({ ...lead, web: pat }, theme)
    const ask = await askToEnrol(baton, { agent: `new-${theme}`, newAgent: true, host: 'box-c', workspaces: [{ workspace: 'PA', role: 'reviewer' }] })
    const card = await openRequest(page, ask)
    await take(`f-card-approve${theme === 'dark' ? '' : '-light'}`)
    await tickAll(card)
    await page.getByTestId('approve-send-bar').getByTestId('send').click()
    await card.getByTestId('request-waiting').waitFor()
  }
  await fullMonth(pat).catch(() => undefined)
  const add = await fillNew(page, 'rev-15')
  await press(add, 'Make the agent')
  await underName(add).waitFor()
  await take('e-month-full')
  const ask = await askToEnrol(baton, { agent: 'rev-15', newAgent: true, host: 'box-d' })
  await openRequest(page, ask)
  await take('f-card-month-full')
  const like = await askToEnrol(baton, { agent: 'rev-l2', newAgent: true, host: 'box-e' })
  await openRequest(page, like)
  await take('f-card-name-like')
  // lead reads an agent's proposal of a name like another's, and is asked.
  await as(page, lead.web, baton)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  await page.goto(`/p/${await propose(coord.session, 'PA', 'agent.create', { handle: 'rev-l2' })}`)
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  await page.getByTestId('proposal-confirm').waitFor()
  await take('g-proposal-name-like', '[data-testid="proposal-confirm"]')
  // A name taken while pat's card was open.
  await as(page, pat, baton)
  const other = want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'pat' }), 201, 'workspace.create').workspace.key
  const two = await askToEnrol(baton, { agent: 'rev-16', newAgent: true, host: 'box-f', workspaces: [{ workspace: other, role: 'reviewer' }] })
  const card = await openRequest(page, two)
  await tickAll(card)
  want(await make(lead.web, 'rev-16'), 201, 'agent.create')
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await card.getByTestId('request-blocked').waitFor()
  await take('f-card-taken-meanwhile')
})
