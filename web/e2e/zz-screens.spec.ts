// The slice 2b screenshot pass (plan section 6): every new state at
// 1280x800 and 390x844 in Chromium and 1280x800 in WebKit, in the four
// looks, Slate and Graphite, each dark and light (look step plan, section
// 7), each look's images in a directory of its own. It
// writes images to BATON_SCREENS for a person (or a model) to look at. It
// runs only in the screens projects (npm run e2e:screens;
// playwright.config.ts, ruling R59), never in the default run; check-all
// runs it as a step of its own on SQLite (ruling R90), so a UI change
// that leaves it stale fails the builder's own check-all.
//
// The follow-up's pass ("follow-up screens", ruling R53) adds every state
// of /approve (code entry; the card with each warning; narrowed; approved
// and waiting; collected; denied; expired; R54's dead end), the proposal
// card's (pending with its diff, the body as fields, stale, approved,
// denied), the Approve tab and its batch, the grants page, the "Others
// may answer" switch, the editor in each form, and the composer's "Discard
// your text?" ask (finding r-19; ruling R88). Its images are named f01-…
// beside 2b's. "Expired" is the browser's clock moved past the
// request's 10 minutes (Playwright's page.clock): the server has no clock
// to move, and derives expiry on read as the page does.
//
// The polish batch's pass ("polish screens", round 0) adds the states its
// fixes bring: named p01-… beside the others. Its second stage's pass
// ("team screens") adds the pages and states the owner's UI rulings
// brought (R102's Team and Server admin, R95(a)'s helper text and its one
// confirmation, R107's empty tab pointing to the work, R99's details on a
// long context): named t01-….
//
// Slice 2c's pass ("2c screens") adds the Dashboard (every section, "1 new",
// Check acknowledged), the review step, the board's For you and Waiting on,
// the ticket's links line, Waits and Items with their composers, the
// blocked move, a decision's Links and See A, Correct my answer, the
// raise form's About tickets, Decide's rows and Approve tab, /owed and a
// role's page: named c01-….
//
// The look step's pass ("look screens") adds the account page (Appearance
// and Keyboard, a change sending, single keys off and the help saying so)
// and the pages of the look step plan's section 4.3 that the others do not
// reach: Home, Not found, and sign-in, an invitation and a reset link, each
// opened signed out in a browser that remembers the look. Named l01-….
//
// Slice 4's pass ("attach screens"; slice 4 plan, section 6) adds its
// views: a ticket with pictures in its notes and description, its gallery,
// the viewer and Compare, and a refused paste; a decision with pictures,
// its card, the viewer, an answer with a picture, and Decide's rows; the
// Lint page and Redact…'s plan; the templates list, a template, the editor
// and New ticket from a template; and the raise form with an option's
// picture, each to be set beside its mock-up in docs/design/blend. Named
// a01-….
//
// Slice 3's pass ("claims screens"; slice 3 plan, section 6) adds its
// views in Slate light and Graphite dark, each to be set beside its frame
// in docs/design/blend: the board with the Agents strip, lanes by holder
// and the card's lease ring; the filter bar and Save view…; the ticket's
// claim line, Take over and Break claim; the hand-off composer's after-row;
// and the bell with its dot and its list. Named s01-…. Its badges pass
// draws each claim badge, a lane at its limit, the stale ticket and its
// Check row from served reads, and the Progress panel. Named b01-….
import type { Browser, Locator, Page, TestInfo } from '@playwright/test'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, connectionPath, humanOn, want } from './support/api'
import { askToEnrol, config as readConfig, NEW_ADDRESS, pickup, propose } from './support/approve'
import { arcsWorld, builtArc, changeFocus, focusBody, focusOf, newArc, toChecking } from './support/arcs'
import { badgeWorld, heldTicket, oneHeld, serveBadges } from './support/claims'
import { answer, claimMove, COMMENT, HOSTILE, LINT_TEXT, move, queueItems, raise, ticketVersion, undoWindow, commentBox } from './support/decision'
import { pictureDecision } from './support/decisionPictures'
import { proposed } from './support/docProposal'
import { boardReady, expect, showColumn, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { addItem, addLink, addWait, goalTicket, needsWorld } from './support/needs'
import { attach, demoFile, pasteFile, ready } from './support/pictures'
import { append, editSummary, LOOKS, lookName, newTicket, openTicket, pickMove, setLook, summaryVersion, text } from './support/ticket'
import { reviewByOther } from './support/workflow'

const out = process.env.BATON_SCREENS ?? 'test-results/screens'

/** Opens one of a decision page's actions: its button, or on a phone the
 *  Actions… menu they fold into when there are two or more (round 3, R3-05). */
async function decisionAction(page: Page, id: string) {
  const button = page.getByTestId(`action-${id}`)
  const menu = page.getByTestId('decision-actions')
  await expect(button.or(menu)).toBeVisible()
  if (await button.isVisible()) return button.click()
  await menu.click()
  await page.locator(`[data-item="${id}"]`).click()
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, full = false) => {
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `${String(++n).padStart(2, '0')}-${name}.png`), fullPage: full })
    }
    await undoWindow(page, 8_000)

    // The world: lead holds owner and reviewer; agents impl-1 and rev-1.
    const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/lead'), 200, 'member.get').member
    want(await lead.web.call('PATCH', '/v1/workspaces/PA/members/lead', { expected_version: m.version, roles: ['owner', 'reviewer'] }), 200, 'member.update')
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
    const other = await humanOn(lead.web, 'PA', 'dev-2', 'member', ['owner'])
    const goal = { goal: 'Totals follow the decided rule.' }
    const t1 = await newTicket(lead.web, 'Checkout totals with a discount code and a gift card', goal)
    want(await move(lead.web, t1, 'ready'), 200, 'to ready')
    const t2 = await newTicket(lead.web, 'Receipts: list the discount above the gift card', goal)
    const t3 = await newTicket(lead.web, 'Icons stay sharp at every zoom level', goal)

    const d1 = await raise(impl.session, {
      blocks: [t1, t2],
      urgency: 'urgent',
      context: 'The terms page says **discount first**; the current code applies the gift card first. See the [run](https://ci.example.org/runs/8812).',
      default: { option: 'A', deadline: Date.now() + 1_500, on_deadline: 'keep_waiting' },
    })
    const d2 = await raise(impl.session, {
      question: 'Show the gift card balance on receipts, on the account page, or on both?',
      options: [
        { key: 'A', label: 'On receipts', explanation: 'Print it under the total.', trade_off: 'Visible at once; longer receipts' },
        { key: 'B', label: 'On the account page', explanation: 'A line in the account summary.', trade_off: 'Short receipts; one more click' },
        { key: 'C', label: 'On both', explanation: 'Receipts and the account page.', trade_off: 'Most visible; two places to keep right' },
      ],
      recommendation: { option: 'B', reason: 'Receipts stay short.' },
      blocks: [t2],
      urgency: 'high',
      default: { option: 'B', deadline: Date.now() + 3 * 86_400_000, on_deadline: 'escalate' },
    })
    const d3 = await raise(impl.session, { question: 'Round each line, or round the total?', urgency: 'low' })
    const tech = await raise(impl.session, {
      question: 'Snap icons to whole pixels, or render vectors at each zoom?',
      kind: 'technical',
      addressee: 'role:reviewer',
      requires_ratification: true,
      blocks: [t3],
      options: [
        { key: 'A', label: 'Snap to whole pixels', explanation: 'Round icon positions.', trade_off: 'Small; slight misalignment' },
        { key: 'B', label: 'Render vectors per zoom', explanation: 'Rasterise at each zoom level.', trade_off: 'Sharp; more memory' },
      ],
      recommendation: { option: 'B', reason: 'Sharp at every zoom; memory cost measured at 2%.' },
    })
    want(await answer(rev.session, tech.key, { kind: 'option', option: 'B', comment: 'Agree; cap the cache at three zoom levels.' }), 201, 'rev-1 answers')
    await page.waitForTimeout(1_600)

    await setLook(lead, look, { page, path: '/decide' })
    // The queue's rows; on a phone the first decision open as its card (R121b).
    await expect(queueItems(page).first()).toBeVisible()
    await shot('decide-queue')
    await shot('decide-queue-full', true)
    // On a phone the filters fold behind one line, after the queue.
    const folded = page.getByTestId('decide-filters')
    if (await folded.isVisible()) await folded.locator('summary').click()
    await page.getByTestId('filter-ws').focus()
    await shot('decide-filter-focus')
    await page.getByRole('tab', { name: /Ratify/ }).click()
    await shot('decide-ratify-tab')
    // The first tab is Answer (round 1, R1-23).
    await page.getByRole('tab', { name: /Answer/ }).click()

    // Batch mode, filled, then its results.
    await page.getByTestId('batch-toggle').click()
    await expect(page.getByTestId('decision-card')).toHaveCount(3)
    await shot('batch-empty')
    const card = (k: string) => page.locator(`[data-testid="decision-card"][data-key="${k}"]`)
    await card(d1.key).getByTestId('option').first().click()
    await card(d2.key).getByTestId('option').nth(2).click()
    await card(d2.key).getByTestId('mode-change').click()
    await card(d2.key).getByTestId('change-text').fill('C, but only for gift cards over 10.')
    await card(d3.key).getByTestId('mode-other').click()
    await card(d3.key).getByTestId('other-text').fill(LINT_TEXT)
    await shot('batch-filled', true)
    // Held a minute, so a busy computer has the time for the picture and the change before it goes.
    await page.evaluate(() => ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 60_000))
    await page.getByTestId('batch-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('sending')).toBeVisible()
    await shot('batch-sending')
    const v2 = (await (await lead.web.call('GET', `/v1/decisions/${d2.key}`)).body).decision.version
    want(await impl.session.call('PATCH', `/v1/decisions/${d2.key}`, { expected_version: v2, question: 'Show the gift card balance on receipts, the account page, or both, from next month?', idempotency_key: `scr:amend:${theme}` }), 200, 'amend')
    await page.getByTestId('send-now').click()
    await expect(page.getByTestId('batch-summary')).toBeVisible({ timeout: 15_000 })
    await shot('batch-results')
    await shot('batch-results-full', true)
    await page.getByTestId('batch-toggle').click()

    // A search, with the answers verbatim.
    await page.getByTestId('decide-search').fill('zoom')
    // Enter searches (round 1, R1-23).
    await page.getByTestId('decide-search').press('Enter')
    await expect(page.getByTestId('decide-row').first()).toBeVisible()
    await shot('decide-search')

    // The card on its page: fresh, then a change with words and a comment, its details open (R99).
    await page.goto(`/d/${d2.key}`)
    const c = page.getByTestId('decision-card')
    await expect(c).toBeVisible()
    await shot('card-fresh')
    await c.getByTestId('option').nth(1).click()
    await c.getByTestId('mode-change').click()
    await c.getByTestId('change-text').fill(HOSTILE)
    await (await commentBox(c)).fill(COMMENT)
    await expect(c.getByTestId('card-details')).toBeVisible()
    await shot('card-change-details', true)
    await c.getByTestId('mode-delegate').click()
    await shot('card-delegate')
    await c.getByTestId('mode-change').click()
    await page.evaluate(() => ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 60_000))
    await page.getByTestId('send').click()
    await expect(page.getByTestId('sending')).toBeVisible()
    await shot('card-sending')
    // dev-2 answers first: the card is marked, Send stopped.
    want(await answer(other, d2.key, { kind: 'other', text: 'Neither for now: the account page next quarter.' }), 201, 'dev-2 answers')
    await expect(c.getByTestId('card-mark')).toBeVisible({ timeout: 10_000 })
    await shot('card-marked', true)

    // The answered decision's page: answers, chain, facts, actions.
    await page.reload()
    await expect(page.getByTestId('decision-page')).toBeVisible()
    await shot('decision-answered', true)

    // Override on an agent's answer, and the ratify card.
    await page.goto(`/d/${tech.key}`)
    await expect(page.getByTestId('decision-card')).toBeVisible()
    await shot('card-ratify', true)
    await page.getByTestId('action-override').click()
    await page.getByTestId('decision-card').getByTestId('option').first().click()
    await shot('card-override', true)
    await decisionAction(page, 'reclassify')
    await shot('dialog-reclassify')
    await page.keyboard.press('Escape')

    // The lint refusal on a phone-sized card.
    await page.goto(`/d/${d3.key}`)
    await page.getByTestId('decision-card').getByTestId('mode-other').click()
    await page.getByTestId('decision-card').getByTestId('other-text').fill(LINT_TEXT)
    await (await commentBox(page.getByTestId('decision-card'))).fill('And ' + LINT_TEXT)
    await page.evaluate(() => ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 0))
    await page.getByTestId('send').click()
    await expect(page.getByTestId('card-result')).toHaveAttribute('data-outcome', 'lint', { timeout: 15_000 })
    await page.getByTestId('card-result').scrollIntoViewIfNeeded()
    await shot('card-lint')
    await shot('card-lint-full', true)

    // Delegation to a role lead holds: the final card.
    const del = await raise(impl.session, { question: 'Which receipts list the discount first?', urgency: 'normal' })
    want(await answer(lead.web, del.key, { kind: 'delegate', delegate_to: 'role:reviewer', comment: 'Decide on the checkout suite.' }), 201, 'delegate')
    await page.goto(`/d/${del.key}`)
    await expect(page.getByTestId('decision-card')).toBeVisible()
    await shot('card-final', true)

    // Withdraw and amend dialogs on lead's own request; reopen on a moot one.
    const own = await raise(lead.web, { question: 'Should the receipt show the code used?', urgency: 'low' })
    await page.goto(`/d/${own.key}`)
    await expect(page.getByTestId('decision-card')).toBeVisible()
    if (await page.getByTestId('decision-actions').isVisible()) {
      await shot('decision-own-phone')
      await page.getByTestId('decision-actions').click()
      await shot('decision-actions-menu')
      await page.keyboard.press('Escape')
    }
    await decisionAction(page, 'amend')
    await shot('dialog-amend')
    await page.keyboard.press('Escape')
    await decisionAction(page, 'withdraw')
    await shot('dialog-withdraw')
    await page.keyboard.press('Escape')
    const t4 = await newTicket(lead.web, 'A ticket closed under its decision', goal)
    const mootD = await raise(impl.session, { question: 'Keep the old coupon field?', blocks: [t4] })
    want(await move(lead.web, t4, 'wont-fix', { fields: { wont_fix_reason: 'Superseded by the new checkout.' } }), 200, 'close')
    await page.goto(`/d/${mootD.key}`)
    await expect(page.getByTestId('decision-page')).toHaveAttribute('data-state', 'moot')
    await page.getByTestId('action-reopen').click()
    await shot('dialog-reopen')
    await page.keyboard.press('Escape')

    // Raising: the form, then its refusal of an early deadline.
    await page.goto(`/w/PA/decide/new?blocks=${t3}`)
    await shot('raise-empty', true)
    await page.getByTestId('raise-kind').selectOption('technical')
    await page.getByTestId('raise-submit').click()
    await shot('raise-errors', true)

    // The ticket: the decisions block, the card in place, entries, the peek, the move dialog.
    await raise(impl.session, { question: 'Charge shipping before or after the discount?', blocks: [t1], unrelated_to: [d1.key], urgency: 'high', default: { option: 'A', deadline: Date.now() + 86_400_000, on_deadline: 'escalate' } })
    await editSummary(lead.web, t1, { status: `Waiting on ${d1.key}; ${tech.key} settled the icons.`, next_step: text(120, 'latin', 'Next ') })
    await openTicket(page, t1)
    await shot('ticket-open-decision')
    await page.getByTestId('block-answer').first().click()
    await expect(page.getByTestId('in-place-card')).toBeVisible()
    await shot('ticket-in-place-card', true)
    // Beside the summary the card is the kit's dialog (the owner's report F3); Esc closes it.
    if (await page.getByTestId('in-place-dialog').isVisible()) {
      await page.keyboard.press('Escape')
      await expect(page.getByTestId('in-place-dialog')).toBeHidden()
    }
    await page.getByTestId('summary-status').locator(`button[data-decision-key="${tech.key}"]`).click()
    await expect(page.getByTestId('decision-peek')).toBeVisible()
    await shot('ticket-peek')
    await page.keyboard.press('Escape')
    await pickMove(page, t1, 'in-progress')
    await expect(page.getByRole('dialog')).toBeVisible()
    await shot('ticket-move-blocked')
    await page.keyboard.press('Escape')
    await openTicket(page, t3)
    await page.locator('#entries').scrollIntoViewIfNeeded()
    await shot('ticket-decision-entries', true)

    // The board's badge, the config's authority, the help dialog, the scope pickers.
    await page.goto('/w/PA/board')
    await expect(page.getByTestId('board')).toBeVisible()
    await shot('board-waiting')
    await page.goto('/w/PA/admin/config#authority')
    await page.getByTestId('cfg-card-decisions').scrollIntoViewIfNeeded()
    await shot('config-authority')
    await page.keyboard.press('?')
    await shot('help')
    await page.keyboard.press('Escape')
    await page.goto('/me/tokens')
    await page.getByRole('button', { name: 'Create token' }).first().click()
    await shot('token-dialog')
    await page.keyboard.press('Escape')
    await page.goto('/decide')
    await shot('decide-after', true)
    // What was decided above, newest first, with the answers as given (R104).
    await page.goto('/decide?tab=decided')
    await expect(page.getByTestId('decided-row').first()).toBeVisible()
    await shot('decide-decided-tab', true)
    await sendNothing(page)
  })
}

