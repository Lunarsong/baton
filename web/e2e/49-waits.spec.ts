// Playwright test 49 (slice 2c plan, sections 6 and 7; ruling 18, ruling
// 27, R64, R110; board-2c.html): what a card waits on, and approving from the
// board. A card the viewer owes carries For you · <action> and no other wait
// mark, and its column says how many are for you; a card that waits on
// someone else carries one neutral badge naming its wait; a card with no
// wait carries none. The board's chip, the ticket panel's Review and
// approve, a drop onto approved and a phone's pick of it open the review
// step, which sends nothing until its Approve (ui_for_you,
// ui_board_approve_detail).
import type { Page, Route } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { config } from './support/approve'
import { boardReady, card, column, dragCard, expect, showColumn, test, type Lead } from './support/fixtures'
import { addWait, goalTicket, toApproval } from './support/needs'
import { key as idemKey } from './support/ticket'

const onPhone = () => test.info().project.name === 'phone'

/** The demo's ticket in awaiting-approval. */
async function awaiting(lead: { web: { call: (m: string, p: string) => Promise<{ body: any }> } }): Promise<string> {
  const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
  const key = board.columns.find((c: { state: string }) => c.state === 'awaiting-approval')?.cards?.[0]?.key
  expect(key, 'the demo has a ticket in awaiting-approval').toBeTruthy()
  return key
}

const state = async (lead: { web: { call: (m: string, p: string) => Promise<{ status: number; body: any }> } }, key: string) => want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.state

test('a card the viewer owes shows For you and no other wait mark; one that waits on someone else, one neutral badge; its column, how many are for you', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)
  // A ticket waiting on rev-1, which lead does not owe: one neutral badge.
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const others = await goalTicket(lead.web, 'Waits: a ticket that waits on rev-1')
  await addWait(impl.session, others, { kind: 'actor', target: 'rev-1', reason: 'check the receipt wording' })
  const none = await goalTicket(lead.web, 'Waits: a ticket that waits on nothing')

  await page.goto('/w/PA/board')
  await boardReady(page)
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const col = board.columns.find((c: { state: string }) => c.state === 'awaiting-approval')
  expect(col.for_you).toBeGreaterThan(0)

  await showColumn(page, 'awaiting-approval')
  const owed = card(page, key)
  await expect(owed.getByTestId('for-you')).toHaveText('For you · Approve')
  await expect(owed.getByTestId('card-waiting')).toHaveCount(0)
  if (onPhone()) {
    // The state's tab carries its "n for you" in the tint of the viewer's own (DC-G7).
    await expect(page.getByRole('tab', { name: /awaiting-approval/ }).getByTestId('tab-for-you')).toHaveText(`${col.for_you} for you`)
  } else {
    await expect(page.locator('[data-testid="column-head"][data-state="awaiting-approval"]').getByTestId('column-for-you')).toHaveText(`${col.for_you} of ${col.cards.length} for you`)
    // The accent's fill is the bar's count's alone (R110).
    await expect(page.locator('[data-tone="filled"]:visible')).toHaveCount(1)
  }

  await showColumn(page, 'backlog')
  await expect(card(page, others).getByTestId('card-waiting')).toHaveText('Waiting on rev-1')
  await expect(card(page, others).getByTestId('for-you')).toHaveCount(0)
  await expect(card(page, none).getByTestId('card-waiting')).toHaveCount(0)
  await expect(card(page, none).getByTestId('for-you')).toHaveCount(0)
})

test('the board’s chip opens the review step over the board, which sends nothing until Approve', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'awaiting-approval')
  await card(page, key).getByTestId('for-you').click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/board\\?review=${key}$`))
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-what')).toContainText(`Approve moves ${key} from awaiting-approval to approved.`)
  await expect(sheet.getByTestId('review-held-none')).toHaveText('Nothing. Your approval is the only wait.')
  expect(await state(lead, key)).toBe('awaiting-approval')
  // Its one primary is Approve (R92).
  await expect(sheet.locator('[data-variant="primary"]:visible')).toHaveText(['Approve'])

  await sheet.getByTestId('review-approve').click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${key} moved to approved.`)
  expect(await state(lead, key)).toBe('approved')
  // The board's list held one: its end says so, and Back is the one primary.
  await expect(sheet.getByTestId('review-end')).toBeVisible()
  await expect(sheet.getByTestId('review-back')).toHaveText('Back to the board')
})

