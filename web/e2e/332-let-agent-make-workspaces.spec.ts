// Playwright spec 332-let-agent-make-workspaces (BAT-4, BAT-D134 A): in
// Server admin, lead lets coord-1 make workspaces: which agent, how many,
// until when, and what it can do in each one it joins. coord-1 makes one,
// which shows in lead's Check and on the list, and lead ends it from either.
// What coord-1's connection may do changes while the form is open: the
// answer keeps what was filled in and says what changed. Someone who runs
// the server but is in no workspace can do the same; someone who doesn't run
// it sees none of it. With SHOTS_LET set to a folder, the last test pictures
// each state.
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, connectionPath, humanOn, want, type AgentSession, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { settled } from './support/settled'
import { scrollsSideways, setLook } from './support/ticket'

const shots = process.env.SHOTS_LET
const PHONE = { width: 390, height: 844 }

const coord = (web: WebClient, handle = 'coord-1', host = 'box-k') => agentOn(web, 'PA', handle, host, 'coordinator', ['read', 'write', 'propose', 'provision'])

/** The one live grant's id, or the newest's. */
const grants = async (web: WebClient) => want(await web.call('GET', '/v1/workspace-grants'), 200, 'workspace_grant.list').grants
const make = (a: AgentSession, grant: string, key: string, name: string) => a.session.call('POST', '/v1/provision/workspaces', { grant, key, name, idempotency_key: `make:${key}` })

/** Lets the agent make workspaces, through the API. */
async function let_(web: WebClient, a: AgentSession, max_count: number, more: object = {}): Promise<string> {
  return want(await web.call('POST', '/v1/workspace-grants', { connection: a.connectionId, max_count, expires_in_days: 7, ...more }), 201, 'workspace_grant.create').grant.id
}

/** A person who runs the server and is in no workspace. */
async function runsOnly(web: WebClient, handle: string): Promise<WebClient> {
  const c = await humanOn(web, 'PA', handle, 'member')
  const { person } = want(await web.call('GET', `/v1/people/${handle}`), 200, 'person.get')
  want(await web.call('PATCH', `/v1/people/${handle}`, { expected_version: person.version, operator: true }), 200, 'person.update')
  const { member } = want(await web.call('GET', `/v1/workspaces/PA/members/${handle}`), 200, 'member.get')
  want(await web.call('POST', `/v1/workspaces/PA/members/${handle}/remove`, { expected_version: member.version }), 200, 'member.remove')
  return c
}

/** What is smaller than a finger's 44 pixels within the part, in a line of text aside. */
const small = (page: Page, within: string) =>
  page.locator(within).evaluate((el) =>
    Array.from(el.querySelectorAll<HTMLElement>('button, select, input:not([type=checkbox]), label:has(input[type=checkbox]), li a')).filter((x) => x.getClientRects().length && x.getBoundingClientRect().height < 43.5).map((x) => `${x.textContent || x.tagName} ${x.getBoundingClientRect().height}`),
  )

/** Changes what an agent's connection may do, as someone else does meanwhile. */
async function mayDo(web: WebClient, a: AgentSession, scopes: string[], confirm: string[] = []) {
  const { connections } = want(await web.call('GET', '/v1/connections?limit=200'), 200, 'connection.list')
  const { version } = connections.find((c: { id: string }) => c.id === a.connectionId)
  want(await web.call('PATCH', connectionPath(a.handle, a.connectionId), { expected_version: version, scopes, ...(confirm.length ? { confirm } : {}) }), 200, 'connection.update')
}

const form = (page: Page) => page.getByTestId('let-agent-form')
const open = async (page: Page) => {
  await page.getByRole('button', { name: 'Allow an agent…' }).click()
  await expect(form(page)).toBeVisible()
}
const axe = async (page: Page, within: string) => {
  await settled(page)
  expect((await new AxeBuilder({ page }).include(within).analyze()).violations).toEqual([])
}
/** The words of the part, none of which is one a person has to learn first. */
const plain = async (page: Page, within: string) => expect(await page.locator(within).innerText()).not.toMatch(/grant|scope|provision/i)

