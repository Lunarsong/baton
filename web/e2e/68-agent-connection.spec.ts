// The connection an agent works through, on Team (BAT-68): it comes first on
// the agent's opened row, one press gives a permission it lacks, which the
// session it is in can use at once (BAT-D123), and those not in use fold
// into one line.
import AxeBuilder from '@axe-core/playwright'
import { test, expect } from './support/fixtures'
import { agentOn, connectionPath, want } from './support/api'
import { newTicket } from './support/ticket'

test.use({ demo: true })

const note = { name: 'checkout.txt', bytes: Buffer.from('a note'), type: 'text/plain' }

test('of three on one host the one in use comes first; attach, given with one press, works in its session at once', async ({ leadPage: page, lead, isMobile }) => {
  const web = lead.web
  const old = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  const idle = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  const live = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  for (const x of [old, idle]) want(await x.session.call('POST', `/v1/sessions/${x.sessionId}/end`, {}), 200, 'session.end')
  const get = async (id: string) => want(await web.call('GET', connectionPath('impl-1', id)), 200, 'connection.get').connection
  for (const x of [old, idle]) want(await web.call('POST', connectionPath('impl-1', x.connectionId, '/confirm'), { expected_version: (await get(x.connectionId)).version }), 200, 'connection.confirm')
  const ticket = await newTicket(web, 'Checkout page, second pass')
  expect((await live.session.upload(ticket, note)).body.code).toBe('scope_missing')

  await page.goto('/team?ws=PA&open=impl-1')
  const all = page.locator('[data-testid="team-connections"][data-agent="impl-1"]')
  const cards = all.getByTestId('connection')
  const first = cards.first()
  await expect(first).toContainText(`c_…${live.connectionId.slice(-4)}`)
  await expect(first.getByTestId('connection-status')).toHaveText('in use now')
  await expect(first).toContainText('What impl-1 may do in')

  // The other two are one line, which one press opens.
  const fold = all.getByTestId('connections-folded')
  await expect(fold.locator('summary').first()).toContainText('2 more on box-a, not in use')
  await expect(cards.filter({ visible: true })).toHaveCount(1)
  await fold.locator('summary').first().click()
  await expect(cards.filter({ visible: true })).toHaveCount(3)
  await expect(cards.nth(1).getByTestId('connection-status')).toHaveText('not in use')
  await fold.locator('summary').first().click()
  await expect(cards.filter({ visible: true })).toHaveCount(1)

  // A phone's buttons are 44 pixels tall at least, two to a line, and nothing scrolls sideways.
  const attach = first.getByRole('button', { name: /^Attach pictures and files ?, attach ?: allow it on box-a/ })
  if (isMobile) {
    for (const b of await first.getByTestId('connection-give').all()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    const [a, b] = [(await attach.boundingBox())!, (await first.locator('[data-give="decide"]').boundingBox())!]
    expect(a.y).toBe(b.y)
    expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false)
  }

  // Pressed twice in a hurry, it is sent once, and nothing beside it moves.
  const patches: { scopes: string[] }[] = []
  page.on('request', (r) => {
    if (r.method() === 'PATCH') patches.push(r.postDataJSON())
  })
  const beside = first.locator('[data-give="provision"]')
  const before = await beside.boundingBox()
  await attach.dblclick()
  await expect(first.locator('[data-scope="attach"][data-held]')).toBeVisible()
  await expect(page.getByText('impl-1 can use attach on box-a now; Baton tells it with its next reply.')).toBeVisible()
  await expect(page.getByTestId('give-to-others')).toHaveText('Give attach to others…')
  expect(patches.map((p) => p.scopes)).toEqual([['read', 'write', 'attach']])
  expect(await beside.boundingBox()).toEqual(before)
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(first.getByTestId('connection-status')).toHaveText('in use now')

  // The same session, not a new one, can use it; the other two gained nothing.
  const sent = await live.session.upload(ticket, note)
  expect(sent.status, JSON.stringify(sent.body)).toBe(201)
  expect((await get(old.connectionId)).scopes).toEqual(['read', 'write'])
})

test('a stronger permission asks once more, and Cancel gives nothing; axe finds nothing on the row, its details and its fold open', async ({ leadPage: page, lead }) => {
  const web = lead.web
  const idle = await agentOn(web, 'PA', 'impl-1', 'box-b', 'implementer')
  want(await idle.session.call('POST', `/v1/sessions/${idle.sessionId}/end`, {}), 200, 'session.end')
  const at = connectionPath('impl-1', idle.connectionId)
  want(await web.call('POST', `${at}/confirm`, { expected_version: want(await web.call('GET', at), 200, 'connection.get').connection.version }), 200, 'connection.confirm')
  const live = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  const scopes = async () => want(await web.call('GET', connectionPath('impl-1', live.connectionId)), 200, 'connection.get').connection.scopes

  await page.goto('/team?ws=PA&open=impl-1')
  const card = page.locator('[data-testid="connection"][data-host="box-a"]')
  const decide = card.getByRole('button', { name: /^Answer decisions… ?, decide ?: allow it on box-a/ })
  await decide.click()
  const dialog = page.getByRole('dialog', { name: 'Permissions of box-a' })
  await expect(dialog.getByTestId('permission-confirm')).toContainText('decide: impl-1 may answer the decisions its roles cover.')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  expect(await scopes()).toEqual(['read', 'write'])

  await decide.click()
  // Past the time in which a second tap would give nothing.
  await page.waitForTimeout(600)
  await dialog.getByRole('button', { name: 'Give this permission' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(card.locator('[data-scope="decide"][data-held]')).toBeVisible()
  expect(await scopes()).toEqual(['decide', 'read', 'write'])

  await card.getByRole('button', { name: 'Details', exact: true }).click()
  await expect(card.getByTestId('live-session')).toHaveCount(1)
  await expect(card.getByRole('button', { name: 'Edit permissions of box-a' })).toBeVisible()
  await page.getByTestId('connections-folded').locator('summary').first().click()
  await expect(page.locator('[data-testid="connection"][data-host="box-b"]')).toBeVisible()
  const r = await new AxeBuilder({ page }).analyze()
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
})

test('a stronger permission refused because another admin changed the connection meanwhile is given by the next press', async ({ leadPage: page, lead }) => {
  const web = lead.web
  const live = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const at = connectionPath('impl-1', live.connectionId)
  const row = async () => want(await web.call('GET', at), 200, 'connection.get').connection
  await page.goto('/team?ws=PA&open=impl-1')
  const card = page.locator('[data-testid="connection"][data-host="box-a"]')
  const dialog = page.getByRole('dialog', { name: 'Permissions of box-a' })
  await expect(card.locator('[data-give="propose"]')).toBeVisible()

  // Write is taken away: the first press is refused and gives nothing back,
  // and the next, in the same dialog, goes by what the connection holds now.
  want(await web.call('PATCH', at, { expected_version: (await row()).version, scopes: ['read', 'decide'] }), 200, 'connection.update')
  await card.locator('[data-give="propose"]').click()
  await page.waitForTimeout(600)
  await dialog.getByRole('button', { name: 'Give this permission' }).click()
  await expect(dialog.getByRole('alert')).toContainText('box-a changed since you loaded it')
  await expect(dialog.getByRole('alert')).toContainText('Nothing was given. Press again to give it.')
  await expect(card.locator('[data-give="write"]')).toBeVisible()
  expect((await row()).scopes).toEqual(['decide', 'read'])
  await dialog.getByRole('button', { name: 'Give this permission' }).click()
  await expect(dialog).toHaveCount(0)
  expect((await row()).scopes).toEqual(['decide', 'propose', 'read'])
})