/** Leaves nothing waiting to send. */
async function sendNothing(page: Page) {
  await page.evaluate(() => ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 0))
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`follow-up screens ${theme}`, async ({ leadPage: page, baton, lead }, info) => {
    test.setTimeout(300_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, full = false) => {
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `f${String(++n).padStart(2, '0')}-${name}.png`), fullPage: full })
    }
    await undoWindow(page, 4_000)
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])

    // /approve: the code entry, then a request with every warning, opened from its link.
    await setLook(lead, look, { page, path: '/approve' })
    await expect(page.getByTestId('approve-code')).toBeVisible()
    await shot('approve-code')
    await page.getByTestId('approve-code').fill('wdjb-mjha')
    await shot('approve-code-invalid')
    const a = await askToEnrol(baton, {
      agent: 'coord-2',
      newAgent: true,
      host: 'box-a',
      from: NEW_ADDRESS,
      binding: 'off',
      scopes: ['read', 'write', 'decide', 'propose'],
      workspaces: [{ workspace: 'PA', role: 'coordinator' }],
      note: 'Coordinator for Project A, set up by the planning agent. [Open the plan](https://example.org/plan) <b>today</b>.',
    })
    await page.goto(`/approve?code=${a.userCode}`)
    const card = page.getByTestId('request-card')
    await expect(card).toBeVisible()
    // decide and propose start unticked (ruling R82e): tick both, so the card
    // shows the request as asked, with every warning, before it is narrowed.
    await card.getByTestId('grant-scope-decide').check()
    await card.getByTestId('grant-scope-propose').check()
    await shot('approve-warnings')
    await shot('approve-warnings-full', true)
    await card.getByTestId('request-warnings').scrollIntoViewIfNeeded()
    await shot('approve-warnings-ticks')
    // Narrowed: decide dropped again, the binding tightened, another role, an expiry.
    await card.getByTestId('grant-scope-decide').uncheck()
    await card.getByTestId('grant-scope-propose').uncheck()
    // The binding, the role and the expiry sit under "Role, address and token", folded as the blend's request card draws it.
    await card.getByTestId('grant-more').locator('summary').click()
    await card.getByTestId('grant-binding').selectOption('subnet')
    await card.getByTestId('grant-role-PA').fill('reviewer')
    await card.getByTestId('grant-expiry').fill('30')
    for (const t of ['user_code_prefilled', 'new_address', 'label_in_use', 'new_agent']) await card.getByTestId(`tick-${t}`).check()
    await card.getByTestId('grant-controls').scrollIntoViewIfNeeded()
    await shot('approve-narrowed')
    await shot('approve-narrowed-full', true)
    await page.getByTestId('approve-send-bar').scrollIntoViewIfNeeded()
    await shot('approve-ready-to-send')
    await page.getByTestId('approve-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('sending')).toBeVisible()
    await shot('approve-sending')
    await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 15_000 })
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('approve-waiting')
    want(await pickup(baton, a), 201, 'pickup')
    await expect(card.getByTestId('request-collected')).toBeVisible({ timeout: 10_000 })
    await shot('approve-collected')
    await shot('approve-collected-full', true)

    // Denied: an existing agent's request, from a seen address.
    const b = await askToEnrol(baton, { agent: 'impl-1', host: 'box-b', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
    await page.goto('/approve')
    await page.getByTestId('approve-code').fill(b.userCode)
    await page.getByTestId('approve-code-go').click()
    await expect(card).toBeVisible()
    await shot('approve-existing-agent')
    await card.getByTestId('choose-deny').click()
    await card.getByTestId('deny-reason').fill('Not one of ours: no box-b was planned this week.')
    await page.evaluate(() => ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 0))
    await shot('approve-deny-reason')
    await page.getByTestId('approve-send-bar').getByTestId('send').click()
    await expect(card.getByTestId('request-denied')).toBeVisible({ timeout: 10_000 })
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('approve-denied')

    // R54's dead end: asked as new, but the agent exists.
    const d = await askToEnrol(baton, { agent: 'impl-1', newAgent: true, host: 'box-d', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
    await page.goto(`/approve/${d.id}`)
    await expect(card.getByTestId('request-blocked')).toBeVisible()
    await shot('approve-blocked')

    // Proposals: a config change with its diff, a member change as fields, an agent asking for decide.
    const cfg = await readConfig(lead.web)
    const p1 = await propose(coord.session, 'PA', 'config.change', { expected_version: cfg.config_version, config: { ...cfg.config, labels: [...(cfg.config.labels ?? []), 'web-ui'], columns: { ...(cfg.config.columns ?? {}), 'in-review': { wip: 4 } } } }, { ws: 'PA' }, 'Tickets about the web UI need a label of their own, and reviews pile up: cap them at 4.')
    const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/impl-1'), 200, 'member.get').member
    const p2 = await propose(coord.session, 'PA', 'member.update', { expected_version: m.version, roles: ['implementer', 'reviewer'] }, { ws: 'PA', handle: 'impl-1' }, 'impl-1 reviews the checkout work too.')
    const conn = want(await lead.web.call('GET', connectionPath(impl.handle, impl.connectionId)), 200, 'connection.get').connection
    const p3 = await propose(coord.session, 'PA', 'connection.update', { expected_version: conn.version, scopes: ['read', 'write', 'decide'] }, { handle: impl.handle, id: impl.connectionId }, 'impl-1 answers technical decisions on box-a.')

    await page.goto('/decide?tab=approve')
    await expect(page.getByTestId('approve-row').first()).toBeVisible()
    await shot('decide-approve-tab')
    await shot('decide-approve-tab-full', true)
    await page.getByTestId('approve-batch-toggle').click()
    await expect(page.getByTestId('approve-batch')).toBeVisible()
    await expect(page.getByTestId('proposal-card').first()).toBeVisible()
    await shot('decide-approve-batch')
    await shot('decide-approve-batch-full', true)
    await page.getByTestId('approve-batch-done').click()

    await page.goto(`/p/${p1}`)
    const pc = page.getByTestId('proposal-card')
    await expect(pc).toBeVisible()
    await shot('proposal-config-diff')
    await pc.getByTestId('proposal-json').locator('summary').click()
    await shot('proposal-config-diff-full', true)
    await page.getByTestId('proposal-send-bar').scrollIntoViewIfNeeded()
    await shot('proposal-ready')
    await page.evaluate(() => ((window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 0))
    await page.getByTestId('proposal-send-bar').getByTestId('send').click()
    await expect(pc.getByTestId('proposal-approved')).toBeVisible({ timeout: 10_000 })
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('proposal-approved')
    await page.goto(`/p/${p2}`)
    await expect(pc).toBeVisible()
    await shot('proposal-member-fields', true)
    await page.goto(`/p/${p3}`)
    await expect(pc).toBeVisible()
    await shot('proposal-connection-decide', true)
    await pc.getByTestId('choose-deny').click()
    await pc.getByTestId('deny-reason').fill('Not yet: after the checkout release.')
    await page.getByTestId('proposal-send-bar').getByTestId('send').click()
    await expect(pc.getByTestId('proposal-denied')).toBeVisible({ timeout: 10_000 })
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('proposal-denied')
    // Stale: proposed against the version p1's approval replaced.
    const p4 = await propose(coord.session, 'PA', 'config.change', { expected_version: cfg.config_version, config: { ...cfg.config, labels: [...(cfg.config.labels ?? []), 'handbook'] } }, { ws: 'PA' }, 'A label for the handbook.').catch(() => '')
    if (p4) {
      await page.goto(`/p/${p4}`)
      await expect(pc.getByTestId('proposal-stale')).toBeVisible()
      await shot('proposal-stale')
    }

    // The authority's "Others may answer", on then off.
    await page.goto('/w/PA/admin/config#decisions')
    await page.getByTestId('others-may-answer').scrollIntoViewIfNeeded()
    await shot('authority-others-on')
    await page.getByTestId('others-may-answer').getByRole('switch').click()
    await expect(page.getByTestId('others-may-answer')).toHaveAttribute('data-on', 'false', { timeout: 10_000 })
    await shot('authority-others-off')

    // Grants: the switch off, on, the ceiling form; a live grant once the server builds grants.
    await page.goto('/w/PA/admin/grants')
    await expect(page.getByTestId('grants-switch')).toBeVisible()
    await shot('grants-off')
    await page.getByTestId('grants-switch').getByRole('switch').click()
    await expect(page.getByTestId('grants-switch')).toHaveAttribute('data-on', 'true', { timeout: 10_000 })
    await shot('grants-on')
    await page.getByTestId('grant-new').click()
    await page.getByTestId('grant-grantee').fill('coord-1')
    await page.getByTestId('grant-form-roles').fill('implementer')
    await shot('grants-form')
    await page.getByTestId('grant-submit').click()
    await page.waitForTimeout(800)
    await shot('grants-after-submit')
    await page.keyboard.press('Escape')
    const g = await lead.web.call('GET', '/v1/grants')
    if (g.status === 200 && (g.body.grants ?? []).length) {
      await page.goto('/w/PA/admin/grants')
      await expect(page.getByTestId('grant').first()).toBeVisible()
      await shot('grants-live', true)
      await page.getByTestId('grant-revoke').first().click()
      await shot('grants-revoke-dialog')
      await page.keyboard.press('Escape')
    }

    // The editor in each form: the composer (write, a check list, preview), the summary, a move's dialog, raise and amend.
    const t = await newTicket(lead.web, 'Checkout totals with a discount code and a gift card', { goal: 'Totals follow the decided rule.' })
    await openTicket(page, t)
    // The composer at the activity's end (the owner's report F3).
    const inline = page.getByTestId('composer-inline')
    await inline.getByTestId('composer-body').fill('Checked the **terms page**: the discount applies first.\n\n- [x] reproduce\n- [ ] fix the order\n\n```\ngo test ./checkout/...\n```')
    await inline.getByRole('toolbar', { name: 'Formatting' }).locator('[data-action="bold"]').focus()
    await inline.scrollIntoViewIfNeeded()
    await shot('editor-composer-write')
    await inline.getByRole('tab', { name: 'Preview' }).click()
    await shot('editor-composer-preview')
    await inline.getByRole('tab', { name: 'Write' }).click()
    await inline.getByTestId('composer-body').fill('')
    // A dialog, Ask… (the Ask dialog, R248): Esc on typed text asks first
    // (finding r-19), a state of its own; Discard then closes it.
    await page.getByTestId('ask-question').click()
    const comp = page.getByTestId('ask-dialog')
    await comp.getByLabel('Question', { exact: true }).fill('Which rounding rule applies to the gift card?')
    await page.keyboard.press('Escape')
    await expect(comp.getByTestId('dialog-discard')).toBeVisible()
    await expect(comp.getByTestId('dialog-keep-editing')).toBeFocused()
    await shot('editor-composer-discard')
    await comp.getByTestId('dialog-discard-confirm').click()
    await expect(comp).toBeHidden()
    await page.getByTestId('edit-summary').click()
    await expect(page.getByTestId('summary-editor')).toBeVisible()
    await shot('editor-summary', true)
    await page.keyboard.press('Escape')
    const c2 = await readConfig(lead.web)
    const states = c2.config.workflow.states.map((st: { name: string; required_fields?: string[] }) => (st.name === 'ready' ? { ...st, required_fields: ['summary.goal', 'summary.notes'] } : st))
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c2.config_version, config: { ...c2.config, workflow: { ...c2.config.workflow, states } } }), 200, 'config.change')
    const t2 = await newTicket(lead.web, 'A ticket moved without its summary')
    await openTicket(page, t2)
    await pickMove(page, t2, 'ready')
    await expect(page.getByTestId('missing-fields')).toBeVisible()
    await shot('editor-move-dialog')
    await page.keyboard.press('Escape')
    await page.goto(`/w/PA/decide/new?blocks=${t}`)
    await page.getByTestId('raise-context').scrollIntoViewIfNeeded()
    await shot('editor-raise-context')
    const own = await raise(lead.web, { question: 'Should the receipt show the code used?', urgency: 'low', context: 'Asked by **support** twice.' })
    await page.goto(`/d/${own.key}`)
    await decisionAction(page, 'amend')
    await shot('editor-amend-context')
    await page.keyboard.press('Escape')

    // Expired: the page left open past the request's 10 minutes.
    const c = await askToEnrol(baton, { agent: 'impl-7', newAgent: true, host: 'box-e', from: '203.0.113.9', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
    await page.clock.install()
    await page.goto(`/approve?code=${c.userCode}`)
    await expect(card).toHaveAttribute('data-state', 'pending')
    await page.clock.fastForward('10:30')
    await expect(card).toHaveAttribute('data-state', 'expired')
    await shot('approve-expired')

  })
}

