// Playwright test p28 (the fidelity round, ruling R121b; the blend's
// decision-phone.html): on a phone, Decide opens the tab's first decision
// as its card under the tabs, each tab's one-line explanation shows, the
// card carries its chips, who asked whom, one row of Change…, Other… and
// Delegate…, its comment box and "If unanswered"; the rest of the tab are
// rows that open their card in place; a sent card's Next opens the next;
// a dashed row, a link to its tab, says where the next waiting work is;
// and while a Send waits the bar names the choice and draws its rule. The
// last card sent stays with its Next to the next tab's work, the search
// and Filters under them, with no filter on and with one, on the Answer
// tab and on Ratify (decision-phone.html's second screen); an empty tab
// says only where the work is. The Approve tab is decision-2c.html's list
// at 390 (R161): Approve in a batch in the page's head, the search and the
// filters above the rows, the one that expires first at the top whichever
// of its two lists is read first, and a request's row opening its card,
// whose bar says what stops Approve whole beside Deny… and Approve;
// nothing is approved from the list. Decide's Decided tab (R104)
// lists what was answered, applied by default or withdrawn, newest first,
// with the answer as given and who gave it.
import { agentOn, want } from './support/api'
import { askToEnrol, phoneBarWords, propose } from './support/approve'
import { answer, decision, queueItems, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, scrollsSideways } from './support/ticket'

