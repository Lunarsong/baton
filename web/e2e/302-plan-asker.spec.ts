// Playwright test 302 (BAT-245, BAT-D124 A): a project's plan goes for
// approval to the person who asked for it. lead asks plan-1 for a plan; sam
// may approve projects too, ops may only propose them. lead's Dashboard has
// the row, "for you, as you asked for it"; sam's has the quiet line, and
// the project's page says it waits on lead and that sam may approve it too;
// ops reads whom it waits on and is offered nothing. lead asks sam to weigh
// in, and sam's page has the weigh-in card and no Approve; then to approve,
// and the plan is sam's as well: whoever approves first settles it. The
// outcome waits on lead again. Where one person alone may approve, every
// page reads as it does with nobody else there. A project whose read is cut
// for size, so that its approval is read apart, reads the same.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { openPicker, pickIn } from './support/picker'
import { key } from './support/ticket'

test.use({ demo: false })

const TITLE = 'Gift cards at checkout'

/** lead's workspace, plan-1's plan of three steps for a project lead pressed Shape this on, and people at each level of the projects permission. */
async function asked(web: WebClient, people: Record<string, 'edit' | 'propose'>, agent?: string) {
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const who: Record<string, WebClient> = {}
  for (const [h, arcs] of Object.entries(people)) {
    who[h] = await humanOn(web, 'PA', h, 'member')
    const ms = want(await web.call('GET', '/v1/workspaces/PA/members'), 200, 'member.list').members as { handle: string; version: number }[]
    want(await web.call('PATCH', `/v1/workspaces/PA/members/${h}`, { expected_version: ms.find((m) => m.handle === h)!.version, arcs }), 200, `member.update ${h}`)
  }
  const plan = await agentOn(web, 'PA', 'plan-1', 'box-a', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(web, TITLE)
  if (agent) {
    const c = want(await web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
    want(await web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, agents_may_shape: true } }), 200, 'config.change')
  }
  const by = agent ? (await agentOn(web, 'PA', agent, 'box-k', 'coordinator', ['read', 'write', 'arcs'])).session : web
  want(await move(by, arc, 'to-shape'), 200, 'Shape this')
  want(await claimMove(plan.session, arc, 'shaping'), 200, 'claim and shape')
  for (const text of ['Enter a gift card at checkout', 'Gift card balance on the account page', 'Refunds go back to the gift card'])
    want(await plan.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when: 'The receipt shows it.', idempotency_key: key('item') }), 201, 'item.add')
  want(await move(plan.session, arc, 'plan-review'), 200, 'submit the plan')
  want(await plan.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release')
  return { arc, who }
}

const approve = (page: Page) => page.locator('[data-testid="needs-section"][data-section="approve"]')
const row = (page: Page) => approve(page).locator('[data-testid="needs-row"]').filter({ hasText: TITLE })
const call = (page: Page) => page.getByTestId('arc-call')
const badge = (page: Page) => page.getByTestId('arc-approval-owed')

