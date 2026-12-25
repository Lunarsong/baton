// Playwright test 42 (slice 2b follow-up plan, sections 6 and 7; ruling
// R53): a new connection asks to be let in, and a human approves it on the
// web. The device's link opened signed out keeps its code through signing
// in; the prefilled code needs a tick rather than retyping; the card shows
// every field asked for, decide unticked; Approve goes through the Send
// bar with its undo; then the page waits for the device, and says when it
// collected its token. The facts are the server's: nothing exists before
// the approval, the device's poll and pickup, the connection's scopes as
// narrowed, the request code spent.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { connectionPath, want } from './support/api'
import { askToEnrol, NEW_ADDRESS, pickup, pollStatus, request, startOn } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, scrollsSideways, setLook } from './support/ticket'
import { reviewByOther } from './support/workflow'

test('the device link, opened signed out, keeps its code through sign-in; approving with the tick lets the device in', async ({ page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_500)
  const ask = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, scopes: ['read', 'write', 'decide'], note: 'Coordinator for Project A.' })
  // Nothing exists until a human approves: no agent, member or connection.
  expect((await lead.web.call('GET', '/v1/agents/coord-1')).status).toBe(404)
  expect(want(await pollStatus(baton, ask), 200, 'enrolment.status').state).toBe('pending')
  // The device polls once per interval (5 s), as baton enroll --request does.
  const polledAt = Date.now()

  // The link, opened signed out: sign-in, then back on /approve with the code.
  const link = new URL(ask.uriComplete)
  expect(link.pathname).toBe('/approve')
  await page.goto(link.pathname + link.search)
  await expect(page).toHaveURL(/\/login\?next=/)
  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Password').fill(lead.password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(new RegExp(`/approve\\?code=${ask.userCode}$`))

  const card = page.getByTestId('request-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  await expect(card.getByTestId('fact-agent')).toContainText('coord-1 (new)')
  await expect(card.getByTestId('fact-label')).toContainText('box-k')
  await expect(card.getByTestId('fact-workspaces')).toHaveText('PA as coordinator')
  await expect(card.getByTestId('fact-scopes')).toHaveText('read, write, decide')
  await expect(card.getByTestId('request-note')).toHaveText('Coordinator for Project A.')
  await expect(card.getByTestId('card-code-shown')).toContainText(ask.userCode)
  // decide was asked for, and starts unticked; the prefilled code and the new agent each need a tick.
  await expect(card.getByTestId('grant-scope-decide')).not.toBeChecked()
  await expect(card.getByTestId('grant-scope-read')).toBeChecked()
  await expect(card.getByTestId('request-warnings').locator('[data-tick]')).toHaveCount(2)
  // One primary action (ruling R92): Approve is the Send bar's alone; the card offers Deny….
  await expect(card.getByTestId('choose-approve')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Approve', exact: true })).toHaveCount(1)
  await expect(card.getByTestId('choose-deny')).toHaveText('Deny…')
  const bar = page.getByTestId('approve-send-bar')
  await expect(bar.getByTestId('send')).toHaveText('Approve')
  await expect(bar.getByTestId('send')).toBeDisabled()
  // Four words on every width, the card listing the warnings (round 3, R3-15); they lead to the first one (R3-30).
  await expect(bar.getByTestId('send-problem')).toHaveText('Tick 2 warnings first')
  await bar.getByTestId('send-problem-go').click()
  await expect(card.getByTestId('tick-user_code_prefilled')).toBeFocused()
  await card.getByTestId('tick-user_code_prefilled').check()
  await card.getByTestId('tick-new_agent').check()
  // What was asked for and is not granted is named in the bar (round 1, R1-44).
  await expect(bar.getByTestId('send-summary')).toHaveText('Approve coord-1 (new) on box-k · PA coordinator · read, write · decide not granted')
  await expect(card.getByTestId('not-granted-decide')).toContainText('decide was asked for')
  await bar.getByTestId('send').click()
  await expect(page.getByTestId('sending')).toBeVisible()

  // Approved: no secret on the page; the page waits for the device.
  await expect(card.getByTestId('request-waiting')).toContainText('Waiting for box-k to pick up its token', { timeout: 10_000 })
  const approved = await request(lead.web, ask.id)
  expect(approved.state).toBe('approved')
  expect(approved.granted.scopes).toEqual(['read', 'write'])
  expect(approved.granted.responsible).toBeTruthy()
  await page.waitForTimeout(Math.max(0, 5_200 - (Date.now() - polledAt)))
  expect(want(await pollStatus(baton, ask), 200, 'enrolment.status').state).toBe('approved')
  expect(await page.content()).not.toContain(ask.requestCode)

  // The device picks its token up; the page says when.
  const got = want(await pickup(baton, ask), 201, 'connection.enroll with the request code')
  await expect(card.getByTestId('request-collected')).toContainText(/box-k collected its token at \d\d:\d\d:\d\d/, { timeout: 10_000 })
  const connection = want(await lead.web.call('GET', connectionPath('coord-1', got.connection.id)), 200, 'connection.get').connection
  expect(connection.scopes).toEqual(['read', 'write'])
  expect(connection.host_label).toBe('box-k')
  const session = await startOn(baton, ask, got.connection_token, { PA: 'coordinator' })
  expect(want(await session.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get').columns.length).toBeGreaterThan(0)
  // The request code is spent.
  expect((await pickup(baton, ask)).status).toBe(401)
  // Team says how the connection came in, under its agent.
  await page.goto('/team?ws=PA&open=coord-1')
  const boxK = page.locator('[data-testid="connection"][data-host="box-k"]')
  await boxK.getByRole('button', { name: 'Details', exact: true }).click()
  await expect(boxK.getByTestId('connection-came-in')).toHaveText(new RegExp(`^via request er_…${ask.id.slice(-4)}, approved by lead$`))
})

test('a typed code, narrowed and approved with decide ticked, grants exactly what the card showed', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const ask = await askToEnrol(baton, { agent: 'impl-4', newAgent: true, host: 'box-n', workspaces: [{ workspace: 'PA', role: 'implementer' }], scopes: ['read', 'write', 'decide', 'propose'] })
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill(ask.userCode.toLowerCase().replace('-', ' '))
  await page.getByTestId('approve-code-go').click()
  const card = page.getByTestId('request-card')
  await expect(card).toBeVisible()
  await expect(card.getByTestId('card-code-shown')).toContainText(`${ask.userCode} (as you typed it)`)
  // Narrow: propose and decide start unticked (ruling R82e); choose decide (said as its consequence, which
  // Approve confirms: R95(a), revised), tighten the binding, rename the role.
  await expect(card.getByTestId('grant-scope-propose')).not.toBeChecked()
  await expect(card.getByTestId('grant-scope-decide')).not.toBeChecked()
  await card.getByTestId('grant-scope-decide').check()
  // The binding and the role sit under "Role, address and token", folded as the blend's request card draws it.
  await card.getByTestId('grant-more').locator('summary').click()
  await card.getByTestId('grant-binding').selectOption('exact')
  await card.getByTestId('grant-role-PA').fill('reviewer')
  await expect(card.getByTestId('narrowed')).toBeVisible()
  await expect(card.getByTestId('grant-consequence-decide')).toContainText('impl-4 may answer the decisions its roles cover. Decisions only humans may answer stay refused.')
  await expect(card.getByTestId('request-warnings').locator('[data-tick]')).toHaveCount(1)
  await expect(card.getByTestId('tick-decide')).toHaveCount(0)
  await card.getByTestId('tick-new_agent').check()
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })

  const r = await request(lead.web, ask.id)
  expect(r.granted).toMatchObject({ scopes: ['decide', 'read', 'write'], address_binding: 'exact', workspaces: [{ workspace: 'PA', role: 'reviewer' }] })
  const member = want(await lead.web.call('GET', '/v1/workspaces/PA/members/impl-4'), 200, 'member.get').member
  expect(member.roles).toEqual(['reviewer'])
  expect(member.access).toBe('agent')
})