// Review round 3, B1: over the board, the review step's Next shows the
// next card's ticket in the same step, which moves nothing until its
// Approve, and Back to the board closes the step, whether the chip, m or
// the ticket panel opened it (DC-G2; ui_board_review_follows).
const reviewSheet = (page: Page) => page.getByTestId('review-sheet')
const approveWords = (k: string) => `Approve moves ${k} from awaiting-approval to approved.`

/** The board's cards that wait for lead's approval, in the board's order. */
async function approvalsOnBoard(lead: { web: { call: (m: string, p: string) => Promise<{ status: number; body: any }> } }): Promise<string[]> {
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  return board.columns.flatMap((c: { cards?: { key: string; owed_by_me?: string }[] }) => (c.cards ?? []).filter((k) => k.owed_by_me === 'approve').map((k) => k.key))
}

/** Two more tickets waiting for lead's approval beside the demo's; the board's list of them. */
async function threeApprovals(lead: Lead, title: string): Promise<string[]> {
  for (const n of ['first', 'second']) await toApproval(lead.web, await goalTicket(lead.web, `${title}: the ${n}`))
  const list = await approvalsOnBoard(lead)
  expect(list).toHaveLength(3)
  return list
}

/** Approves the ticket the step shows, from its Approve; then the key Next names, or undefined at the list's end. */
async function approveInStep(page: Page, lead: Lead, key: string): Promise<string | undefined> {
  const sheet = reviewSheet(page)
  await expect(sheet.getByTestId('review-what')).toContainText(approveWords(key))
  expect(await state(lead, key), 'nothing moves until Approve').toBe('awaiting-approval')
  await sheet.getByTestId('review-approve').click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${key} moved to approved.`)
  const next = sheet.getByTestId('review-next')
  await expect(next.or(sheet.getByTestId('review-end'))).toBeVisible({ timeout: 10_000 })
  if (!(await next.count())) return undefined
  return /Next: ([A-Z]+-\d+)/.exec(await next.innerText())?.[1]
}

/** Next: the step shows the key it names, sending nothing. */
async function pressNext(page: Page, lead: Lead, key: string) {
  const sheet = reviewSheet(page)
  await sheet.getByTestId('review-next').click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/board\\?review=${key}$`))
  await expect(sheet.getByTestId('review-done')).toHaveCount(0)
  await expect(sheet.getByTestId('review-what')).toContainText(approveWords(key))
  await expect(sheet.getByTestId('review-approve')).toBeVisible()
  expect(await state(lead, key), 'Next sends nothing').toBe('awaiting-approval')
}

test('opened by the board’s chip, Next shows the next card’s review step, which moves nothing until its Approve; at the list’s end Back closes the step', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const list = await threeApprovals(lead, 'Next from the chip')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'awaiting-approval')
  await card(page, list[0]).getByTestId('for-you').click()
  const sheet = reviewSheet(page)
  const approved: string[] = []
  let key: string | undefined = list[0]
  while (key) {
    const next = await approveInStep(page, lead, key)
    approved.push(key)
    if (!next) break
    expect(approved, 'Next names one still waiting').not.toContain(next)
    await pressNext(page, lead, next)
    key = next
  }
  expect([...approved].sort()).toEqual([...list].sort())
  // The board's list is spent: its end says so, and Back to the board, the one primary, closes the step.
  await expect(sheet.getByTestId('review-end')).toBeVisible()
  await expect(sheet.locator('[data-variant="primary"]:visible')).toHaveText(['Back to the board'])
  await sheet.getByTestId('review-back').click()
  await expect(sheet).toHaveCount(0)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
})

test('opened by m on the board, Next shows the next card’s review step; Back to the board, under Next or at the list’s end, closes the step @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const list = await threeApprovals(lead, 'Next from m')
  await page.goto('/w/PA/board')
  await boardReady(page)
  const sheet = reviewSheet(page)
  const byM = async (k: string) => {
    const link = page.locator(`[data-card-link="${k}"]`).first()
    await link.scrollIntoViewIfNeeded()
    await link.focus()
    await page.keyboard.press('m')
    await page.getByRole('dialog', { name: `Move ${k}` }).locator('[data-item="approved"]').click()
  }
  await byM(list[0])
  const next = await approveInStep(page, lead, list[0])
  expect(next).toBeTruthy()
  await pressNext(page, lead, next!)
  expect(await approveInStep(page, lead, next!)).toBeTruthy()
  // Under Next, Back to the board is a link: it closes the step.
  await sheet.getByTestId('review-back').click()
  await expect(sheet).toHaveCount(0)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
  // The last, by m: at the list's end Back is the one primary, and closes the step.
  const last = list.find((k) => k !== list[0] && k !== next)!
  await byM(last)
  expect(await approveInStep(page, lead, last)).toBeUndefined()
  await expect(sheet.locator('[data-variant="primary"]:visible')).toHaveText(['Back to the board'])
  await sheet.getByTestId('review-back').click()
  await expect(sheet).toHaveCount(0)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
})