test('a plan goes to the one who asked for it, who asks another to weigh in, then to approve it too', async ({ page, context, lead, baton }) => {
  test.setTimeout(180_000)
  const { arc, who } = await asked(lead.web, { sam: 'edit', ops: 'propose' })
  const as = async (c: WebClient, path: string) => {
    await context.clearCookies()
    await context.addCookies([c.browserCookie(baton.url)])
    await page.goto(path)
  }
  const listed = page.locator(`[data-testid="arc-owes"]`)
  const project = `/t/${arc}`

  // lead asked: the row is lead's, and says why.
  await as(lead.web, '/')
  await expect(row(page).getByTestId('needs-row-for')).toHaveText('for you, as you asked for it')
  // sam may approve it: a quiet line, whose row says whose it is.
  await as(who.sam!, '/')
  await expect(page.getByTestId('needs-quiet')).toContainText('1 waits on lead.')
  await expect(row(page)).toHaveCount(0)
  await page.getByTestId('needs-quiet').getByRole('button', { name: 'Show' }).click()
  await expect(page.getByTestId('needs-row-for').filter({ hasText: 'for lead' })).toBeVisible()
  await page.goto(project)
  await expect(badge(page)).toHaveText('Plan waits on lead')
  await expect(call(page).getByRole('heading')).toHaveText('Waiting for lead’s approval: 3 steps, no ticket yet')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('lead asked for this plan. You may approve it too.')
  await expect(page.getByTestId('arc-approve')).toBeEnabled()
  await expect(page.getByTestId('approval-share')).toHaveCount(0)
  await page.goto('/w/PA/arcs')
  await expect(listed).toHaveText('Plan waits on lead')
  // ops may not: whom it waits on, and nothing to press.
  await as(who.ops!, '/')
  await expect(page.getByTestId('needs-nothing')).toBeVisible()
  await expect(page.locator('[data-testid="needs-row"], [data-testid="needs-quiet"]').filter({ hasText: /lead|Gift/ })).toHaveCount(0)
  await page.goto(project)
  await expect(badge(page)).toHaveText('Plan waits on lead')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('lead asked for this plan.')
  await expect(call(page)).toContainText('edit level approves the plan')
  await expect(page.getByTestId('arc-approve').or(page.getByTestId('approval-share'))).toHaveCount(0)

  // lead asks sam's view: only one who may approve is offered.
  await as(lead.web, project)
  await expect(badge(page)).toHaveText('Plan waits on you')
  await expect(call(page).getByRole('heading')).toHaveText('Waiting for your approval: 3 steps, no ticket yet')
  await expect(page.getByTestId('arc-call-whose')).toHaveCount(0)
  const share = async (level: 'weigh_in' | 'approve') => {
    await page.getByTestId('approval-share').click()
    const panel = page.getByTestId('approval-share-panel')
    const to = panel.getByTestId('share-to')
    const open = await openPicker(to)
    expect(await open.getByRole('option').evaluateAll((os) => os.map((o) => o.getAttribute('data-value')))).toEqual(['sam'])
    await open.getByRole('combobox').press('Escape')
    await pickIn(to, 'sam')
    await panel.getByTestId(`share-level-${level}`).click()
    await panel.getByTestId('share-send').click()
    await expect(panel).toHaveCount(0)
  }
  await share('weigh_in')
  await expect(page.getByTestId('approval-leanings')).toContainText('Weighing in: sam')

  // sam: the weigh-in card a ticket shows, and no Approve that is refused.
  await as(who.sam!, '/')
  await expect(row(page).getByTestId('needs-row-for')).toHaveText('lead asks your view')
  await row(page).getByTestId('needs-row-link').click()
  await expect(page).toHaveURL(new RegExp(`${project}$`))
  await expect(badge(page)).toHaveText('Plan waits on lead')
  const weigh = page.getByTestId('approval-weigh')
  await expect(weigh.getByRole('heading')).toHaveText('lead asked your view')
  await expect(weigh).toHaveCount(1)
  await expect(call(page)).toHaveCount(0)
  await expect(page.getByTestId('arc-approve').or(page.getByTestId('arc-send-back'))).toHaveCount(0)
  await weigh.getByTestId('approval-lean-approve').click()
  await weigh.getByTestId('approval-lean-line').fill('Refunds are covered.')
  await weigh.getByTestId('approval-lean-send').click()
  await expect(weigh.getByTestId('approval-lean-change')).toBeVisible()
  await page.goto('/w/PA/arcs')
  await expect(listed).toHaveText('Plan waits on lead')

  // lead reads it, and asks sam to approve it too: it is then sam's as well as lead's.
  await as(lead.web, project)
  await expect(page.getByTestId('approval-leaning')).toHaveText('sam leans approve: “Refunds are covered.”')
  await share('approve')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('You asked sam to approve it too.')
  await expect(page.getByTestId('approval-share')).toHaveCount(0)
  await as(who.sam!, '/')
  await expect(row(page).getByTestId('needs-row-for')).toHaveText('for you, shared by lead')
  await row(page).getByTestId('needs-row-link').click()
  await expect(badge(page)).toHaveText('Plan waits on you')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('lead asked for this plan. lead asks you to approve it too.')
  await page.getByTestId('arc-make-tick').uncheck()
  await page.getByTestId('arc-approve').click()
  await page.getByTestId('arc-move-dialog').getByTestId('arc-move-confirm').click()
  await expect(call(page)).toHaveCount(0)

  // Settled for both; the outcome waits on lead again.
  want(await move(lead.web, arc, 'checking'), 200, 'to checking')
  await page.goto(project)
  await expect(badge(page)).toHaveText('Outcome waits on lead')
  await expect(call(page).getByRole('heading')).toHaveText('Waiting for lead to accept the outcome')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('lead asked for this project’s plan. You may accept the outcome too.')
  await as(lead.web, '/')
  await expect(row(page)).toHaveCount(1)
  await expect(row(page).getByTestId('needs-row-for')).toHaveText('for you, as you asked for it')
})