test('a request for attach shows it as a tick beside the others, kept with no tick of its own, or narrowed away (R235)', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const approveAs = async (agent: string, host: string, narrow: boolean): Promise<string> => {
    const ask = await askToEnrol(baton, { agent, newAgent: true, host, workspaces: [{ workspace: 'PA', role: 'implementer' }], scopes: ['read', 'write', 'attach'] })
    await page.goto('/approve')
    await page.getByTestId('approve-code').fill(ask.userCode)
    await page.getByTestId('approve-code-go').click()
    const card = page.getByTestId('request-card')
    await expect(card).toBeVisible()
    const attach = card.getByTestId('grant-scope-attach')
    await expect(attach).toBeChecked()
    await expect(attach.locator('xpath=ancestor::label')).toContainText('Attaches files and pictures to tickets')
    await expect(card.getByTestId('grant-consequence-attach')).toHaveCount(0)
    await expect(card.getByTestId('tick-attach')).toHaveCount(0)
    if (narrow) {
      await attach.uncheck()
      await expect(card.getByTestId('narrowed')).toBeVisible()
    } else await expect(card.getByTestId('narrowed')).toHaveCount(0)
    await card.getByTestId('tick-new_agent').check()
    await page.getByTestId('approve-send-bar').getByTestId('send').click()
    await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })
    return ask.id
  }
  expect((await request(lead.web, await approveAs('pics-1', 'box-p', false))).granted.scopes).toEqual(['attach', 'read', 'write'])
  expect((await request(lead.web, await approveAs('pics-2', 'box-q', true))).granted.scopes).toEqual(['read', 'write'])
})