test('a phone’s Decide opens the first card under the tabs, as decision-phone.html draws it, and answers in place @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 4_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const t = await newTicket(lead.web, 'Apply discount codes', { goal: 'Codes apply in the decided order.' })
  const first = await raise(impl.session, { question: 'Can a discount code stack with a gift card?', addressee: 'lead', urgency: 'high', blocks: [t] })
  const second = await raise(impl.session, { question: 'Should a code apply to the shipping cost?', addressee: 'lead', urgency: 'normal' })
  const tech = await raise(impl.session, { question: 'Round each line, or only the total?', kind: 'technical', addressee: 'role:reviewer', requires_ratification: true })
  want(await answer(rev.session, tech.key, { kind: 'option', option: 'A' }), 201, 'decision.answer by rev-1')

  await page.goto('/decide')
  // The tab's line shows on a phone too (R107), and the first decision is open.
  await expect(page.getByTestId('tab-explanation')).toBeVisible()
  await expect(page.getByRole('tab', { name: 'Decided' })).toBeVisible()
  const open = page.getByTestId('queue-card')
  await expect(open).toHaveAttribute('data-key', first.key)
  const card = open.getByTestId('decision-card')
  await expect(card.getByTestId('card-urgency')).toHaveText('high')
  await expect(card.getByTestId('card-blocks-chip')).toHaveText(`blocks ${t}`)
  await expect(card.getByTestId('card-question')).toHaveText('Can a discount code stack with a gift card?')
  await expect(card.getByText('impl-1 asked you')).toBeVisible()
  // One row of three buttons, each a 44-pixel target.
  const modes = card.getByTestId('card-modes').getByRole('button')
  await expect(modes).toHaveText(['Change…', 'Other…', 'Delegate…'])
  const boxes = await Promise.all([0, 1, 2].map((i) => modes.nth(i).boundingBox()))
  for (const b of boxes) {
    expect(Math.abs(b!.y - boxes[0]!.y)).toBeLessThan(1)
    expect(b!.height).toBeGreaterThanOrEqual(44)
  }
  // The comment box is open, and the facts start with "If unanswered".
  await expect(card.getByTestId('comment')).toBeVisible()
  await expect(card.getByTestId('card-facts').locator('dt').first()).toHaveText('If unanswered')
  // The rest of the tab is rows under the card; none of them is the open one.
  await expect(page.locator(`[data-testid="decide-row"][data-key="${second.key}"]`)).toBeVisible()
  await expect(page.locator(`[data-testid="decide-row"][data-key="${first.key}"]`)).toHaveCount(0)
  expect(await scrollsSideways(page)).toBe(false)

  // A row opens its card in place, at the top; the one it replaced is a row again.
  await page.locator(`[data-testid="decide-row"][data-key="${second.key}"]`).getByRole('link').tap()
  await expect(open).toHaveAttribute('data-key', second.key)
  await expect(page).toHaveURL(new RegExp(`open=${second.key}`))
  await page.locator(`[data-testid="decide-row"][data-key="${first.key}"]`).getByRole('link').tap()
  await expect(open).toHaveAttribute('data-key', first.key)

  // While a Send waits, the bar names the choice under the count and draws its rule.
  await card.getByTestId('option').nth(1).tap()
  await card.getByTestId('comment').fill('Keep the receipt order.')
  await page.getByTestId('send').tap()
  await expect(page.getByTestId('sending')).toHaveText(/^Sending in \d s$/)
  await expect(page.getByTestId('sending-what')).toHaveText('B: Gift card first · with a comment')
  await expect(page.getByTestId('send-progress')).toBeVisible()
  await page.getByTestId('send-now').tap()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  expect((await decision(lead.web, first.key)).state).toBe('answered')
  // The sent card stays where it was, and its Next opens the next in place.
  await expect(open).toHaveAttribute('data-key', first.key)
  await expect(page.getByTestId('next-decision')).toContainText(second.key)
  await page.getByTestId('next-decision').tap()
  await expect(open).toHaveAttribute('data-key', second.key)
  // Nothing else to answer: the dashed row says where the next work is.
  // The ratification, then the demo's ticket waiting for approval (slice 2c
  // plan, section 0: the Approve tab lists approval waits too).
  await expect(page.getByTestId('queue-next').getByRole('listitem')).toHaveText([`Next: 1 to ratify, ${tech.key}`, 'Next: 1 to approve'])
  await page.getByTestId('queue-next').getByRole('link').first().tap()
  await expect(page).toHaveURL(/tab=ratify/)
  await expect(open).toHaveAttribute('data-key', tech.key)
  await expect(page.getByTestId('send')).toHaveText('Ratify')
  // Ratified as the tab's last, the sent card keeps the search and Filters
  // under it and its Next, as the Answer tab's does (decision-phone.html's
  // second screen).
  await page.getByTestId('send').tap()
  await page.getByTestId('send-now').tap()
  await expect(open.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect(page.getByRole('tab', { name: /Ratify/ })).toContainText('0')
  await expect(open).toHaveAttribute('data-key', tech.key)
  await expect(page.getByTestId('decide-search')).toBeVisible()
  await expect(page.getByTestId('decide-filters')).toBeVisible()
})