test('where one person alone may approve, no page names anyone or offers Share…', async ({ page, context, lead, baton }) => {
  test.setTimeout(90_000)
  const { arc } = await asked(lead.web, {})
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await page.goto('/')
  await expect(row(page)).toBeVisible()
  await expect(row(page).getByTestId('needs-row-meta')).toContainText('Planned by plan-1')
  await expect(row(page).getByTestId('needs-row-for')).toHaveCount(0)
  await expect(page.getByTestId('needs-quiet')).toHaveCount(0)
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arc-owes')).toHaveText('Plan waits on you')
  await page.goto(`/t/${arc}`)
  await expect(badge(page)).toHaveText('Plan waits on you')
  await expect(call(page).getByRole('heading')).toHaveText('Waiting for your approval: 3 steps, no ticket yet')
  await expect(page.getByTestId('arc-approve')).toBeEnabled()
  await expect(page.getByTestId('arc-call-whose').or(page.getByTestId('approval-share')).or(page.getByTestId('approval-leanings'))).toHaveCount(0)
})

test('a project whose read is cut for size says the same of its approval, read apart, and of the agent that asked', async ({ page, context, lead, baton }) => {
  test.setTimeout(120_000)
  const { arc, who } = await asked(lead.web, { sam: 'edit' }, 'coord-1')
  // The server gives these parts up first when a view passes its size (view.go fitCurrent); it is over it here.
  await page.route(new RegExp(`/v1/tickets/${arc}\\?.*view=current`), async (r) => {
    const res = await r.fetch()
    const { arc: _arc, rollup: _rollup, ...b } = await res.json()
    const { approval: _approval, ...current } = b.current
    await r.fulfill({ response: res, json: { ...b, current: { ...current, omitted: { ...current.omitted, approval: 1, arc: 2 } } } })
  })
  const as = async (c: WebClient, path: string) => {
    await context.clearCookies()
    await context.addCookies([c.browserCookie(baton.url)])
    await page.goto(path)
  }
  await as(who.sam!, `/t/${arc}`)
  await expect(badge(page)).toHaveText('Plan waits on lead')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('coord-1, lead’s agent, asked for this plan. You may approve it too.')
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arc-owes')).toHaveText('Plan waits on lead')
  await expect(page.getByRole('main')).toContainText('3 planned')

  // lead shares it from the keyboard; the focus stays in the call, on Share…, then on whom was asked when nobody is left to ask.
  await as(lead.web, `/t/${arc}`)
  await expect(page.getByTestId('arc-call-whose')).toHaveText('coord-1, your agent, asked for this plan.')
  const share = async (level: 'weigh_in' | 'approve') => {
    await page.getByTestId('approval-share').focus()
    await page.keyboard.press('Enter')
    const panel = page.getByTestId('approval-share-panel')
    await pickIn(panel.getByTestId('share-to'), 'sam')
    await panel.getByTestId(`share-level-${level}`).click()
    await panel.getByTestId('share-send').press('Enter')
    await expect(panel).toHaveCount(0)
  }
  await share('weigh_in')
  await expect(page.getByTestId('approval-leanings')).toContainText('Weighing in: sam')
  await expect(page.getByTestId('approval-share')).toBeFocused()
  await share('approve')
  await expect(page.getByTestId('arc-call-whose')).toHaveText('coord-1, your agent, asked for this plan. You asked sam to approve it too.')
  await expect(page.getByTestId('approval-share')).toHaveCount(0)
  await expect(page.getByTestId('arc-call-whose')).toBeFocused()
})