test('Undo stops an approval; Deny tells the device why, in its words', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 4_000)
  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-q' })
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill(ask.userCode)
  await page.getByTestId('approve-code').press('Enter')
  const card = page.getByTestId('request-card')
  await card.getByTestId('tick-new_agent').check()
  const bar = page.getByTestId('approve-send-bar')
  await bar.getByTestId('send').click()
  await expect(bar.getByTestId('sending')).toBeVisible()
  await bar.getByTestId('undo').click()
  await expect(bar.getByTestId('send')).toBeEnabled()
  await page.waitForTimeout(4_500)
  expect((await request(lead.web, ask.id)).state).toBe('pending')

  const why = 'Not one of ours: no host called box-q was planned.'
  await card.getByTestId('choose-deny').click()
  // Deny… asks for the reason, with the cursor in it, and turns the bar into Deny; no control shares its label.
  await expect(card.getByTestId('deny-reason')).toBeFocused()
  await expect(card.getByTestId('choose-deny')).toHaveCount(0)
  await expect(card.getByTestId('cancel-deny')).toBeVisible()
  await card.getByTestId('deny-reason').fill(why)
  await expect(bar.getByTestId('send')).toHaveText('Deny')
  await expect(page.getByRole('button', { name: 'Approve', exact: true })).toHaveCount(0)
  await bar.getByTestId('send').click()
  await expect(card.getByTestId('request-denied')).toContainText(`The device is told: “${why}”`, { timeout: 10_000 })
  const polled = await pollStatus(baton, ask)
  expect(polled.status).toBe(403)
  expect(polled.body.code).toBe('enrolment_denied')
  expect(JSON.stringify(polled.body)).toContain(why)
  expect((await lead.web.call('GET', '/v1/agents/coord-2')).status).toBe(404)
})

test('the request card fits a phone: its facts above the sticky Send bar, nothing sideways @phone', async ({ leadPage: page, baton }) => {
  await undoWindow(page, 1_000)
  const ask = await askToEnrol(baton, { agent: 'impl-5', newAgent: true, host: 'box-p', scopes: ['read', 'write', 'decide'], note: 'For the phone check.' })
  await page.goto(`/approve?code=${ask.userCode}`)
  const card = page.getByTestId('request-card')
  await expect(card).toBeVisible()
  const facts = await card.getByTestId('request-facts').boundingBox()
  expect(facts!.y + facts!.height).toBeLessThanOrEqual(844)
  expect(await scrollsSideways(page)).toBe(false)
  const bar = page.getByTestId('approve-send-bar')
  await page.evaluate(() => window.scrollTo(0, 0))
  const box = await bar.boundingBox()
  expect(box!.y + box!.height).toBeLessThanOrEqual(844 + 1)
  for (const b of await card.getByRole('checkbox').all()) {
    const label = await b.evaluateHandle((el) => el.closest('label')!)
    const r = await label.asElement()!.boundingBox()
    expect(r!.height).toBeGreaterThanOrEqual(44)
  }
})

test('past the pickup deadline the page stops waiting, says the connection was never picked up, and what to do (finding r-20) @desktop', async ({ leadPage: page, baton, lead }) => {
  const ask = await askToEnrol(baton, { agent: 'late-1', newAgent: true, from: NEW_ADDRESS })
  const v = await request(lead.web, ask.id)
  want(await lead.web.call('POST', `/v1/enrolment-requests/${ask.id}/approve`, { expected_version: v.version, user_code: ask.userCode, confirm: ['new_address', 'new_agent'], idempotency_key: 'late:approve:1' }), 200, 'enrolment.approve')
  const approved = await request(lead.web, ask.id)
  expect(approved.pickup_by).toBeGreaterThan(Date.now())
  // The browser's clock 20 minutes on: past the request's expiry and the 2-minute grace.
  await page.clock.install({ time: new Date(Date.now() + 20 * 60 * 1000) })
  await page.goto(`/approve/${ask.id}`)
  const card = page.getByTestId('request-card')
  await expect(card).toBeVisible()
  // The request's sentence is the page's h1 (round 1, R1-10).
  await expect(page.getByRole('heading', { level: 1 })).toContainText('was approved, but never picked its token up')
  await expect(page.getByTestId('request-pickup-expired')).toContainText('reissue its code')
  await expect(page.getByTestId('request-waiting')).toHaveCount(0)
})