test('on a phone the last card sent on an unfiltered Answer tab keeps the search and Filters under it and its Next, as decision-phone.html’s second screen draws them @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const only = await raise(impl.session, { question: 'Can a discount code stack with a gift card?', addressee: 'lead', urgency: 'high' })
  const tech = await raise(impl.session, { question: 'Round each line, or only the total?', kind: 'technical', addressee: 'role:reviewer', requires_ratification: true })
  want(await answer(rev.session, tech.key, { kind: 'option', option: 'A' }), 201, 'decision.answer by rev-1')

  // No filter and no search: the Answer tab's one card open, the search and
  // Filters, folded, under it.
  await page.goto('/decide')
  const open = page.getByTestId('queue-card')
  await expect(open).toHaveAttribute('data-key', only.key)
  const search = page.getByRole('searchbox', { name: 'Search what was decided, and why' })
  const filters = page.getByTestId('decide-filters')
  await expect(search).toBeVisible()
  await expect(filters.locator('summary')).toHaveText('Filters')

  const card = open.getByTestId('decision-card')
  await card.getByTestId('option').first().tap()
  await page.getByTestId('send').tap()
  await page.getByTestId('send-now').tap()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  // The lists are read again and the tab holds nothing: the sent card stays
  // with its Next to the next tab's work, the view's one primary.
  await expect(page.getByRole('tab', { name: /Answer/ })).toContainText('0')
  await expect(open).toHaveAttribute('data-key', only.key)
  const next = card.getByTestId('next-decision')
  await expect(next).toHaveText(`Next: 1 to ratify, ${tech.key} →`)
  await expect(page.locator("main [data-variant='primary']:visible")).toHaveCount(1)
  // Under them the search and Filters, folded with no filter on, as the
  // second screen draws them; nothing of an empty tab, and no batch of
  // nothing. A read the feed brings changes none of it.
  for (const wait of [0, 4_000]) {
    await page.waitForTimeout(wait)
    await expect(search).toBeVisible()
    await expect(filters).toBeVisible()
    await expect(filters).not.toHaveAttribute('open')
    await expect(filters.locator('summary')).toHaveText('Filters')
    await expect(page.getByTestId('decide-empty')).toHaveCount(0)
    await expect(page.getByTestId('batch-toggle')).toHaveCount(0)
  }
  const cardBox = (await open.boundingBox())!
  const nextBox = (await next.boundingBox())!
  const footBox = (await page.getByTestId('decide-foot').boundingBox())!
  expect(nextBox.y + nextBox.height).toBeLessThanOrEqual(cardBox.y + cardBox.height)
  expect(footBox.y).toBeGreaterThanOrEqual(cardBox.y + cardBox.height)
  expect(await scrollsSideways(page)).toBe(false)
})