test('a person lets an agent make workspaces, sees each one, and ends it from the list or from Check @webkit', async ({ leadPage: page, lead }) => {
  const agent = await coord(lead.web)
  await page.goto('/admin#workspaces')
  await expect(page.getByTestId('agent-workspaces')).toContainText('No agent may make workspaces')
  await open(page)
  // The only agent that can be chosen is; how many and until when have an answer; it joins none until told to.
  await expect(form(page).getByLabel('Agent and its computer').locator('option:checked')).toHaveText('coord-1 on box-k')
  await expect(form(page).getByLabel('How many')).toHaveValue('1')
  await expect(form(page).getByLabel('Until')).toHaveValue('7')
  await expect(form(page)).toContainText('You are the admin of each one. coord-1 never is.')
  await expect(form(page).getByTestId('let-agent-can')).toHaveCount(0)
  await form(page).getByLabel('How many').selectOption('3')
  await form(page).getByLabel('Their keys start with').fill('x')
  await form(page).getByRole('checkbox', { name: 'coord-1 joins each one as an ordinary member' }).check()
  // It starts with the role a new workspace's agents start with, in sight.
  await expect(form(page).getByLabel('Its roles there')).toHaveValue('implementer')
  // What it can do there, the far-reaching first.
  await expect(form(page).getByTestId('let-agent-can')).toHaveText(/^It can add connections and agents where an admin allows it there\. It can also read, write and propose there, and is not an admin\.$/)
  await plain(page, '[data-testid="let-agent-dialog"]')
  await axe(page, '[data-testid="let-agent-dialog"]')
  await form(page).getByLabel('Its roles there').fill('')
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  await expect(form(page).getByLabel('Its roles there')).toHaveAccessibleDescription(/Write a role/)
  await form(page).getByLabel('Its roles there').fill('implementer')
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  await expect(form(page)).toHaveCount(0)

  const row = page.getByTestId('agent-allowed')
  await expect(row).toContainText('coord-1 on box-k may make 3 workspaces')
  await expect(row).toContainText('keys starting X')
  await expect(row).toContainText('made none yet')
  const [grant] = await grants(lead.web)
  expect(grant).toMatchObject({ giver: 'lead', max_count: 3, key_prefix: 'X', join_roles: ['implementer'], state: 'live' })
  expect([...grant.join_scopes].sort()).toEqual(['propose', 'provision', 'read', 'write'])

  // coord-1 makes one. It is on the list, and in Check.
  want(await make(agent, grant.id, 'XA', 'Project A2'), 201, 'provision.workspace_create')
  await page.reload()
  await expect(row).toContainText('may make 2 more of 3')
  await expect(row.getByRole('link', { name: 'XA' })).toHaveAttribute('href', '/w/XA/board')
  await plain(page, '[data-testid="agent-workspaces"]')
  await axe(page, '[data-testid="agent-workspaces"]')

  // The question can be left; ended, what it made stays.
  await row.getByRole('button', { name: 'Stop…' }).click()
  const ask = page.getByTestId('end-allowed')
  await expect(ask).toContainText('XA stays, and you are its admin.')
  await ask.getByRole('button', { name: 'Cancel' }).click()
  expect((await grants(lead.web))[0].state).toBe('live')

  await page.goto('/')
  const check = page.locator('[data-source="workspace_made"]')
  await expect(check).toContainText('coord-1 made the workspace XA, Project A2, as you allowed (1 of 3)')
  await plain(page, '[data-source="workspace_made"]')
  await expect(check.getByRole('link', { name: 'Open XA' })).toHaveAttribute('href', '/w/XA')
  await axe(page, '[data-source="workspace_made"]')
  await check.getByRole('button', { name: 'Stop it making more…' }).press('Enter')
  await expect(ask).toBeVisible()
  await ask.getByRole('button', { name: 'Stop now' }).press('Enter')
  await expect(ask).toHaveCount(0)
  // Over, it has nothing left to end, and its workspace is still a press away.
  await expect(check.getByRole('button')).toHaveCount(0)
  await expect(check.getByRole('link')).toHaveAttribute('href', '/w/XA')
  expect((await make(agent, grant.id, 'XB', 'Project B2')).status).not.toBe(201)

  await page.goto('/admin#workspaces')
  await expect(row).toContainText('coord-1 on box-k made 1 of 3 workspaces')
  await expect(row).toContainText('You stopped it on')
  await expect(row.getByRole('button')).toHaveCount(0)
})