test('the app bar counts a waiting request, and /decide opens on Approve when nothing else waits (finding r-18) @desktop', async ({ leadPage: page, baton, lead }) => {
  // The move out of review takes a review by someone else, as an admin ticks it.
  await reviewByOther(lead.web)
  const ask = await askToEnrol(baton, { agent: 'count-1', newAgent: true, from: NEW_ADDRESS })
  await page.goto('/decide')
  // The Dashboard's count: the request, the demo's ticket waiting for approval
  // and its ticket in review, which waits on lead under review_by_other
  // (R226). The breakdown is the link's title and
  // description; its name is its words and its count (round 3, R3-43; slice
  // 2c plan, section 0).
  await expect(page.getByTestId('nav-needs')).toHaveAttribute('title', '2 to approve · 1 to review')
  await expect(page.getByTestId('needs-count')).toHaveText('3')
  await expect(page).toHaveURL(/tab=approve/)
  await expect(page.getByRole('tab', { name: /Approve/ })).toHaveAttribute('aria-selected', 'true')
  void ask
})

test('u, which the Undo button advertises, stops an approval on /approve (finding r-22) @desktop', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(60_000)
  await undoWindow(page, 4_000)
  const ask = await askToEnrol(baton, { agent: 'keys-1', newAgent: true, from: NEW_ADDRESS })
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill(ask.userCode)
  await page.getByTestId('approve-code-go').click()
  const card = page.getByTestId('request-card')
  // all() does not wait: the card's warnings must be there before they are listed.
  await expect(card.getByTestId('tick-new_agent')).toBeVisible()
  for (const t of await card.locator('[data-testid^="tick-"]').all()) await t.check()
  const bar = page.getByTestId('approve-send-bar')
  await bar.getByTestId('send').click()
  await expect(bar.getByTestId('sending')).toBeVisible()
  await expect(bar.getByTestId('undo')).toHaveAttribute('aria-keyshortcuts', 'u')
  await page.locator('body').press('u')
  await expect(bar.getByTestId('send')).toBeVisible()
  await page.waitForTimeout(4_500)
  expect((await request(lead.web, ask.id)).state).toBe('pending')
})

// The captures (R235): the owner's (lead's) view of /approve with a request
// that asks for attach, as asked and with attach narrowed away; Slate light
// on a desktop, Graphite dark on a phone.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`a request for attach, screens, ${theme}`, async ({ leadPage: page, baton, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.skip((info.project.name === 'desktop') !== (theme === 'slate-light'), 'Slate light on a desktop, Graphite dark on a phone')
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const ask = await askToEnrol(baton, { agent: 'pics-1', newAgent: true, host: 'box-p', workspaces: [{ workspace: 'PA', role: 'implementer' }], scopes: ['read', 'write', 'attach', 'decide'], note: 'Implementer that posts screenshots of its work.' })
    await setLook(lead, look, { page, path: '/approve' })
    await page.getByTestId('approve-code').fill(ask.userCode)
    await page.getByTestId('approve-code-go').click()
    const card = page.getByTestId('request-card')
    await expect(card.getByTestId('grant-scope-attach')).toBeChecked()
    // The Send bar is sticky, so each capture is the screen the owner sees
    // with the permissions in its middle, not the whole page under the bar.
    const shoot = async (name: string) => {
      await card.getByTestId('grant-scope-attach').evaluate((e) => e.scrollIntoView({ block: 'center' }))
      await page.waitForTimeout(400)
      await page.screenshot({ path: join(dir, name) })
    }
    await page.screenshot({ path: join(dir, '01-approve-attach-asked-top.png') })
    await shoot('02-approve-attach-asked.png')
    await card.getByTestId('grant-scope-attach').uncheck()
    await expect(card.getByTestId('narrowed')).toBeVisible()
    await shoot('03-approve-attach-narrowed.png')
  })
}