// The polish batch's pass (round 0; rulings R91, R92 and R94): the
// described new ticket, Ask… to an agent with its answer, the raise form
// with an agent and with a request that comes back to the asker, Send
// now, a card whose option keys are longer than one letter (the
// owner's report F1 on BAT-1), and a ticket opened in place over the board
// (the owner's report F2). Its images are named p01-… beside the others.
for (const look of LOOKS) {
  const theme = lookName(look)
  test(`polish screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, full = false) => {
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `p${String(++n).padStart(2, '0')}-${name}.png`), fullPage: full })
    }
    await undoWindow(page, 8_000)
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'decide'])
    await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')

    // R94: New ticket with a goal and a description.
    await setLook(lead, look, { page, path: '/w/PA/new' })
    await page.getByTestId('new-ticket').getByLabel('Title').fill('Receipts: list the discount above the gift card')
    await page.getByTestId('new-goal').fill('Receipts list the **discount** first, as the terms page says.')
    await page.getByTestId('new-notes').fill('## Steps\n1. Apply a discount code.\n2. Pay part by gift card.\n\n> The terms page says **discount first**.')
    await shot('new-ticket-described', true)
    await page.getByTestId('new-ticket').getByRole('button', { name: 'Create ticket' }).click()
    await expect(page.getByTestId('ticket-page')).toBeVisible()
    const t = new URL(page.url()).pathname.split('/').pop()!
    await shot('ticket-described')

    // R94: Ask… a question of an agent, then its answer on the ticket.
    await page.getByTestId('ask-question').click()
    const ask = page.getByTestId('ask-dialog')
    await pickIn(ask.getByTestId('ask-to'), 'role:owner')
    await shot('ask-back-to-you')
    await pickIn(ask.getByTestId('ask-to'), 'coord-1')
    await ask.getByLabel('Question', { exact: true }).fill('Which receipts template does the shop use?')
    await shot('ask-agent')
    await ask.getByTestId('ask-submit').click()
    await expect(ask).toBeHidden()
    const q = want(await lead.web.call('GET', `/v1/tickets/${t}/entries`, undefined, { state: 'all', limit: 20 }), 200, 'entry.list').entries.find((e: { type: string }) => e.type === 'question')
    // The focus in the composer, in the timeline, holds the answer behind
    // "1 new entry" (R175), and it still waits a second after the answer
    // draws "coord-1 answered your question" above the page.
    const note = page.getByTestId('composer').getByLabel('New entry')
    await note.focus()
    await append(coord.session, t, { type: 'answer', body: 'The shop template, version 3.', fields: { target: q.id } })
    await expect(page.getByTestId('asked-bar')).toBeVisible()
    await page.waitForTimeout(1_000)
    await expect(page.getByTestId('new-entries')).toBeVisible()
    await page.getByTestId('new-entries').click()
    await note.blur()
    await shot('ask-answered', true)

    // R94: the raise form with an agent, and with a request that comes back to the asker.
    await page.goto(`/w/PA/decide/new?blocks=${t}`)
    await pickIn(page.getByTestId('raise-addressee'), 'impl-1')
    await expect(page.getByTestId('raise-agent-decide')).toContainText('None of its connections')
    await shot('raise-agent-no-decide')
    await pickIn(page.getByTestId('raise-addressee'), 'coord-1')
    await expect(page.getByTestId('raise-agent-decide')).toContainText('has the decide permission')
    await shot('raise-agent', true)
    await pickIn(page.getByTestId('raise-addressee'), 'role:owner')
    await shot('raise-back-to-you')
    // The form read again holds no addressee: the picker has no empty row to pick.
    await page.goto(`/w/PA/decide/new?blocks=${t}`)
    await page.getByTestId('raise-submit').click()
    await expect(page.getByText('Choose who answers.')).toBeVisible()
    await shot('raise-no-addressee', true)

    // R91: the countdown with Undo and Send now, then sent at once.
    const d = await raise(coord.session, { question: 'Round each line, or the total?' })
    await page.goto(`/d/${d.key}`)
    await page.getByTestId('decision-card').getByTestId('option').first().click()
    await page.getByTestId('send-bar').getByTestId('send').click()
    await expect(page.getByTestId('send-bar').getByTestId('send-now')).toBeVisible()
    await shot('send-now-countdown')
    await page.getByTestId('send-bar').getByTestId('send-now').click()
    await expect(page.getByTestId('decision-card').getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent', { timeout: 5_000 })
    await shot('send-now-sent')
    await sendNothing(page)

    // The owner's report F1 on BAT-1: keys of five to eight characters,
    // each on one line in its mark, then the longest chosen.
    const keyed = await raise(coord.session, {
      question: 'Which rule keeps the totals right?',
      options: [
        { key: 'stack', label: 'Stack both', explanation: 'Apply the code and the gift card together.', trade_off: 'Simplest; a zero total to handle' },
        { key: 'split', label: 'Split the payment', explanation: 'Pay part by card, part by gift card.', trade_off: 'Two charges on the statement' },
        { key: 'round2', label: 'Round to two places', explanation: 'Round each line to the cent.', trade_off: 'Totals can drift a cent' },
        { key: 'giftcard', label: 'Gift card first', explanation: 'Apply the gift card, then the code.', trade_off: 'Contradicts the terms' },
      ],
      recommendation: { option: 'split' },
    })
    await page.goto(`/d/${keyed.key}`)
    const kc = page.getByTestId('decision-card')
    await expect(kc.getByTestId('option')).toHaveCount(4)
    await shot('option-keys-long')
    await kc.locator('[data-testid="option"][data-option="giftcard"]').click()
    await shot('option-keys-chosen')

    // The owner's report F2 on BAT-1: the described ticket opened in place
    // over the board, at its top and its end, then a ticket waiting for the
    // viewer's approval.
    await append(coord.session, t, { type: 'finding', body: 'The receipt prints the gift card above the discount.', fields: { severity: 'major', at: 'receipts/print.ts:40' } })
    await page.goto(`/w/PA/board?peek=${t}`)
    const pk = page.getByTestId('ticket-peek')
    await expect(pk.getByTestId('peek-findings')).toBeVisible()
    await expect(pk.getByTestId('peek-entry').first()).toBeVisible()
    await shot('peek')
    await pk.getByTestId('peek-body').evaluate((b) => b.parentElement?.scrollTo({ top: 99_999 }))
    await shot('peek-end')
    const waiting = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get').columns.find((c: { state: string }) => c.state === 'awaiting-approval').cards[0].key
    await page.goto(`/w/PA/board?peek=${waiting}`)
    await expect(pk.getByTestId('approval-call')).toBeVisible()
    await shot('peek-approval')
  })
}

// The second stage's pass (rulings R102, R95(a), R107 and R99): Team scoped
// to a workspace with an agent opened to its connections and Waiting for
// you, a request and a person's unused invitation in it, Team for All
// workspaces, the Pending chip, Change permissions with
// each permission's helper text and then its one confirmation, Server
// admin, Decide's empty Ratify tab pointing to the work elsewhere, and a
// decision with a long context (folded on a phone). Named t01-….
for (const look of LOOKS) {
  const theme = lookName(look)
  test(`team screens ${theme}`, async ({ leadPage: page, baton, lead }, info) => {
    test.setTimeout(240_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, full = false) => {
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `t${String(++n).padStart(2, '0')}-${name}.png`), fullPage: full })
    }
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'decide'])
    // A connection whose code is not used yet, and a request to connect: both pending.
    want(await lead.web.call('POST', '/v1/agents/impl-1/connections', { host_label: 'box-b', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
    await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-n' })
    // A person invited to PA who has not used the link: team.html's invitation row.
    want(await lead.web.call('POST', '/v1/people', { handle: 'qa' }), 201, 'person.create')
    want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'qa', access: 'member', roles: [] }), 201, 'member.add')
    const long = Array.from({ length: 14 }, (_, i) => `Line ${i + 1} of the context: what the run showed, and why it matters.`).join('\n\n')
    const d = await raise(impl.session, { context: `## What the run showed\n\n${long}` })

    // R102: Team of PA, an agent opened to its connections, with Waiting for you.
    await setLook(lead, look, { page, path: '/team?ws=PA&open=impl-1' })
    await expect(page.locator('[data-testid="team-connections"][data-agent="impl-1"]')).toBeVisible()
    await expect(page.getByTestId('waiting-count')).toHaveText('2')
    await expect(page.locator('[data-testid="team-waiting-invitation"][data-handle="qa"]')).toContainText('Invitation for qa to PA, as a member')
    await shot('team-pa-open', true)
    await page.goto('/team')
    await expect(page.locator('[data-testid="team-row"][data-row="lead"]')).toContainText('BASIC')
    await shot('team-all', true)
    await page.goto('/team?ws=PA&chip=pending')
    await expect(page.locator('[data-testid="team-row"][data-row="impl-1"]')).toBeVisible()
    await shot('team-pending-chip')

    // R95(a): each permission's helper text, then the one confirmation at Save.
    await page.goto('/team?ws=PA&open=impl-1')
    const boxA = page.locator('[data-testid="connection"][data-host="box-a"]')
    await boxA.getByRole('button', { name: 'Details', exact: true }).click()
    await boxA.getByTestId('connection-rescope').click()
    const dialog = page.getByRole('dialog', { name: 'Permissions of box-a' })
    await expect(dialog.getByRole('checkbox', { name: 'decide', exact: true })).toBeVisible()
    await shot('team-permissions')
    await dialog.getByRole('checkbox', { name: 'decide', exact: true }).check()
    await dialog.getByTestId('rescope-save').click()
    await expect(dialog.getByTestId('permission-confirm')).toBeFocused()
    await shot('team-permissions-confirm')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    expect(want(await lead.web.call('GET', connectionPath(impl.handle, impl.connectionId)), 200, 'connection.get').connection.scopes).toEqual(['read', 'write'])

    // R102: Server admin, operators only.
    await page.goto('/admin')
    await expect(page.getByRole('heading', { name: 'Accounts' })).toBeVisible()
    await shot('server-admin', true)

    // R107: an empty tab points to the work waiting elsewhere.
    await page.goto('/decide?tab=ratify')
    await expect(page.getByTestId('decide-empty')).toContainText('Nothing to ratify.')
    await expect(page.getByTestId('decide-elsewhere')).toBeVisible()
    await shot('decide-empty-pointers')

    // R99, R416: the context above the options under the raiser's heading; a long context folds on a phone.
    await page.goto(`/d/${d.key}`)
    await expect(page.getByTestId('card-context-above').getByRole('heading', { name: 'What the run showed' })).toBeVisible()
    await page.getByTestId('card-context-above').scrollIntoViewIfNeeded()
    await shot('decision-details-long')
  })
}