test('from the ticket panel, Next opens the next card’s review step over the board, and Back to the board closes the panel and the step', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const list = await threeApprovals(lead, 'Next from the panel')
  const sheet = reviewSheet(page)
  await page.goto(`/w/PA/board?peek=${list[0]}`)
  await page.getByTestId('ticket-peek').getByTestId('approval-review').click()
  const next = await approveInStep(page, lead, list[0])
  expect(next).toBeTruthy()
  await pressNext(page, lead, next!)
  await expect(page.getByTestId('ticket-peek')).toHaveCount(0)
  expect(await approveInStep(page, lead, next!)).toBeTruthy()
  await sheet.getByTestId('review-back').click()
  await expect(sheet).toHaveCount(0)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
  // The panel's step at the list's end: Back, the one primary, closes the step and the panel.
  const last = list.find((k) => k !== list[0] && k !== next)!
  await page.goto(`/w/PA/board?peek=${last}`)
  await page.getByTestId('ticket-peek').getByTestId('approval-review').click()
  expect(await approveInStep(page, lead, last)).toBeUndefined()
  await sheet.getByTestId('review-back').click()
  await expect(sheet).toHaveCount(0)
  await expect(page.getByTestId('ticket-peek')).toHaveCount(0)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
})

test('the ticket panel’s Review and approve opens the review step, and Reject… asks a reason that goes with the move', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)
  await page.goto(`/w/PA/board?peek=${key}`)
  const pk = page.getByTestId('ticket-peek')
  await pk.getByTestId('approval-review').click()
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet).toBeVisible()
  expect(await state(lead, key)).toBe('awaiting-approval')
  await sheet.getByTestId('review-reject').click()
  const send = sheet.getByTestId('review-reject-send')
  await expect(send).toBeDisabled()
  await sheet.getByTestId('review-reason').fill('The plain-text email still shows the whole code.')
  await send.click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Rejected · ${key} moved back to in-review, with your reason.`)
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`, undefined, { full: true }), 200, 'ticket.get').ticket
  expect(t.state).toBe('in-review')
  expect(t.changed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })
})

test('a drop onto approved opens the review step, the column saying so while the card is over it @desktop', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)
  await page.goto('/w/PA/board')
  await boardReady(page)
  // While the card is over approved, the column says the drop reviews it.
  const src = card(page, key)
  const dst = column(page, 'approved')
  await src.scrollIntoViewIfNeeded()
  await dst.scrollIntoViewIfNeeded()
  const a = (await src.boundingBox())!
  const b = (await dst.boundingBox())!
  await page.mouse.move(a.x + a.width / 2, a.y + 20)
  await page.mouse.down()
  await page.mouse.move(b.x + b.width / 2, b.y + 40, { steps: 12 })
  await expect(dst.getByTestId('drop-hint')).toHaveText(`Drop to review ${key} for approval`)
  // board-2c.html's hint: 8 by 12 inside its dashed edge, its words centred.
  await expect(dst.getByTestId('drop-hint')).toHaveCSS('padding', '8px 12px')
  await expect(dst.getByTestId('drop-hint')).toHaveCSS('text-align', 'center')
  await page.mouse.up()
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-approve')).toBeVisible()
  expect(await state(lead, key)).toBe('awaiting-approval')
  await page.keyboard.press('Escape')
  await expect(sheet).toHaveCount(0)
  expect(await state(lead, key)).toBe('awaiting-approval')
  // A drop onto any other allowed column is sent: wont-fix asks for its field.
  await dragCard(page, key, 'wont-fix')
  await expect(page.getByRole('dialog', { name: `Move ${key} to Won't fix` })).toBeVisible()
})

