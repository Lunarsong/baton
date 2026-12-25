// An agent proposes a human-only move (BAT-42, R244): The Dashboard and Approve
// say each move in words with its ticket's title, why and who proposed it;
// its card names the ticket; a person approves on the card or several
// together in Approve's batch, and each move runs under that person; the
// ticket's history names whose proposal the move approved.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, humanOn, want, type AgentSession, type WebClient } from './support/api'
import { config, proposal, propose } from './support/approve'
import { ticketVersion, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { LOOKS, lookName, openTicket, setLook } from './support/ticket'

const WHY = ['Same crash as the login ticket, fixed there.', 'The old exporter is gone; nothing to fix.', 'Asked for twice; the first ticket holds it.']

/** An agent's proposal to move ticket t to wont-fix with a reason; its key. */
async function proposeWontFix(lead: WebClient, coord: AgentSession, t: string, why: string): Promise<string> {
  return propose(coord.session, 'PA', 'ticket.transition', { to: 'wont-fix', expected_version: await ticketVersion(lead, t), fields: { wont_fix_reason: why } }, { key: t }, why)
}

/** The agent may not make the move itself: its edge is human-only. */
async function refusedToAgent(lead: WebClient, coord: AgentSession, t: string) {
  const r = await coord.session.call('POST', `/v1/tickets/${t}/transition`, { to: 'wont-fix', expected_version: await ticketVersion(lead, t), fields: { wont_fix_reason: 'x' }, idempotency_key: `e2e:move:${t}:${Date.now()}` })
  expect(r.status).toBe(403)
  expect(r.body.code).toBe('human_only')
  expect(r.body.fix).toContain('proposal')
}

test('an agent’s human-only move reads in words on the Dashboard, Approve and its card; Approve on the card moves the ticket under the person', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const t = await goalTicket(lead.web, 'Login fails on the old browser')
  await refusedToAgent(lead.web, coord, t)
  const k = await proposeWontFix(lead.web, coord, t, WHY[0])

  // The Dashboard: the move in words and why, the ticket's title, who proposed it.
  await page.goto('/')
  const row = page.locator(`[data-testid="needs-row"][data-section="approve"][data-object="${k}"]`)
  // Basic's states have no labels, so the move names them.
  await expect(row).toContainText(`Move ${t} from Backlog to Won't fix: ${WHY[0]}`)
  await expect(row.getByTestId('needs-row-meta')).toContainText('Login fails on the old browser')
  await expect(row.getByTestId('needs-row-meta')).toContainText('by coord-1')

  // Approve's row: the same, its title and why on their own line.
  await page.goto('/decide?tab=approve')
  const arow = page.locator('[data-testid="approve-row"][data-kind="proposal"]')
  await expect(arow).toHaveCount(1)
  await expect(arow).toContainText(`Move ${t} from Backlog to Won't fix`)
  await expect(arow.getByTestId('approve-row-line')).toContainText('coord-1')
  await expect(arow.getByTestId('approve-row-move')).toContainText(`Login fails on the old browser`)
  await expect(arow.getByTestId('approve-row-move')).toContainText(`why: ${WHY[0]}`)

  // The card names the ticket by key and title, and the move's field.
  await page.goto(`/p/${k}`)
  const card = page.getByTestId('move-proposal')
  await expect(card.getByTestId('move-ticket')).toHaveText(`${t} Login fails on the old browser`)
  await expect(card).toContainText(WHY[0])
  await page.getByRole('button', { name: /^Approve/ }).last().click()
  await expect(page.locator('#main').getByText(/approved/i).first()).toBeVisible()

  expect((await proposal(lead.web, k)).state).toBe('approved')
  const moved = want(await lead.web.call('GET', `/v1/tickets/${t}`, undefined, { full: true }), 200, 'ticket.get').ticket
  expect(moved.state).toBe('wont-fix')
  expect(moved.changed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })

  // The history names whose proposal the person's move approved.
  await openTicket(page, t)
  const history = page.getByTestId('history')
  await history.locator('summary').click()
  const ev = history.locator('[data-type="ticket.transitioned"]').first()
  await expect(ev).toContainText("moved from Backlog to Won't fix")
  await expect(ev.getByTestId('history-proposal')).toHaveText(`, approving coord-1’s proposal ${k}`)
  await expect(ev.getByTestId('identity-line')).toHaveText('lead (human, web)')
})

