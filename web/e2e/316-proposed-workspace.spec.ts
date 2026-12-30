// Playwright spec 316-proposed-workspace (BAT-4): coord-1, an agent,
// proposes workspaces and names lead, who runs the server, as admin. lead
// approves one on its page, which says it is made though its members can't
// be read, and its next step opens Add agent for coord-1 in it. Among several approved together, one whose key is used can't be
// approved, says why, and its Deny has the reason ready; one whose key is
// taken while its page is open is refused, and says so. Once the person
// named no longer runs the server, the page says that no one can approve
// it. A proposal that says so lets coord-1 in with the one approval
// (BAT-D133): its card names the role and what coord-1 can do there, and once
// its connection has changed it can't be approved. With SHOTS_BAT4 set to a
// folder, the last test pictures each.
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type BearerClient, type WebClient } from './support/api'
import { proposal, propose } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { setLook } from './support/ticket'

const shots = process.env.SHOTS_BAT4
const WHY = 'The port needs its own board: 14 tickets, two agents.'

/** coord-1, in PA, and SHOP, a workspace it does not see. */
async function world(web: WebClient): Promise<BearerClient> {
  want(await web.call('POST', '/v1/workspaces', { key: 'SHOP', name: 'Shop front', admin: 'lead' }), 201, 'workspace.create')
  return (await agentOn(web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])).session
}
const space = (c: BearerClient, key: string, name: string, admin = 'lead') => propose(c, 'PA', 'workspace.create', { key, name, admin }, {}, WHY)

/** The same, coord-1 joining it as implementer. */
const joined = (c: BearerClient, key: string, name: string) => propose(c, 'PA', 'workspace.create', { key, name, admin: 'lead', join: { roles: ['implementer'] } }, {}, WHY)

const membersOf = (ws: string) => new RegExp(`/v1/workspaces/${ws}/members(\\?|$)`)

/** Makes or unmakes a person one who runs the server. */
async function runs(web: WebClient, handle: string, operator: boolean) {
  const { person } = want(await web.call('GET', `/v1/people/${handle}`), 200, 'person.get')
  want(await web.call('PATCH', `/v1/people/${handle}`, { expected_version: person.version, operator }), 200, 'person.update')
}

test('a proposed workspace is approved on its page, and its proposer is added from there', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await world(lead.web)
  const key = await space(coord, 'PORT', 'The port')
  await page.goto(`/p/${key}`)
  await expect(page.getByTestId('proposal-what')).toHaveText('Create the workspace PORT, The port')
  await expect(page.getByTestId('proposal-workspace')).toContainText('lead (you)')
  await expect(page.getByTestId('proposal-looks-like')).toHaveCount(0)
  // Its members can't be read at first: that it is made does not wait for them.
  await page.route(membersOf('PORT'), (route) => route.abort())
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  const made = page.getByTestId('workspace-made')
  await expect(made).toHaveText('PORT is made.')
  const unread = page.getByTestId('error-state')
  await expect(unread).toContainText('Could not check whether coord-1 is in PORT.')
  await page.unroute(membersOf('PORT'))
  await unread.getByTestId('try-again').click()
  await expect(made).toContainText('PORT is made. coord-1 isn’t in it.')
  await expect(unread).toHaveCount(0)
  await made.getByRole('button', { name: 'Add coord-1 to PORT…' }).click()
  const dialog = page.getByTestId('add-agent')
  await expect(dialog.getByRole('heading', { name: 'Add coord-1 to The port' })).toBeVisible()
  await dialog.getByTestId('add-agent-add').click()
  await dialog.getByRole('button', { name: 'Give these permissions' }).click()
  await expect(made).toContainText('PORT is made. coord-1 is in it.')
  await expect(made.getByRole('button')).toHaveCount(0)
})

test('among several approved together, a used key is not, and says so', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await world(lead.web)
  const [used, like] = [await space(coord, 'SHOP', 'Second shop'), await space(coord, 'SH0P', 'Third shop')]
  await page.goto('/decide?tab=approve')
  // One that names someone else is not lead's to approve, so it is not among them.
  await humanOn(lead.web, 'PA', 'ops', 'member')
  await runs(lead.web, 'ops', true)
  const others = await space(coord, 'QUAY', 'The quay', 'ops')
  await page.reload()
  await expect(page.locator('[data-testid="approve-row"][data-kind="proposal"]')).toHaveCount(2)
  await expect(page.locator(`[data-testid="approve-row"][data-id="${others}"]`)).toHaveCount(0)
  await page.getByTestId('approve-batch-toggle').click()
  const card = (k: string) => page.locator(`[data-testid="proposal-card"][data-key="${k}"]`)
  await expect(card(used).getByTestId('proposal-key-used')).toContainText('Another workspace has the key SHOP')
  await expect(card(used).getByTestId('choose-approve')).toBeDisabled()
  await expect(card(like).getByTestId('proposal-looks-like')).toContainText('Looks like SHOP, Shop front.')
  await card(like).getByTestId('choose-approve').click()
  await card(used).getByTestId('choose-deny').click()
  await expect(card(used).getByTestId('deny-reason')).toHaveValue('The key SHOP is already used. Propose it again with another key.')
  await page.getByTestId('approve-batch-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('approve-batch-summary')).toHaveText('2 items done.', { timeout: 15_000 })
  await expect(card(like).getByTestId('workspace-made')).toContainText('SH0P is made. coord-1 isn’t in it.')
  expect((await proposal(coord, used)).state).toBe('denied')
})