test('on a phone the last card sent stays with Next to the next tab, an empty tab says only where the work is, and Approve is the list decision-2c.html draws, where nothing is approved in one tap @phone', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const only = await raise(impl.session, { question: 'Can a discount code stack with a gift card?', addressee: 'lead' })
  await askToEnrol(baton, { agent: 'impl-4', newAgent: true, host: 'box-c', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
  await askToEnrol(baton, { agent: 'impl-5', newAgent: true, host: 'box-e', workspaces: [{ workspace: 'PA', role: 'implementer' }] })

  // Opened with no tab named, on the Answer tab: its one card open. The
  // workspace's filter makes the page's reads one at load, so the read
  // after the send is the one that judges the tab again.
  await page.goto('/decide?ws=PA')
  const open = page.getByTestId('queue-card')
  await expect(open).toHaveAttribute('data-key', only.key)
  const card = open.getByTestId('decision-card')
  await card.getByTestId('option').first().tap()
  await page.getByTestId('send').tap()
  await page.getByTestId('send-now').tap()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  // The lists are read again and the tab is empty: the sent card stays where
  // it was, and its Next names the next tab's work (the owner's Next, R127).
  await expect(page.getByRole('tab', { name: /Answer/ })).toContainText('0')
  await page.waitForTimeout(600)
  expect(page.url()).not.toMatch(/tab=approve/)
  await expect(open).toHaveAttribute('data-key', only.key)
  const next = card.getByTestId('next-decision')
  // The two requests, and the demo's ticket waiting for approval (slice 2c
  // plan, section 0: one Approve source).
  await expect(next).toHaveText('Next: 3 to approve →')
  // Under them the search and Filters, open with the workspace's filter on.
  await expect(page.getByTestId('decide-search')).toBeVisible()
  await expect(page.getByTestId('decide-filters')).toHaveAttribute('open')
  await expect(page.getByTestId('decide-filters').locator('summary')).toHaveText('Filters · 1 on')
  await next.tap()

  // The Approve tab, as decision-2c.html draws it at 390 (R161): a list,
  // no card open in it; Approve in a batch in the page's head, above the
  // tabs; the search and the filters, not folded, above the rows; the two
  // requests and the demo's ticket, whose row says Review.
  await expect(page).toHaveURL(/tab=approve/)
  const rows = page.getByTestId('approve-row')
  await expect(rows).toHaveCount(3)
  await expect(page.getByTestId('approve-open')).toHaveCount(0)
  await expect(page.getByTestId('approve-send-bar')).toHaveCount(0)
  const toggle = page.getByTestId('approve-batch-toggle')
  await expect(toggle).toHaveText('Approve in a batch · 2 requests')
  const tabs = page.getByRole('tablist', { name: 'Decisions' })
  expect((await toggle.boundingBox())!.y).toBeLessThan((await tabs.boundingBox())!.y)
  await expect(page.getByTestId('decide-filters')).toHaveCount(0)
  await expect(page.getByTestId('filter-ws')).toBeVisible()
  const firstRow = (await rows.first().boundingBox())!
  expect((await page.getByTestId('decide-search').boundingBox())!.y).toBeLessThan(firstRow.y)
  expect((await page.getByTestId('filter-kind').boundingBox())!.y).toBeLessThan(firstRow.y)
  await expect(page.getByTestId('approve-polled')).toBeVisible()
  const ticketRow = page.locator('[data-testid="approve-row"][data-kind="approval"]')
  await expect(ticketRow).toHaveCount(1)
  await expect(ticketRow.getByTestId('approve-review')).toContainText('Review')
  // Its Review is grey, the muted text's colour, as decision-2c.html draws it.
  const review = ticketRow.getByTestId('approve-review').getByText('Review', { exact: true })
  const [colour, muted] = await review.evaluate((el) => {
    const probe = document.createElement('span')
    probe.style.color = 'var(--text-muted)'
    el.parentElement!.append(probe)
    const m = getComputedStyle(probe).color
    probe.remove()
    return [getComputedStyle(el).color, m]
  })
  expect(colour).toBe(muted)
  // Its chevron stands 5 pixels after the word, as decision-2c.html's .qrow-u.
  await expect(review).toHaveCSS('column-gap', '5px')
  expect(await scrollsSideways(page)).toBe(false)

  // Back on the Answer tab, its sent card has gone: the tab is empty and
  // says where the work is; with the filter on, its tools stay.
  await page.getByRole('tab', { name: /Answer/ }).tap()
  await expect(page.getByTestId('decide-empty')).toContainText('Nothing to decide.')
  await expect(page.getByTestId('decide-elsewhere').getByRole('link')).toHaveText('3 wait for your approval →')
  await expect(page.getByTestId('decide-search')).toBeVisible()
  // With no filter, it says that and nothing else (decision-phone.html's empty tab).
  await page.goto('/decide?tab=decide')
  await expect(page.getByTestId('decide-empty')).toContainText('Nothing to decide.')
  await expect(page.getByTestId('decide-search')).toHaveCount(0)

  // A request's row opens its card on its own page; the tap approves
  // nothing (R64). Its bar says what stops Approve, whole on up to two
  // lines beside Deny… and Approve, the bar about 67 pixels (R1-26's
  // budget).
  await page.goto('/decide?tab=approve')
  const row = page.locator('[data-testid="approve-row"][data-kind="request"]').filter({ hasText: 'box-c' })
  const id = await row.getAttribute('data-id')
  await row.getByRole('link').tap()
  await expect(page).toHaveURL(new RegExp(`/approve/${id}$`))
  await expect(page.getByTestId('request-card')).toHaveAttribute('data-state', 'pending')
  const bar = page.getByTestId('approve-send-bar')
  await expect(bar.getByTestId('send')).toHaveText('Approve')
  const words = await phoneBarWords(bar)
  expect(words, JSON.stringify(words)).toMatchObject({ texts: ['Type the code the device shows.'], cut: false })
  expect(words.lines).toBeLessThanOrEqual(2)
  expect(words.height).toBeLessThanOrEqual(76)
  expect(want(await lead.web.call('GET', `/v1/enrolment-requests/${id}`), 200, 'enrolment.get').request.state).toBe('pending')
})

test('on a phone the Approve tab lists the item that expires first at the top, though the proposals are read before the requests @phone', async ({ leadPage: page, lead, baton }) => {
  // A proposal (7 days) and a request (10 minutes) wait on lead.
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const before = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'web-ui'] } }, { ws: 'PA' }, 'A label for the web UI.')
  await askToEnrol(baton, { agent: 'impl-4', newAgent: true, host: 'box-c', workspaces: [{ workspace: 'PA', role: 'implementer' }] })
  // The requests' list answers well after the proposals' list.
  await page.route('**/v1/enrolment-requests?*', async (route) => {
    await new Promise((r) => setTimeout(r, 1_500))
    await route.continue()
  })
  await page.goto('/decide?tab=approve')
  // The request, the proposal, then the demo's ticket waiting for
  // approval, in the Approve source's order: what falls due first leads,
  // and no row is listed until both lists are read.
  const rows = page.getByTestId('approve-row')
  await expect(rows).toHaveCount(3)
  await expect(rows.nth(0)).toHaveAttribute('data-kind', 'request')
  await expect(rows.nth(0)).toContainText('impl-4 (a new agent) asks to connect from box-c')
  await expect(rows.nth(1)).toHaveAttribute('data-kind', 'proposal')
  await expect(rows.nth(2)).toHaveAttribute('data-kind', 'approval')
})

