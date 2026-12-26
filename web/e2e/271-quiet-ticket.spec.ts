// A ticket whose agent went quiet (BAT-239, BAT-238; the owner's BAT-D121,
// option A): its claim ran out and it stays In progress, and the board's
// card, the panel and the ticket's page say since when, who was on it and
// what happens next, as it happens. Another agent may take it; after the
// workspace's hours it goes back to Ready; where the workflow has no way
// back it stays, and its person is asked. Config sets the hours. The claims
// are real and as short as the server allows, 60 seconds; page.clock moves
// the page's own clock a day on, since the server's cannot be moved.
import type { Page } from '@playwright/test'
import { agentOn, want, type AgentSession, type WebClient } from './support/api'
import { config } from './support/approve'
import { move, ticketVersion } from './support/decision'
import { boardReady, card, expect, test } from './support/fixtures'
import { key, newTicket } from './support/ticket'

const LAPSE = 100_000 // a 60 s claim, a reaper's tick, a read
const TIME = String.raw`\d\d:\d\d`
/** Since when: with the day once midnight has passed. */
const SINCE = String.raw`((Sun|Mon|Tue|Wed|Thu|Fri|Sat)\u00a0)?${TIME}`
/** A time of the next hours, as the page says it: another day's when the run passes midnight. */
const AT = String.raw`(at ${TIME}|on (Sun|Mon|Tue|Wed|Thu|Fri|Sat)\u00a0${TIME})`

/** A ticket agent holds in the active state for 60 seconds. */
async function holdFor60s(lead: WebClient, agent: AgentSession, title: string): Promise<string> {
  const t = await newTicket(lead, title, { goal: `${title}, as the customer expects.` })
  want(await move(lead, t, 'ready'), 200, 'to ready')
  want(await agent.session.call('POST', `/v1/tickets/${t}/claim`, { expected_version: await ticketVersion(agent.session, t), move_to: 'in-progress', ttl_s: 60 }), 200, 'claim into in-progress')
  return t
}

/** PA's config changed by edit, as lead. */
async function change(lead: WebClient, edit: (c: any) => void) {
  const c = await config(lead)
  edit(c.config)
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: c.config }), 200, 'config.change')
}

/** Every way back from In progress to Ready needs a reason (or, undone, none), so a lapse has none. */
const needReason = (on: boolean) => (c: any) => {
  for (const t of c.workflow.transitions) if (t.to === 'ready' && t.from.includes('in-progress')) t.guards = { ...t.guards, requires_reason: on }
}

const quiet = (page: Page, t: string) => card(page, t).getByTestId('card-quiet')