test('a drop onto a column no edge reaches, then Approve picked from the refusal’s allowed moves, opens the review step and sends nothing @desktop', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)
  const before = want(await lead.web.call('GET', `/v1/tickets/${key}`, undefined, { full: true }), 200, 'ticket.get').ticket
  await page.goto('/w/PA/board')
  await boardReady(page)
  for (const onto of ['done', 'backlog']) {
    // The server refuses the move (transition_not_allowed), and the dialog lists the moves it allows.
    await dragCard(page, key, onto)
    const refused = page.getByRole('dialog', { name: `${key} was not moved` })
    await expect(refused).toBeVisible()
    const approve = refused.locator('[data-item="approved"]')
    await expect(approve).toContainText('opens the review step')
    await expect(refused.locator('[data-item="in-review"]')).toContainText('opens the review step')
    await approve.click()
    const sheet = page.getByTestId('review-sheet')
    await expect(sheet.getByTestId('review-approve')).toBeVisible()
    await expect(sheet.getByTestId('review-what')).toContainText(`Approve moves ${key} from awaiting-approval to approved.`)
    await page.keyboard.press('Escape')
    await expect(sheet).toHaveCount(0)
  }
  const after = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect(after.state, 'no ticket is approved without its review step').toBe('awaiting-approval')
  expect(after.version).toBe(before.version)
  const events = want(await lead.web.call('GET', '/v1/workspaces/PA/events', undefined, { after: before.changed.seq, limit: 500 }), 200, 'event.read').events
  expect(events.filter((e: { type: string; tickets?: string[] }) => e.type === 'ticket.transitioned' && (e.tickets ?? []).includes(key))).toEqual([])
})

// Review round 2, B1: until the workspace's workflow is read, whether a
// move approves cannot be told, so a drop or a pick that may approve sends
// nothing. A failed read says so, and Try again reads it; once read, the
// move goes on, here to the review step (ui_board_approve_detail).
const CONFIG = /\/v1\/workspaces\/PA\/config(\?|$)/
const transitioned = async (lead: Lead, after: number, keys: string[]) =>
  want(await lead.web.call('GET', '/v1/workspaces/PA/events', undefined, { after, limit: 500 }), 200, 'event.read').events.filter(
    (e: { type: string; tickets?: string[] }) => e.type === 'ticket.transitioned' && (e.tickets ?? []).some((k) => keys.includes(k)),
  )
const headOf = async (lead: Lead) =>
  want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get').as_of_seq as number

test('with the workflow’s read failing, a drop onto approved and the ticket page’s pick of it send nothing; Try again reads it and opens the review step @desktop', async ({ leadPage: page, lead }) => {
  const a = await goalTicket(lead.web, 'Unread workflow: a drop')
  const b = await goalTicket(lead.web, 'Unread workflow: the ticket page’s pick')
  await toApproval(lead.web, a)
  await toApproval(lead.web, b)
  const head = await headOf(lead)
  // A busy read is sent again quietly for up to ten seconds before it fails
  // (R394), so each failure below is awaited that long.
  const busy = (r: Route) =>
    r.fulfill({ status: 503, contentType: 'application/problem+json', body: JSON.stringify({ type: 'urn:baton:problem:busy', title: 'Service Unavailable', status: 503, code: 'busy', detail: 'The server is busy.', retryable: true }) })
  await page.route(CONFIG, busy)

  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'awaiting-approval')
  await dragCard(page, a, 'approved')
  const held = page.getByTestId('move-held')
  await expect(held).toHaveAttribute('data-failed', '', { timeout: 15_000 })
  await expect(held).toContainText('The workflow could not be read, so nothing was sent')
  await expect(page.getByTestId('review-sheet')).toHaveCount(0)
  expect(await state(lead, a)).toBe('awaiting-approval')
  // Read again, the move goes on to the review step, which still sends nothing.
  await page.unroute(CONFIG)
  await page.getByTestId('move-held-retry').click()
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-approve')).toBeVisible()
  await expect(held).toHaveCount(0)
  expect(await state(lead, a)).toBe('awaiting-approval')
  await page.keyboard.press('Escape')
  await expect(sheet).toHaveCount(0)

  // The ticket page's Move picker: its approving item waits for the workflow too.
  await page.route(CONFIG, busy)
  await page.goto(`/t/${b}`)
  await expect(page.getByTestId('approval-call')).toHaveCount(0)
  await page.getByTestId('move-ticket').first().click()
  await page.getByRole('dialog', { name: `Move ${b}` }).locator('[data-item="approved"]').click()
  await expect(held).toHaveAttribute('data-failed', '', { timeout: 15_000 })
  await page.getByRole('dialog', { name: `${b} was not moved` }).getByRole('button', { name: 'Cancel' }).click()
  await expect(held).toHaveCount(0)
  expect(await state(lead, b)).toBe('awaiting-approval')
  expect(await transitioned(lead, head, [a, b]), 'no ticket is approved without its review step').toEqual([])
})