/** A signed-out browser of the project's device that remembers a look, as boot.js reads it. */
async function signedOut(browser: Browser, baseURL: string, device: TestInfo['project']['use'], look: { theme: string; palette: string }) {
  const { viewport, isMobile, hasTouch, deviceScaleFactor, userAgent } = device
  const ctx = await browser.newContext({ baseURL, viewport, isMobile, hasTouch, deviceScaleFactor, userAgent, colorScheme: 'dark' })
  await ctx.addInitScript((l) => {
    localStorage.setItem('baton.theme', l.theme)
    localStorage.setItem('baton.palette', l.palette)
  }, look)
  return ctx
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`2c screens ${theme}`, async ({ leadPage: page, baton, lead }, info) => {
    test.setTimeout(240_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, full = false) => {
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `c${String(++n).padStart(2, '0')}-${name}.png`), fullPage: full })
    }
    const phone = info.project.name.includes('phone')
    await undoWindow(page, 0)
    const world = await needsWorld(baton, lead)

    // The Dashboard: every section, the one count in the bar and the title.
    await setLook(lead, look, { page, path: '/' })
    await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
    await shot('needs', true)
    await shot('needs-top')
    // A wait that arrives while the pointer is on the list waits behind "1 new" (R175).
    await page.getByTestId('needs-row').first().hover()
    const fresh = await goalTicket(lead.web, 'Live: the receipt order for gift cards')
    await addWait(world.impl.session, fresh, { kind: 'actor', target: 'lead', reason: 'confirm the receipt order' })
    await expect(page.getByTestId('needs-new')).toBeVisible()
    await shot('needs-new')
    // Check acknowledged: one line saying what was done.
    const check = page.locator('[data-testid="needs-section"][data-section="check"]')
    await check.getByTestId('needs-acknowledge').click()
    await expect(check).toHaveAttribute('data-empty', 'true')
    await shot('needs-check-acknowledged')

    // The review step, from a Dashboard row: the work, and nothing sent on open.
    await page.goto(`/t/${world.approvals[1]}?review&from=needs`)
    await expect(page.getByTestId('review-step')).toBeVisible()
    await shot('review-step', true)

    // The board: For you on a card and in its column; Waiting on in Filter.
    await page.goto('/w/PA/board')
    await expect(page.getByTestId('board')).toBeVisible()
    await shot('board-for-you')
    await page.goto('/w/PA/board?waiting=me')
    await expect(page.getByTestId('board')).toBeVisible()
    await page.getByTestId('board-filter').click()
    await shot('board-waiting-on')
    await page.keyboard.press('Escape')
    // The panel: Review and approve, Waits and Items.
    await page.goto(`/w/PA/board?peek=${world.approvals[1]}`)
    await expect(page.getByTestId('ticket-peek')).toBeVisible()
    await shot('board-peek')

    // A ticket with every block: the links line, Waits, Items.
    const t = await goalTicket(lead.web, 'Cap a gift card discount at half the order')
    await editSummary(lead.web, t, { notes: 'Before it ships:\n\n- [x] Read the terms page on gift cards\n- [ ] Ask support which carts were refused' })
    await addWait(world.impl.session, t, { kind: 'actor', target: 'lead', reason: 'confirm the rounding rule for the cap' })
    await addWait(lead.web, t, { kind: 'role', target: 'reviewer', reason: 'name the cap in the terms page' })
    await addWait(lead.web, t, { kind: 'ticket', target: world.unblock.unassigned })
    for (let i = 0; i < 4; i++) await addItem(lead.web, t, { text: `Step ${i + 1} of the cap`, owner: i % 2 ? 'impl-1' : 'lead', ...(i < 2 ? { done_when: `the check for step ${i + 1} passes` } : {}) })
    const parent = await goalTicket(lead.web, 'Gift cards at checkout')
    await addLink(lead.web, t, { kind: 'child-of', target: parent })
    await addLink(lead.web, t, { kind: 'external', url: 'https://git.example.org/shop/pulls/52', url_kind: 'pull_request' })
    await openTicket(page, t)
    await shot('ticket-blocks')
    await shot('ticket-blocks-full', true)
    const actor = page.getByTestId('waits-block').locator('[data-testid="wait-row"][data-kind="actor"]')
    await actor.getByRole('button', { name: /show all of it/ }).click()
    await shot('ticket-wait-open')
    await page.getByTestId('waits-add').click()
    await expect(page.getByTestId('add-wait')).toBeVisible()
    await shot('ticket-add-wait')
    await page.keyboard.press('Escape')
    await page.getByTestId('links-add').click()
    await expect(page.getByTestId('add-link')).toBeVisible()
    await shot('ticket-add-link')
    await page.keyboard.press('Escape')

    // A decision with looks, about two tickets; See A under each option.
    const about = [await goalTicket(lead.web, 'Balance on the confirmation'), await goalTicket(lead.web, 'Gift card terms')]
    const looks = await raise(world.impl.session, {
      question: 'Where should the gift card field go at checkout?',
      addressee: 'lead',
      blocks: [t],
      about,
      options: [
        { key: 'A', label: 'In the payment step, under the card', explanation: 'Customers enter the code where they pay.', trade_off: 'Found a step later from the summary.', look: { n: 1, fragment: '#a' } },
        { key: 'B', label: 'In the order summary, beside the discount code', explanation: 'One box takes both kinds of code.', trade_off: 'The two codes look alike there.', look: { n: 1, fragment: '#b' } },
      ],
      looks: [
        { url: 'http://127.0.0.1:4173/mock/gift-card.html', label: 'Gift card field, the three layouts', kind: 'design' },
        { url: 'https://previews.example.org/checkout', label: 'The checkout on a phone', kind: 'design' },
        { url: 'https://git.example.org/shop/pulls/52', label: 'The field behind a flag, all three layouts', kind: 'pull_request' },
      ],
    })
    await page.goto(`/d/${looks.key}`)
    await expect(page.getByTestId('look-first')).toBeVisible()
    // Links sit below the options: the window shows them, clear of the Send bar.
    await page.getByTestId('look-first').evaluate((e) => e.scrollIntoView({ block: 'center' }))
    await shot('decision-look-first')
    await shot('decision-look-first-full', true)
    // Sent: Correct my answer under Next, for an hour.
    await page.getByTestId('decision-card').locator('[data-testid="option"][data-option="A"]').click()
    await page.getByTestId('send').click()
    await expect(page.getByTestId('correct')).toBeVisible()
    await shot('decision-correct')
    // The raise form: Blocks and About tickets side by side.
    await page.goto(`/w/PA/decide/new?blocks=${t}&about=${about.join(',')}`)
    await expect(page.getByTestId('raise-about').getByTestId('picked')).toHaveCount(2)
    await page.getByTestId('raise-about').scrollIntoViewIfNeeded()
    await shot('raise-about')

    // Decide: rows saying how many links each has; the Approve tab.
    await page.goto('/decide?tab=decide')
    await shot('decide-rows', true)
    await page.goto('/decide?tab=approve')
    await expect(page.getByTestId('approve-tab')).toBeVisible()
    await shot('decide-approve-tab', true)

    // What lead owes, and a role's page.
    await page.goto('/owed')
    await expect(page.getByTestId('owed-list')).toBeVisible()
    await shot('owed', true)
    await page.goto('/w/PA/role/reviewer')
    await expect(page.getByTestId('owed-list')).toBeVisible()
    await shot('role-page', true)
    if (phone) {
      await page.goto('/')
      await expect(page.getByTestId('phone-needs')).toBeVisible()
      await shot('needs-phone-bar')
    }
  })

  test(`look screens ${theme}`, async ({ leadPage: page, baton, lead, browser }, info) => {
    test.setTimeout(240_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shoot = async (p: Page, name: string, full = false) => {
      await p.waitForTimeout(150)
      await p.screenshot({ path: join(dir, `l${String(++n).padStart(2, '0')}-${name}.png`), fullPage: full })
    }
    const shot = (name: string, full = false) => shoot(page, name, full)
    await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')

    // The account page: Appearance's cards with their previews, Keyboard,
    // the forms and the connections lead answers for.
    await setLook(lead, look, { page, path: '/me' })
    await expect(page.getByTestId('setting-appearance')).toBeVisible()
    await expect(page.getByTestId('my-connection').first()).toBeVisible()
    await shot('account', true)
    // A change sending: me.update held while the group says so.
    let release = () => {}
    const held = new Promise<void>((r) => (release = r))
    await page.route('**/v1/me', async (route) => {
      if (route.request().method() === 'PATCH') await held
      await route.continue()
    })
    await page.getByTestId('shortcuts-switch').click()
    await expect(page.getByTestId('shortcuts-switch')).toHaveAttribute('aria-disabled', 'true')
    await shot('account-sending')
    release()
    await expect(page.getByText('Single-key shortcuts off.')).toBeVisible()
    await page.unroute('**/v1/me')
    await shot('account-keys-off')
    // The help with single keys off, opened by its button (Menu's, below 1,100 pixels).
    const help = page.getByRole('button', { name: 'Keyboard shortcuts', exact: true })
    if (await help.isVisible()) {
      await help.click()
      await expect(page.getByTestId('shortcuts-off-note')).toBeVisible()
      await shot('help-keys-off')
      await page.keyboard.press('Escape')
    }
    await page.getByTestId('shortcuts-switch').click()
    await expect(page.getByText('Single-key shortcuts on.')).toBeVisible()

    // The workspace list: the workspaces as one panel of rows.
    await page.goto('/workspaces')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await shot('workspaces', true)
    // Not found.
    await page.goto('/nowhere/at/all')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await shot('not-found')

    // Signed out, in a browser that remembers the look: sign-in, an
    // invitation and a reset link.
    const invite = want(await lead.web.call('POST', '/v1/people', { handle: 'qa', display_name: 'Quality' }), 201, 'person.create').invitation_link as string
    const ctx = await signedOut(browser, baton.url, info.project.use, look)
    const out_ = await ctx.newPage()
    await out_.goto('/login')
    await expect(out_.locator('html')).toHaveAttribute('data-palette', look.palette)
    await expect(out_.getByRole('button', { name: 'Sign in' })).toBeVisible()
    await shoot(out_, 'sign-in')
    // A refused sign-in: its notice in the panel.
    await out_.getByLabel('Handle').fill('qa')
    await out_.getByLabel('Password').fill('not the password at all')
    await out_.getByRole('button', { name: 'Sign in' }).click()
    await expect(out_.getByRole('alert').first()).toBeVisible()
    await shoot(out_, 'sign-in-refused')
    await out_.goto(`/invite#${invite.slice(invite.indexOf('#') + 1)}`)
    await expect(out_.getByRole('heading', { name: 'Accept your invitation' })).toBeVisible()
    await shoot(out_, 'invitation')
    const reset = want(await lead.web.call('POST', '/v1/people/qa/reset-link', {}), 201, 'person.reset_link').reset_link as string
    await out_.goto(`/reset#${reset.slice(reset.indexOf('#') + 1)}`)
    await expect(out_.getByLabel('New password', { exact: true })).toBeVisible()
    await shoot(out_, 'reset')
    await ctx.close()
  })
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`attach screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(300_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, opts: { full?: boolean; of?: Locator } = {}) => {
      await page.evaluate(() => document.fonts.ready)
      await page.waitForTimeout(150)
      const path = join(dir, `a${String(++n).padStart(2, '0')}-${name}.png`)
      if (opts.of) await opts.of.screenshot({ path, animations: 'disabled' })
      else await page.screenshot({ path, fullPage: opts.full, animations: 'disabled' })
    }

    // A ticket: pictures in its description and a note, an external image
    // as a link, evidence citing a file, a log beside the pictures.
    const ticket = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email lists each gift card bought, its code masked to the last four characters.' })
    const before = await attach(lead.web, ticket, 'receipt-before.png')
    const after = await attach(lead.web, ticket, 'receipt-after.png')
    const onPhone = await attach(lead.web, ticket, 'a-phone.png', 'email-phone.png')
    await attach(lead.web, ticket, 'checkout/build.log', 'build.log', { meta: { revision: '9c41e7a' } })
    for (const id of [before, after, onPhone]) await ready(lead.web, ticket, id)
    await editSummary(lead.web, ticket, { notes: `Applies to orders with at least one gift card. Gift cards sent as a present have their own email.\n\nToday: ![The order email today](attachment:${before})` })
    await append(lead.web, ticket, { type: 'note', body: `The receipt after the change:\n\n![The order email after](attachment:${after})\n\nThe partner’s email, for comparison: ![partner’s order email](https://cdn.example.org/mail.png)` })
    await append(lead.web, ticket, { type: 'evidence', body: 'Snapshot tests for the order email: 14 passed.', fields: { evidence_key: 'email-snapshots' }, evidence: [{ attachment: after } as never, { url: 'https://ci.example.org/runs/9120' }] } as never)
    await setLook(lead, look, { page, path: `/t/${ticket}` })
    await openTicket(page, ticket)
    await shot('ticket-top')
    await shot('ticket-full', { full: true })
    await shot('gallery', { of: page.getByTestId('gallery') })
    await page.getByTestId('gallery').locator(`button[data-picture="${after}"]`).click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await shot('viewer')
    await page.getByTestId('viewer-compare').click()
    await expect(page.getByTestId('image-compare')).toBeVisible()
    await shot('compare')
    await page.keyboard.press('Escape')
    // A paste the lint refuses: its rule and fix, nothing inserted.
    const box = page.getByTestId('composer-inline')
    await box.getByTestId('composer-body').click()
    await box.getByTestId('composer-body').fill('On a phone the masked code sits on its own line:\n')
    await pasteFile(page, '[data-testid="composer-inline"] textarea', await demoFile('chunk.png', 'Screenshot 10:41.png'))
    await expect(box.getByTestId('upload-chip')).toHaveAttribute('data-state', 'refused', { timeout: 15_000 })
    await shot('composer-refused', { of: box })
    await box.getByRole('button', { name: /Dismiss/ }).click()
    await box.getByTestId('composer-body').fill('')

    // A decision with pictures: its card, the viewer, an answer with a
    // picture before Send; then Decide's rows.
    const { d } = await pictureDecision(lead.web, { context: true })
    await page.goto(`/d/${d.key}`)
    const card = page.getByTestId('decision-card')
    await expect(card.getByTestId('option-pictures').first()).toBeVisible()
    await shot('decision-top')
    await shot('decision-card', { of: card })
    await card.locator('[data-option="B"] [data-testid="option-pictures"] button').first().click()
    await expect(page.getByTestId('decision-viewer')).toBeVisible()
    await shot('decision-viewer')
    await page.keyboard.press('Escape')
    await card.locator('[data-testid="option"][data-option="B"]').click()
    const add = card.getByTestId('add-comment')
    if (await add.isVisible()) await add.click()
    await card.getByTestId('comment').fill('B, but the message needs the card’s last four digits.')
    const f = await demoFile('receipt-after.png', 'Suggested wording.png')
    await card.getByTestId('answer-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
    await expect(card.getByTestId('answer-picture')).toHaveCount(1, { timeout: 15_000 })
    await shot('decision-answering', { of: card })
    await page.goto('/decide')
    await expect(page.getByTestId('decision-card').or(page.getByRole('heading', { level: 1 })).first()).toBeVisible()
    await shot('decide-rows')

    // The Lint page: a rule of the workspace's, a confidential one, an
    // allow-list entry, a try, a scan with a hit; then Redact…'s plan.
    const secret = ['partner', 'staging', '7'].join('-')
    await append(lead.web, ticket, { type: 'note', body: `The receipts match on ${secret}.` })
    want(await lead.web.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'partner', kind: 'literal', pattern: secret, reason: 'The partner’s staging name', idempotency_key: `scr:rule:${theme}` }), 201, 'lint_rule.add')
    want(await lead.web.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'build-host', kind: 're2', pattern: 'build-\\d+\\.corp\\.internal', confidential: true, reason: 'Build host names', idempotency_key: `scr:rule2:${theme}` }), 201, 'lint_rule.add')
    want(await lead.web.call('POST', '/v1/workspaces/PA/lint/allow', { kind: 'literal', pattern: '/workspace/', rule: 'abs-path', reason: 'The build container’s own paths', idempotency_key: `scr:allow:${theme}` }), 201, 'lint_allow.add')
    await page.goto('/w/PA/admin/lint')
    // Typed once the page has read its rules, as 80-lint-admin does: the
    // text is held before Check is pressed.
    await expect(page.locator('[data-testid="lint-rule"][data-rule="partner"]')).toBeVisible()
    const tryText = `Customer saw ${secret} in the old email.`
    await page.getByTestId('lint-try-text').fill(tryText)
    await expect(page.getByTestId('lint-try-text')).toHaveValue(tryText)
    await page.getByTestId('lint-try-check').click()
    await page.getByTestId('lint-scan-run').click()
    await expect(page.getByTestId('lint-scan-hit').first()).toBeVisible()
    await shot('lint-top')
    await shot('lint-full', { full: true })
    await page.getByTestId('lint-scan-redact').first().click()
    await expect(page.getByTestId('redact-places')).toBeVisible()
    await page.getByTestId('redact-reason').fill('partner name')
    await shot('redact-plan')
    await page.keyboard.press('Escape')
    const discard = page.getByRole('button', { name: /Discard/ })
    if (await discard.isVisible()) await discard.click()

    // Templates: the list, a template, the editor, New ticket from one.
    await page.goto('/w/PA/templates')
    await expect(page.getByTestId('template-row').first()).toBeVisible()
    await shot('templates-list')
    await page.goto('/w/PA/templates/bug-report')
    await expect(page.getByTestId('template-items')).toBeVisible()
    await shot('template', { full: true })
    await page.goto('/w/PA/templates/bug-report/edit')
    await page.getByTestId('template-edit-field').first().getByLabel('Required').check()
    await shot('template-edit', { full: true })
    await page.goto('/w/PA/new?template=bug-report')
    await expect(page.getByTestId('new-template-items')).toBeVisible()
    await shot('new-ticket-template', { full: true })

    // The raise form with a picture on an option.
    await page.goto(`/w/PA/decide/new?blocks=${ticket}`)
    const form = page.getByTestId('raise-form')
    await form.getByTestId('raise-question').fill('Where should the gift card field go at checkout?')
    await form.getByTestId('raise-label-0').fill('In the payment step, under the card')
    await form.getByTestId('raise-label-1').fill('In the order summary')
    const one = await demoFile('a-desktop.png')
    await form.getByTestId('raise-option').nth(0).getByTestId('raise-picture-file').setInputFiles({ name: one.name, mimeType: 'image/png', buffer: Buffer.from(one.bytes) })
    await expect(form.getByTestId('raise-picture')).toHaveCount(1, { timeout: 15_000 })
    await form.getByTestId('raise-picture-caption').fill('On a desktop')
    await shot('raise-form', { of: form.getByTestId('raise-option').nth(0) })
  })
}