test('@desktop a quiet ticket on the board, in the panel and on its page, as it is taken, waits on a person or goes back', async ({ leadPage: page, lead, context, browser }) => {
  test.setTimeout(300_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const other = await agentOn(lead.web, 'PA', 'impl-2', 'box-c', 'implementer')
  const [taken, asked, back] = [await holdFor60s(lead.web, impl, 'Move the order history to the new store'), await holdFor60s(lead.web, impl, 'Show the refund on the receipt'), await holdFor60s(lead.web, impl, 'Let support void a gift card')]
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(card(page, back).getByTestId('card-held')).toHaveText(/^held · /)
  const own = await context.newPage()
  await own.goto(`/t/${asked}`)
  await expect(own.getByTestId('hold-holder')).toContainText('Held by impl-1')

  // Its card in a state's column, in whichever lane.
  const inState = (state: string, t: string) => page.locator(`[data-testid="column"][data-state="${state}"] [data-key="${t}"]`)

  // No reload from here: each change comes through the page's own stream.
  await expect(quiet(page, back)).toHaveText(new RegExp(`^quiet since ${SINCE}$`), { timeout: LAPSE })
  const says = new RegExp(`^quiet since ${SINCE}: impl-1’s claim ran out, and it goes back to Ready ${AT}$`)
  await expect(quiet(page, back)).toHaveAccessibleName(says)
  await expect(quiet(page, back)).toHaveAttribute('title', new RegExp(says.source.replace('^q', '^Q')))
  for (const id of ['card-held', 'card-unheld', 'card-stranded', 'card-stale']) await expect(card(page, back).getByTestId(id)).toHaveCount(0)
  await expect(inState('in-progress', back)).toHaveCount(1)
  const line = own.getByTestId('hold-unheld-meta')
  await expect(line).toHaveText(new RegExp(`^Quiet since ${SINCE}: impl-1’s claim ran out, and it goes back to Ready ${AT}\\.$`), { timeout: LAPSE })
  await expect(own.getByTestId('hold-holder')).toHaveText('Nobody holds it')
  await expect(own.getByTestId('hold-claim')).toBeVisible()

  // The panel says it as the card does.
  await quiet(page, taken).waitFor()
  await card(page, taken).locator('[data-card-link]').click()
  await expect(page.getByTestId('peek-quiet').getByTestId('card-quiet')).toHaveAccessibleName(says)
  await expect(page.getByTestId('peek-quiet-next')).toHaveText(new RegExp(`^impl-1’s claim ran out, and it goes back to Ready ${AT}$`))

  // Another agent takes one: the panel's mark and the card's go, and the card names its holder.
  want(await other.session.call('POST', `/v1/tickets/${taken}/claim`, {}), 200, 'claim by another')
  await expect(page.getByTestId('peek-quiet')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(card(page, taken).getByTestId('card-held')).toHaveText(/^held by impl-2 · /)
  await expect(quiet(page, taken)).toHaveCount(0)

  // Its agent asks lead about one: it waits on a person, no longer quiet, on its open page too, though no claim changed.
  const q = want(await impl.session.call('POST', `/v1/tickets/${asked}/entries`, { idempotency_key: key('ask'), type: 'question', body: 'Which total does the receipt name?', fields: { addressee: 'lead' } }), 201, 'entry.append')
  want(await impl.session.call('POST', `/v1/tickets/${asked}/waits`, { idempotency_key: key('wait'), kind: 'question', target: q.entry.id }), 201, 'wait.add')
  await expect(line).toContainText('Active, waiting on a wait')
  await expect(quiet(page, asked)).toHaveCount(0)

  // With no way back, it stays and lead is asked; a day on, the words carry the day.
  await change(lead.web, (c) => {
    needReason(true)(c)
    c.timings = { ...c.timings, quiet_hours: 168 }
  })
  // A context of its own: a clock is its whole context's.
  const aside = await browser.newContext({ storageState: await context.storageState(), baseURL: new URL(page.url()).origin })
  const later = await aside.newPage()
  await later.clock.install({ time: new Date(Date.now() + 24 * 3600_000) })
  await later.goto('/w/PA/board')
  await boardReady(later)
  const DAY = '(Sun|Mon|Tue|Wed|Thu|Fri|Sat)\u00a0'
  await expect(quiet(later, back)).toHaveText(new RegExp(`^quiet since ${DAY}${TIME}$`))
  await expect(quiet(later, back)).toHaveAccessibleName(new RegExp(`^quiet since ${DAY}${TIME}: impl-1’s claim ran out, and it stays in In progress; you are asked to look at it on \\d+\u00a0[A-Z][a-z]{2}(\u00a0\\d{4})?\u00a0${TIME}$`))
  // Its hours over on a page left open, it reads stranded, as the server says it from then.
  await later.clock.fastForward(168 * 3600_000)
  await expect(card(later, back).getByTestId('card-stranded')).toBeVisible()
  await expect(quiet(later, back)).toHaveCount(0)
  await aside.close()

  // Its hours over, it goes back to Ready; a move waits behind the board's updates, as every move does.
  await change(lead.web, (c) => {
    needReason(false)(c)
    c.timings = { ...c.timings, quiet_hours: 0 }
  })
  await expect(async () => {
    const updates = page.getByTestId('updates')
    if (await updates.isVisible()) await updates.click()
    await expect(inState('ready', back)).toHaveCount(1, { timeout: 500 })
  }).toPass({ timeout: 60_000 })
  await expect(quiet(page, back)).toHaveCount(0)
})

test('@desktop Config sets how long a quiet ticket waits: 0 and 168 are saved as such, 169 is refused in words, and a workflow with no way back is named', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/admin/config#agents')
  const box = page.getByTestId('cfg-quiet-hours')
  const save = page.getByTestId('cfg-card-agents').getByTestId('cfg-save')
  await expect(page.getByLabel('Quiet ticket waits (hours)')).toHaveAttribute('placeholder', '4')
  await expect(page.getByTestId('cfg-quiet-stays')).toHaveCount(0)
  await box.fill('169')
  await expect(page.getByTestId('cfg-quiet-row')).toContainText('A whole number of hours, from 0 to 168.')
  await expect(save).toBeDisabled()
  for (const hours of [168, 0]) {
    await box.fill(String(hours))
    await save.click()
    await expect.poll(async () => (await config(lead.web)).config.timings?.quiet_hours).toBe(hours)
    await page.goto('/w/PA/board')
    await page.goto('/w/PA/admin/config#agents')
    await expect(box).toHaveValue(String(hours))
  }
  await change(lead.web, needReason(true))
  await page.reload()
  await expect(page.getByTestId('cfg-quiet-stays')).toContainText('The workflow has no move from In progress to Ready that an agent may make by itself')
  await page.getByTestId('cfg-quiet-moves').click()
  await expect(page.getByRole('tab', { name: 'Moves' })).toHaveAttribute('aria-selected', 'true')
})

test('@phone a quiet ticket with long state names and the longest handle fits the board, its page and the setting', async ({ leadPage: page, lead }) => {
  test.setTimeout(200_000)
  const long = 'implementer-of-the-order-history-store-1'
  // 40 characters, the longest a label may be.
  const [active, ready] = ['Being worked on by an agent or by people', 'Shaped and ready for anyone to take over']
  await change(lead.web, (c) => {
    for (const st of c.workflow.states) if (st.name === 'in-progress') st.label = active
      else if (st.name === 'ready') st.label = ready
  })
  const impl = await agentOn(lead.web, 'PA', long, 'box-b', 'implementer')
  const t = await holdFor60s(lead.web, impl, 'Move the order history to the new store')
  const fits = async (testid: string) => {
    const b = (await page.getByTestId(testid).first().boundingBox())!
    expect(b.x, testid).toBeGreaterThanOrEqual(0)
    expect(b.x + b.width, testid).toBeLessThanOrEqual(390)
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${testid}: the page's width`).toBeLessThanOrEqual(390)
  }
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByRole('tab', { name: new RegExp(active.slice(0, 20)) }).click()
  await expect(quiet(page, t)).toHaveText(new RegExp(`^quiet since ${SINCE}$`), { timeout: LAPSE })
  await expect(quiet(page, t)).toHaveAccessibleName(new RegExp(`: ${long}’s claim ran out, and it goes back to ${ready} ${AT}$`))
  await fits('card-quiet')
  await card(page, t).locator('[data-card-link]').click()
  await expect(page.getByTestId('peek-quiet-next')).toHaveText(new RegExp(`^${long}’s claim ran out, and it goes back to ${ready} ${AT}$`))
  await fits('peek-quiet-next')
  await page.goto(`/t/${t}`)
  await expect(page.getByTestId('hold-unheld-meta')).toContainText(`${long}’s claim ran out, and it goes back to ${ready}`)
  await fits('hold-unheld-meta')
  await change(lead.web, needReason(true))
  await page.goto('/w/PA/admin/config#agents')
  await expect(page.getByTestId('cfg-quiet-stays')).toContainText(active)
  await fits('cfg-quiet-row')
  await fits('cfg-quiet-stays')
})