test('with the workflow’s read slow, a drop onto approved waits for it, then opens the review step @desktop', async ({ leadPage: page, lead }) => {
  const a = await goalTicket(lead.web, 'Slow workflow: a drop')
  await toApproval(lead.web, a)
  const head = await headOf(lead)
  // The read is answered only when the test lets it go.
  let release = () => {}
  const gate = new Promise<void>((r) => (release = r))
  await page.route(CONFIG, async (r) => {
    await gate
    await r.continue()
  })
  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'awaiting-approval')
  await dragCard(page, a, 'approved')
  const held = page.getByTestId('move-held')
  await expect(held).toHaveText(`${a} moves once the workflow is read: a move onto approved may approve it, and approving opens the review step first.`)
  expect(await state(lead, a)).toBe('awaiting-approval')
  release()
  await expect(page.getByTestId('review-sheet').getByTestId('review-approve')).toBeVisible()
  await expect(held).toHaveCount(0)
  expect(await state(lead, a)).toBe('awaiting-approval')
  expect(await transitioned(lead, head, [a])).toEqual([])
})

test('a ?move= link focuses the state it names in the move picker, else the picker’s title, so Enter alone moves nowhere it did not name', async ({ leadPage: page, lead }) => {
  // Review round 2, N3: approved is no move from backlog, so nothing in the picker has the focus.
  const k = await goalTicket(lead.web, 'Move link: from backlog')
  const head = await headOf(lead)
  await page.goto(`/t/${k}?move=approved`)
  const picker = page.getByRole('dialog', { name: `Move ${k}` })
  await expect(picker.getByRole('heading', { name: `Move ${k}` })).toBeFocused()
  await page.keyboard.press('Enter')
  await page.waitForTimeout(1000)
  await expect(picker).toBeVisible()
  expect(await state(lead, k)).toBe('backlog')
  expect(await transitioned(lead, head, [k])).toEqual([])
  // A state it may move to has the focus, so Enter moves there.
  await page.goto(`/t/${k}?move=ready`)
  await expect(picker.locator('[data-item="ready"]')).toBeFocused()
})

test('one who may reject but not approve gets Reject… alone, with its reason, and the move is called a rejection; their Waits say they owe it', async ({ page, context, baton, lead }) => {
  // Approve names the role owner and Reject the role approver: pat, an approver, owes the wait (ruling 29's union).
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['approver'])
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const e of cfg.workflow.transitions) {
    if (e.label === 'approve') e.guards = { ...(e.guards ?? {}), allowed_roles: ['owner'] }
    if (e.label === 'reject') e.guards = { ...(e.guards ?? {}), allowed_roles: ['approver'] }
  }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const key = await goalTicket(lead.web, 'Reject only: pat may send it back')
  await toApproval(lead.web, key)
  await context.addCookies([pat.browserCookie(baton.url)])

  // The ticket's Waits say pat owes it, though the row names only the first role.
  await page.goto(`/t/${key}`)
  await expect(page.getByTestId('waits-block').locator('[data-kind="approval"]')).toContainText('you')
  // pat may only send it back: no blue button, Reject… alone, beside no Review and approve.
  await expect(page.getByTestId('approval-send-back')).toHaveText('Reject…')
  await expect(page.getByTestId('approval-review')).toHaveCount(0)
  await expect(page.getByTestId('approval-call').locator('[data-variant="primary"]')).toHaveCount(0)

  await page.goto(`/t/${key}?review&from=needs`)
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('review-what')).toContainText('Approve is for role owner; you may reject it, with a reason.')
  // pat is not the approver: nothing else holds the move (review round 2, N2).
  await expect(sheet.getByTestId('review-held-none')).toHaveText('Nothing else holds it.')
  await expect(sheet.getByTestId('review-approve')).toHaveCount(0)
  await expect(sheet.locator('[data-variant="primary"]:visible')).toHaveCount(0)
  await sheet.getByTestId('review-reject').click()
  const send = sheet.getByTestId('review-reject-send')
  await expect(send).toBeDisabled()
  await sheet.getByTestId('review-reason').fill('The receipt still prints the whole code.')
  await send.click()
  // The sent line names whom the move is addressed to: lead moved it there, and it has no assignee (review round 2, N4).
  await expect(sheet.getByTestId('review-done')).toContainText(`Rejected · ${key} moved back to in-review, with your reason. lead is told.`)
  const moved = want(await lead.web.call('GET', `/v1/tickets/${key}`, undefined, { full: true }), 200, 'ticket.get').ticket
  expect(moved.state).toBe('in-review')
  expect(moved.changed.by).toMatchObject({ handle: 'pat', credential: 'web_session' })
})