test('a key taken after the page was read: the approval is refused, and the page says why', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await world(lead.web)
  const key = await space(coord, 'PORT', 'The port')
  await page.goto(`/p/${key}`)
  await expect(page.getByTestId('proposal-workspace')).toContainText('Its tickets will be PORT-1')
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PORT', name: 'Another port', admin: 'lead' }), 201, 'workspace.create')
  const send = page.getByTestId('proposal-send-bar').getByTestId('send')
  await send.click()
  await expect(page.getByTestId('proposal-key-used')).toContainText('Another workspace has the key PORT')
  await expect(send).toBeDisabled()
  expect((await proposal(coord, key)).state).toBe('pending')
})

test('once the person named no longer runs the server, the page says no one can approve it', async ({ leadPage: page, lead }) => {
  const coord = await world(lead.web)
  await humanOn(lead.web, 'PA', 'ops', 'member')
  await runs(lead.web, 'ops', true)
  const key = await space(coord, 'PORT', 'The port', 'ops')
  await page.goto(`/p/${key}`)
  await expect(page.getByTestId('proposal-cannot-approve')).toHaveText('Only ops can approve it, because coord-1 named them as the workspace’s admin. You can deny it.')
  await expect(page.getByTestId('proposal-workspace')).not.toContainText('(you)')
  await runs(lead.web, 'ops', false)
  await page.reload()
  await expect(page.getByTestId('proposal-cannot-approve')).toContainText('no longer runs this server or has left PA, so no one can approve it. Deny it, and coord-1 can propose it again')
  // Scrolled to its end, the reason and its count clear the Send bar.
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  const count = page.getByText(/ of 300 characters/)
  await expect.poll(async () => (await count.boundingBox())!.y + (await count.boundingBox())!.height <= (await page.getByTestId('proposal-send-bar').boundingBox())!.y + 1).toBe(true)
  await expect(page.getByTestId('deny-reason')).toHaveValue('ops no longer runs this server or has left PA. Propose it again, naming someone in PA who runs it.')
  expect((await proposal(coord, key)).approver_gone).toBe(true)
})

test('a workspace its proposer joins: the card says as what and what it can do, and one approval does both @webkit', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await world(lead.web)
  const key = await joined(coord, 'PORT', 'The port')
  await page.goto(`/p/${key}`)
  const joins = page.getByTestId('proposal-joins')
  await expect(joins).toHaveText('Joinscoord-1, as implementerIt can read, write and propose there, and is not an admin')
  await expect(page.getByTestId('proposal-workspace')).not.toContainText('is not a member of it')
  expect((await new AxeBuilder({ page }).include('[data-testid="proposal-workspace"]').analyze()).violations).toEqual([])
  await setLook(lead, 'dark', { page, path: `/p/${key}` })
  await expect(joins).toBeVisible()
  expect((await new AxeBuilder({ page }).include('[data-testid="proposal-workspace"]').analyze()).violations).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  const made = page.getByTestId('workspace-made')
  await expect(made).toHaveText('PORT is made. coord-1 is in it.')
  await expect(made.getByRole('button')).toHaveCount(0)
  await expect(joins).toHaveCount(0)
  const { members } = want(await lead.web.call('GET', '/v1/workspaces/PORT/members'), 200, 'member.list')
  expect(members.map((m: { handle: string; access: string; roles: string[] }) => [m.handle, m.access, m.roles.join()])).toContainEqual(['coord-1', 'agent', 'implementer'])
})

test('once its connection has changed, a workspace its proposer joins can’t be approved, and says why @webkit', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await world(lead.web)
  const key = await joined(coord, 'PORT', 'The port')
  await page.goto(`/p/${key}`)
  await expect(page.getByTestId('proposal-joins')).toContainText('It can read, write and propose there')
  const listed = want(await lead.web.call('GET', '/v1/connections'), 200, 'connection.list')
  const own = listed.connections.find((c: { agent: string }) => c.agent === 'coord-1')!
  want(await lead.web.call('PATCH', `/v1/agents/coord-1/connections/${own.id}`, { expected_version: own.version, scopes: ['read', 'write', 'propose', 'decide'], confirm: ['decide', 'propose'] }), 200, 'connection.update')
  const send = page.getByTestId('proposal-send-bar').getByTestId('send')
  await send.click()
  await expect(page.getByTestId('proposal-join-changed')).toContainText('coord-1’s connection has changed.')
  await expect(send).toBeDisabled()
  await page.getByTestId('proposal-send-bar').getByRole('button', { name: 'Deny…' }).click()
  await expect(page.getByTestId('deny-reason')).toHaveValue('Your connection has changed or ended since you proposed this. Propose it again.')
  want(await lead.web.call('GET', '/v1/workspaces/PORT'), 404, 'workspace.get')
})