for (const look of LOOKS.filter((l) => (l.palette === 'slate' && l.theme === 'light') || (l.palette === 'graphite' && l.theme === 'dark'))) {
  const theme = lookName(look)
  test(`claims screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const phone = info.project.name.includes('phone')
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, opts: { full?: boolean; of?: Locator } = {}) => {
      // A page with a live stream is shot once its mark reads Live, as the pages draw it, never Connecting….
      for (const mark of await page.locator('[data-testid="live-mark"][data-state]').all()) {
        if (await mark.isVisible()) await expect(mark).toHaveAttribute('data-state', 'live')
      }
      await page.evaluate(() => document.fonts.ready)
      await page.waitForTimeout(150)
      const path = join(dir, `s${String(++n).padStart(2, '0')}-${name}.png`)
      if (opts.of) await opts.of.screenshot({ path, animations: 'disabled' })
      else await page.screenshot({ path, fullPage: opts.full, animations: 'disabled' })
    }

    // impl-1 holds one ticket; lead holds another, which ops takes over,
    // so lead's bell has something new; a third nobody holds.
    const { impl: agent, held } = await oneHeld(lead.web)
    const ops = await humanOn(lead.web, 'PA', 'ops', 'admin')
    const mine = await newTicket(lead.web, 'Name the refund on the receipt', { goal: 'The receipt names each refund.' })
    want(await move(lead.web, mine, 'ready'), 200, 'to ready')
    const c = want(await lead.web.call('POST', `/v1/tickets/${mine}/claim`, { idempotency_key: `s-${theme}-take` }), 200, 'claim.take') as { claim: string; version: number }
    want(await ops.call('POST', `/v1/tickets/${mine}/claim/takeover`, { expected_claim_id: c.claim, expected_claim_version: c.version, reason: 'Release is at 16:00', idempotency_key: `s-${theme}-over` }), 200, 'claim.takeover')
    const free = await newTicket(lead.web, 'Send the receipt email', { goal: 'Each order sends one receipt.' })
    want(await move(lead.web, free, 'ready'), 200, 'to ready')
    // Active, where the line says nobody holds it and offers Claim… (R242).
    want(await move(lead.web, free, 'in-progress'), 200, 'to in-progress')

    await setLook(lead, look, { page, path: '/w/PA/board' })
    await boardReady(page)
    await expect(page.getByTestId('agents-strip').or(page.getByTestId('agents-one'))).toBeVisible()
    await shot('board')
    if (phone) {
      await page.getByTestId('agents-one').click()
      await shot('board-agents-dialog')
      await page.keyboard.press('Escape')
    } else {
      await page.getByTestId('board-search').fill('receipt')
      await expect(page.getByTestId('board-filterbar')).toBeVisible()
      await shot('board-filterbar')
      await page.getByTestId('board-save-view').click()
      await expect(page.getByTestId('board-save-dialog')).toBeVisible()
      await shot('board-save-dialog')
      await page.keyboard.press('Escape')
    }

    await openTicket(page, held)
    await expect(page.getByTestId('hold-line')).toBeVisible()
    await shot('ticket-held')
    await page.getByTestId('hold-takeover').click()
    await expect(page.getByTestId('claim-dialog-takeover')).toBeVisible()
    await shot('ticket-takeover')
    await page.keyboard.press('Escape')
    await page.getByTestId('hold-break').click()
    await expect(page.getByTestId('claim-dialog-break')).toBeVisible()
    await shot('ticket-break')
    await page.keyboard.press('Escape')

    await openTicket(page, free)
    await page.getByTestId('hold-claim').click()
    await page.getByTestId('claim-dialog-claim').getByTestId('claim-dialog-go').click()
    await expect(page.getByTestId('hold-holder')).toContainText('You hold it')
    await shot('ticket-mine')
    const card = page.getByTestId('composer-inline')
    if (await card.isVisible()) {
      await card.getByLabel('Type').selectOption('handoff')
      await expect(card.getByTestId('handoff-after')).toBeVisible()
      await shot('composer-after', { of: card })
    }

    // The bell opens over the ticket's head, as bell-3.html draws it, not
    // over the composer the after-row scrolled to.
    await page.evaluate(() => window.scrollTo(0, 0))
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    const bell = page.getByTestId('bell')
    await expect(bell).toHaveAttribute('data-dot', 'true')
    await shot('bell-dot')
    await bell.click()
    await expect(page.getByTestId('bell-list')).toBeVisible()
    await shot('bell-list')
    await page.keyboard.press('Escape')

    // Team's grid with claim (team-3.html): impl-1's connection has write,
    // so its claim reads "by write"; taking write away leaves claim ticked,
    // and the review says the connection keeps it.
    await page.goto('/team?view=connections')
    const grid = page.getByTestId('team-grid')
    await expect(grid.getByTestId('grid-by-write').first()).toBeVisible()
    await shot('team-grid')
    const impl = grid.locator('[data-testid="grid-row"][data-host="box-b"]')
    await impl.locator('[data-scope="write"] input').uncheck()
    await expect(impl.locator('[data-scope="claim"] input')).toBeChecked()
    await shot('team-write-away')
    await page.getByTestId('grid-review').click()
    await expect(page.getByTestId('grid-review-dialog')).toBeVisible()
    await shot('team-review')
    await page.keyboard.press('Escape')

    // The Dashboard (needs-3.html): impl-1's ticket in review waits on lead, and
    // ops's takeover of impl-1's claim while it renews is lead's Check row.
    // The move out of review takes a review by someone else, as an admin ticks it.
    await reviewByOther(lead.web)
    const rv = await newTicket(lead.web, 'Coupon codes in the receipt', { goal: 'The receipt names each coupon.' })
    want(await move(lead.web, rv, 'ready'), 200, 'to ready')
    want(await claimMove(agent.session, rv, 'in-progress'), 200, 'claim.take with move_to')
    want(await agent.session.call('POST', `/v1/tickets/${rv}/handoff`, { idempotency_key: `s-${theme}-ask`, stopped_at: '3 findings fixed' }), 201, 'handoff.write')
    const fields = { head_revision: '4f2a9c1e', verification: [{ check: 'unit tests', result: 'pass', evidence: '50 of 50 passed' }] }
    const summary = { expected_version: await summaryVersion(agent.session, rv), status: 'Ready for review.' }
    want(await agent.session.call('POST', `/v1/tickets/${rv}/transition`, { expected_version: await ticketVersion(agent.session, rv), to: 'in-review', fields, summary }), 200, 'to in-review')
    const tk = await newTicket(lead.web, 'Refund the shipping on a late order', { goal: 'Refund the shipping, as support expects.' })
    want(await move(lead.web, tk, 'ready'), 200, 'to ready')
    const ic = want(await claimMove(agent.session, tk, 'in-progress'), 200, 'claim.take with move_to') as { claim: string; version: number }
    want(await ops.call('POST', `/v1/tickets/${tk}/claim/takeover`, { expected_claim_id: ic.claim, expected_claim_version: ic.version, reason: 'Release is at 16:00.', idempotency_key: `s-${theme}-forced` }), 200, 'claim.takeover')
    await page.goto('/')
    await expect(page.locator('[data-testid="needs-section"][data-section="review"]')).toBeVisible()
    await expect(page.locator('[data-testid="needs-check-row"][data-source="claim_forced"]')).toBeVisible()
    await expect(page.locator(`[data-testid="needs-row"][data-ticket="${rv}"]`).getByTestId('needs-row-ask')).toBeVisible()
    await shot('needs-review', { full: true })
  })

  // Each claim badge on the board (board-3.html), impl-1's lane at its
  // limit, the stale ticket's claim line and an idle holder's takeover
  // (ticket-3.html), and the stale ticket's Check row (needs-3.html), drawn
  // from served reads (R266; support/claims.ts serveBadges); and the
  // Progress panel (ticket-3.html), from impl-1's own renewals. Named b01-….
  test(`badge screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    let n = 0
    const shot = async (name: string, opts: { full?: boolean; of?: Locator } = {}) => {
      for (const mark of await page.locator('[data-testid="live-mark"][data-state]').all()) {
        if (await mark.isVisible()) await expect(mark).toHaveAttribute('data-state', 'live')
      }
      await page.evaluate(() => document.fonts.ready)
      await page.waitForTimeout(150)
      const path = join(dir, `b${String(++n).padStart(2, '0')}-${name}.png`)
      if (opts.of) await opts.of.screenshot({ path, animations: 'disabled' })
      else await page.screenshot({ path, fullPage: opts.full, animations: 'disabled' })
    }

    const w = await badgeWorld(lead.web)
    // Four notes, so Progress lists the three newest and says "All 4"; the
    // second newest set quiet_until, which Progress draws with its clock.
    const notes: [string, number][] = [
      ['Order total read from the cart.', 0],
      ['Balance query written; its test passes.', 0],
      ['Running the order page’s full suite.', Date.now() + 40 * 60_000],
      ['Balance row renders; checking it with two cards.', 0],
    ]
    for (const [i, [note, quiet]] of notes.entries()) {
      const progress = { note, work: { branch: 'order-balance', head: `9c1e2a${i}` }, ...(quiet ? { quiet_until: quiet } : {}) }
      want(await w.impl.session.call('POST', '/v1/claims/renew', { tickets: [w.held], progress }), 200, 'claim.renew with progress')
    }
    await serveBadges(page, w)
    await setLook(lead, look, { page, path: '/w/PA/board' })
    await boardReady(page)
    const card = (k: string) => page.locator(`[data-testid="card"][data-key="${k}"]`)
    await showColumn(page, 'in-progress')
    await expect(card(w.stale).getByTestId('card-stale')).toBeVisible()
    await shot('board', { full: true })
    const badges: [string, string, string][] = [
      [w.idle, 'idle', 'in-progress'],
      [w.unheld, 'unheld', 'in-progress'],
      [w.stranded, 'stranded', 'in-progress'],
      [w.parked, 'parked', 'in-progress'],
      [w.stale, 'stale', 'in-progress'],
      [w.selfReviewed, 'self-reviewed', 'awaiting-approval'],
    ]
    for (const [key, badge, state] of badges) {
      await showColumn(page, state)
      await expect(card(key).getByTestId(`card-${badge}`)).toBeVisible()
      await shot(`badge-${badge}`, { of: card(key) })
    }
    await showColumn(page, 'in-progress')
    const lane = page.getByTestId('lane').filter({ has: page.getByTestId('lane-head').filter({ hasText: 'impl-1' }) })
    await expect(lane.getByTestId('lane-claims')).toHaveText('2/2 claims · at its limit')
    await shot('lane-at-limit', { of: lane })

    await openTicket(page, w.stale)
    await expect(page.getByTestId('hold-holder')).toHaveText('Nobody holds it')
    await shot('ticket-stale')
    await openTicket(page, w.idle)
    await page.getByTestId('hold-takeover').click()
    await expect(page.getByTestId('claim-dialog-takeover')).toContainText('(idle holder)')
    await shot('ticket-idle-takeover')
    await page.keyboard.press('Escape')
    await openTicket(page, w.held)
    await expect(page.getByTestId('progress-note')).toHaveCount(3)
    await shot('ticket-progress', { full: true })
    await shot('progress', { of: page.getByTestId('progress-block') })

    await page.goto('/')
    await expect(page.locator('[data-testid="needs-check-row"][data-source="stale"]')).toBeVisible()
    await shot('needs-stale', { full: true })
  })

  // The workflow editor's Limits and timings (workflow-limits.html): the
  // lease at 20 and reviewer's limit at 2, then a lease the check refuses.
  test(`limits screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(120_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    // The frame starts at the tabs: a tall viewport scrolled to them, so the
    // sticky app bar and the changes bar sit where the page puts them.
    const shot = async (name: string) => {
      await page.setViewportSize({ width: page.viewportSize()!.width, height: 1500 })
      await page.evaluate(() => document.fonts.ready)
      await page.evaluate(() => {
        const tabs = document.querySelector('[role="tablist"], [data-testid="wf-tabsel"]')
        if (tabs) window.scrollTo(0, tabs.getBoundingClientRect().top + window.scrollY - 70)
      })
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `l0${name}.png`), animations: 'disabled' })
    }
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    await heldTicket(lead.web, impl, 'Keep the cart when the session renews')
    const before = await readConfig(lead.web)
    const c = structuredClone(before.config)
    delete c.timings
    delete c.grants?.claim_takeover
    c.limits = { roles: { reviewer: 1 } }
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: c }), 200, 'config.change')
    await setLook(lead, look, { page, path: '/w/PA/admin/workflow?tab=limits' })
    await expect(page.locator('#lt-ws-hint')).toHaveText('Set on Config’s Capacity card. 1 held now.')
    const lease = page.getByTestId('lt-field-timings.lease_s')
    await lease.fill('20')
    await page.getByTestId('lt-field-limits.roles.reviewer').fill('2')
    await expect(page.getByTestId('wf-bar')).toContainText('2 changes · checked: nothing stops a save')
    await shot('1-limits')
    await lease.fill('0.5')
    await expect(page.getByTestId('wf-bar')).toContainText('1 problem stops a save')
    await shot('2-limits-refused')
    // The save's confirm says when each section applies (R226 item 10).
    await lease.fill('20')
    await page.getByRole('button', { name: 'Remove coordinator' }).click()
    await expect(page.getByTestId('wf-bar')).toContainText('3 changes · checked: nothing stops a save')
    await page.getByTestId('wf-review-open').click()
    await page.getByTestId('wf-save').click()
    await expect(page.getByTestId('wf-confirm-applies')).toBeVisible()
    await shot('3-limits-confirm')
  })

  // Server admin's Security tab, the account's sign-in activity and the
  // next sign-in's banner (security.html), after five failed sign-ins to
  // lead's account from an address new to it.
  test(`security screens ${theme}`, async ({ leadPage: page, lead, baton }, info) => {
    test.setTimeout(120_000)
    const dir = join(out, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (name: string, top?: string) => {
      await page.setViewportSize({ width: page.viewportSize()!.width, height: 1100 })
      await page.evaluate(() => document.fonts.ready)
      await page.evaluate((sel) => {
        const el = sel ? document.querySelector(sel) : null
        window.scrollTo(0, el ? el.getBoundingClientRect().top + window.scrollY - 70 : 0)
      }, top ?? '')
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(dir, `s0${name}.png`), animations: 'disabled' })
    }
    // impl-1 is refused a human-only move: a row worded from what it tried (R226 item 8).
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const t = await newTicket(lead.web, 'Let support void a gift card')
    const refused = await impl.session.call('POST', `/v1/tickets/${t}/transition`, { expected_version: await ticketVersion(impl.session, t), to: 'wont-fix', fields: { wont_fix_reason: 'Support has a tool for it.' } })
    expect(refused.body.code).toBe('human_only')
    // The stream counts a minute's failures as one row: begin before its 51st second.
    const sec = new Date().getSeconds()
    if (sec > 50) await new Promise((r) => setTimeout(r, (61 - sec) * 1000))
    for (let i = 0; i < 5; i++) {
      const r = await fetch(`${baton.apiUrl}/v1/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Origin: baton.apiUrl, 'X-Forwarded-For': '198.51.100.23' },
        body: JSON.stringify({ handle: 'lead', password: `not-the-password-${i}` }),
      })
      expect(r.status).toBe(401)
    }
    await expect
      .poll(async () => ((await lead.web.call('GET', '/v1/notifications')).body?.notifications ?? []).some((n: { kind: string; new?: boolean }) => n.kind === 'sign_in_failed' && n.new), { timeout: 50_000, intervals: [2_000] })
      .toBe(true)
    await setLook(lead, look, { page, path: '/' })
    await expect(page.getByTestId('signin-banner')).toBeVisible()
    await shot('3-banner')
    await page.goto('/admin#security')
    await expect(page.getByTestId('sec-row')).toHaveCount(2)
    await shot('1-security')
    await page.goto('/me#signins')
    await expect(page.getByTestId('signin-notice')).toBeVisible()
    await shot('2-signins', '#signins')
  })
}

// The arcs screens (arcs plan section 6, docs/design/arcs/): each screen and
// dialog full, empty and refused, in Slate light and Graphite dark.
const ARC_LOOKS = LOOKS.filter((l) => (l.palette === 'slate' && l.theme === 'light') || (l.palette === 'graphite' && l.theme === 'dark'))

/** A shot helper writing <prefix>-NN-name.png (arcs- by default) under the project's look. */
function arcsShots(page: Page, info: TestInfo, theme: string, first: number, prefix = 'arcs') {
  const dir = join(out, info.project.name, theme)
  mkdirSync(dir, { recursive: true })
  let n = first
  return async (name: string, opts: { full?: boolean; of?: Locator } = {}) => {
    await page.evaluate(() => document.fonts.ready)
    // Shot once a live mark reads Live, as the page draws it, never Connecting….
    for (const mark of await page.locator('[data-testid="live-mark"][data-state]').all()) {
      if (await mark.isVisible()) await expect(mark).toHaveAttribute('data-state', 'live')
    }
    // A full shot starts at the top, so the bar and the side column sit where the page draws them.
    if (opts.full) await page.evaluate(() => window.scrollTo(0, 0))
    await page.waitForTimeout(150)
    const path = join(dir, `${prefix}-${String(++n).padStart(2, '0')}-${name}.png`)
    if (opts.of) await opts.of.screenshot({ path, animations: 'disabled' })
    else await page.screenshot({ path, fullPage: opts.full, animations: 'disabled' })
  }
}