test('an agent whose connection changed while the form was open is not let: the form keeps what it held and says what changed', async ({ leadPage: page, lead }) => {
  const one = await coord(lead.web)
  await coord(lead.web, 'coord-2', 'box-m')
  await page.goto('/admin')
  await open(page)
  // Of two, none is chosen for the person.
  await expect(form(page).getByLabel('Agent and its computer')).toHaveValue('')
  await form(page).getByLabel('Agent and its computer').selectOption({ label: 'coord-1 on box-k' })
  await form(page).getByLabel('How many').selectOption('2')
  await form(page).getByRole('checkbox').check()
  await form(page).getByLabel('Its roles there').fill('admin')
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  await expect(form(page)).toContainText('It can’t be an admin, owner, coordinator or operator there.')
  await form(page).getByLabel('Its roles there').fill('implementer')
  await mayDo(lead.web, one, ['read', 'propose', 'provision', 'decide'], ['decide'])
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  const said = form(page).getByTestId('let-agent-changed')
  await expect(said).toContainText('What coord-1 on box-k can do has changed since you opened this: it can now answer the decisions its roles cover, and it can no longer write and claim tickets.')
  await expect(form(page).getByTestId('let-agent-can')).toContainText('answer the decisions its roles cover there')
  await expect(form(page).getByLabel('How many')).toHaveValue('2')
  await expect(form(page).getByLabel('Its roles there')).toHaveValue('implementer')
  expect(await grants(lead.web)).toEqual([])
  // Let meanwhile by someone else, it can't be chosen again; the other can.
  await let_(lead.web, one, 1)
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  await expect(said).toContainText('coord-1 on box-k has been allowed to make workspaces since you opened this.')
  await plain(page, '[data-testid="let-agent-dialog"]')
  // Leaving asks, as it holds an answer; staying keeps it.
  await page.keyboard.press('Escape')
  await expect(page.getByText('Discard your text?').filter({ visible: true })).toBeVisible()
  await page.getByRole('button', { name: 'Keep editing' }).click()
  await form(page).getByLabel('Agent and its computer').selectOption({ label: 'coord-2 on box-m' })
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  await expect(page.getByTestId('agent-allowed').filter({ hasText: 'coord-2 on box-m may make 2 workspaces' })).toBeVisible()
  expect((await grants(lead.web)).map((g: { agent: string }) => g.agent).sort()).toEqual(['coord-1', 'coord-2'])
})