test('on a phone the card’s moves say that approving opens the review step, and picking it does @phone', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'awaiting-approval')
  await card(page, key).getByTestId('card-move').click()
  const picker = page.getByRole('dialog', { name: `Move ${key}` })
  const approve = picker.locator('[data-item="approved"]')
  await expect(approve).toContainText('opens the review step')
  await expect(picker.locator('[data-item="in-review"]')).toContainText('opens the review step')
  await expect(picker.locator('[data-item="wont-fix"]')).not.toContainText('opens the review step')
  await approve.click()
  await expect(page.getByTestId('review-sheet').getByTestId('review-approve')).toBeVisible()
  expect(await state(lead, key)).toBe('awaiting-approval')
})

test('Waiting on in the board’s Filter keeps the cards a chosen party owes a wait on; a role’s page and /owed list what each owes @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const byRole = await goalTicket(lead.web, 'Owed: the terms page names the cap')
  await addWait(lead.web, byRole, { kind: 'role', target: 'reviewer', reason: 'name the cap in the terms page' })
  const byMe = await goalTicket(lead.web, 'Owed: the rounding rule for the cap')
  await addWait(impl.session, byMe, { kind: 'actor', target: 'lead', reason: 'confirm the rounding rule for the cap' })
  const none = await goalTicket(lead.web, 'Owed: a ticket that waits on nothing')

  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByTestId('board-filter').click()
  const panel = page.getByTestId('board-filter-panel')
  await panel.getByRole('checkbox', { name: 'role reviewer' }).check()
  await expect(page).toHaveURL(/[?&]waiting=role%3Areviewer/)
  await expect(card(page, byRole)).toBeVisible()
  await expect(card(page, byMe)).toHaveCount(0)
  await expect(card(page, none)).toHaveCount(0)
  await panel.getByRole('checkbox', { name: 'role reviewer' }).uncheck()
  await panel.getByRole('checkbox', { name: 'Me', exact: true }).check()
  await expect(card(page, byMe)).toBeVisible()
  await expect(card(page, byRole)).toHaveCount(0)
  await page.keyboard.press('Escape')

  // A role's page lists what its holders owe as the role.
  await page.goto('/w/PA/role/reviewer')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Role reviewer')
  await expect(page.locator(`[data-testid="owed-row"][data-ticket="${byRole}"]`)).toBeVisible()
  await expect(page.locator(`[data-testid="owed-row"][data-ticket="${byMe}"]`)).toHaveCount(0)

  // /owed: what lead owes, each row acting as on the Dashboard; and what is owed to lead.
  await page.goto('/owed')
  const mine = page.locator(`[data-testid="owed-row"][data-ticket="${byMe}"]`)
  await expect(mine).toBeVisible()
  await expect(mine.getByTestId('needs-close')).toBeVisible()
  const owedTo = want(await lead.web.call('GET', '/v1/owed', undefined, { dir: 'to', party: 'me', limit: 50 }), 200, 'owed.list').total
  await page.getByRole('tab', { name: /Owed to you/ }).click()
  await expect(page).toHaveURL(/[?&]dir=to/)
  await expect(page.getByTestId('owed-list')).toHaveAttribute('data-dir', 'to')
  if (owedTo > 0) await expect(page.getByTestId('owed-row').first()).toBeVisible()
  else await expect(page.getByTestId('owed-empty')).toBeVisible()

  // A person's or a role's wait says why on its line (ticket-2c.html).
  await page.goto(`/t/${byMe}`)
  await expect(page.getByTestId('waits-block').locator('[data-testid="wait-row"][data-kind="actor"]')).toContainText('you: confirm the rounding rule for the cap')
  // A wait opened in place links the list of whoever owes it.
  await page.goto(`/t/${byRole}`)
  const row = page.getByTestId('waits-block').locator('[data-testid="wait-row"][data-kind="role"]')
  await expect(row).toContainText('reviewer: name the cap in the terms page')
  await row.getByRole('button', { name: /show all of it/ }).click()
  await row.getByTestId('wait-owed-list').click()
  await expect(page).toHaveURL(/\/w\/PA\/role\/reviewer$/)
})