test('Decided lists what was answered or withdrawn, newest first, with the answer as given and who gave it', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PZ', name: 'Packaging', admin: 'lead' }), 201, 'workspace.create')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const answered = await raise(impl.session, { question: 'Do gift cards apply before shipping?', addressee: 'lead' })
  const comment = 'Shipping is paid last,\nafter every discount.'
  want(await answer(lead.web, answered.key, { kind: 'option', option: 'A', comment }), 201, 'decision.answer')
  const gone = await raise(impl.session, { question: 'Should a code apply to items on sale?', addressee: 'lead' })
  const v = await decision(impl.session, gone.key)
  want(await impl.session.call('POST', `/v1/decisions/${gone.key}/withdraw`, { expected_version: v.version, reason: 'The sale rules answer it.' }), 200, 'decision.withdraw')
  const waiting = await raise(impl.session, { question: 'Round each line, or only the total?', addressee: 'lead' })

  await page.goto('/decide?tab=decided')
  await expect(page.getByRole('tab', { name: 'Decided' })).toHaveAttribute('aria-selected', 'true')
  // No count: nothing there waits.
  await expect(page.getByRole('tab', { name: 'Decided' })).toHaveText('Decided')
  await expect(page.getByTestId('tab-explanation')).toHaveText('Decisions answered, applied by default or withdrawn, newest first, each with its answer as given and who gave it.')
  const rows = page.getByTestId('decided-row')
  await expect(rows).toHaveCount(2)
  await expect(rows.nth(0)).toHaveAttribute('data-key', gone.key)
  await expect(rows.nth(1)).toHaveAttribute('data-key', answered.key)
  await expect(page.locator(`[data-testid="decided-row"][data-key="${waiting.key}"]`)).toHaveCount(0)
  // The answer as given, line breaks kept, and who gave it; who withdrew the other.
  await expect(rows.nth(1).getByTestId('decided-answer-who')).toContainText('lead')
  await expect(rows.nth(1).getByTestId('decided-answer-comment')).toHaveText(comment)
  await expect(rows.nth(0).getByTestId('decided-withdrawn')).toContainText('Withdrawn by impl-1')
  // The page's workspace filter scopes it, as it does the other tabs.
  const folded = page.getByTestId('decide-filters')
  if (await folded.isVisible()) await folded.locator('summary').click()
  await page.getByTestId('filter-ws').selectOption('PZ')
  await expect(page.getByTestId('decided-empty')).toContainText('Nothing decided yet.')
  await page.getByTestId('filter-ws').selectOption('')
  await expect(rows).toHaveCount(2)
  // A row opens the decision's page.
  await rows.nth(1).getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/d/${answered.key}$`))
  await expect(queueItems(page)).toHaveCount(0)
})