test('someone who runs the server and is in no workspace lets and ends too; someone who doesn’t run it sees none of it', async ({ page, context, lead, baton }) => {
  const agent = await coord(lead.web)
  await let_(lead.web, agent, 1)
  want(await make(agent, (await grants(lead.web))[0].id, 'XA', 'Project A2'), 201, 'provision.workspace_create')
  await coord(lead.web, 'coord-2', 'box-m')
  const ops = await runsOnly(lead.web, 'ops')
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  await context.addCookies([ops.browserCookie(baton.url)])
  await page.goto('/admin')
  // Whose they are is said, as they are not the reader's.
  await expect(page.getByTestId('agent-allowed')).toContainText('allowed by lead, the admin of each')
  await open(page)
  await form(page).getByLabel('Agent and its computer').selectOption({ label: 'coord-2 on box-m' })
  await form(page).getByLabel('How many').selectOption('2')
  await page.getByRole('button', { name: 'Allow', exact: true }).press('Enter')
  const mine = page.getByTestId('agent-allowed').filter({ hasText: 'coord-2 on box-m' })
  await expect(mine).toContainText('it can’t enter what it makes until someone adds it')
  await mine.getByRole('button', { name: 'Stop…' }).press('Enter')
  await page.getByTestId('end-allowed').getByRole('button', { name: 'Stop now' }).press('Enter')
  await expect(mine).toContainText('You stopped it on')
  await expect(mine).toBeFocused()
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/admin')
  await expect(page.getByText('Only operators manage the server.')).toBeVisible()
  await expect(page.getByTestId('agent-workspaces')).toHaveCount(0)
})

test('on a phone every part has room for a finger, and nothing scrolls sideways', async ({ leadPage: page, lead }) => {
  await page.setViewportSize(PHONE)
  const agent = await coord(lead.web, 'coordinator-of-refunds-and-pay-1', 'box-with-a-name-as-long-as-a-name-can-be')
  const id = await let_(lead.web, agent, 3, { join: { roles: ['implementer'] } })
  want(await make(agent, id, 'XA', 'Project A2'), 201, 'provision.workspace_create')
  await coord(lead.web, 'coord-2', 'box-m')
  await page.goto('/admin')
  const section = page.getByTestId('agent-workspaces')
  await expect(section).toContainText('may make 2 more of 3')
  expect(await small(page, '[data-testid="agent-workspaces"]')).toEqual([])
  expect(await scrollsSideways(page)).toBe(false)
  await axe(page, '[data-testid="agent-workspaces"]')
  await open(page)
  await form(page).getByRole('checkbox').check()
  expect(await small(page, '[data-testid="let-agent-dialog"]')).toEqual([])
  expect(await scrollsSideways(page)).toBe(false)
  await axe(page, '[data-testid="let-agent-dialog"]')
  await setLook(lead, 'dark', { page, path: '/admin' })
  await expect(section).toContainText('may make 2 more of 3')
  await axe(page, '[data-testid="agent-workspaces"]')
  await open(page)
  await form(page).getByRole('checkbox').check()
  await axe(page, '[data-testid="let-agent-dialog"]')
})