test('a move’s proposal along an edge naming a role stays its holders’ once approved: the history shows a member without the role only its key', async ({ page, context, baton, lead }) => {
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const e of cfg.workflow.transitions) if (e.to === 'wont-fix') e.guards = { ...(e.guards ?? {}), allowed_roles: ['gatekeeper'] }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: `e2e:140:roles:${Date.now()}`, expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const ann = await humanOn(lead.web, 'PA', 'ann', 'member', ['gatekeeper'])
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['approver'])
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const t = await goalTicket(lead.web, 'The parcel tracker')
  const body = { to: 'wont-fix', expected_version: await ticketVersion(lead.web, t), fields: { wont_fix_reason: WHY[1] } }
  const k = await propose(coord.session, 'PA', 'ticket.transition', body, { key: t }, WHY[1])
  want(await ann.call('POST', `/v1/tickets/${t}/transition`, { idempotency_key: `e2e:140:roles:${t}`, ...body, proposal: k }), 200, 'ticket.transition approval by ann')
  // Approved, the move is still read by the edge it was made along (R251).
  await context.addCookies([pat.browserCookie(baton.url)])
  // The row names the proposer only from the proposal, read as pat.
  const read = page.waitForResponse((r) => new URL(r.url()).pathname === `/v1/proposals/${k}`)
  await openTicket(page, t)
  const history = page.getByTestId('history')
  await history.locator('summary').click()
  const ev = history.locator('[data-type="ticket.transitioned"]').first()
  await expect(ev.getByTestId('identity-line')).toHaveText('ann (human, web)')
  const res = await read
  await expect(ev.getByTestId('history-proposal')).toHaveText(`, approving proposal ${k}`)
  await expect(ev).not.toContainText('coord-1')
  expect(res.status()).toBe(404)
})

test('Approve’s batch approves three moves together, each under the person', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const ts: string[] = []
  const ks: string[] = []
  for (const [i, title] of ['Login fails on the old browser', 'Export to the old format', 'Dark mode for the print view'].entries()) {
    const t = await goalTicket(lead.web, title)
    ts.push(t)
    ks.push(await proposeWontFix(lead.web, coord, t, WHY[i]))
  }

  await page.goto('/decide?tab=approve')
  await expect(page.locator('[data-testid="approve-row"][data-kind="proposal"]')).toHaveCount(3)
  await page.getByTestId('approve-batch-toggle').click()
  const cards = page.getByTestId('proposal-card')
  await expect(cards).toHaveCount(3)
  for (let i = 0; i < 3; i++) await cards.nth(i).getByTestId('choose-approve').click()
  const bar = page.getByTestId('approve-batch-send-bar')
  await expect(bar.getByTestId('send')).toHaveText('Send 3')
  const desktop = test.info().project.name === 'desktop'
  const before = desktop ? Number(await page.getByTestId('needs-count').textContent()) : 0
  await bar.getByTestId('send').click()
  await expect(page.getByTestId('approve-batch-summary')).toHaveText('3 items done.', { timeout: 15_000 })
  // Each card reads approved, and the bar's Dashboard count drops by three.
  for (let i = 0; i < 3; i++) await expect(cards.nth(i)).toHaveAttribute('data-state', 'approved')
  if (desktop) await expect(page.getByTestId('needs-count')).toHaveText(String(before - 3))

  for (const [i, t] of ts.entries()) {
    expect((await proposal(lead.web, ks[i])).state).toBe('approved')
    const moved = want(await lead.web.call('GET', `/v1/tickets/${t}`, undefined, { full: true }), 200, 'ticket.get').ticket
    expect(moved.state).toBe('wont-fix')
    expect(moved.changed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })
  }
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`move proposal screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(150_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    await undoWindow(page, 0)
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
    const ts: string[] = []
    const ks: string[] = []
    for (const [i, title] of ['Login fails on the old browser', 'Export to the old format', 'Dark mode for the print view'].entries()) {
      const t = await goalTicket(lead.web, title)
      ts.push(t)
      ks.push(await proposeWontFix(lead.web, coord, t, WHY[i]))
    }
    // The person's view: The Dashboard with the three moves under Approve.
    await setLook(lead, look, { page, path: '/' })
    const approve = page.locator('[data-testid="needs-section"][data-section="approve"]')
    await expect(approve.locator(`[data-testid="needs-row"][data-object="${ks[0]}"]`)).toBeVisible()
    await approve.evaluate((el) => el.scrollIntoView({ block: 'start' }))
    await shot('01-person-needs-me-three-moves')
    // One proposal's card.
    await page.goto(`/p/${ks[0]}`)
    await expect(page.getByTestId('move-proposal')).toBeVisible()
    await shot('02-person-move-proposal-card')
    // The three approved together in Approve's batch.
    await page.goto('/decide?tab=approve')
    await page.getByTestId('approve-batch-toggle').click()
    const cards = page.getByTestId('proposal-card')
    await expect(cards).toHaveCount(3)
    for (let i = 0; i < 3; i++) await cards.nth(i).getByTestId('choose-approve').click()
    await page.getByTestId('approve-batch-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('approve-batch-summary')).toHaveText('3 items done.', { timeout: 15_000 })
    await page.getByTestId('approve-batch-summary').evaluate((el) => el.scrollIntoView({ block: 'start' }))
    await shot('03-person-batch-approved')
    // The ticket moved, its history naming who proposed and who approved.
    await openTicket(page, ts[0])
    const history = page.getByTestId('history')
    await history.locator('summary').click()
    const ev = history.locator('[data-type="ticket.transitioned"]').first()
    await expect(ev.getByTestId('history-proposal')).toContainText('coord-1’s proposal')
    await ev.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('04-person-ticket-history')
  })
}