test('pictures', async ({ leadPage: page, lead }) => {
  test.skip(!shots, 'only when pictures are asked for')
  test.setTimeout(180_000)
  await undoWindow(page, 0)
  const size = test.info().project.name === 'phone' ? '390' : '1280'
  const coord = await world(lead.web)
  const [plain, like, used] = [await space(coord, 'PORT', 'The port'), await space(coord, 'SH0P', 'Third shop'), await space(coord, 'SHOP', 'Second shop')]
  await humanOn(lead.web, 'PA', 'ops', 'member')
  await runs(lead.web, 'ops', true)
  const other = (await agentOn(lead.web, 'PA', 'coord-2', 'box-m', 'coordinator', ['read', 'write', 'propose'])).session
  const gone = await space(other, 'QUAY', 'The quay', 'ops')
  const shoot = async (p: Page, name: string) => {
    await p.evaluate(() => document.fonts.ready)
    // As tall as the page, so that the Send bar and + lie over nothing.
    const was = p.viewportSize()!
    for (let i = 0; i < 2; i++) await p.setViewportSize({ width: was.width, height: Math.max(was.height, await p.evaluate(() => document.documentElement.scrollHeight)) })
    await p.screenshot({ path: join(shots!, `${name}-${size}.png`) })
    await p.setViewportSize(was)
  }
  const look = size === '390' ? 'dark' : 'light'
  await setLook(lead, look, { page, path: `/p/${gone}` })
  await expect(page.getByTestId('proposal-cannot-approve')).toContainText('Only ops can approve it')
  await shoot(page, `page-other-${look}`)
  await runs(lead.web, 'ops', false)
  for (const theme of ['light', 'dark'] as const) {
    await setLook(lead, theme, { page, path: '/' })
    await expect(page.getByText('Create the workspace PORT').first()).toBeVisible()
    await shoot(page, `dashboard-${theme}`)
    await page.goto('/decide?tab=approve')
    await page.getByTestId('approve-batch-toggle').click()
    await expect(page.getByTestId('proposal-workspace')).toHaveCount(3)
    await shoot(page, `together-${theme}`)
    for (const [name, key] of [['page', plain], ['page-like', like], ['page-used', used], ['page-gone', gone]]) {
      await page.goto(`/p/${key}`)
      await expect(page.getByTestId('proposal-workspace')).toBeVisible()
      await shoot(page, `${name}-${theme}`)
    }
  }
  // One whose proposer joins it, before and after: another agent's, as each may have three open in a day.
  const third = (await agentOn(lead.web, 'PA', 'coord-3', 'box-n', 'coordinator', ['read', 'write', 'propose'])).session
  for (const [theme, ws, name] of [['light', 'DOCK', 'The dock'], ['dark', 'PIER', 'The pier']] as const) {
    const k = await joined(third, ws, name)
    await setLook(lead, theme, { page, path: `/p/${k}` })
    await expect(page.getByTestId('proposal-joins')).toBeVisible()
    await shoot(page, `join-${theme}`)
    await page.getByTestId('proposal-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('workspace-made')).toContainText('coord-3 is in it.')
    await shoot(page, `joined-${theme}`)
  }
  // One whose connection holds every permission: what a person weighs comes first.
  const far = (await agentOn(lead.web, 'PA', 'coord-4', 'box-q', 'coordinator', ['read', 'write', 'attach', 'propose', 'decide', 'provision', 'arcs_propose', 'arcs', 'arcs_approve'])).session
  const all = await joined(far, 'MOLE', 'The mole')
  for (const theme of ['light', 'dark'] as const) {
    await setLook(lead, theme, { page, path: `/p/${all}` })
    await expect(page.getByTestId('proposal-joins-powers')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await shoot(page, `join-all-${theme}`)
  }
  for (const [theme, key] of [['dark', plain], ['light', like]] as const) {
    await setLook(lead, theme, { page, path: `/p/${key}` })
    await page.route(membersOf('.*'), (route) => route.abort())
    await page.getByTestId('proposal-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('error-state')).toBeVisible()
    await shoot(page, `made-unread-${theme}`)
    await page.unroute(membersOf('.*'))
    await page.getByTestId('try-again').click()
    await expect(page.getByTestId('workspace-add-agent')).toBeVisible()
    await shoot(page, `made-${theme}`)
    await page.getByTestId('workspace-add-agent').click()
    await expect(page.getByTestId('add-agent')).toContainText('coord-1')
    await shoot(page, `add-${theme}`)
  }
})