test('pictures of each state', async ({ leadPage: page, lead }) => {
  test.skip(!shots, 'only when pictures are asked for')
  test.setTimeout(150_000)
  const take = async (name: string, within?: string) => {
    for (const [size, width, height] of [['1280', 1280, 900], ['390', 390, 844]] as const) {
      await page.setViewportSize({ width, height })
      if (within) await page.locator(within).first().scrollIntoViewIfNeeded()
      await settled(page)
      await page.screenshot({ path: join(shots!, `${name}-${size}.png`) })
    }
  }
  const list = '[data-testid="agent-workspaces"]'
  const to = async (theme: 'light' | 'dark', path = '/admin') => {
    await setLook(lead, theme, { page, path })
    await page.locator('#agent-workspaces, [data-source="workspace_made"]').first().waitFor()
    await page.evaluate(() => document.querySelector('#agent-workspaces')?.scrollIntoView({ block: 'start' }))
  }
  await to('light')
  await page.getByText('No agent may make workspaces').waitFor()
  await take('a-none', list)
  await page.getByRole('button', { name: 'Allow an agent…' }).click()
  await take('b-no-agent')
  const one = await coord(lead.web)
  await agentOn(lead.web, 'PA', 'coord-3', 'box-p', 'coordinator', ['read', 'write', 'propose', 'provision', 'decide', 'arcs_approve'])
  await let_(lead.web, await coord(lead.web, 'coordinator-of-refunds-and-pay-1', 'box-with-a-name-as-long-as-a-name-can-be'), 5, { key_prefix: 'PAY' })
  for (const theme of ['light', 'dark'] as const) {
    await to(theme)
    await open(page)
    await take(`c-form-${theme}`)
    await form(page).getByLabel('Agent and its computer').selectOption({ label: 'coord-3 on box-p' })
    await form(page).getByLabel('How many').selectOption('3')
    await form(page).getByLabel('Their keys start with').fill('X')
    await form(page).getByRole('checkbox').check()
    await take(`d-form-joins-${theme}`)
    await form(page).getByLabel('Its roles there').fill('')
    await page.getByRole('button', { name: 'Allow', exact: true }).click()
    await take(`d-form-no-role-${theme}`)
    await form(page).getByLabel('Its roles there').fill('implementer')
    await form(page).getByTestId('let-agent-can').scrollIntoViewIfNeeded()
    await take(`d-form-joins-end-${theme}`)
  }
  await form(page).getByLabel('Agent and its computer').selectOption({ label: 'coord-1 on box-k' })
  await mayDo(lead.web, one, ['read', 'propose', 'provision', 'decide'], ['decide'])
  await page.getByRole('button', { name: 'Allow', exact: true }).click()
  await form(page).getByTestId('let-agent-changed').waitFor()
  await take('e-changed')
  const maker = await coord(lead.web, 'coord-2', 'box-m')
  const id = await let_(lead.web, maker, 3, { join: { roles: ['implementer'] } })
  want(await make(maker, id, 'XA', 'Project A2'), 201, 'provision.workspace_create')
  want(await make(maker, id, 'YB', 'Project B2'), 201, 'provision.workspace_create')
  // One whose connection changed since, one ended, one used up, one of an agent disabled since.
  const [four, five, six] = [await coord(lead.web, 'coord-4', 'box-q'), await coord(lead.web, 'coord-5', 'box-r'), await coord(lead.web, 'coord-6', 'box-s')]
  await let_(lead.web, four, 2, { join: { roles: ['implementer'] } })
  await mayDo(lead.web, four, ['read', 'provision'])
  const gone = await let_(lead.web, five, 1)
  want(await make(five, gone, 'ZC', 'Project C2'), 201, 'provision.workspace_create')
  want(await lead.web.call('POST', `/v1/workspace-grants/${await let_(lead.web, six, 2)}/end`, {}), 200, 'workspace_grant.end')
  for (const theme of ['light', 'dark'] as const) {
    await to(theme)
    await page.getByTestId('agent-allowed').filter({ hasText: 'YB' }).waitFor()
    await page.evaluate(() => document.querySelector('#agent-workspaces')?.scrollIntoView({ block: 'start' }))
    await take(`f-list-${theme}`)
  }
  await page.setViewportSize(PHONE)
  await page.locator('[data-state="used_up"]').scrollIntoViewIfNeeded()
  await page.screenshot({ path: join(shots!, 'f-list-end-dark-390.png') })
  await page.getByTestId('agent-allowed').filter({ hasText: 'YB' }).getByRole('button').click()
  await take('g-end')
  for (const theme of ['light', 'dark'] as const) {
    await to(theme, '/')
    await take(`h-check-${theme}`, '[data-source="workspace_made"]')
  }
  // Many that are over: five, and the rest on request.
  for (let n = 0; n < 7; n++) want(await lead.web.call('POST', `/v1/workspace-grants/${await let_(lead.web, six, 1)}/end`, {}), 200, 'workspace_grant.end')
  await to('light')
  const more = page.getByRole('button', { name: 'Show 4 more that are over' })
  await more.scrollIntoViewIfNeeded()
  await take('i-many', '[data-testid="agent-workspaces"] > button')
  await more.click()
  await expect(page.locator('[data-testid="agent-allowed"]:not([data-state="live"])')).toHaveCount(9)
})