for (const look of ARC_LOOKS) {
  const theme = lookName(look)
  test(`arcs screens full ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 0)
    const w = await arcsWorld(lead.web)
    // plan-1 proposes at least 2 agents on the checkout arc: lead sees the banner.
    const f = focusBody(await focusOf(lead.web))
    const now = (f.now as { arc: string }[]).map((r) => (r.arc === w.checkout ? { ...r, at_least: 2 } : r))
    await propose(w.planner.session, 'PA', 'focus.change', { expected_version: (await focusOf(lead.web)).version, ...f, now }, { ws: 'PA' }, 'So the next free agent works on the release’s first arc.')
    await setLook(lead, look, { page, path: '/w/PA/arcs' })
    await expect(page.getByTestId('arcs-proposal')).toBeVisible()
    await expect(page.getByTestId('arcs-every').getByTestId('every-row')).toHaveCount(8)
    await shot('arcs', { full: true })
  })

  test(`arcs screens empty and refused ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 50)
    await setLook(lead, look, { page, path: '/w/PA/arcs' })
    await expect(page.getByTestId('arcs-none')).toBeVisible()
    await shot('arcs-empty', { full: true })

    // A member at none: the page without Change focus….
    const sam = await humanOn(lead.web, 'PA', 'sam', 'member')
    const me = want(await sam.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await sam.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([sam.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto('/w/PA/arcs')
    await expect(other.getByTestId('arcs-page')).toBeVisible()
    await expect(other.getByTestId('arcs-change-focus')).toHaveCount(0)
    // Shot once its live mark reads Live, never Connecting… (B-N2).
    for (const mark of await other.locator('[data-testid="live-mark"][data-state]').all()) if (await mark.isVisible()) await expect(mark).toHaveAttribute('data-state', 'live')
    await other.evaluate(() => document.fonts.ready)
    await other.screenshot({ path: join(out, info.project.name, theme, 'arcs-60-arcs-at-none.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })

  test(`arcs screens focus change ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 10)
    const w = await arcsWorld(lead.web)
    const pick = async (arc: string, item: string) => {
      await page.locator(`[data-key="${arc}"]`).getByTestId('fc-move').click()
      await page.locator(`[data-key="${arc}"] [data-move="${item}"]`).click()
    }
    await setLook(lead, look, { page, path: '/w/PA/arcs/focus' })
    await expect(page.getByTestId('fc-row-loose')).toBeVisible()
    await shot('focus-change-empty', { full: true })
    // The design's draft: an arc up into Now with at least 1, the first arc paused.
    await pick(w.gifts, 'now')
    await page.locator(`[data-key="${w.gifts}"]`).getByTestId('fc-at-least').selectOption('1')
    // A problem: Arcs in Now at most 1, with two arcs in Now.
    await page.getByTestId('fc-now-max').selectOption('1')
    await expect(page.getByTestId('fc-problems')).toBeVisible()
    await shot('focus-change-problems', { of: page.getByTestId('fc-review') })
    await page.getByTestId('fc-now-max').selectOption('3')
    await expect(page.getByTestId('fc-problems')).toBeHidden()
    await pick(w.checkout, 'pause')
    await expect(page.getByTestId('fc-pause-dialog')).toBeVisible()
    await shot('focus-change-pause')
    await page.getByTestId('fc-pause-confirm').click()
    await expect(page.getByTestId('fc-effects')).toBeVisible()
    await shot('focus-change', { full: true })
    // Smaller arcs…: ticked, then unticked to keep one running.
    await page.getByTestId('fc-smaller').click()
    await shot('focus-change-pause-smaller')
    await page.getByTestId('fc-hold-box').uncheck()
    await shot('focus-change-pause-except')
    await page.getByTestId('fc-pause-dialog').getByRole('button', { name: 'Cancel' }).click()
    // A second session's save in between: Save meets it.
    await changeFocus(lead.web, (b) => ({ ...b, now_max: 4 }))
    await page.getByTestId('fc-save').click()
    await expect(page.getByTestId('fc-stale')).toBeVisible()
    await shot('focus-change-stale', { full: true })

    // A member at none: refused.
    const sam = await humanOn(lead.web, 'PA', 'sam', 'member')
    const me = want(await sam.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await sam.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([sam.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto('/w/PA/arcs/focus')
    await expect(other.getByTestId('fc-refused')).toBeVisible()
    await other.evaluate(() => document.fonts.ready)
    await other.screenshot({ path: join(out, info.project.name, theme, 'arcs-61-focus-change-at-none.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })

  test(`arcs screens focus proposal ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 20)
    const w = await arcsWorld(lead.web)
    // plan-1 proposes the gift cards arc into Now 2 with at least 2, then with at least 1: the second goes stale once the first is approved.
    const proposeGifts = async (at_least: number) => {
      const f = await focusOf(lead.web)
      const b = focusBody(f)
      return propose(w.planner.session, 'PA', 'focus.change', { expected_version: f.version, ...b, now: [...(b.now as object[]), { arc: w.gifts, at_least }], next: [] }, { ws: 'PA' }, 'Gift cards ship with the release, so the phone app needs them in Now.')
    }
    const k = await proposeGifts(2)
    const k2 = await proposeGifts(1)
    await setLook(lead, look, { page, path: `/w/PA/arcs/focus?proposal=${k}` })
    await expect(page.getByTestId('fp-effects')).toBeVisible()
    await expect(page.getByTestId('fp-approvers')).toContainText('lead')
    await shot('focus-proposal', { full: true })
    await page.getByTestId('fp-deny').click()
    await expect(page.getByTestId('fp-deny-dialog')).toBeVisible()
    await page.getByTestId('fp-deny-dialog').getByLabel('Why').fill('Checkout first: the release needs it whole.')
    await shot('focus-proposal-deny')
    await page.getByTestId('fp-deny-dialog').getByRole('button', { name: 'Cancel' }).click()
    await page.getByTestId('fp-approve').click()
    await expect(page.getByTestId('fp-countdown')).toBeVisible()
    await shot('focus-proposal-approving', { of: page.getByTestId('fp-foot') })
    await page.getByTestId('fp-send-now').click()
    await expect(page.getByTestId('fp-outcome')).toContainText('Approved')
    await shot('focus-proposal-approved', { full: true })
    await page.goto(`/w/PA/arcs/focus?proposal=${k2}`)
    await expect(page.getByTestId('fp-stale')).toBeVisible()
    await shot('focus-proposal-stale', { full: true })

    // ria, at propose, reads her own web proposal: Withdraw in place of Approve and Deny (R262).
    const ria = await humanOn(lead.web, 'PA', 'ria', 'member')
    const rm = want(await lead.web.call('GET', '/v1/workspaces/PA/members/ria'), 200, 'member.get')
    want(await lead.web.call('PATCH', '/v1/workspaces/PA/members/ria', { expected_version: rm.member.version, arcs: 'propose' }), 200, 'member.update arcs')
    const riaMe = want(await ria.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await ria.call('PATCH', '/v1/me', { expected_version: riaMe.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const rf = await focusOf(lead.web)
    const own = want(await ria.call('POST', '/v1/workspaces/PA/proposals', { idempotency_key: `ria-${look.theme}-${Date.now()}`, operation: 'focus.change', params: { ws: 'PA' }, body: { expected_version: rf.version, ...focusBody(rf), now_max: 4 }, reason: 'Room for one more arc while the release is on.' }), 201, 'proposal.create from the web').proposal.key
    const riaCtx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await riaCtx.addCookies([ria.browserCookie(baton.url)])
    const riaPage = await riaCtx.newPage()
    await riaPage.goto(`/w/PA/arcs/focus?proposal=${own}`)
    await expect(riaPage.getByTestId('fp-withdraw')).toBeVisible()
    await riaPage.evaluate(() => document.fonts.ready)
    await riaPage.screenshot({ path: join(out, info.project.name, theme, 'arcs-26-focus-proposal-own.png'), fullPage: true, animations: 'disabled' })
    await riaCtx.close()

    // A member at none: refused.
    const sam = await humanOn(lead.web, 'PA', 'sam', 'member')
    const me = want(await sam.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await sam.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([sam.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto(`/w/PA/arcs/focus?proposal=${k2}`)
    await expect(other.getByTestId('fp-refused')).toBeVisible()
    await other.evaluate(() => document.fonts.ready)
    await other.screenshot({ path: join(out, info.project.name, theme, 'arcs-62-focus-proposal-at-none.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })

  test(`arcs screens new arc ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 30)
    const w = await arcsWorld(lead.web)
    const c = await readConfig(lead.web)
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, labels: ['checkout', 'guests'] } }), 200, 'config.change labels')
    await setLook(lead, look, { page, path: '/w/PA/arcs/new' })
    await expect(page.getByTestId('na-capacity')).toBeVisible()
    await shot('new-arc-empty', { full: true })
    // Shape this with nothing written: the name asked for, the missing named.
    await page.getByTestId('na-title').fill('Guest checkout')
    await page.getByTestId('na-shape').click()
    await expect(page.getByTestId('na-missing')).toBeVisible()
    await page.getByTestId('na-nogos').fill('x'.repeat(121))
    await shot('new-arc-missing', { full: true })
    await page.getByTestId('na-why').fill('First-time customers can pay without making an account, so fewer of them leave at the sign-up step.')
    await page.getByTestId('na-needs').fill('- Pay with only an email address\n- A receipt by email, as members get today\n- Guests can find their order later from that email')
    await page.getByTestId('na-nogos').fill('- No password or sign-up step before paying\n- No change to how members check out')
    await page.getByTestId('na-done').fill('A first-time customer pays without an account, and the link in their receipt email opens the order.')
    await page.getByTestId('na-nice').fill('~ Offer an account after paying\n~ Remember the email on this device')
    await page.getByTestId('na-ideas').fill('Could the receipt link sign the guest in, once?')
    await page.getByTestId('na-size').selectOption('A week or two')
    await page.getByTestId('na-labels').getByLabel('checkout').check()
    await page.getByTestId('na-labels').getByLabel('guests').check()
    await expect(page.getByTestId('na-saved')).toContainText('Draft saved at')
    await shot('new-arc', { full: true })
    await page.getByTestId('na-parent').selectOption(w.checkout)
    await shot('new-arc-part-of', { of: page.getByTestId('na-where') })
    // The screen as it opens: on a phone, Save as idea and Shape this pinned at its foot (new-arc 390).
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('new-arc-screen')

    // A member at none: Save as idea alone; a viewer: refused.
    for (const [handle, access, n] of [['sam', 'member', 63], ['vic', 'viewer', 64]] as const) {
      const web = await humanOn(lead.web, 'PA', handle, access)
      const me = want(await web.call('GET', '/v1/auth/session'), 200, 'auth.session').person
      want(await web.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
      const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
      await ctx.addCookies([web.browserCookie(baton.url)])
      const other = await ctx.newPage()
      await other.goto('/w/PA/arcs/new')
      await expect(other.getByTestId(access === 'viewer' ? 'na-refused' : 'na-level')).toBeVisible()
      await other.evaluate(() => document.fonts.ready)
      await other.screenshot({ path: join(out, info.project.name, theme, `arcs-${n}-new-arc-${access === 'viewer' ? 'refused' : 'at-none'}.png`), fullPage: true, animations: 'disabled' })
      await ctx.close()
    }
  })

  test(`arcs screens arc page ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 40)
    const w = await arcsWorld(lead.web)
    // The brief as New arc writes it, so the page shows each section.
    await editSummary(lead.web, w.checkout, {
      goal: 'Customers pay with a gift card at checkout, and can buy one to send to someone.',
      notes: '## Needs\nPay part or all of an order with a gift card\n\n## Done when\nSomeone pays at checkout with a gift card they were sent, and the card shows the balance that is left.\n\n## Nice-to-haves\n~ A short message from the buyer in the gift card email\n\n## Rough size\nA week or two',
    })
    // A ticket made from the plan's first item, held by a decision that asks lead, as arc-building.html draws PA-D3.
    const items = want(await lead.web.call('GET', `/v1/tickets/${w.checkout}/items?state=all`), 200, 'item.list').items as { id: string }[]
    const planned = want(
      await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Gift card and discount code on the same order', priority: 'normal', parent: w.checkout, fields: { from_item: items[0]!.id }, summary: { goal: 'An order takes a discount code and a gift card together.' }, idempotency_key: `planned-${Date.now()}` }),
      201,
      'ticket.create from a plan item',
    ).ticket.key as string
    await raise(w.impl2.session, { question: 'Can a discount code and a gift card be used on the same order?', addressee: 'lead', blocks: [planned] })
    await setLook(lead, look, { page, path: `/t/${w.checkout}` })
    await expect(page.getByTestId('arc-plan')).toBeVisible()
    await expect(page.getByTestId('arc-decision')).toBeVisible()
    // The agents on it sit folded under the plan, in More on this project: opened for the shot.
    await page.getByTestId('arc-more').locator('[data-testid="fold-chip"][data-fold="agents"]').click()
    await expect(page.getByTestId('arc-agents')).toBeVisible()
    await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await shot('arc-building', { full: true })
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('arc-building-screen')
    // An arc with no plan or tickets yet.
    await page.goto(`/t/${w.gifts}`)
    await expect(page.getByTestId('arc-strip')).toBeVisible()
    await expect(page.getByTestId('arc-brief')).toBeVisible()
    await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await shot('arc-empty', { full: true })

    // A viewer reads the arc with no Edit brief.
    const web = await humanOn(lead.web, 'PA', 'vic', 'viewer')
    const me = want(await web.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await web.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto(`/t/${w.checkout}`)
    await expect(other.getByTestId('viewer-line')).toBeVisible()
    await expect(other.getByTestId('arc-plan')).toBeVisible()
    await expect(other.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await other.evaluate(() => document.fonts.ready)
    await other.screenshot({ path: join(out, info.project.name, theme, 'arcs-65-arc-viewer.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })

  // Screen 5 part b: Plan review with its dialogs, Checking, Done with Reopen…, the parent arc and Shaping; refused, a member below arcs edit.
  test(`arcs screens arc page part b ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 43)
    const w = await arcsWorld(lead.web)
    const step = page.getByTestId('arc-strip').locator('[aria-current="step"]')
    const dlg = page.getByTestId('arc-move-dialog')
    // Content for Plan review's panels, as plan-review.html draws them: the planner's summary, a decision settled while shaping, and rev-1's verdict.
    const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
    await editSummary(w.planner.session, w.invoices, { status: 'The plan is written: 3 items, each with a done when a test can show.', next_step: 'Wait for lead to approve the plan, then make its tickets.' })
    const settled = await raise(w.planner.session, { question: 'Should a customer get the invoice as a PDF, or as a link?', addressee: 'lead', about: [w.invoices] })
    want(await answer(lead.web, settled.key, { kind: 'change', option: 'A', text: 'A PDF attached to the receipt email. Never a link on its own.' }), 201, 'decision.answer')
    const review = (arc: string, body: string) => rev.session.call('POST', `/v1/tickets/${arc}/reviews`, { idempotency_key: `screens-review-${arc}-${Date.now()}`, verdict: 'READY', body })
    want(await review(w.invoices, 'Every item has a done when that a test can show. The no-gos hold.\n\nOne note, now in the plan: the invoice link must expire, or it can be guessed.'), 200, 'review.submit of the plan')
    await setLook(lead, look, { page, path: `/t/${w.invoices}` })
    // When you approve opens under the call from What approving does; rev-1's
    // verdict and what shaping settled sit folded under the plan, in More on
    // this project, one open at a time: the shot opens the verdict, then a
    // second shot of the row opens what was settled.
    const fold = (id: string) => page.getByTestId('arc-more').locator(`[data-testid="fold-chip"][data-fold="${id}"]`)
    await expect(page.getByTestId('arc-call')).toBeVisible()
    await page.getByTestId('arc-what-approving').click()
    await expect(page.getByTestId('arc-when')).toBeVisible()
    await fold('review').click()
    await expect(page.getByTestId('arc-review')).toBeVisible()
    await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await shot('arc-plan-review', { full: true })
    await fold('settled').click()
    await expect(page.getByTestId('arc-settled')).toBeVisible()
    await page.getByTestId('arc-more').screenshot({ path: join(out, info.project.name, theme, 'arcs-44b-arc-plan-review-settled.png'), animations: 'disabled' })
    if (info.project.name === 'screens') {
      // When you approve's middle branch: from 700 to 999 pixels the side column sits below, so the main column takes three columns again.
      const size = page.viewportSize()!
      await page.setViewportSize({ width: 900, height: 800 })
      await page.evaluate(() => window.scrollTo(0, 0))
      await page.waitForTimeout(150)
      await page.screenshot({ path: join(out, info.project.name, theme, 'arcs-67-arc-plan-review-900.png'), fullPage: true, animations: 'disabled' })
      await page.setViewportSize(size)
    }
    await page.getByTestId('arc-when').getByRole('radio', { name: /^Now after / }).click()
    await page.getByTestId('arc-approve').click()
    await expect(dlg).toContainText('Approve the plan for')
    await shot('arc-approve-dialog')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await page.getByTestId('arc-send-back').click()
    await dlg.getByRole('textbox').fill('Split the PDF from the one-click invoice.')
    await shot('arc-send-back-dialog')
    await dlg.getByRole('button', { name: 'Cancel' }).click()

    const b = await builtArc(lead.web, w)
    await toChecking(lead.web, w, b)
    // Reviewed against the plan, as arc-checking.html draws it: rev-1's verdict on the outcome.
    want(await review(b.arc, 'Both done whens hold: I re-ran both test runs and got the same results. Neither no-go is crossed.'), 200, 'review.submit of the outcome')
    await page.goto(`/t/${b.arc}`)
    await expect(step).toHaveText('Checking')
    await expect(page.getByTestId('arc-met').first()).toBeVisible()
    // Reviewed against the plan sits folded under the plan: opened for the shot.
    await fold('review').click()
    await expect(page.getByTestId('arc-review')).toBeVisible()
    await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await shot('arc-checking', { full: true })
    await page.getByTestId('arc-approve').click()
    await dlg.getByTestId('arc-move-confirm').click()
    await expect(step).toHaveText('Done')
    await page.getByTestId('arc-reopen').click()
    await dlg.getByRole('textbox').fill('The receipt still shows the full price.')
    await shot('arc-done-reopen')
    await dlg.getByRole('button', { name: 'Cancel' }).click()

    await page.goto(`/t/${w.search}`)
    await expect(page.getByTestId('arc-smaller')).toBeVisible()
    await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await shot('arc-parent', { full: true })
    // Shaping opens with the summary plan-2 keeps, as arc-shaping.html draws it.
    await editSummary(w.planner2.session, w.shaping, { status: 'The approach is written. The plan is drafted: 2 of about 3 items.', next_step: 'Write the third item, then ask rev-1 to review the plan.' })
    await page.goto(`/t/${w.shaping}`)
    await expect(step).toHaveText('Shaping')
    await expect(page.getByTestId('arc-summary-by')).toBeVisible()
    await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await shot('arc-shaping', { full: true })

    // A member below arcs edit reads the plan waiting, with no buttons.
    const web = await humanOn(lead.web, 'PA', 'sam', 'member')
    const me = want(await web.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await web.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto(`/t/${w.invoices}`)
    await expect(other.getByTestId('arc-call')).toContainText('Waiting for approval')
    await expect(other.getByTestId('arc-approve')).toHaveCount(0)
    await expect(other.getByTestId('arc-approval-owed')).toHaveCount(0)
    // Words for someone who cannot act: who approves, never "Approve asks you to confirm".
    await expect(other.getByTestId('arc-call')).toContainText('A person at the projects permission’s edit level approves the plan or sends it back to plan-1.')
    await expect(other.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
    await other.evaluate(() => document.fonts.ready)
    await other.screenshot({ path: join(out, info.project.name, theme, 'arcs-66-arc-plan-review-at-none.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })

  // Screen 6, the Dashboard's arc rows (needs-me-phone.html): a plan to approve, an
  // outcome to accept and a focus proposal under Approve, a decision under
  // Decide naming the arc its ticket is under, and the list's foot; then a
  // member at arcs none, owed none of it.
  test(`arcs screens needs me ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 67)
    await setLook(lead, look)
    const w = await arcsWorld(lead.web)
    const b = await builtArc(lead.web, w)
    await toChecking(lead.web, w, b)
    const f = await focusOf(lead.web)
    const fb = focusBody(f)
    await propose(w.planner.session, 'PA', 'focus.change', { expected_version: f.version, ...fb, now: [...(fb.now as object[]), { arc: w.gifts, at_least: 2 }], next: [] }, { ws: 'PA' }, 'Gift cards ship with the release, so the phone app needs them in Now.')
    const held = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Gift card total on the order', priority: 'normal', parent: w.checkout, idempotency_key: `needs-held-${Date.now()}` }), 201, 'ticket.create').ticket.key as string
    await raise(w.impl2.session, { question: 'Can a discount code and a gift card be used on the same order?', addressee: 'lead', blocks: [held] })
    await setLook(lead, look, { page, path: '/' })
    await expect(page.locator('[data-arc-row]')).toHaveCount(3)
    await expect(page.getByTestId('needs-row-arc')).toBeVisible()
    await expect(page.getByTestId('needs-arc-foot')).toBeVisible()
    await shot('needs-arcs', { full: true })
    await shot('needs-arcs-screen')

    const sam = await humanOn(lead.web, 'PA', 'sam', 'member')
    const me = want(await sam.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await sam.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([sam.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto('/')
    await expect(other.getByTestId('needs-list')).toBeVisible()
    await expect(other.locator('[data-arc-row]')).toHaveCount(0)
    for (const mark of await other.locator('[data-testid="live-mark"][data-state]').all()) if (await mark.isVisible()) await expect(mark).toHaveAttribute('data-state', 'live')
    await other.evaluate(() => document.fonts.ready)
    await other.screenshot({ path: join(out, info.project.name, theme, 'arcs-70-needs-at-none.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })

  // The board's arc marks (arc-steps-compare.html's board): each card's arc,
  // "Paused" and "n paused", then Lanes: arc.
  test(`arcs screens board ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 70)
    await setLook(lead, look)
    const w = await arcsWorld(lead.web)
    await setLook(lead, look, { page, path: '/w/PA/board' })
    const lanes = page.getByRole('combobox', { name: 'Lanes', exact: true })
    await lanes.selectOption('none')
    // A phone shows one state: Ready, with its paused card.
    if (info.project.name === 'screens-phone') await page.getByRole('tab', { name: /^Ready/ }).click()
    await expect(page.getByTestId('card-paused').first()).toBeVisible()
    await shot('board-arcs', { full: true })
    await lanes.selectOption('arc')
    await expect(page.getByTestId('lane-head').filter({ hasText: w.search }).getByTestId('lane-step')).toHaveText('Building · paused')
    await shot('board-lanes-arc', { full: true })
    // The workflow editor's Arc workflow tab, on Moves (arc-steps-compare.html, B).
    await page.goto('/w/PA/admin/workflow?tab=arc')
    await page.getByRole('tablist', { name: "The project workflow's sections" }).getByRole('tab', { name: 'Moves' }).click()
    await expect(page.getByTestId('wf-arc-move')).toBeVisible()
    await shot('workflow-arc-moves', { full: true })
  })

  test(`arcs screens team ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 73)
    await setLook(lead, look)
    await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
    await agentOn(lead.web, 'PA', 'steward', 'box-e', 'coordinator', ['read', 'write', 'arcs_approve'])
    await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    await setLook(lead, look, { page, path: '/team?view=connections' })
    const row = (host: string) => page.getByTestId('grid-row').and(page.locator(`[data-host="${host}"]`))
    await expect(row('box-e').getByTestId('grid-arcs')).toContainText('Edit and approve')
    // Team's Arcs column (team-arcs-permission.html's levels, in the grid): a level pending, then its levels open.
    await row('box-a').getByTestId('grid-arcs-open').click()
    await page.getByRole('group', { name: /Projects permission/ }).getByRole('radio', { name: /^Propose only/ }).click()
    await shot('team-arcs-grid', { full: true })
    await row('box-p').getByTestId('grid-arcs-open').click()
    await expect(page.getByRole('group', { name: /Projects permission/ })).toBeVisible()
    await shot('team-arcs-levels', { full: true })
  })

  // A person's arcs permission (team-arcs-permission.html): qa opened at
  // Edit, not saved, then the People table with each level held.
  test(`arcs screens team people ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 80)
    await setLook(lead, look)
    await humanOn(lead.web, 'PA', 'design', 'member')
    await humanOn(lead.web, 'PA', 'qa', 'member')
    await agentOn(lead.web, 'PA', 'coordinator', 'box-d', 'coordinator', ['read', 'write', 'arcs_propose'])
    await agentOn(lead.web, 'PA', 'steward', 'box-e', 'coordinator', ['read', 'write', 'arcs_approve'])
    await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    await setLook(lead, look, { page, path: '/team?ws=PA&open=qa' })
    const set = page.getByRole('region', { name: 'qa’s projects permission' })
    await set.getByRole('radio', { name: 'Edit' }).check()
    await expect(set.getByTestId('team-arcs-unsaved')).toBeVisible()
    await shot('team-arcs-person', { full: true })
    await set.getByRole('button', { name: /^Save/ }).click()
    await expect(page.locator('#member-qa').getByTestId('team-arcs-cell')).toHaveText('projects · edit')
    await page.locator('#member-qa').getByTestId('team-row-toggle').click()
    await shot('team-arcs-people', { full: true })
  })

  // An arcs level among the powers confirmed (R273): Add agent's
  // confirmation, the enrolment card's arcs row as asked and at None, and a
  // proposal giving a connection a level.
  test(`arcs screens powers confirmed ${theme}`, async ({ leadPage: page, lead, baton }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 75)
    await setLook(lead, look)
    want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
    await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'decide', 'arcs'])
    await setLook(lead, look, { page, path: '/team?ws=ATLAS' })
    const dialog = page.getByTestId('add-agent')
    await page.getByRole('button', { name: 'Add agent', exact: true }).click()
    await dialog.locator('[data-agent="plan-1"][role="option"]').click()
    await dialog.getByTestId('add-agent-next').click()
    await dialog.getByTestId('add-agent-add').click()
    await expect(dialog.getByTestId('permission-confirm')).toContainText('projects · Edit')
    await shot('add-agent-arcs-confirm', { full: true })

    const card = page.getByTestId('request-card')
    const asked = await askToEnrol(baton, { agent: 'plan-7', newAgent: true, host: 'box-s', scopes: ['read', 'write', 'arcs'] })
    await page.goto('/approve')
    await page.getByTestId('approve-code').fill(asked.userCode)
    await page.getByTestId('approve-code-go').click()
    const level = card.getByRole('group', { name: 'projects' })
    await expect(level.getByRole('radio', { name: 'Edit', exact: true })).toBeChecked()
    // The arcs row mid-screen, so the Send bar, fixed at the foot, leaves its consequence in view.
    await level.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('enrol-arcs-asked')
    await level.getByRole('radio', { name: 'None', exact: true }).check()
    await expect(card.getByTestId('not-granted-arcs')).toBeVisible()
    await level.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('enrol-arcs-none')

    const coord = await agentOn(lead.web, 'PA', 'coord-3', 'box-u', 'coordinator', ['read', 'write', 'propose'])
    const impl = await agentOn(lead.web, 'PA', 'impl-3', 'box-v', 'implementer')
    const conn = want(await lead.web.call('GET', connectionPath('impl-3', impl.connectionId)), 200, 'connection.get').connection
    const key = await propose(coord.session, 'PA', 'connection.update', { expected_version: conn.version, scopes: ['read', 'write', 'arcs'] }, { handle: 'impl-3', id: impl.connectionId }, 'impl-3 keeps the focus in step with the release.')
    await page.goto(`/p/${key}`)
    await expect(page.getByTestId('proposal-card').getByTestId('proposal-permissions').locator('[data-scope="arcs"]')).toBeVisible()
    await shot('proposal-arcs-level', { full: true })
  })

  // The app bar's Arcs (the arcs pages' bar): current on the Arcs page; in
  // ATLAS, whose longer key once wrapped the Dashboard on a phone; and on a
  // phone, Menu open with Arcs second.
  test(`arcs screens app bar ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 82)
    await setLook(lead, look)
    want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
    await setLook(lead, look, { page, path: '/w/PA/arcs' })
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    await shot('app-bar-arcs', { of: page.getByRole('banner') })
    await page.goto('/w/ATLAS/arcs')
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    await shot('app-bar-atlas', { of: page.getByRole('banner') })
    if (page.viewportSize()!.width < 1100) {
      await page.getByRole('button', { name: 'Menu' }).click()
      await expect(page.locator('#appbar-nav').getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
      await shot('app-bar-menu')
    }
  })

  // Add agent's separate way is the workspace admin's alone (R278): before
  // Add, an operator outside ATLAS is told "an admin of Atlas", and a member
  // is told its admin by name; a separate add refused after its membership
  // says so at Cancel and offers Remove.
  test(`arcs screens add agent admin only ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(180_000)
    const shot = arcsShots(page, info, theme, 85)
    await setLook(lead, look)
    await agentOn(lead.web, 'PA', 'plan-9', 'box-w', 'coordinator')
    const ada = await humanOn(lead.web, 'PA', 'ada', 'member')
    want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'ada' }), 201, 'workspace.create ATLAS')
    const dialog = page.getByTestId('add-agent')
    const part = dialog.locator('[data-testid="add-agent-join"][data-agent="plan-9"]')
    const changed = async (path: string) => {
      await setLook(lead, look, { page, path })
      await page.getByRole('button', { name: 'Add agent', exact: true }).click()
      await dialog.locator('[data-agent="plan-9"][role="option"]').click()
      await dialog.getByTestId('add-agent-next').click()
      await part.getByRole('checkbox', { name: 'write', exact: true }).click()
      await expect(part).toHaveAttribute('data-way', 'separate')
      await part.getByTestId('add-agent-admin-only').scrollIntoViewIfNeeded()
    }
    await changed('/team?ws=ATLAS')
    await expect(part.getByTestId('add-agent-admin-only')).toContainText('ask an admin of Atlas')
    await shot('add-agent-admin-only')
    want(await ada.call('POST', '/v1/workspaces/ATLAS/members', { handle: 'lead', access: 'member' }), 201, 'member.add lead')
    await changed('/team?ws=ATLAS')
    await expect(part.getByTestId('add-agent-admin-only')).toContainText('ask ada, Atlas’s admin,')
    await shot('add-agent-admin-named')

    await agentOn(lead.web, 'PA', 'plan-10', 'box-x', 'coordinator')
    want(await lead.web.call('POST', '/v1/workspaces', { key: 'BETA', name: 'Beta', admin: 'lead' }), 201, 'workspace.create BETA')
    const refusal = { type: 'urn:baton:problem:validation_failed', title: 'Unprocessable Entity', status: 422, code: 'validation_failed', detail: 'The host label box-x-beta is in use.', fix: 'Choose another host label.', field: 'host_label', retryable: false }
    await page.route('**/v1/agents/plan-10/connections', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 422, contentType: 'application/problem+json', body: JSON.stringify(refusal) }) : route.continue()))
    const half = dialog.locator('[data-testid="add-agent-join"][data-agent="plan-10"]')
    await page.goto('/team?ws=BETA')
    await page.getByRole('button', { name: 'Add agent', exact: true }).click()
    await dialog.locator('[data-agent="plan-10"][role="option"]').click()
    await dialog.getByTestId('add-agent-next').click()
    await half.getByRole('checkbox', { name: 'write', exact: true }).click()
    await expect(half).toHaveAttribute('data-way', 'separate')
    await dialog.getByTestId('add-agent-add').click()
    await expect(dialog.locator('[data-code="validation_failed"]')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(dialog.getByTestId('add-agent-half')).toBeFocused()
    await shot('add-agent-half')
  })

  // The bar on an arc's own page, Arcs current as the arc pages draw it.
  test(`arcs screens app bar arc page ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(120_000)
    const shot = arcsShots(page, info, theme, 88)
    await setLook(lead, look)
    const arc = await newArc(lead.web, 'Checkout redesign')
    await setLook(lead, look, { page, path: `/t/${arc}` })
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    const bar = page.getByRole('banner')
    if (page.viewportSize()!.width >= 1100) await expect(bar.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
    await shot('app-bar-arc-page', { of: bar })
    if (page.viewportSize()!.width < 1100) {
      await page.getByRole('button', { name: 'Menu' }).click()
      await expect(page.locator('#appbar-nav').getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
      await shot('app-bar-arc-page-menu')
    }
  })
}

// The design documents screens (design documents plan, B2a): Docs empty and
// full, a document with its comments beside (under on a phone), All comments
// (a column at 1280, a sheet on a phone), under and folded with one opened,
// and a viewer's read-only document, in Slate light and Graphite dark, each
// to be set beside docs.html, doc.html and design-docs-phone.html in
// docs/design/blend. Named docs-NN-….
const DOC_TEXT = (named: string, picture?: string) =>
  '## The problem\n\nA shopper without an account stops at the sign-up step. Checkout asks for a password before it takes payment, and many shoppers leave there.\n\nThe goal: pay with an email address alone, and find the order again later.\n\n' +
  `## What a guest sees\n\nThe payment step offers Continue as a guest beside sign-in. A guest gives an email and the card, and nothing else.\n${picture ? `\n![The payment step with Continue as a guest](attachment:${picture})\n` : ''}\n` +
  `## Finding an order later\n\nA guest finds an order with its number and the email used, on the order page. ${named} sends the receipt with both.\n\n` +
  '## What we leave out\n\n- A hidden account per email: a sign-up by another name.\n- Joining a guest’s orders to an account made later.\n\n' +
  '## Building it\n\nThe payment step first, then the order page.\n'

for (const look of ARC_LOOKS) {
  const theme = lookName(look)
  test(`docs screens ${theme}`, async ({ leadPage: page, lead, browser, baton }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 0, 'docs')
    const phone = page.viewportSize()!.width < 700
    await setLook(lead, look, { page, path: '/w/PA/docs' })
    await expect(page.getByText('No design documents yet')).toBeVisible()
    await shot('docs-empty', { full: true })

    // The world: the guest checkout design about an arc and a ticket, with a
    // picture, three open threads and a section that needs updating; two
    // more documents, one by dev-2.
    const arc = await newArc(lead.web, 'Guest checkout')
    const pays = await newTicket(lead.web, 'Guest pays with an email address')
    const receipt = await newTicket(lead.web, 'Send the receipt with the order number')
    const created = await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: DOC_TEXT(receipt), about: [arc, pays] })
    expect([200, 201], `doc.create: ${JSON.stringify(created.body)}`).toContain(created.status)
    const key = (created.body as { doc: string }).doc
    const pic = await attach(lead.web, key, 'receipt-after.png', 'The payment step.png')
    await ready(lead.web, key, pic)
    const { version } = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { version: number }
    const saved = await lead.web.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: DOC_TEXT(receipt, pic), expected_version: version })
    expect([200, 201], `doc.save: ${JSON.stringify(saved.body)}`).toContain(saved.status)
    const outline = (want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }).outline
    const sec = (h: string) => outline.find((s) => s.heading === h)!.id
    const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
    const say = async (c: typeof dev, section: string, body: string, reply_to?: string) =>
      (want(await c.call('POST', `/v1/workspaces/PA/docs/${key}/comments`, { section, body, reply_to }), 201, 'doc.comment') as { id: string }).id
    const q = await say(dev, sec('What a guest sees'), 'Should the email field come before the card?')
    await say(lead.web, sec('What a guest sees'), 'People type the card last.', q)
    await say(lead.web, sec('Finding an order later'), 'The receipt should carry a link that opens the order without the number.')
    await say(dev, sec('What we leave out'), 'Should a guest’s orders join an account made later?')
    want(await move(lead.web, receipt, 'wont-fix', { fields: { wont_fix_reason: 'The order email carries the link instead.' } }), 200, 'ticket.transition to wont-fix')
    const gift = await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Gift cards at checkout', text: '# Gift cards at checkout\n\nA gift card code beside the card details.\n\n## What it covers\n\nThe order total, after any discount.\n' })
    expect([200, 201]).toContain(gift.status)
    const review = await dev.call('POST', '/v1/workspaces/PA/docs', { title: 'How review works', text: '# How review works\n\nThe steps every ticket passes, and who reviews.\n' })
    expect([200, 201]).toContain(review.status)

    await page.reload()
    await expect(page.getByTestId('docs-list').locator('[data-doc]')).toHaveCount(3)
    await shot('docs-full', { full: true })

    // The document, comments beside it at 1280 and under each section on a phone.
    await page.goto(`/w/PA/docs/${key}`)
    const picture = page.locator(`button[data-picture="${pic}"] img`)
    // The picture loads once on screen; the page may draw it again meanwhile, so each try finds it afresh.
    await expect
      .poll(() =>
        picture.evaluate((i: HTMLImageElement) => {
          i.scrollIntoView({ block: 'center' })
          return i.complete ? i.naturalWidth : 0
        }),
      )
      .toBeGreaterThan(0)
    await expect(page.getByTestId('doc-stale')).toBeVisible()
    await shot(phone ? 'doc-under' : 'doc-beside', { full: true })

    // All comments: a column right of the text, a sheet on a phone.
    await page.getByRole('button', { name: 'All comments, 3 open' }).click()
    if (phone) {
      await expect(page.getByRole('dialog', { name: 'All comments' })).toBeVisible()
      await shot('all-comments-sheet')
      await page.getByRole('dialog', { name: 'All comments' }).getByRole('button', { name: /Close/ }).click()
    } else {
      await expect(page.getByRole('complementary', { name: 'All comments' })).toBeVisible()
      await shot('all-comments', { full: true })
      await page.getByRole('button', { name: 'All comments, 3 open' }).click()
      // Under, folded, the person's choice; then one section's threads opened.
      await page.getByTestId('doc-comment-mode').getByRole('radio', { name: 'Under, folded' }).check()
      await expect(page.getByTestId('doc-folded').first()).toBeVisible()
      await shot('doc-under-folded', { full: true })
      await page.locator(`[data-testid="doc-section"][data-section="${sec('What a guest sees')}"]`).getByTestId('doc-folded').click()
      await shot('doc-under-one-opened', { full: true })
    }

    // pat, a viewer: the document read-only, in the same look.
    const pat = await humanOn(lead.web, 'PA', 'pat', 'viewer')
    const me = want(await pat.call('GET', '/v1/auth/session'), 200, 'auth.session').person
    want(await pat.call('PATCH', '/v1/me', { expected_version: me.version, theme: look.theme, palette: look.palette }), 200, 'me.update')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([pat.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto(`/w/PA/docs/${key}`)
    await expect(other.getByTestId('doc-readonly')).toBeVisible()
    await other.evaluate(() => document.fonts.ready)
    await other.waitForTimeout(150)
    await other.screenshot({ path: join(out, info.project.name, theme, 'docs-20-doc-viewer-pat.png'), fullPage: true, animations: 'disabled' })
    await ctx.close()
  })
}

// The page's B1e reads (design documents plan, B2a-2): plan-1's document
// with a section that needs updating and plan-1's edit waiting for review,
// About with its states, and All comments' Resolved tab, each to be set
// beside doc.html and design-docs-phone.html. Named docs-b2a2-NN-….
for (const look of ARC_LOOKS) {
  const theme = lookName(look)
  test(`docs reads screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 0, 'docs-b2a2')
    const phone = page.viewportSize()!.width < 700
    await setLook(lead, look, { page, path: '/w/PA/docs' })
    const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
    const arc = await newArc(lead.web, 'Guest checkout')
    const pays = await newTicket(lead.web, 'Guest pays with an email address')
    const receipt = await newTicket(lead.web, 'Send the receipt with the order number')
    const created = await plan.session.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: DOC_TEXT(receipt), about: [arc, pays] })
    expect([200, 201], `doc.create: ${JSON.stringify(created.body)}`).toContain(created.status)
    const key = (created.body as { doc: string }).doc
    const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { version: number; outline: { id: string; heading: string }[] }
    const sec = (h: string) => read.outline.find((s) => s.heading === h)!.id
    const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
    const say = async (c: typeof dev, section: string, body: string, reply_to?: string) =>
      (want(await c.call('POST', `/v1/workspaces/PA/docs/${key}/comments`, { section, body, reply_to }), 201, 'doc.comment') as { id: string }).id
    const q = await say(dev, sec('What a guest sees'), 'Should the email field come before the card?')
    await say(lead.web, sec('What a guest sees'), 'People type the card last.', q)
    await say(lead.web, sec('Finding an order later'), 'The receipt should carry a link that opens the order without the number.')
    const join1 = await say(dev, sec('What we leave out'), 'Should a guest’s orders join an account made later?')
    await say(lead.web, sec('What we leave out'), 'Not in this design; a later one can.', join1)
    const name = await say(lead.web, sec('The problem'), 'Is the password step the only place shoppers leave?')
    for (const [c, id] of [[dev, join1], [lead.web, name]] as const) {
      const r = await c.call('POST', `/v1/workspaces/PA/docs/${key}/comments/${id}/resolve`, {})
      expect(r.status, `doc.comment_resolve: ${JSON.stringify(r.body)}`).toBe(200)
    }
    want(await move(lead.web, receipt, 'wont-fix', { fields: { wont_fix_reason: 'The order email carries the link instead.' } }), 200, 'ticket.transition to wont-fix')
    const proposed = await plan.session.call('POST', `/v1/workspaces/PA/docs/${key}/proposals`, {
      idempotency_key: `p-${key}`,
      read: read.version,
      sections: [sec('Finding an order later')],
      text: DOC_TEXT(receipt).replace('sends the receipt with both.', 'sends the receipt with a link to the order.'),
      reason: 'The receipt carries a link now.',
    })
    expect(proposed.status, `doc.propose: ${JSON.stringify(proposed.body)}`).toBe(201)

    // The owner's view: the document, its section that needs updating, and the edit waiting.
    await page.goto(`/w/PA/docs/${key}`)
    await expect(page.getByTestId('doc-stale')).toContainText('waits for review')
    await expect(page.getByTestId('doc-about')).toBeVisible()
    await shot('doc-needs-updating', { full: true })
    // The head: the meta line's saved by and About with its states.
    await shot('doc-head-about')
    await page.getByTestId('doc-stale').scrollIntoViewIfNeeded()
    await shot('doc-stale-mark', { of: page.locator(`[data-testid="doc-section"][data-section="${sec('Finding an order later')}"]`) })

    // All comments' Resolved tab: a column at 1280, a sheet on a phone.
    await page.getByRole('button', { name: /^All comments, \d+ open$/ }).click()
    const panel = phone ? page.getByRole('dialog', { name: 'All comments' }) : page.getByRole('complementary', { name: 'All comments' })
    await panel.getByRole('tab', { name: 'Resolved 2' }).click()
    await expect(panel.getByTestId('doc-resolved-by')).toHaveCount(2)
    await shot('all-comments-resolved', { full: !phone })
  })
}

// B2c (design documents plan): the Needs updating mark with who and when
// and Mark as still right; About folded to +3 on a phone; Docs' Import
// dialog (R359); and the arc page's Design row in Shaping and Building
// (R360), each to be set beside doc.html, docs.html, design-docs-phone.html
// and the arc pages. Viewport shots, named docs-b2c-NN-….
for (const look of ARC_LOOKS) {
  const theme = lookName(look)
  test(`docs b2c screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 0, 'docs-b2c')
    await setLook(lead, look, { page, path: '/w/PA/docs' })
    const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
    const arc = await newArc(lead.web, 'Guest checkout')
    const pays = await newTicket(lead.web, 'Guest pays with an email address')
    const page2 = await newTicket(lead.web, 'Show the order page to a guest')
    const receipt = await newTicket(lead.web, 'Send the receipt with the order number')
    const decision = (await raise(lead.web)).key
    const created = await plan.session.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: DOC_TEXT(`${receipt} with ${decision}`), about: [arc, pays, page2] })
    expect([200, 201], `doc.create: ${JSON.stringify(created.body)}`).toContain(created.status)
    const doc = (created.body as { doc: string }).doc
    want(await move(lead.web, receipt, 'wont-fix', { fields: { wont_fix_reason: 'The order email carries the link instead.' } }), 200, 'ticket.transition to wont-fix')

    // The owner's view: the head with About, then the mark with who and when and Mark as still right.
    await page.goto(`/w/PA/docs/${doc}`)
    const mark = page.getByTestId('doc-stale')
    await expect(mark).toContainText(`which lead closed`)
    await shot('doc-head-about')
    await mark.scrollIntoViewIfNeeded()
    await page.evaluate(() => window.scrollBy(0, -120))
    await shot('doc-stale-mark')

    // Docs with Import…, and the Import dialog with a file and one of its two pictures.
    await page.goto('/w/PA/docs')
    await expect(page.getByTestId('docs-import')).toBeVisible()
    const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByTestId('docs-import').click()])
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')
    await chooser.setFiles([
      { name: 'guest-checkout.md', mimeType: 'text/markdown', buffer: Buffer.from('# Guest checkout\n\n## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## What a guest sees\n\n![The payment step](images/guest-pay.png)\n\n## Finding an order later\n\n![The link](images/order-link.png)\n\n## What we leave out\n\n- A hidden account per email.\n\n## Building it\n\nThe payment step first.\n') },
      { name: 'guest-pay.png', mimeType: 'image/png', buffer: png },
      { name: 'order-link.png', mimeType: 'image/png', buffer: png },
    ])
    await expect(page.getByRole('dialog', { name: 'Import guest-checkout.md' })).toBeVisible()
    await shot('import-dialog')
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()

    // The arc page's Design row: the summary's last row in Shaping, the brief's in Building.
    want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
    want(await claimMove(plan.session, arc, 'shaping'), 200, 'claim and shape')
    await page.goto(`/t/${arc}`)
    const row = (panel: string) => page.getByTestId(panel).getByTestId('arc-design-row')
    await expect(row('arc-summary')).toBeVisible()
    await row('arc-summary').scrollIntoViewIfNeeded()
    await shot('arc-shaping-design-row')
    want(await plan.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'A guest path beside the member path', idempotency_key: `b2c-item-${theme}` }), 201, 'item.add')
    want(await move(plan.session, arc, 'plan-review'), 200, 'submit plan')
    want(await plan.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: `b2c-release-${theme}` }), 200, 'claim.release after the plan')
    want(await move(lead.web, arc, 'building'), 200, 'approve plan')
    await page.goto(`/t/${arc}`)
    await expect(row('arc-brief')).toBeVisible()
    await row('arc-brief').scrollIntoViewIfNeeded()
    await shot('arc-building-design-row')
  })
}

// How a person writes a document (B2d, R344), in lead's view: the head's
// {All comments, More}; a section in place and its conflict, beside
// doc-edit-b.html; the whole text with the caret's section marked, its
// refused save and Carry mine over, beside doc-edit-a.html; a new document,
// beside doc-edit-b.html. Viewport shots: docked bars cover content in
// full-page ones. Named docs-b2d-NN-….
for (const look of ARC_LOOKS) {
  const theme = lookName(look)
  test(`docs writing screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 0, 'docs-b2d')
    const phone = page.viewportSize()!.width < 700
    await setLook(lead, look, { page, path: '/w/PA/docs' })
    const receipt = await newTicket(lead.web, 'Send the receipt with the order number')
    const key = (want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: DOC_TEXT(receipt) }), 201, 'doc.create') as { doc: string }).doc
    const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { version: number; outline: { id: string; heading: string }[] }
    const sec = (h: string) => read.outline.find((s) => s.heading === h)!.id
    const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
    const say = async (c: typeof dev, section: string, body: string) => want(await c.call('POST', `/v1/workspaces/PA/docs/${key}/comments`, { section, body }), 201, 'doc.comment')
    await say(dev, sec('Finding an order later'), 'Should the receipt carry a link to the order?')
    await say(lead.web, sec('What a guest sees'), 'People type the card last.')
    const top = (l: Locator) => l.evaluate((e) => window.scrollBy(0, e.getBoundingClientRect().top - 72))
    const discard = async () => {
      await page.getByRole('button', { name: 'Cancel' }).first().click()
      await page.getByRole('alertdialog', { name: 'Discard your text?' }).getByRole('button', { name: 'Discard' }).click()
    }

    // The head: All comments and More.
    await page.goto(`/w/PA/docs/${key}`)
    await expect(page.getByRole('button', { name: 'More for this document' })).toBeVisible()
    await shot('doc-head')

    // Section 3 in place, its comment beside it.
    const s3 = page.locator(`[data-testid="doc-section"][data-section="${sec('Finding an order later')}"]`)
    await s3.getByRole('button', { name: 'Edit section 3' }).click()
    await expect(s3).toHaveAttribute('data-editing', 'true')
    const t3 = s3.getByRole('textbox', { name: 'Section 3’s text' })
    await t3.fill((await t3.inputValue()).replace('sends the receipt with both.', 'sends the receipt with both, and a link to the order.'))
    await top(s3)
    await shot('section-edit')

    // dev-2 saves section 3 meanwhile: both texts, nothing lost.
    const v2 = DOC_TEXT(receipt).replace('on the order page.', 'on the order page, or from the receipt.')
    want(await dev.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: v2, expected_version: read.version }), 200, 'doc.save by dev-2')
    await s3.getByRole('button', { name: 'Save section' }).click()
    await expect(s3.getByTestId('doc-edit-refused')).toBeVisible()
    await top(s3)
    await shot('section-conflict')
    await s3.getByRole('button', { name: 'Keep theirs' }).click()
    await expect(s3).not.toHaveAttribute('data-editing', 'true')

    // The whole text from More, the caret in section 3.
    await page.getByRole('button', { name: 'More for this document' }).click()
    await page.getByRole('button', { name: 'Edit the whole text' }).click()
    const text = page.getByRole('textbox', { name: 'Text', exact: true })
    await expect(text).toHaveValue(/or from the receipt/)
    await text.fill((await text.inputValue()).replace('made later.', 'made later: a later design.'))
    if (!phone) await page.getByRole('complementary', { name: 'Sections, from the headings' }).getByRole('link', { name: /Finding an order later/ }).click()
    await page.getByRole('textbox', { name: 'What changed' }).fill('Section 4: joining orders is a later design')
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('whole-text')

    // dev-2 saves section 2 meanwhile: the save refused, theirs beside what lead read.
    want(await dev.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: v2.replace('and nothing else.', 'and nothing more.'), expected_version: read.version + 1 }), 200, 'doc.save by dev-2')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    const carry = page.getByRole('button', { name: /^Carry mine over to version/ })
    await expect(carry).toBeVisible()
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('whole-refused')
    await carry.click()
    await expect(page.getByTestId('doc-whole-version')).toHaveText(/^Editing version 3/)
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('whole-carried')
    await discard()

    // A new document: the title and a first section.
    await page.goto('/w/PA/docs/new')
    await page.getByRole('textbox', { name: 'Title' }).fill('Saved carts: the design')
    await page.getByRole('textbox', { name: 'First section' }).fill('The problem')
    await page.getByRole('textbox', { name: 'Its text' }).fill('A shopper who leaves checkout loses the cart.')
    await page.evaluate(() => window.scrollTo(0, 0))
    await shot('new-document')
  })
}

// B2e's views (doc-proposal.html, doc-history.html, design-docs-phone.html):
// Edit before approving (1280 only, as the phone's page draws no such button),
// Approve's countdown with its second line, Deny's reason in the card,
// History at the house width with the approval with edits, and the ask when
// the quick-action "+" would leave a section being written. Named docs-b2e-….
for (const look of ARC_LOOKS) {
  const theme = lookName(look)
  test(`docs b2e screens ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.setTimeout(240_000)
    const shot = arcsShots(page, info, theme, 0, 'docs-b2e')
    const phone = page.viewportSize()!.width < 700
    await setLook(lead, look, { page, path: '/w/PA/docs' })
    const d = await proposed(lead.web, `box-b2e-${theme}`)
    await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
    const bar = page.getByTestId('proposal-send-bar')
    await expect(bar.getByRole('button', { name: 'Approve' })).toBeEnabled()
    const edit = async () => {
      await page.getByTestId('doc-proposal-edit').click()
      const field = page.getByRole('textbox', { name: 'Text', exact: true })
      await field.fill((await field.inputValue()).replace('That link works for 30 days.', 'That link works for 7 days.'))
      await page.evaluate(() => window.scrollTo(0, 0))
    }

    // Edit before approving: the editor where the diff was, the bar naming what it saves.
    if (!phone) {
      await edit()
      await shot('edit-before-approving')
      await bar.getByTestId('doc-proposal-edit-cancel').click()
      await bar.getByRole('button', { name: 'Discard', exact: true }).click()
    }

    // Approve counts down: the bar's second line names what it sends.
    await bar.getByRole('button', { name: 'Approve' }).click()
    await expect(bar.getByTestId('sending-what')).toBeVisible()
    await shot('countdown')
    await bar.getByRole('button', { name: 'Undo' }).click()

    // Deny…: the reason in the design's card, over the bar, with Cancel.
    await bar.getByTestId('choose-deny').click()
    await page.getByTestId('deny-reason').fill('The receipt link waits for the email work.')
    await shot('deny')
    await bar.getByRole('button', { name: 'Cancel', exact: true }).click()

    // Approved (with edits at 1280), then History at the house width.
    if (!phone) await edit()
    await bar.getByRole('button', { name: 'Approve' }).click()
    await bar.getByRole('button', { name: 'Send now' }).click()
    await expect(page.getByTestId('proposal-approved')).toBeVisible()
    await page.goto(`/w/PA/docs/${d.key}/history`)
    await expect(page.getByText(phone ? /approved by lead/ : /approved with edits by lead/).first()).toBeVisible()
    await shot('history')

    // A section being written, then the quick-action "+": the ask, before anything leaves.
    await page.goto(`/w/PA/docs/${d.key}`)
    const s2 = page.locator(`[data-testid="doc-section"][data-section="${d.outline[1]!.id}"]`)
    await s2.getByRole('button', { name: 'Edit section 2' }).click()
    await s2.getByRole('textbox', { name: 'Section 2’s text' }).fill('A guest finds an order from the receipt link.')
    await page.getByTestId('quick-actions').click()
    await page.getByTestId('quick-new').click()
    await expect(page.getByTestId('leave-discard')).toBeVisible()
    await shot('leave-plus')
  })
}
